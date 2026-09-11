package logic

import (
	"context"
	"errors"
	"fmt"
	"log"

	"luoan/internal/backend"
	"luoan/internal/logic/core"
	"luoan/internal/logic/handler"

	"google.golang.org/protobuf/proto"
)

// dispatch.go 协议分发门面（单一职责）：实现 backend.Handler，把 gate 转发来的
// 消息投递到玩家专属执行线程（player goroutine）按协议号分发。不包含任何业务细节。

// Handle 按协议号分发（backend.Handler 实现）。
// CMD_ENTER_GAME：经 core.Login 登录（玩家线程上跑流水线并等待结果，失败回错误码 101）；
// 其他协议：要求玩家已在线（已 Enter），否则回错误码 102。
// 业务分发统一投递到玩家线程：与该玩家的登录/下线/其它消息串行执行，
// 保证"从入口到结束都在玩家自己的虚拟线程上"，模块数据无需加锁。
// 业务响应由 handler 经 p.Respond 推送，本方法返回 backend.ErrNoReply（框架回空包，gate 不下发）。
func (h *LogicHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	pr, ok := h.reg.Lookup(cmd)
	if !ok {
		return nil, core.NewError(core.ErrCodeUnknownCmd, "unknown cmd %d", cmd)
	}

	if cmd == handler.CmdEnterGame {
		p, err := h.login.Enter(ctx, playerID)
		if err != nil {
			return nil, core.NewError(core.ErrCodeEnterFailed, "enter game: %v", err)
		}
		// EnterGame 响应的收集（各模块 LoginData）也投递到玩家线程，与登录串行
		if err := h.enqueueDispatch(ctx, pr, p, body); err != nil {
			return nil, core.NewError(core.ErrCodeNotReady, "player %d not ready: %v", playerID, err)
		}
		return nil, backend.ErrNoReply
	}

	p := h.sessions.Get(playerID)
	if p == nil {
		return nil, core.NewError(core.ErrCodeNotReady, "player %d not online, send CMD_ENTER_GAME first", playerID)
	}
	if err := h.enqueueDispatch(ctx, pr, p, body); err != nil {
		return nil, core.NewError(core.ErrCodeNotReady, "player %d not ready: %v", playerID, err)
	}
	return nil, backend.ErrNoReply
}

// enqueueDispatch 把一条消息投递到玩家执行线程：线程上先校验 Ready
// （登录完成前到达的消息自然排在登录任务之后，若登录失败则在此丢弃），
// 再反序列化并调用处理器（处理器自行推送响应）。
func (h *LogicHandler) enqueueDispatch(ctx context.Context, pr core.Protocol, p *core.Player, body []byte) error {
	return p.Enqueue(func() {
		if !p.Ready() {
			log.Printf("[logic] drop cmd=%d player=%d seq=%s: not ready (login incomplete or failed)", pr.Cmd, p.ID(), backend.SeqFrom(ctx))
			return
		}
		if err := h.dispatch(ctx, pr, p, body); err != nil && !errors.Is(err, backend.ErrNoReply) {
			log.Printf("[logic] handle cmd=%d player=%d seq=%s err: %v", pr.Cmd, p.ID(), backend.SeqFrom(ctx), err)
		}
	})
}

// dispatch 统一分发：按协议声明的请求类型反序列化，调用处理器（处理器自行推送响应）。
// 返回 nil 表示已推送成功，由 Handle 转成 backend.ErrNoReply。
func (h *LogicHandler) dispatch(ctx context.Context, pr core.Protocol, p *core.Player, body []byte) error {
	req := pr.New()
	if err := proto.Unmarshal(body, req); err != nil {
		return fmt.Errorf("cmd %d: bad body: %w", pr.Cmd, err)
	}
	if err := pr.Do(ctx, p, req); err != nil {
		return err
	}
	return backend.ErrNoReply
}

// KickPlayer 玩家下线：委托登录编排器（玩家线程上跑 OnSave/OnLogout 并退出）。
// 由 gate 断连通知触发（backend.KickAware）。
func (h *LogicHandler) KickPlayer(ctx context.Context, playerID int64) {
	h.login.Kick(ctx, playerID)
}
