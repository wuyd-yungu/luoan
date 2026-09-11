package appearance

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdFrameList 协议号：cmd=23 头像框列表，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdFrameList = uint32(logicv1.Cmd_CMD_FRAME_LIST)

// frameListHandler 头像框列表协议处理器：查询当前穿戴与拥有列表并推送
type frameListHandler struct{}

func (frameListHandler) Cmd() uint32 { return CmdFrameList }
func (frameListHandler) NewReq() *logicv1.FrameListReq {
	return &logicv1.FrameListReq{}
}
func (frameListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.FrameListReq) error {
	resp := &logicv1.FrameListResp{Code: logicv1.FrameListResp_SUCCESS}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.FrameListResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdFrameList, resp)
	}
	resp.Equipped, _ = m.Frames()
	resp.Owned = m.FrameProto()
	return p.Respond(ctx, CmdFrameList, resp)
}
