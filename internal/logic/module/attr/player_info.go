package attr

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/module/bag"
	"luoan/internal/logic/player"
)

// CmdPlayerInfo 协议号：cmd=1 玩家信息，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdPlayerInfo = uint32(logicv1.Cmd_CMD_PLAYER_INFO)

// playerInfoHandler 玩家信息协议处理器：聚合本模块属性 + 背包数据并推送。
// 模块互访示例：走玩家容器取其他模块。
type playerInfoHandler struct{}

func (playerInfoHandler) Cmd() uint32 { return CmdPlayerInfo }
func (playerInfoHandler) NewReq() *logicv1.PlayerInfoReq {
	return &logicv1.PlayerInfoReq{}
}
func (playerInfoHandler) Handle(_ context.Context, p *player.Player, _ *logicv1.PlayerInfoReq) error {
	resp := &logicv1.PlayerInfoResp{
		Code:     logicv1.PlayerInfoResp_SUCCESS,
		PlayerId: p.ID(),
		Name:     p.Name(),
		Level:    p.Level(),
		Info:     "player online",
	}
	if m, ok := player.Get[*Manager](p); ok {
		resp.Attack = m.Attack()
		resp.Defense = m.Defense()
		resp.Exp = m.Exp()
	}
	if bagM, ok := player.Get[*bag.Manager](p); ok {
		for _, it := range bagM.Items() {
			resp.Bag = append(resp.Bag, &logicv1.BagItem{
				ItemId: it.ID,
				Name:   it.Name,
				Count:  it.Count,
			})
		}
	}
	return p.Respond(CmdPlayerInfo, resp)
}
