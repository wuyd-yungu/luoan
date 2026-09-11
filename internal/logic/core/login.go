package core

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"luoan/internal/backend"
)

// ProfileLoader 玩家档案读取（数据层就绪后注入，逻辑层不依赖具体存储实现）
type ProfileLoader func(ctx context.Context, playerID int64) (name string, level int32)

// loginTimeout 登录流水线在玩家线程上执行的等待上限：
// 超过即判定失败（回错误码 101），避免 DB 故障时 gate 转发一直挂着。
const loginTimeout = 5 * time.Second

// Login 登录编排：创建玩家容器、启动玩家专属执行线程、在玩家线程上
// 跑登录/下线流水线、维护在线表。
// 与协议分发解耦：Handle 只负责"取容器 + 投递"，登录怎么建容器由本类负责。
//
// 并发模型：Enter/Kick 只投递任务到玩家线程（player goroutine），
// 登录流水线与下线清理都在该线程上串行执行，与业务消息无竞争。
type Login struct {
	mu          sync.Mutex // 串行化 Enter，防止同玩家并发重复建容器
	sessions    *Players
	factories   []Factory                     // 模块工厂列表（登录时按此实例化 Service）
	loadProfile ProfileLoader                 // 玩家档案读取（Configure 后注入）
	push        func(playerID int64) PushFunc // 推送回调工厂（注入 pusher 后生成）
}

// NewLogin 创建登录编排器
func NewLogin(sessions *Players, factories []Factory) *Login {
	return &Login{sessions: sessions, factories: factories}
}

// SetProfileLoader 注入玩家档案读取（数据层就绪后调用）
func (l *Login) SetProfileLoader(fn ProfileLoader) {
	l.loadProfile = fn
}

// SetPusher 注入推送回调工厂：进游戏时绑定到玩家（logic -> gate -> 客户端）
func (l *Login) SetPusher(push func(playerID int64) PushFunc) {
	l.push = push
}

// Enter 玩家进入游戏：创建容器并启动玩家线程，登录流水线在该线程上执行并
// 等待结果（失败回错误码，容器不登记在线表）；已在线直接复用容器（幂等）。
func (l *Login) Enter(ctx context.Context, playerID int64) (*Player, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if p := l.sessions.Get(playerID); p != nil {
		log.Printf("[logic] player %d already online, reuse container state=%s seq=%s", playerID, p.State(), backend.SeqFrom(ctx))
		return p, nil
	}

	name, level := fmt.Sprintf("player-%d", playerID), int32(1)
	if l.loadProfile != nil {
		name, level = l.loadProfile(ctx, playerID)
	}

	p := NewPlayer(playerID, name, level, l.factories)
	p.Start()
	if l.push != nil {
		p.SetPusher(l.push(playerID))
	}

	if err := l.runOnPlayer(p, func() error { return p.Login() }); err != nil {
		l.stopPlayer(p) // 登录失败：让玩家线程退出，回收容器
		return nil, fmt.Errorf("player %d login pipeline failed: %w", playerID, err)
	}

	l.sessions.Put(p)
	log.Printf("[logic] player %d login ok, state=%s name=%s level=%d seq=%s", playerID, p.State(), p.Name(), p.Level(), backend.SeqFrom(ctx))
	return p, nil
}

// OnlineCount 当前在线玩家数（委托在线会话表）
func (l *Login) OnlineCount() int {
	return l.sessions.Count()
}

// Kick 玩家下线：投递下线任务到玩家线程（OnSave 落库 -> OnLogout 清理 ->
// 线程退出，全部在玩家 goroutine 内完成）。由 gate 断连通知触发；幂等。
func (l *Login) Kick(ctx context.Context, playerID int64) {
	p := l.sessions.Get(playerID)
	if p == nil {
		return
	}
	if err := p.Enqueue(func() {
		if l.sessions.Remove(playerID) == nil {
			return // 已被并发下线任务处理，幂等
		}
		p.Logout()
		p.Close()
		log.Printf("[logic] player %d logged out seq=%s", playerID, backend.SeqFrom(ctx))
	}); err != nil {
		log.Printf("[logic] kick player %d failed: %v", playerID, err)
	}
}

// runOnPlayer 在玩家线程上运行任务并等待结果（带超时防挂死）
func (l *Login) runOnPlayer(p *Player, fn func() error) error {
	done := make(chan error, 1)
	if err := p.Enqueue(func() { done <- fn() }); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-time.After(loginTimeout):
		return fmt.Errorf("player %d login timeout after %s", p.ID(), loginTimeout)
	}
}

// stopPlayer 让玩家线程在消费完当前任务后退出（回收 goroutine 与 mailbox）。
// 用于登录失败路径（容器未登记在线表，无后续任务）。
func (l *Login) stopPlayer(p *Player) {
	if err := p.Enqueue(func() { p.Close() }); err != nil {
		// 线程已退出（如 panic），无需处理
		return
	}
}
