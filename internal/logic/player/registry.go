package player

import "sync"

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
		panic("player: invalid module: Type and New are required")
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
