package core

import "sync"

// 框架协议全局注册表：handler 包在 init() 中自注册（database/sql 风格），
// 框架启动时收集到实例注册表（LogicHandler.reg），新协议只需在 handler 包
// 加一个文件 + init 注册，装配层零改动。
// 与模块注册表（RegisterModule/Modules）对称：一个管"业务模块"，一个管"框架协议"。
var (
	frameworksMu sync.RWMutex
	frameworks   []Protocol // 注册顺序 = 注册表插入顺序
)

// RegisterFramework 注册框架协议定义（handler 包 init() 调用）。
// 幂等：同协议号已注册则忽略（重复导入/二次初始化安全）。
func RegisterFramework(pr Protocol) {
	frameworksMu.Lock()
	defer frameworksMu.Unlock()
	for _, e := range frameworks {
		if e.Cmd == pr.Cmd {
			return
		}
	}
	frameworks = append(frameworks, pr)
}

// Frameworks 返回已注册的框架协议定义（只读副本，按注册顺序）
func Frameworks() []Protocol {
	frameworksMu.RLock()
	defer frameworksMu.RUnlock()
	return append([]Protocol(nil), frameworks...)
}

// FrameworkCount 已注册框架协议数
func FrameworkCount() int {
	frameworksMu.RLock()
	defer frameworksMu.RUnlock()
	return len(frameworks)
}
