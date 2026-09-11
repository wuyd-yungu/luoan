package appearance

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdSkinList 协议号：cmd=25 形象列表，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdSkinList = uint32(logicv1.Cmd_CMD_SKIN_LIST)

// skinListHandler 形象列表协议处理器：查询当前穿戴与拥有列表并推送
type skinListHandler struct{}

func (skinListHandler) Cmd() uint32 { return CmdSkinList }
func (skinListHandler) NewReq() *logicv1.SkinListReq {
	return &logicv1.SkinListReq{}
}
func (skinListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.SkinListReq) error {
	resp := &logicv1.SkinListResp{Code: logicv1.SkinListResp_SUCCESS}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.SkinListResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdSkinList, resp)
	}
	resp.Equipped, _ = m.Skins()
	resp.Owned = m.SkinProto()
	return p.Respond(ctx, CmdSkinList, resp)
}
