package appearance

import (
	"context"
	"errors"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdSkinSet 协议号：cmd=26 设置形象，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdSkinSet = uint32(logicv1.Cmd_CMD_SKIN_SET)

// skinSetHandler 设置形象协议处理器：校验拥有后切换当前形象并标脏
type skinSetHandler struct{}

func (skinSetHandler) Cmd() uint32 { return CmdSkinSet }
func (skinSetHandler) NewReq() *logicv1.SkinSetReq {
	return &logicv1.SkinSetReq{}
}
func (skinSetHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.SkinSetReq) error {
	resp := &logicv1.SkinSetResp{Code: logicv1.SkinSetResp_SUCCESS, SkinId: req.SkinId}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.SkinSetResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdSkinSet, resp)
	}
	switch {
	case req.SkinId <= 0:
		resp.Code = logicv1.SkinSetResp_BAD_REQUEST
	case errors.Is(m.SetSkin(req.SkinId), ErrNotOwned):
		resp.Code = logicv1.SkinSetResp_NOT_OWNED
	default:
		log.Printf("[appearance] player %d set skin=%d", p.ID(), req.SkinId)
	}
	return p.Respond(ctx, CmdSkinSet, resp)
}
