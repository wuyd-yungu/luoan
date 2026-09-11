package gate

import (
	"context"
	"log"
	"sync"
	"time"

	pb "luoan/api/gate/v1"

	"luoan/internal/etcd"
)

// InstanceSelector 服务实例选择器：路由层只依赖这个最小接口，
// 生产实现为 discovery.EtcdDiscovery，测试可注入内存实现。
type InstanceSelector interface {
	// WatchService 开始监听指定服务
	WatchService(serviceName string) error
	// SelectOne 选一个可用实例
	SelectOne(serviceName string) (*etcd.ServiceInstance, error)
}

// 错误码约定（与 gateserver 框架一致）：
// 0 成功；1-99 网关层错误；>=100 后端业务错误
const (
	// ErrCodeForwardFailed gate 转发后端失败（后端无实例/连接失败/超时）
	ErrCodeForwardFailed = 1
	// ErrCodeAuthFailed 未认证 / token 无效或过期，连接被拒绝
	ErrCodeAuthFailed = 2
)

// serverTypeToServiceName ServerType 枚举 → etcd 服务名
func serverTypeToServiceName(t pb.ServerType) string {
	switch t {
	case pb.ServerType_SERVER_TYPE_LOGIC:
		return "logic"
	case pb.ServerType_SERVER_TYPE_CHAT:
		return "chat"
	case pb.ServerType_SERVER_TYPE_BATTLE:
		return "battle"
	case pb.ServerType_SERVER_TYPE_LOGIN:
		return "login"
	default:
		return ""
	}
}

// Forwarder 后端消息转发通道抽象（gRPC 实现见 forwarder.go）。
// 注意：实例选择由 Router 完成（粘性路由），这里只负责"发给哪个地址"。
type Forwarder interface {
	// ForwardTo 把消息转发给指定实例地址，返回后端回包
	ForwardTo(ctx context.Context, addr string, req *pb.GateToBackend) (*pb.BackendToGate, error)
	// KickPlayer 通知后端服务该玩家已断线（回收玩家内存态）
	KickPlayer(ctx context.Context, addr string, playerID int64)
}

// Router 客户端消息路由：心跳回包、按 target_server 粘性转发后端。
//
// 粘性路由：玩家 auth 通过后（长链合法），首次向某服务（logic/chat/battle）发消息时
// 从 etcd 选一个实例并记录 playerID -> 实例 的绑定；后续该玩家的消息固定发往该实例，
// 保证玩家会话始终落在同一个后端实例（断线时由 Server 调用 UnbindPlayer 清理）。
type Router struct {
	disc           InstanceSelector
	forwarder      Forwarder
	defaultTimeout time.Duration
	timeouts       map[pb.ServerType]time.Duration // 按服务类型分级超时

	mu     sync.RWMutex
	routes map[int64]map[pb.ServerType]string // playerID -> (serviceType -> instance addr)
}

// NewRouter 创建路由；timeouts 为空时全部使用 defaultTimeout
func NewRouter(disc InstanceSelector, f Forwarder, defaultTimeout time.Duration, timeouts map[pb.ServerType]time.Duration) *Router {
	if defaultTimeout <= 0 {
		defaultTimeout = 3 * time.Second
	}
	return &Router{
		disc:           disc,
		forwarder:      f,
		defaultTimeout: defaultTimeout,
		timeouts:       timeouts,
		routes:         make(map[int64]map[pb.ServerType]string),
	}
}

// bind 记录玩家在某服务上绑定的实例
func (r *Router) bind(playerID int64, target pb.ServerType, addr string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.routes[playerID]
	if m == nil {
		m = make(map[pb.ServerType]string)
		r.routes[playerID] = m
	}
	if m[target] != addr {
		m[target] = addr
		log.Printf("[router] bind player=%d target=%v -> %s", playerID, target, addr)
	}
}

// instanceFor 取玩家在某服务上绑定的实例地址
func (r *Router) instanceFor(playerID int64, target pb.ServerType) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if m, ok := r.routes[playerID]; ok {
		addr, ok := m[target]
		return addr, ok
	}
	return "", false
}

// UnbindPlayer 玩家断线时清理其全部服务绑定，返回断开前绑定的服务实例
// （调用方据此通知各后端回收玩家，如 logic 的下线清理）。
func (r *Router) UnbindPlayer(playerID int64) map[pb.ServerType]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.routes[playerID]
	if !ok {
		return nil
	}
	delete(r.routes, playerID)
	log.Printf("[router] unbind player=%d services=%v", playerID, m)
	return m
}

// HandleMessage 处理一条客户端消息（玩家绑定由上层 Server 负责）
func (r *Router) HandleMessage(sess ClientSession, pkt *pb.GateClientMsg) {
	switch pkt.MsgType {
	case pb.MsgType_MSG_TYPE_PING:
		r.handlePing(sess, pkt)
	case pb.MsgType_MSG_TYPE_REQ:
		r.forwardToService(sess, pkt)
	default:
		log.Printf("unknown msg type:%v player=%d", pkt.MsgType, sess.PlayerID())
	}
}

