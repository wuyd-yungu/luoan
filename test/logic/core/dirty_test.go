// Package core_test 脏标记 + 统一落库测试（玩家线程任务结束 Save）。
package core_test

import (
	"sync/atomic"
	"testing"
	"time"

	"luoan/internal/logic/core"
)

// saveCounter 测试模块：OnSave 计数
type saveCounter struct {
	saves atomic.Int32
}

func (s *saveCounter) Type() core.ServiceType { return "counter" }
func (s *saveCounter) OnInit(p *core.Player) error {
	return nil
}
func (s *saveCounter) OnLogin(p *core.Player) error {
	return nil
}
func (s *saveCounter) OnSave(p *core.Player) {
	s.saves.Add(1)
}
func (s *saveCounter) OnLogout(p *core.Player) {}

// TestDirtyMarkAndSave MarkDirty 后 Save 触发全部模块 OnSave 并清脏
func TestDirtyMarkAndSave(t *testing.T) {
	counter := &saveCounter{}
	p := core.NewPlayer(1, "t", 1, []core.Factory{func() core.Service { return counter }})

	if p.IsDirty() {
		t.Fatal("fresh player should not be dirty")
	}
	p.MarkDirty()
	if !p.IsDirty() {
		t.Fatal("after MarkDirty should be dirty")
	}
	p.Save()
	if counter.saves.Load() != 1 {
		t.Fatalf("OnSave calls = %d, want 1", counter.saves.Load())
	}
	if p.IsDirty() {
		t.Fatal("after Save should not be dirty")
	}
	// 未标脏时 Save 不应被触发（saveIfDirty 只检查标记）
	p.Save()
	if counter.saves.Load() != 2 { // 显式 Save 仍然执行（幂等）
		t.Fatalf("explicit Save calls = %d, want 2", counter.saves.Load())
	}
}

// TestEnqueueAutoSave 玩家线程任务结束自动落库：任务内 MarkDirty -> 任务后自动 Save
func TestEnqueueAutoSave(t *testing.T) {
	counter := &saveCounter{}
	p := core.NewPlayer(2, "t", 1, []core.Factory{func() core.Service { return counter }})
	p.Start()
	defer func() {
		_ = p.Enqueue(func() { p.Close() })
	}()

	if err := p.Enqueue(func() {
		p.MarkDirty() // 模拟业务修改数据后标脏
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// 轮询等待任务执行完 + 自动 Save（loop 在任务后调用 saveIfDirty）
	deadline := time.After(3 * time.Second)
	for counter.saves.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("timeout: auto save not triggered after dirty task")
		default:
		}
	}
	if p.IsDirty() {
		t.Fatal("dirty should be cleared after auto save")
	}
}

// TestNoDirtyNoSave 只读任务不触发保存
func TestNoDirtyNoSave(t *testing.T) {
	counter := &saveCounter{}
	p := core.NewPlayer(3, "t", 1, []core.Factory{func() core.Service { return counter }})
	p.Start()
	defer func() {
		_ = p.Enqueue(func() { p.Close() })
	}()

	if err := p.Enqueue(func() {}); err != nil { // 只读任务，不标脏
		t.Fatalf("enqueue: %v", err)
	}
	// 短暂等待后确认没有触发 Save
	deadline := time.After(50 * time.Millisecond)
	<-deadline
	if counter.saves.Load() != 0 {
		t.Fatalf("read-only task should not trigger save, got %d", counter.saves.Load())
	}
}
