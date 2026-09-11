// Package core_test core 框架黑盒测试（玩家容器/模块生命周期/状态机/注册表/在线表/登录编排）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package core_test

import (
	"testing"

	"luoan/internal/logic/core"
)

// TestIllegalTransitionRejected 非法迁移经公开 API 被拒绝且状态保持
func TestIllegalTransitionRejected(t *testing.T) {
	p := core.NewPlayer(1, "t", 1, nil)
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

// TestStateLifecycle 状态生命周期：创建 -> 就绪 -> 下线（公开 API 可见的状态流转）
func TestStateLifecycle(t *testing.T) {
	p := core.NewPlayer(2, "alice", 1, nil)
	if p.State() != core.PlayerStateCreating {
		t.Fatalf("state = %s, want creating", p.State())
	}
	if err := p.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	if p.State() != core.PlayerStateReady {
		t.Fatalf("state = %s, want ready", p.State())
	}
	p.Logout()
	if p.State() != core.PlayerStateLogout {
		t.Fatalf("state = %s, want logout", p.State())
	}
}
