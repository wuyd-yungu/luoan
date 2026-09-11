package attr

import (
	"luoan/internal/logic/player"
)

// Type 模块标识（注册表 key，见 player.ServiceType）。
// 类型标识为 "player"（登录返回 modules["player"]），包名 attr 避免与
// 玩家容器包 internal/logic/player 冲突。
const Type player.ServiceType = "player"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（player_info.go），实现 player.Handler[T] 接口，
// 这里用 player.NewProtocol 适配后登记。
func init() {
	player.RegisterModule(player.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []player.Protocol{
			player.NewProtocol(playerInfoHandler{}),
		},
	})
}