// handlePing 心跳：原样回 PONG
func (r *Router) handlePing(sess ClientSession, pkt *pb.GateClientMsg) {
	pong := &pb.GateClientMsg{
		Version:  pkt.Version,
		Seq:      pkt.Seq,
		MsgType:  pb.MsgType_MSG_TYPE_PONG,
		PlayerId: pkt.PlayerId,
	}
	if err := sess.WriteMsg(pong); err != nil {
		log.Printf("write pong err: %v", err)
	}
}

// NotifyKicked 通知各后端服务该玩家已断线（断线清理时调用）。
// 异步尽力而为：逐个实例调 KickPlayer（3s 超时），失败仅日志，不阻塞断线流程。
func (r *Router) NotifyKicked(playerID int64, bound map[pb.ServerType]string) {
	if r.forwarder == nil {
		return
	}
	for _, addr := range bound {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		r.forwarder.KickPlayer(ctx, addr, playerID)
		cancel()
	}
}

// forwardToService 构造 GateToBackend 转发后端，回包推回客户端
func (r *Router) forwardToService(sess ClientSession, pkt *pb.GateClientMsg) {
	if r.forwarder == nil {
		log.Printf("forwarder not set, drop msg player=%d seq=%s", sess.PlayerID(), pkt.Seq)
		return
	}

	// player_id 以会话绑定为准，不信任客户端传值，防止伪造；cmd 协议号原样透传
	req := &pb.GateToBackend{
		Version:  pkt.Version,
		Seq:      pkt.Seq,
		PlayerId: sess.PlayerID(),
		Cmd:      pkt.Cmd,
		Body:     pkt.Body,
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeoutFor(pkt.TargetServer))
	defer cancel()

	// 粘性路由：先查玩家在目标服务上的绑定实例，无则从 etcd 选一个并记录
	svcName := serverTypeToServiceName(pkt.TargetServer)
	if svcName == "" {
		log.Printf("invalid target server %v player=%d seq=%s", pkt.TargetServer, sess.PlayerID(), pkt.Seq)
		_ = sess.WriteMsg(&pb.GateClientMsg{
			Seq:       pkt.Seq,
			MsgType:   pb.MsgType_MSG_TYPE_RESP,
			PlayerId:  sess.PlayerID(),
			ErrorCode: ErrCodeForwardFailed,
		})
		return
	}
	addr, ok := r.instanceFor(sess.PlayerID(), pkt.TargetServer)
	if !ok {
		inst, err := r.disc.SelectOne(svcName)
		if err != nil {
			log.Printf("select instance of %s failed: %v player=%d seq=%s", svcName, err, sess.PlayerID(), pkt.Seq)
			_ = sess.WriteMsg(&pb.GateClientMsg{
				Seq:       pkt.Seq,
				MsgType:   pb.MsgType_MSG_TYPE_RESP,
				PlayerId:  sess.PlayerID(),
				ErrorCode: ErrCodeForwardFailed,
			})
			return
		}
		addr = inst.Addr
		r.bind(sess.PlayerID(), pkt.TargetServer, addr)
	} else {
		log.Printf("[router] sticky route player=%d target=%v -> %s", sess.PlayerID(), pkt.TargetServer, addr)
	}

	resp, err := r.forwarder.ForwardTo(ctx, addr, req)
	if err != nil {
		log.Printf("forward to %v failed: %v player=%d seq=%s", pkt.TargetServer, err, sess.PlayerID(), pkt.Seq)
		// 返回错误码给客户端，由客户端决定是否重发；游戏指令不自动重试
		_ = sess.WriteMsg(&pb.GateClientMsg{
			Seq:       pkt.Seq,
			MsgType:   pb.MsgType_MSG_TYPE_RESP,
			PlayerId:  sess.PlayerID(),
			ErrorCode: ErrCodeForwardFailed,
		})
		return
	}

	// 后端已自行推送响应（无回包体、无错误码）：不再下发，避免客户端收到空消息
	if resp.ErrorCode == 0 && len(resp.Body) == 0 {
		return
	}

	// 后端回包：按 player_id 推给客户端，cmd 原样带回便于客户端匹配
	back := &pb.GateClientMsg{
		Seq:       resp.Seq,
		MsgType:   resp.MsgType,
		PlayerId:  resp.PlayerId,
		Cmd:       resp.Cmd,
		Body:      resp.Body,
		ErrorCode: resp.ErrorCode,
	}
	if err := sess.WriteMsg(back); err != nil {
		log.Printf("write backend resp err: %v", err)
	}
}

// timeoutFor 取该服务的转发超时，未配置则用默认值
func (r *Router) timeoutFor(target pb.ServerType) time.Duration {
	if r.timeouts != nil {
		if t, ok := r.timeouts[target]; ok && t > 0 {
			return t
		}
	}
	return r.defaultTimeout
}
