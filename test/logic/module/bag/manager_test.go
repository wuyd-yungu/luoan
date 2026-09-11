// Package bag_test bag 模块黑盒测试（数据与业务，独立 test/ 目录）。
package bag_test

import (
	"testing"

	"luoan/internal/logic/core"
	"luoan/internal/logic/module/bag"
)

// TestConsume 验证道具消耗：数量不足拒绝、扣减、堆叠归零移除
func TestConsume(t *testing.T) {
	m := &bag.Manager{}
	m.Add(1001, "金币", 100)
	m.Add(2001, "低级强化石", 3)

	// 数量不足：拒绝且数量不变
	if ok, remain := m.Consume(1001, 101); ok || remain != 100 {
		t.Fatalf("consume 101/100 should fail, remain=%d ok=%v", remain, ok)
	}
	// 正常扣减
	if ok, remain := m.Consume(1001, 40); !ok || remain != 60 {
		t.Fatalf("consume 40/100 should ok, remain=%d ok=%v", remain, ok)
	}
	// 道具不存在
	if ok, _ := m.Consume(9999, 1); ok {
		t.Fatal("consume missing item should fail")
	}
	// 堆叠归零：从背包移除（Items 里不再有该道具）
	if ok, remain := m.Consume(2001, 3); !ok || remain != 0 {
		t.Fatalf("consume all should ok, remain=%d ok=%v", remain, ok)
	}
	for _, it := range m.Items() {
		if it.ID == 2001 {
			t.Fatal("item 2001 should be removed after count hits 0")
		}
	}
}

// TestAdd 添加道具：堆叠累加，新道具插入
func TestAdd(t *testing.T) {
	m := &bag.Manager{}
	m.Add(1001, "金币", 100)
	m.Add(1001, "金币", 50)
	items := m.Items()
	if len(items) != 1 || items[0].Count != 150 {
		t.Fatalf("items = %+v, want one item count=150", items)
	}
	m.Add(2001, "强化石", 5)
	if len(m.Items()) != 2 {
		t.Fatalf("items = %d, want 2", len(m.Items()))
	}
}

// TestMarkDirtyOnDataChange 挂载到玩家（OnInit）后，改数据自动标脏：
// Add/Consume 后玩家 IsDirty=true，Save 后清除（统一落库闭环）。
func TestMarkDirtyOnDataChange(t *testing.T) {
	m := &bag.Manager{}
	p := core.NewPlayer(1, "t", 1, nil)
	if err := m.OnInit(p); err != nil {
		t.Fatalf("oninit: %v", err)
	}
	if p.IsDirty() {
		t.Fatal("fresh should not be dirty")
	}
	m.Add(1001, "金币", 10)
	if !p.IsDirty() {
		t.Fatal("Add should mark dirty")
	}
	p.Save() // 统一落库（OnSave 演示钩子）+ 清脏
	if p.IsDirty() {
		t.Fatal("after Save should not be dirty")
	}
	// Consume 也标脏
	m.Consume(1001, 2)
	if !p.IsDirty() {
		t.Fatal("Consume should mark dirty")
	}
	// 未命中（道具不存在）不改数据，不标脏
	p.Save()
	m.Consume(9999, 1)
	if p.IsDirty() {
		t.Fatal("no-op consume should not mark dirty")
	}
}
