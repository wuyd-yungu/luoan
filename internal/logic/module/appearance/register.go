package appearance

import "luoan/internal/logic/core"

// Type 模块标识（登录返回 modules["appearance"]）
const Type core.ServiceType = "appearance"

// init 模块自注册：类型、工厂、协议。
// 协议按资源分文件（avatar/frame/skin 各两个：列表 + 设置），实现 core.Handler[T] 接口，
// 这里用 core.NewProtocol 适配后登记。
func init() {
	core.RegisterModule(core.Module{
		Type: Type,
		New:  NewManager,
		Protocols: []core.Protocol{
			core.NewProtocol(avatarListHandler{}),
			core.NewProtocol(avatarSetHandler{}),
			core.NewProtocol(frameListHandler{}),
			core.NewProtocol(frameSetHandler{}),
			core.NewProtocol(skinListHandler{}),
			core.NewProtocol(skinSetHandler{}),
		},
	})
}
