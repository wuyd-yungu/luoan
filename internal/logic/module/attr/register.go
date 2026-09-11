package attr

import (
	"luoan/internal/logic/core"
)

// Type 模块标识（注册表 key，见 core.ServiceType）。
// 类型标识为 "player"（登录返回 modules["player"]），包名 attr 避免与
// 玩家容器包 internal/logic/core 冲突。
const Type core.ServiceType = "player"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（player_info.go），实现 core.Handler[T] 接口，
// 这里用 core.NewProtocol 适配后登记。
func init() {
	core.RegisterModule(core.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []core.Protocol{
			core.NewProtocol(playerInfoHandler{}),
		},
	})
}
