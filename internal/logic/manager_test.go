package logic

import (
	"testing"

	"luoan/internal/logic/player"
)

func newTestPlayer(id int64) *player.Player {
	return player.NewPlayer(id, "test", 1, nil)
}

// TestSessionManager 在线表增删查与遍历
func TestSessionManager(t *testing.T) {
	m := NewSessionManager()
	if m.Count() != 0 {
		t.Fatalf("count = %d, want 0", m.Count())
	}

	p1 := newTestPlayer(1001)
	p2 := newTestPlayer(1002)
	m.Put(p1)
	m.Put(p2)
	if m.Count() != 2 {
		t.Fatalf("count = %d, want 2", m.Count())
	}
	if got := m.Get(1001); got != p1 {
		t.Fatalf("Get(1001) = %v, want p1", got)
	}
	if got := m.Get(999); got != nil {
		t.Fatalf("Get(999) = %v, want nil", got)
	}

	// Range 遍历全部
	seen := 0
	m.Range(func(p *player.Player) bool {
		seen++
		return true
	})
	if seen != 2 {
		t.Fatalf("range visited %d, want 2", seen)
	}

	// Remove
	if got := m.Remove(1001); got != p1 {
		t.Fatalf("Remove(1001) = %v, want p1", got)
	}
	if m.Count() != 1 {
		t.Fatalf("count after remove = %d, want 1", m.Count())
	}
	if got := m.Remove(999); got != nil {
		t.Fatalf("Remove(999) = %v, want nil", got)
	}
}
