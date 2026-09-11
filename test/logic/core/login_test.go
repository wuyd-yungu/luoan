// Package core_test core 框架黑盒测试（玩家容器/模块生命周期/状态机/注册表/在线表/登录编排）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package core_test

import (
	"context"
	"testing"
	"time"

	"luoan/internal/logic/core"

	// 业务模块副作用导入：触发 init 自注册（编排器/流水线需要模块注册表）
	_ "luoan/internal/logic/module/attr"
	_ "luoan/internal/logic/module/bag"
	_ "luoan/internal/logic/module/task"
)

// TestLoginEnter 首次进入：建容器跑流水线并入在线表
func TestLoginEnter(t *testing.T) {
	initConfig(t)
	o := newOrchestrator(t)

	p, err := o.Enter(context.Background(), 1001)
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	if p == nil || !p.Ready() {
		t.Fatalf("player not ready: %+v", p)
	}
	if o.OnlineCount() != 1 {
		t.Fatalf("online count = %d, want 1", o.OnlineCount())
	}
	// 模块齐全（appearance/bag/player/task；bag 副作用导入会连带注册其依赖 appearance）
	if got := p.Services(); len(got) != 4 {
		t.Fatalf("services = %d, want 4", len(got))
	}
}

// TestLoginEnterReuse 已在线：幂等复用同一容器，不重复登录
func TestLoginEnterReuse(t *testing.T) {
	initConfig(t)
	o := newOrchestrator(t)

	p1, err := o.Enter(context.Background(), 2002)
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	p2, err := o.Enter(context.Background(), 2002)
	if err != nil {
		t.Fatalf("enter again: %v", err)
	}
	if p1 != p2 {
		t.Fatal("enter should reuse the same container")
	}
	if o.OnlineCount() != 1 {
		t.Fatalf("online count = %d, want 1", o.OnlineCount())
	}
}

// TestLoginKick 下线：投递到玩家线程执行（异步），等待在线表清空
func TestLoginKick(t *testing.T) {
	initConfig(t)
	o := newOrchestrator(t)

	if _, err := o.Enter(context.Background(), 3003); err != nil {
		t.Fatalf("enter: %v", err)
	}
	o.Kick(context.Background(), 3003)
	// 下线任务在玩家 goroutine 上执行，轮询等待
	deadline := time.Now().Add(3 * time.Second)
	for o.OnlineCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("online count after kick = %d, want 0 (kick task not processed)", o.OnlineCount())
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 重复 Kick 幂等
	o.Kick(context.Background(), 3003)
}

// newOrchestrator 从模块注册表装配登录编排器（同 logic.New 的装配方式）
func newOrchestrator(t *testing.T) *core.Login {
	t.Helper()
	modules := core.Modules()
	factories := make([]core.Factory, 0, len(modules))
	for _, m := range modules {
		factories = append(factories, m.New)
	}
	return core.NewLogin(core.NewPlayers(), factories)
}
