package player

import (
	"fmt"
	"sync"

	gatepb "luoan/api/gate/v1"

	"google.golang.org/protobuf/proto"
)

// Player 玩家模块化容器：持有该玩家的一组 Service 实例 + 登录状态。
// 每个在线玩家一个实例，gate 粘性路由保证其请求固定落在同一 logic 实例，
// 因此这里的数据就是权威内存态。
type Player struct {
	id    int64
	name  string
	level int32

	mu       sync.RWMutex
	st       State
	svcOrder []Service
	svcs     map[ServiceType]Service

	push func(msgType uint32, cmd uint32, body []byte) error // 推送回调（进游戏时注入，经 gate 下发客户端）
}

// PushFunc 推送回调：msgType 为帧头消息类型（RESP 响应 / NOTIFY 通知），
// cmd 为协议号（与请求共用），body 为序列化后的业务消息体。
type PushFunc = func(msgType uint32, cmd uint32, body []byte) error

// NewPlayer 创建玩家容器：按工厂列表实例化一组 Service 并建立注册表。
// factories 的顺序即 Pipeline 各阶段（OnInit/OnLogin/OnSave/OnLogout）的执行顺序，
// 基础模块放前面、依赖基础模块的放后面。
func NewPlayer(id int64, name string, level int32, factories []Factory) *Player {
	p := &Player{
		id:    id,
		name:  name,
		level: level,
		st:    StateCreating,
		svcs:  make(map[ServiceType]Service, len(factories)),
	}
	for _, f := range factories {
		s := f()
		if s == nil {
			continue
		}
		p.svcOrder = append(p.svcOrder, s)
		p.svcs[s.Type()] = s
	}
	return p
}

// ID 玩家 ID
func (p *Player) ID() int64 { return p.id }

// Name 玩家名（来自账号档案）
func (p *Player) Name() string { return p.name }

// Level 等级
func (p *Player) Level() int32 { return p.level }

// State 当前登录状态
func (p *Player) State() State {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.st
}

// Ready 是否已就绪（可放行业务消息）
func (p *Player) Ready() bool { return p.State() == StateReady }

// SetPusher 注入推送回调（登录/进游戏时由框架绑定到本玩家）。
// push 实现：logic -> backend.Pusher.Push -> gate -> 目标玩家 WS 长连接。
func (p *Player) SetPusher(push PushFunc) {
	p.push = push
}

// Respond 推送请求响应（msg_type=RESP，cmd 与请求一致）：
// 业务 handler 的"回参"通道。msg 为对应 proto 响应消息；返回 nil 表示已投递给 gate。
func (p *Player) Respond(cmd uint32, msg proto.Message) error {
	return p.pushTo(uint32(gatepb.MsgType_MSG_TYPE_RESP), cmd, msg)
}

// Notify 推送主动通知（msg_type=NOTIFY，无对应请求）：
// 系统消息、战斗广播等。cmd 为通知协议号（各服务自定），msg 为通知消息体。
func (p *Player) Notify(cmd uint32, msg proto.Message) error {
	return p.pushTo(uint32(gatepb.MsgType_MSG_TYPE_NOTIFY), cmd, msg)
}

// pushTo 推送实现：序列化消息后走注入的推送回调
func (p *Player) pushTo(msgType uint32, cmd uint32, msg proto.Message) error {
	if p.push == nil {
		return fmt.Errorf("player %d: pusher not set (enter game first)", p.id)
	}
	body, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("player %d: marshal push type=%d cmd=%d: %w", p.id, msgType, cmd, err)
	}
	return p.push(msgType, cmd, body)
}

// transition 状态迁移：非法迁移返回 error（开发期暴露状态机设计错误）
func (p *Player) transition(to State) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !canTransition(p.st, to) {
		return fmt.Errorf("player %d illegal state transition %s -> %s", p.id, p.st, to)
	}
	p.st = to
	return nil
}

// GetService 按模块类型取 Service；未注册返回 nil
func (p *Player) GetService(t ServiceType) Service {
	return p.svcs[t]
}

// Services 按注册顺序返回全部模块实例（登录流水线/登录数据收集遍历用）
func (p *Player) Services() []Service {
	return p.svcOrder
}

// Get 泛型取模块，类型安全：player.Get[bag.BagService](p)
func Get[T Service](p *Player) (T, bool) {
	var zero T
	s, ok := p.svcs[zero.Type()]
	if !ok {
		return zero, false
	}
	t, ok := s.(T)
	if !ok {
		return zero, false
	}
	return t, true
}

// Require 泛型取模块，取不到直接 panic（用于已确认必有的模块，减少 error 噪音）
func Require[T Service](p *Player) T {
	t, ok := Get[T](p)
	if !ok {
		panic(fmt.Sprintf("player %d: service %s not registered", p.id, t.Type()))
	}
	return t
}
