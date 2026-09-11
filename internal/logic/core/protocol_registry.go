package core

import (
	"sync"
)

// ProtocolRegistry 协议注册表：协议号 -> Protocol（处理器适配条目）。
// 启动期注册（框架协议 + 模块协议），运行期只读查找，带锁保证安全。
type ProtocolRegistry struct {
	mu       sync.RWMutex
	handlers map[uint32]Protocol
}

// NewProtocolRegistry 创建空注册表
func NewProtocolRegistry() *ProtocolRegistry {
	return &ProtocolRegistry{handlers: make(map[uint32]Protocol)}
}

// Register 注册协议处理器；重复协议号覆盖（后注册者生效）
func (r *ProtocolRegistry) Register(pr Protocol) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handlers == nil {
		r.handlers = make(map[uint32]Protocol)
	}
	r.handlers[pr.Cmd] = pr
}

// Lookup 按协议号取处理器
func (r *ProtocolRegistry) Lookup(cmd uint32) (Protocol, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	pr, ok := r.handlers[cmd]
	return pr, ok
}

// Count 已注册协议数
func (r *ProtocolRegistry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.handlers)
}
