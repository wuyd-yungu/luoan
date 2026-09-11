package appearance

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdAvatarList 协议号：cmd=21 头像列表，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdAvatarList = uint32(logicv1.Cmd_CMD_AVATAR_LIST)

// avatarListHandler 头像列表协议处理器：查询当前穿戴与拥有列表并推送
type avatarListHandler struct{}

func (avatarListHandler) Cmd() uint32 { return CmdAvatarList }
func (avatarListHandler) NewReq() *logicv1.AvatarListReq {
	return &logicv1.AvatarListReq{}
}
func (avatarListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.AvatarListReq) error {
	resp := &logicv1.AvatarListResp{Code: logicv1.AvatarListResp_SUCCESS}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code = logicv1.AvatarListResp_MODULE_NOT_READY
		return p.Respond(ctx, CmdAvatarList, resp)
	}
	resp.Equipped, _ = m.Avatars()
	resp.Owned = m.AvatarProto()
	return p.Respond(ctx, CmdAvatarList, resp)
}
