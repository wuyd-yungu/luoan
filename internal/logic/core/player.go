package core

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
	"sync"

	gatepb "luoan/api/gate/v1"

	"google.golang.org/protobuf/proto"
)

// ErrPlayerStopped 玩家执行线程已退出（下线/登录失败），任务无法投递。
var ErrPlayerStopped = fmt.Errorf("player goroutine stopped")

// mailboxCap 玩家执行队列容量：阻塞投递自带背压（gate 转发随之阻塞），
// 256 足够覆盖一波突发消息，又不至于让下游等待过久。
const mailboxCap = 256

// Player 玩家模块化容器：持有该玩家的一组 Service 实例 + 登录状态。
// 每个在线玩家一个实例，gate 粘性路由保证其请求固定落在同一 logic 实例，
// 因此这里的数据就是权威内存态。
//
// 【并发模型】每个玩家一条专属执行线程（goroutine）：从登录流水线、业务消息
// 处理到下线清理，全部经 Enqueue 投递到 mailbox 由该线程串行执行。玩家状态与
// 模块数据只在该线程上被访问，业务代码无需加锁（actor 模式，Go 惯例
// "不要通过共享内存通信，而要通过通信共享内存"）。
type Player struct {
	id    int64
	name  string
	level int32

	mu       sync.RWMutex
	st       PlayerState
	svcOrder []Service
	svcs     map[ServiceType]Service

	push PushFunc // 推送回调（进游戏时注入，经 gate 下发客户端；ctx 携带请求 seq/transId）

	dirty bool // 脏标记：业务改数据后 MarkDirty()，任务结束统一 Save（仅玩家线程访问，无需锁）

	mailbox   chan func()   // 玩家专属执行队列（仅 Start 的 goroutine 消费）
	done      chan struct{} // close 表示执行线程已退出（Enqueue 据此快速失败）
	startOnce sync.Once
	closeOnce sync.Once
}

// PushFunc 推送回调：ctx 为当前请求上下文（携带 seq/transId，日志与 gate 回包用），
// msgType 为帧头消息类型（RESP 响应 / NOTIFY 通知），cmd 为协议号（与请求共用），
// body 为序列化后的业务消息体。
type PushFunc = func(ctx context.Context, msgType uint32, cmd uint32, body []byte) error

// NewPlayer 创建玩家容器：按工厂列表实例化一组 Service 并建立注册表。
// factories 的顺序即 Pipeline 各阶段（OnInit/OnLogin/OnSave/OnLogout）的执行顺序，
// 基础模块放前面、依赖基础模块的放后面。
func NewPlayer(id int64, name string, level int32, factories []Factory) *Player {
	p := &Player{
		id:      id,
		name:    name,
		level:   level,
		st:      PlayerStateCreating,
		svcs:    make(map[ServiceType]Service, len(factories)),
		mailbox: make(chan func(), mailboxCap),
		done:    make(chan struct{}),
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

// Start 启动玩家专属执行线程：该玩家的所有任务（登录/业务/下线）从此
// 都在这条 goroutine 上串行执行。登录流程（Login.Enter）调用，只启动一次。
func (p *Player) Start() {
	p.startOnce.Do(func() { go p.loop() })
}

// loop 玩家执行线程主体：串行消费 mailbox 里的任务。
// panic 不跨任务传播：单条任务崩溃只终止该任务，玩家线程继续；
// 线程正常退出（Close）或异常终止后，Enqueue 返回 ErrPlayerStopped。
func (p *Player) loop() {
	defer close(p.done)
	for task := range p.mailbox {
		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[player] player %d task panic: %v\n%s", p.id, r, debug.Stack())
				}
			}()
			task()
		}()
		// 任务结束统一落库：本任务若有数据变更（MarkDirty），一次 Save 全部模块
		p.saveIfDirty()
	}
}

// saveIfDirty 有脏标记才统一保存（玩家线程内调用）
func (p *Player) saveIfDirty() {
	if !p.dirty {
		return
	}
	p.Save()
}

