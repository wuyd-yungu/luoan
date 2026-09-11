package player

import (
	"testing"
)

// TestCanTransition 合法/非法迁移矩阵（内部测试：直接验证状态迁移表）
func TestCanTransition(t *testing.T) {
	cases := []struct {
		from State
		to   State
		ok   bool
	}{
		// 合法迁移
		{StateCreating, StateIniting, true},
		{StateIniting, StateLoading, true},
		{StateIniting, StateFailed, true},
		{StateLoading, StateReady, true},
		{StateLoading, StateFailed, true},
		{StateReady, StateLogout, true},
		{StateFailed, StateLogout, true},
		// 非法迁移（状态机拒绝，开发期暴露设计错误）
		{StateCreating, StateReady, false},
		{StateCreating, StateFailed, false},
		{StateFailed, StateReady, false},
		{StateReady, StateLoading, false},
		{StateReady, StateCreating, false},
		{StateLogout, StateReady, false},
		{StateLogout, StateIniting, false},
		{StateLogout, StateFailed, false},
	}
	for _, c := range cases {
		if got := canTransition(c.from, c.to); got != c.ok {
			t.Errorf("canTransition(%s -> %s) = %v, want %v", c.from, c.to, got, c.ok)
		}
	}
}

// TestIllegalTransitionRejected 非法迁移经公开 API 被拒绝且状态保持
func TestIllegalTransitionRejected(t *testing.T) {
	p := NewPlayer(1, "t", 1, nil)
	if err := p.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	if !p.Ready() {
		t.Fatal("player should be ready")
	}
	// Ready 时再次 Login：Creating/Initing 迁移非法，报错且状态保持 Ready
	if err := p.Login(); err == nil {
		t.Fatal("second login from ready should be rejected")
	}
	if !p.Ready() {
		t.Fatal("state should remain ready after illegal transition")
	}
}
