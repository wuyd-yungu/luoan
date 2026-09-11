package bag

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdBagList 协议号：cmd=11 背包列表（查询），与 api/proto/logic/v1/logic.proto 枚举一致
const CmdBagList = uint32(logicv1.Cmd_CMD_BAG_LIST)

// bagListHandler 背包列表协议处理器：从玩家容器取背包模块返回列表并推送。
// 约定：处理器不持有模块实例状态，经 core.Get 取容器内实例执行。
type bagListHandler struct{}

func (bagListHandler) Cmd() uint32 { return CmdBagList }
func (bagListHandler) NewReq() *logicv1.BagListReq {
	return &logicv1.BagListReq{}
}
func (bagListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.BagListReq) error {
	resp := &logicv1.BagListResp{}
	m, ok := core.Get[*Manager](p)
	if !ok {
		return p.Respond(ctx, CmdBagList, resp)
	}
	for _, it := range m.Items() {
		resp.Items = append(resp.Items, &logicv1.BagItem{ItemId: it.ID, Name: it.Name, Count: it.Count})
	}
	return p.Respond(ctx, CmdBagList, resp)
}
