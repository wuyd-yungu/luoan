package logic

import (
	"context"
	"fmt"
	"log"

	"luoan/internal/logic/player"
)

// ProfileLoader 玩家档案读取（数据层就绪后注入，逻辑层不依赖具体存储实现）
type ProfileLoader func(ctx context.Context, playerID int64) (name string, level int32)

// LoginOrchestrator 登录编排：创建玩家容器、跑登录流水线、维护在线表。
// 与协议分发解耦：Handle 只负责"取容器 + 分发"，登录怎么建容器由本类负责。
type LoginOrchestrator struct {
	sessions    *SessionManager
	factories   []player.Factory                     // 模块工厂列表（登录时按此实例化 Service）
	loadProfile ProfileLoader                        // 玩家档案读取（Configure 后注入）
	push        func(playerID int64) player.PushFunc // 推送回调工厂（注入 pusher 后生成）
}

// NewLoginOrchestrator 创建登录编排器
func NewLoginOrchestrator(sessions *SessionManager, factories []player.Factory) *LoginOrchestrator {
	return &LoginOrchestrator{sessions: sessions, factories: factories}
}

// SetProfileLoader 注入玩家档案读取（数据层就绪后调用）
func (o *LoginOrchestrator) SetProfileLoader(fn ProfileLoader) {
	o.loadProfile = fn
}

// SetPusher 注入推送回调工厂：进游戏时绑定到玩家（logic -> gate -> 客户端）
func (o *LoginOrchestrator) SetPusher(push func(playerID int64) player.PushFunc) {
	o.push = push
}

// Enter 玩家进入游戏：已在线直接复用容器（幂等）；否则创建容器跑登录流水线
// （各模块 OnInit -> OnLogin 加载数据）并加入在线表。
// 登录失败返回 error（容器不登记在线表），由上层回错误码。
func (o *LoginOrchestrator) Enter(ctx context.Context, playerID int64) (*player.Player, error) {
	if p := o.sessions.Get(playerID); p != nil {
		log.Printf("[logic] player %d already online, reuse container state=%s", playerID, p.State())
		return p, nil
	}

	name, level := fmt.Sprintf("player-%d", playerID), int32(1)
	if o.loadProfile != nil {
		name, level = o.loadProfile(ctx, playerID)
	}

	p := player.NewPlayer(playerID, name, level, o.factories)
	if err := p.Login(); err != nil {
		return nil, fmt.Errorf("player %d login pipeline failed: %w", playerID, err)
	}
	if o.push != nil {
		p.SetPusher(o.push(playerID))
	}
	o.sessions.Put(p)
	log.Printf("[logic] player %d login ok, state=%s name=%s level=%d", playerID, p.State(), p.Name(), p.Level())
	return p, nil
}

// Kick 玩家下线：移出在线表并跑下线流水线（OnSave 落库 -> OnLogout 清理，幂等）。
// 由 gate 断连通知/空闲超时回收等触发。
func (o *LoginOrchestrator) Kick(ctx context.Context, playerID int64) {
	p := o.sessions.Remove(playerID)
	if p == nil {
		return
	}
	p.Logout()
	log.Printf("[logic] player %d logged out", playerID)
}
