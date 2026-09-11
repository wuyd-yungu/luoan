package logic

import (
	"sync"

	"luoan/internal/logic/player"
)

// SessionManager 在线玩家会话表：playerID -> 玩家容器（线程安全）。
// 每个在线玩家一个容器，gate 粘性路由保证其请求固定落在本实例，
// 因此容器内数据就是该玩家在本服务的权威内存态。
type SessionManager struct {
	mu     sync.RWMutex
	online map[int64]*player.Player
}

// NewSessionManager 创建在线表
func NewSessionManager() *SessionManager {
	return &SessionManager{online: make(map[int64]*player.Player)}
}

// Get 按玩家 ID 取在线容器；不在线返回 nil
func (m *SessionManager) Get(playerID int64) *player.Player {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.online[playerID]
}

// Put 登记在线玩家（重复登记覆盖旧容器）
func (m *SessionManager) Put(p *player.Player) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.online[p.ID()] = p
}

// Remove 移除并返回玩家容器；不在线返回 nil
func (m *SessionManager) Remove(playerID int64) *player.Player {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.online[playerID]
	if ok {
		delete(m.online, playerID)
	}
	return p
}

// Count 在线玩家数
func (m *SessionManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.online)
}

// Range 遍历在线玩家（如定时保存）；回调返回 false 停止遍历
func (m *SessionManager) Range(fn func(p *player.Player) bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.online {
		if !fn(p) {
			return
		}
	}
}
