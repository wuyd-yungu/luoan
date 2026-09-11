package bag

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"
	"luoan/internal/logic/module/appearance"
)

// CmdItemUse 协议号：cmd=12 道具使用，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdItemUse = uint32(logicv1.Cmd_CMD_ITEM_USE)

// itemUseHandler 道具使用协议处理器（演示：扣数量；真实项目在此结算效果/落库）
type itemUseHandler struct{}

func (itemUseHandler) Cmd() uint32 { return CmdItemUse }
func (itemUseHandler) NewReq() *logicv1.ItemUseReq {
	return &logicv1.ItemUseReq{}
}
func (itemUseHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.ItemUseReq) error {
	resp := &logicv1.ItemUseResp{ItemId: req.ItemId}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code, resp.Msg = logicv1.ItemUseResp_MODULE_NOT_READY, "bag module not ready"
		return p.Respond(ctx, CmdItemUse, resp)
	}
	// 参数校验：数量缺省 1；超出持有量拒绝
	if req.Count <= 0 {
		req.Count = 1
	}
	ok, remain := m.Consume(req.ItemId, req.Count)
	switch {
	case !ok && remain == 0:
		resp.Code, resp.Msg = logicv1.ItemUseResp_ITEM_NOT_FOUND, "item not exists"
	case !ok:
		resp.Code, resp.Msg = logicv1.ItemUseResp_NOT_ENOUGH, "item not enough"
	default:
		resp.Code, resp.Msg = logicv1.ItemUseResp_SUCCESS, "item used"
		log.Printf("[bag] player=%d use item=%d count=%d remain=%d", p.ID(), req.ItemId, req.Count, remain)
		activateAppearance(p, req.ItemId)
	}
	resp.Remain = remain
	return p.Respond(ctx, CmdItemUse, resp)
}

// activateAppearance 外观道具效果结算：item 表配置了外观解锁（appearance_type != 0）时，
// 激活对应资源（支持限时，时长取配置 duration_sec）。
func activateAppearance(p *core.Player, itemID int64) {
	items, ok := config.Of[config.CfgItem]()
	if !ok {
		return
	}
	item, ok := items.Item(itemID)
	if !ok || item.AppearanceType == 0 {
		return // 普通道具，无外观效果
	}
	am, ok := core.Get[*appearance.Manager](p)
	if !ok {
		log.Printf("[bag] player=%d use item=%d: appearance module not ready, skip unlock", p.ID(), itemID)
		return
	}
	am.Activate(appearance.Kind(item.AppearanceType), item.AppearanceID, item.DurationSec)
	log.Printf("[bag] player=%d use item=%d unlock kind=%d id=%d duration=%ds",
		p.ID(), itemID, item.AppearanceType, item.AppearanceID, item.DurationSec)
}
