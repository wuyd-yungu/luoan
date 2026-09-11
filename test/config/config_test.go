// Package config_test config 配置表黑盒测试（播种/加载/类型化读取/热刷新，独立 test/ 目录）。
package config_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"luoan/internal/config"

	"go.mongodb.org/mongo-driver/bson"
)

// writeCSV 测试助手：在 dir 下写 CSV 种子文件
func writeCSV(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// initManager 用临时 CSV 目录 + MemoryStore 初始化全局 Configs。
// 返回 store 供测试直接操作"库内数据"（模拟 GM 热刷新场景）。
func initManager(t *testing.T) (*config.Manager, *config.MemoryStore) {
	t.Helper()
	store := config.NewMemoryStore()
	dir := t.TempDir()
	writeCSV(t, dir, "item.csv", "id,name,stack,appearance_type,appearance_id,duration_sec\n1001,金币,999999,0,0,0\n2001,低级强化石,999,0,0,0\n4001,剑客头像(7天),1,1,1003,604800\n")
	writeCSV(t, dir, "init_bag.csv", "item_id,count\n1001,1000\n")
	writeCSV(t, dir, "task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n")
	writeCSV(t, dir, "level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n2,200,15,8\n")
	writeCSV(t, dir, "avatar.csv", "id,name\n1001,默认头像\n1002,侠客头像\n")
	writeCSV(t, dir, "frame.csv", "id,name\n2001,默认头像框\n")
	writeCSV(t, dir, "skin.csv", "id,name\n3001,默认形象\n")

	m := config.InitConfigs(store, dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return m, store
}

// TestInitSeedsAndLoad 验证启动流程：空库播种 CSV -> 加载进内存 -> 类型化读取
func TestInitSeedsAndLoad(t *testing.T) {
	m, _ := initManager(t)

	items, ok := config.Of[config.CfgItem]()
	if !ok {
		t.Fatal("CfgItem not loaded")
	}
	if _, ok := items.Item(1001); !ok {
		t.Fatal("item 1001 missing")
	}

	bag, ok := config.Of[config.CfgBag]()
	if !ok || len(bag.Rows) != 1 {
		t.Fatalf("CfgBag rows = %v, want 1", bag.Rows)
	}

	tasks, ok := config.Of[config.CfgTask]()
	if !ok || len(tasks.Tasks) != 1 {
		t.Fatalf("CfgTask tasks = %v, want 1", tasks.Tasks)
	}

	attrs, ok := config.Of[config.CfgLevelAttr]()
	if !ok {
		t.Fatal("CfgLevelAttr not loaded")
	}
	if a, ok := attrs.Attr(1); !ok || a.Attack != 10 {
		t.Fatalf("lv1 attr = %+v, want atk=10", a)
	}

	// 刷新版本从 1 开始（Init 各加载一次）
	if m.Version("task") != 1 {
		t.Fatalf("task version = %d, want 1", m.Version("task"))
	}
}

// TestReloadFromStore 验证 GM 热刷新：库内数据变更 -> Reload -> 内存原子替换
func TestReloadFromStore(t *testing.T) {
	m, store := initManager(t)

	// 模拟策划在库内新增一张任务表并刷新
	rows, err := store.Load(context.Background(), "task")
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	rows = append(rows, bson.M{"id": int64(1002), "name": "金币富翁", "target_type": int32(2),
		"target": int32(1000), "reward_item_id": int64(1001), "reward_count": int32(500)})
	if err := store.Replace(context.Background(), "task", rows); err != nil {
		t.Fatalf("store.Replace: %v", err)
	}

	if err := m.Reload(context.Background(), "task"); err != nil {
		t.Fatalf("Reload(task): %v", err)
	}

	tasks, _ := config.Of[config.CfgTask]()
	if _, ok := tasks.Task(1002); !ok {
		t.Fatal("task 1002 should be visible after reload")
	}
	if m.Version("task") != 2 {
		t.Fatalf("task version = %d, want 2", m.Version("task"))
	}

	// 其他表不受影响（版本不变）
	if m.Version("item") != 1 {
		t.Fatalf("item version = %d, want 1 (untouched)", m.Version("item"))
	}

	// 刷新不存在的表报错
	if err := m.Reload(context.Background(), "not_exist"); err == nil {
		t.Fatal("Reload(unknown) should error")
	}
}

// TestReloadAll 验证全量刷新
func TestReloadAll(t *testing.T) {
	m, _ := initManager(t)
	if err := m.Reload(context.Background()); err != nil {
		t.Fatalf("ReloadAll: %v", err)
	}
	for _, name := range m.Names() {
		if m.Version(name) != 2 {
			t.Fatalf("%s version = %d, want 2", name, m.Version(name))
		}
	}
}
