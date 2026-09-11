package appearance

import (
	"context"
	"errors"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdFrameSet 协议号：cmd=24 设置头像框，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdFrameSet = uint32(logicv1.Cmd_CMD_FRAME_SET)

// frameSetHandler 设置头像框协议处理器：校验拥有后切换当前头像框并标脏
type frameSetHandler struct{}

func (frameSetHandler) Cmd() uint32 { return CmdFrameSet }
func (frameSetHandler) NewReq() *logicv1.FrameSetReq {
	return &logicv1.FrameSetReq{}
}
func (frameSetHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.FrameSetReq) error {
	resp := &logicv1.FrameSetResp{Code: logicv1.FrameSetResp_SUCCESS, FrameId: req.FrameId}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.FrameSetResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdFrameSet, resp)
	}
	switch {
	case req.FrameId <= 0:
		resp.Code = logicv1.FrameSetResp_BAD_REQUEST
	case errors.Is(m.SetFrame(req.FrameId), ErrNotOwned):
		resp.Code = logicv1.FrameSetResp_NOT_OWNED
	default:
		log.Printf("[appearance] player %d set frame=%d", p.ID(), req.FrameId)
	}
	return p.Respond(ctx, CmdFrameSet, resp)
}
