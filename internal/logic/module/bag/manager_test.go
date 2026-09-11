package bag

import "testing"

// TestConsume 验证道具消耗：数量不足拒绝、扣减、堆叠归零移除
func TestConsume(t *testing.T) {
	m := &Manager{}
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
	// 移除后再查数量为 0，再消耗失败
	if m.Count(2001) != 0 {
		t.Fatalf("count of removed item = %d, want 0", m.Count(2001))
	}
	if ok, _ := m.Consume(2001, 1); ok {
		t.Fatal("consume removed item should fail")
	}
}
