package bag

import (
	"luoan/internal/logic/core"
)

// Type 模块标识（注册表 key，见 core.ServiceType）
const Type core.ServiceType = "bag"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（bag_list.go/item_use.go/item_discard.go），每个实现
// core.Handler[T] 接口，这里用 core.NewProtocol 适配后登记；
// 新增协议 = 新文件 + 往 Protocols 加一行，框架零改动。
func init() {
	core.RegisterModule(core.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []core.Protocol{
			core.NewProtocol(bagListHandler{}),
			core.NewProtocol(itemUseHandler{}),
			core.NewProtocol(itemDiscardHandler{}),
		},
	})
}
