package bag

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdItemDiscard 协议号：cmd=13 道具销毁，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdItemDiscard = uint32(logicv1.Cmd_CMD_ITEM_DISCARD)

// itemDiscardHandler 道具销毁协议处理器（演示：扣数量移除；真实项目在此做防误删/二次确认）
type itemDiscardHandler struct{}

func (itemDiscardHandler) Cmd() uint32 { return CmdItemDiscard }
func (itemDiscardHandler) NewReq() *logicv1.ItemDiscardReq {
	return &logicv1.ItemDiscardReq{}
}
func (itemDiscardHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.ItemDiscardReq) error {
	resp := &logicv1.ItemDiscardResp{ItemId: req.ItemId}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code, resp.Msg = logicv1.ItemDiscardResp_MODULE_NOT_READY, "bag module not ready"
		return p.Respond(ctx, CmdItemDiscard, resp)
	}
	if req.Count <= 0 {
		req.Count = 1
	}
	ok, remain := m.Consume(req.ItemId, req.Count)
	switch {
	case !ok && remain == 0:
		resp.Code, resp.Msg = logicv1.ItemDiscardResp_ITEM_NOT_FOUND, "item not exists"
	case !ok:
		resp.Code, resp.Msg = logicv1.ItemDiscardResp_NOT_ENOUGH, "item not enough"
	default:
		resp.Code, resp.Msg = logicv1.ItemDiscardResp_SUCCESS, "item discarded"
		log.Printf("[bag] player=%d discard item=%d count=%d remain=%d", p.ID(), req.ItemId, req.Count, remain)
	}
	resp.Remain = remain
	return p.Respond(ctx, CmdItemDiscard, resp)
}
