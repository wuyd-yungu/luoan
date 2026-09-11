package player

// Module 模块元信息：模块向框架声明自己的类型、工厂与协议。
// 模块通常在 init() 中调用 player.RegisterModule 自注册（database/sql 风格），
// 框架启动时从注册表收集工厂与协议，新模块无需改动框架代码。
type Module struct {
	Type      ServiceType
	New       Factory    // 玩家创建时按此实例化一份（每玩家一份）
	Protocols []Protocol // 本模块拥有的协议（可选），由 NewProtocol(handler) 构造
}

// LoginDataProvider 可选接口：模块登录数据。
// 登录（CMD_ENTER_GAME）时，登录处理器跑完各模块 OnLogin 后，
// 调用本方法收集各模块需要返回的数据，按模块名组装进统一 LoginResp.modules。
type LoginDataProvider interface {
	// LoginData 返回本模块登录时回给客户端的数据（对应 proto 消息序列化）
	LoginData(p *Player) ([]byte, error)
}
