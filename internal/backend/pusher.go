// 后端 -> gate 主动推送：聊天广播、战斗状态同步等。
// 后端通过 etcd 发现 gate 实例，调用其 GatePushService.Push 把消息推给在线玩家。
package backend

import (
	"context"
	"log"
	"sync"
	"time"

	pb "luoan/api/gate/v1"
	"luoan/internal/etcd/discovery"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Pusher 后端推送器：向 gate 推送消息给指定玩家
type Pusher struct {
	disc  *discovery.EtcdDiscovery
	mu    sync.Mutex
	conns map[string]*grpc.ClientConn // gate addr -> conn
}

// NewPusher 创建推送器；调用前需先 discovery.WatchService("gate")
func NewPusher(disc *discovery.EtcdDiscovery) *Pusher {
	return &Pusher{
		disc:  disc,
		conns: make(map[string]*grpc.ClientConn),
	}
}

// Push 推送一条业务消息给指定玩家。
// msgType：帧头消息类型（RESP 请求响应 / NOTIFY 主动通知），cmd 为协议号，body 为业务消息体。
// seq 从 ctx 取（请求链路注入的 transId）：RESP 推送时原样带回客户端，便于请求-响应匹配。
func (p *Pusher) Push(ctx context.Context, playerID int64, msgType uint32, cmd uint32, body []byte) error {
	seq := SeqFrom(ctx)
	inst, err := p.disc.SelectOne("gate")
	if err != nil {
		return err
	}
	conn, err := p.connFor(inst.Addr)
	if err != nil {
		return err
	}
	resp, err := pb.NewGatePushServiceClient(conn).Push(ctx, &pb.GatePushReq{
		PlayerId: playerID,
		Cmd:      cmd,
		Body:     body,
		MsgType:  pb.MsgType(msgType),
		Seq:      seq,
	})
	if err != nil {
		return err
	}
	if resp.ErrorCode != 0 {
		log.Printf("[pusher] push player=%d type=%d cmd=%d seq=%s failed: %s", playerID, msgType, cmd, seq, resp.Msg)
		return nil // 目标不在线等属业务可接受情况，不视为错误
	}
	return nil
}

// connFor 按 gate 地址取复用连接
func (p *Pusher) connFor(addr string) (*grpc.ClientConn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.conns[addr]; ok {
		return c, nil
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	p.conns[addr] = conn
	return conn, nil
}

// Close 关闭全部连接
func (p *Pusher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for addr, c := range p.conns {
		_ = c.Close()
		delete(p.conns, addr)
	}
}

// EnsurePusher 确保 Handler 已 watch gate 并配置好推送器（幂等）
func EnsurePusher(h Handler, disc *discovery.EtcdDiscovery) *Pusher {
	if err := disc.WatchService("gate"); err != nil {
		log.Printf("[backend] watch gate failed: %v", err)
	}
	pusher := NewPusher(disc)
	if pa, ok := h.(PushAware); ok {
		pa.SetupPusher(pusher)
	}
	return pusher
}

// PushAware 可选接口：Handler 需要主动推送给玩家时实现，框架注入 Pusher
type PushAware interface {
	SetupPusher(p *Pusher)
}

// PushCtx 构造带超时的推送上下文（业务推送默认 3s）
func PushCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 3*time.Second)
}
