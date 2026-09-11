package task

import (
	"luoan/internal/logic/core"
)

// Type 模块标识（注册表 key，见 core.ServiceType）
const Type core.ServiceType = "task"

// init 模块自注册：类型、工厂、协议。
// 处理器按协议分文件（task_list.go），实现 core.Handler[T] 接口，
// 这里用 core.NewProtocol 适配后登记。
func init() {
	core.RegisterModule(core.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []core.Protocol{
			core.NewProtocol(taskListHandler{}),
		},
	})
}
