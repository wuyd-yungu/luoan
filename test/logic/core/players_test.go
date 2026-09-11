// Package core_test core 框架黑盒测试（玩家容器/模块生命周期/状态机/注册表/在线表/登录编排）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package core_test

import (
	"testing"

	"luoan/internal/logic/core"
)

// TestPlayers 在线表增删查与遍历
func TestPlayers(t *testing.T) {
	m := core.NewPlayers()
	if m.Count() != 0 {
		t.Fatalf("count = %d, want 0", m.Count())
	}

	p1 := core.NewPlayer(1, "a", 1, nil)
	p2 := core.NewPlayer(2, "b", 1, nil)
	m.Put(p1)
	m.Put(p2)
	if m.Count() != 2 {
		t.Fatalf("count = %d, want 2", m.Count())
	}
	if got := m.Get(1); got != p1 {
		t.Fatalf("get(1) = %+v, want p1", got)
	}
	if got := m.Get(99); got != nil {
		t.Fatalf("get(99) = %+v, want nil", got)
	}

	// 遍历在线玩家
	seen := map[int64]bool{}
	m.Range(func(p *core.Player) bool {
		seen[p.ID()] = true
		return true
	})
	if !seen[1] || !seen[2] || len(seen) != 2 {
		t.Fatalf("each seen = %v, want {1,2}", seen)
	}

	// 删除
	if removed := m.Remove(1); removed != p1 {
		t.Fatalf("remove(1) = %+v, want p1", removed)
	}
	if m.Remove(1) != nil {
		t.Fatal("remove(1) again should be nil")
	}
	if m.Count() != 1 {
		t.Fatalf("count after remove = %d, want 1", m.Count())
	}
}
