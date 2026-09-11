package bag

import (
	"luoan/internal/logic/player"
)

// Type 模块标识（注册表 key，见 player.ServiceType）
const Type player.ServiceType = "bag"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（bag_list.go/item_use.go/item_discard.go），每个实现
// player.Handler[T] 接口，这里用 player.NewProtocol 适配后登记；
// 新增协议 = 新文件 + 往 Protocols 加一行，框架零改动。
func init() {
	player.RegisterModule(player.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []player.Protocol{
			player.NewProtocol(bagListHandler{}),
			player.NewProtocol(itemUseHandler{}),
			player.NewProtocol(itemDiscardHandler{}),
		},
	})
}
