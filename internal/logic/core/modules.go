package core

import "sync"

// Module 模块元信息：模块向框架声明自己的类型、工厂与协议。
// 模块通常在 init() 中调用 RegisterModule 自注册（database/sql 风格），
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

// 模块注册表：模块通过 init() 自注册（database/sql 风格），
// 框架启动时读取一次（Modules()），玩家创建时按模块工厂实例化。
var (
	modulesMu    sync.RWMutex
	modules      = make(map[ServiceType]Module)
	modulesOrder []Module // 注册顺序 = 工厂/流水线执行顺序
)

// RegisterModule 注册模块元信息。幂等：同 Type 重复注册覆盖（保持首次注册顺序）。
// 非法模块（Type 为空 / 无工厂）直接 panic，属编程错误。
func RegisterModule(m Module) {
	if m.Type == "" || m.New == nil {
		panic("core: invalid module: Type and New are required")
	}
	modulesMu.Lock()
	defer modulesMu.Unlock()
	if _, ok := modules[m.Type]; !ok {
		modulesOrder = append(modulesOrder, m)
	}
	modules[m.Type] = m
}

// Modules 按注册顺序返回全部模块元信息（只读副本）
func Modules() []Module {
	modulesMu.RLock()
	defer modulesMu.RUnlock()
	out := make([]Module, len(modulesOrder))
	copy(out, modulesOrder)
	return out
}

// ModuleCount 已注册模块数量
func ModuleCount() int {
	modulesMu.RLock()
	defer modulesMu.RUnlock()
	return len(modulesOrder)
}
