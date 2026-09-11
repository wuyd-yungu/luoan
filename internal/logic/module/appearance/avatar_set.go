package appearance

import (
	"context"
	"errors"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdAvatarSet 协议号：cmd=22 设置头像，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdAvatarSet = uint32(logicv1.Cmd_CMD_AVATAR_SET)

// avatarSetHandler 设置头像协议处理器：校验拥有后切换当前头像并标脏
type avatarSetHandler struct{}

func (avatarSetHandler) Cmd() uint32 { return CmdAvatarSet }
func (avatarSetHandler) NewReq() *logicv1.AvatarSetReq {
	return &logicv1.AvatarSetReq{}
}
func (avatarSetHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.AvatarSetReq) error {
	resp := &logicv1.AvatarSetResp{Code: logicv1.AvatarSetResp_SUCCESS, AvatarId: req.AvatarId}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.AvatarSetResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdAvatarSet, resp)
	}
	switch {
	case req.AvatarId <= 0:
		resp.Code = logicv1.AvatarSetResp_BAD_REQUEST
	case errors.Is(m.SetAvatar(req.AvatarId), ErrNotOwned):
		resp.Code = logicv1.AvatarSetResp_NOT_OWNED
	default:
		log.Printf("[appearance] player %d set avatar=%d", p.ID(), req.AvatarId)
	}
	return p.Respond(ctx, CmdAvatarSet, resp)
}
