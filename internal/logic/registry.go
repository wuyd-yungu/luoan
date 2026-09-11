package logic

import (
	"sync"

	"luoan/internal/logic/player"
)

// Registry 协议注册表：协议号 -> Protocol（处理器适配条目）。
// 启动期注册（框架协议 + 模块协议），运行期只读查找，带锁保证安全。
type Registry struct {
	mu       sync.RWMutex
	handlers map[uint32]player.Protocol
}

// NewRegistry 创建空注册表
func NewRegistry() *Registry {
	return &Registry{handlers: make(map[uint32]player.Protocol)}
}

// Register 注册协议处理器；重复协议号覆盖（后注册者生效）
func (r *Registry) Register(pr player.Protocol) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handlers == nil {
		r.handlers = make(map[uint32]player.Protocol)
	}
	r.handlers[pr.Cmd] = pr
}

// Lookup 按协议号取处理器
func (r *Registry) Lookup(cmd uint32) (player.Protocol, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	pr, ok := r.handlers[cmd]
	return pr, ok
}

// Count 已注册协议数
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.handlers)
}