// MarkDirty 标记玩家数据已变更：业务代码在玩家线程上修改数据后调用。
// 玩家线程在每条任务处理完后统一 Save（各模块 OnSave 落库），无需业务关心保存时机。
func (p *Player) MarkDirty() {
	p.dirty = true
}

// IsDirty 是否有未落库的数据变更（仅玩家线程/测试读取）
func (p *Player) IsDirty() bool {
	return p.dirty
}

// Save 统一落库：按注册顺序调各模块 OnSave 并清除脏标记。
// 模块 OnSave 内部失败需自行处理（可再次 MarkDirty 等下次保存重试）。
func (p *Player) Save() {
	for _, s := range p.svcOrder {
		s.OnSave(p)
	}
	p.dirty = false
}

// Enqueue 投递任务到玩家执行线程（FIFO 串行）。
// 阻塞式投递：玩家处理不过来时自然背压到 gate 转发，不丢消息；
// 玩家线程已退出返回 ErrPlayerStopped。
func (p *Player) Enqueue(task func()) error {
	select {
	case <-p.done:
		return ErrPlayerStopped
	case p.mailbox <- task:
		return nil
	}
}

// Close 停止玩家执行线程：必须在玩家线程内的任务里调用（下线任务），
// 由消费方关闭 mailbox 安全无 panic；外部调用方一律走 Enqueue。
func (p *Player) Close() {
	p.closeOnce.Do(func() { close(p.mailbox) })
}

// ID 玩家 ID
func (p *Player) ID() int64 { return p.id }

// Name 玩家名（来自账号档案）
func (p *Player) Name() string { return p.name }

// Level 等级
func (p *Player) Level() int32 { return p.level }

// State 当前登录状态
func (p *Player) State() PlayerState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.st
}

// Ready 是否已就绪（可放行业务消息）
func (p *Player) Ready() bool { return p.State() == PlayerStateReady }

// SetPusher 注入推送回调（登录/进游戏时由框架绑定到本玩家）。
// push 实现：logic -> backend.Pusher.Push -> gate -> 目标玩家 WS 长连接。
func (p *Player) SetPusher(push PushFunc) {
	p.push = push
}

// Respond 推送请求响应（msg_type=RESP，cmd 与请求一致）：
// 业务 handler 的"回参"通道。ctx 为当前请求上下文（携带 seq，透传到客户端帧便于匹配），
// msg 为对应 proto 响应消息；返回 nil 表示已投递给 gate。
func (p *Player) Respond(ctx context.Context, cmd uint32, msg proto.Message) error {
	return p.pushTo(ctx, uint32(gatepb.MsgType_MSG_TYPE_RESP), cmd, msg)
}

// Notify 推送主动通知（msg_type=NOTIFY，无对应请求）：
// 系统消息、战斗广播等。cmd 为通知协议号（各服务自定），msg 为通知消息体。
func (p *Player) Notify(ctx context.Context, cmd uint32, msg proto.Message) error {
	return p.pushTo(ctx, uint32(gatepb.MsgType_MSG_TYPE_NOTIFY), cmd, msg)
}

// pushTo 推送实现：序列化消息后走注入的推送回调
func (p *Player) pushTo(ctx context.Context, msgType uint32, cmd uint32, msg proto.Message) error {
	if p.push == nil {
		return fmt.Errorf("player %d: pusher not set (enter game first)", p.id)
	}
	body, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("player %d: marshal push type=%d cmd=%d: %w", p.id, msgType, cmd, err)
	}
	return p.push(ctx, msgType, cmd, body)
}

// transition 状态迁移：非法迁移返回 error（开发期暴露状态机设计错误）
func (p *Player) transition(to PlayerState) error {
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

// Get 泛型取模块，类型安全：Get[bag.BagService](p)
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
		var zero T
		panic(fmt.Sprintf("player %d: service %T not registered", p.id, zero))
	}
	return t
}
