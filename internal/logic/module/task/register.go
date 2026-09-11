package task

import (
	"luoan/internal/logic/player"
)

// Type 模块标识（注册表 key，见 player.ServiceType）
const Type player.ServiceType = "task"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（task_list.go），实现 player.Handler[T] 接口，
// 这里用 player.NewProtocol 适配后登记。
func init() {
	player.RegisterModule(player.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []player.Protocol{
			player.NewProtocol(taskListHandler{}),
		},
	})
}
