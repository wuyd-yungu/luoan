package logic

import (
	"context"
	"log"

	"luoan/internal/backend"
	"luoan/internal/logic/core"
)

// pusher.go 推送装配（单一职责）：实现 backend.PushAware，把后端推送器
// 注入登录编排，进游戏时绑定到玩家（p.Respond / p.Notify 的底层通道）。

// SetLoginPusher 注入登录推送回调工厂（装配点）：进游戏时绑定到玩家，
// 玩家响应/服务器主动推送经该回调发出（msgType/cmd/body）。
// 生产实现由 SetupPusher 注入（走 backend.Pusher -> gate），测试可注入内存 mock。
func (h *LogicHandler) SetLoginPusher(push func(playerID int64) core.PushFunc) {
	h.login.SetPusher(push)
}

// SetupPusher 框架注入推送器（实现 backend.PushAware）：
// 进游戏时绑定到玩家，业务 handler 的 p.Respond / p.Notify 走它推给 gate。
// 回调透传 handler 的 ctx（携带请求 seq/transId），由 backend.Pusher.Push 取 seq 带回客户端。
func (h *LogicHandler) SetupPusher(p *backend.Pusher) {
	h.pusher = p
	h.SetLoginPusher(func(playerID int64) core.PushFunc {
		return func(ctx context.Context, msgType uint32, cmd uint32, body []byte) error {
			// 推送用独立超时（3s），但保留请求 seq（transId）透传给 gate 回包
			pctx, cancel := backend.PushCtx()
			defer cancel()
			pctx = backend.WithSeq(pctx, backend.SeqFrom(ctx))
			return p.Push(pctx, playerID, msgType, cmd, body)
		}
	})
	log.Printf("[logic] pusher ready")
}
