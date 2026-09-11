package player_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/module/attr"
	"luoan/internal/logic/module/bag"
	"luoan/internal/logic/module/task"
	"luoan/internal/logic/player"

	"google.golang.org/protobuf/proto"
)

// writeCSV 在 dir 下写一张测试种子表
func writeCSV(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// initConfig 用临时 CSV + MemoryStore 初始化全局配置单例
// （含 item/init_bag/task/level_attr 四张表）
func initConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeCSV(t, dir, "item.csv", "id,name,stack\n1001,金币,999999\n2001,低级强化石,999\n3001,回血药水,99\n")
	writeCSV(t, dir, "init_bag.csv", "item_id,count\n1001,1000\n2001,50\n3001,10\n")
	writeCSV(t, dir, "task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n1002,金币富翁,2,1000,1001,500\n")
	writeCSV(t, dir, "level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n2,200,15,8\n")

	m := config.InitConfigs(config.NewMemoryStore(), dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("Init: %v", err)
	}
}

// TestLoginPipeline 验证玩家登录流水线：
// 创建容器 -> OnInit -> OnLogin（各模块按全局配置表加载）-> Ready -> 取模块 -> Logout 清理
func TestLoginPipeline(t *testing.T) {
	initConfig(t)
	p := player.NewPlayer(1001, "test", 1, []player.Factory{bag.NewManager})

	// 登录前：Creating，未 Ready
	if p.State() != player.StateCreating {
		t.Fatalf("state before login = %s, want creating", p.State())
	}
	if p.Ready() {
		t.Fatal("player should not be ready before login")
	}

	// 登录流水线
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}
	if p.State() != player.StateReady {
		t.Fatalf("state after login = %s, want ready", p.State())
	}

	// 泛型取模块 + 验证按配置表加载的初始背包
	bm, ok := player.Get[*bag.Manager](p)
	if !ok {
		t.Fatal("bag manager not registered on player")
	}
	items := bm.Items()
	if len(items) != 3 {
		t.Fatalf("bag items = %d, want 3 (from init_bag table)", len(items))
	}
	want := map[int64]int32{1001: 1000, 2001: 50, 3001: 10}
	for _, it := range items {
		if it.Name == "" {
			t.Errorf("item %d name empty (should come from item table)", it.ID)
		}
		if want[it.ID] != it.Count {
			t.Errorf("item %d count = %d, want %d", it.ID, it.Count, want[it.ID])
		}
	}

	// 业务操作演示：加物品
	bm.Add(2001, "低级强化石", 10)
	items = bm.Items()
	found := false
	for _, it := range items {
		if it.ID == 2001 && it.Count == 60 {
			found = true
		}
	}
	if !found {
		t.Error("Add should stack to existing item (50+10=60)")
	}

	// 下线：落库钩子 + 清理
	p.Logout()
	if p.State() != player.StateLogout {
		t.Fatalf("state after logout = %s, want logout", p.State())
	}
	if len(bm.Items()) != 0 {
		t.Error("bag should be cleared after logout")
	}

	// Logout 幂等
	p.Logout()
	if p.State() != player.StateLogout {
		t.Fatal("logout should be idempotent")
	}
}

// TestTaskModule 验证任务模块：登录加载 -> 推进进度达标 -> 领取奖励入背包
func TestTaskModule(t *testing.T) {
	initConfig(t)
	p := player.NewPlayer(1001, "test", 1,
		[]player.Factory{attr.NewManager, bag.NewManager, task.NewManager})
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}

	tm, ok := player.Get[*task.Manager](p)
	if !ok {
		t.Fatal("task manager not registered")
	}
	tasks := tm.List()
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want 2 (from task table)", len(tasks))
	}

	// 初始状态：全部进行中
	if tasks[0].State != task.StateDoing {
		t.Errorf("task %d state = %d, want doing", tasks[0].ID, tasks[0].State)
	}

	// 推进到目标值 -> 自动完成
	done := tm.AddProgress(1001, 5)
	if !done {
		t.Fatal("AddProgress to target should mark task done")
	}
	if tsk, _ := tm.Get(1001); tsk.State != task.StateDone {
		t.Errorf("task state = %d, want done", tsk.State)
	}

	// 领取奖励 -> 进背包
	if !tm.Claim(p, 1001) {
		t.Fatal("Claim should succeed on done task")
	}
	bm, _ := player.Get[*bag.Manager](p)
	found := false
	for _, it := range bm.Items() {
		if it.ID == 2001 && it.Count == 60 { // 初始 50 + 任务奖励 10
			found = true
		}
	}
	if !found {
		t.Error("task reward should be added to bag (50+10=60)")
	}
	if tsk, _ := tm.Get(1001); tsk.State != task.StateRewarded {
		t.Errorf("task state = %d, want rewarded", tsk.State)
	}
	// 重复领取无效
	if tm.Claim(p, 1001) {
		t.Error("double claim should fail")
	}
}

// TestAttrModule 验证玩家基础属性模块：登录按等级表计算属性 -> 加经验升级重算
func TestAttrModule(t *testing.T) {
	initConfig(t)
	p := player.NewPlayer(1001, "test", 1, []player.Factory{attr.NewManager})
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}

	am, ok := player.Get[*attr.Manager](p)
	if !ok {
		t.Fatal("attr manager not registered")
	}
	if am.Attack() != 10 || am.Defense() != 5 {
		t.Fatalf("lv1 attrs = atk%d def%d, want atk10 def5 (from level_attr)", am.Attack(), am.Defense())
	}

	// 加 150 经验：100 升 2 级（余 50），再需 200 不够升 3
	if lv := am.AddExp(150); lv != 2 {
		t.Fatalf("level after AddExp(150) = %d, want 2", lv)
	}
	if am.Attack() != 15 || am.Defense() != 8 {
		t.Errorf("lv2 attrs = atk%d def%d, want atk15 def8", am.Attack(), am.Defense())
	}
	if am.Exp() != 50 {
		t.Errorf("exp = %d, want 50 (150-100)", am.Exp())
	}
}

// TestGetService 验证按类型取模块（非泛型路径）
func TestGetService(t *testing.T) {
	initConfig(t)
	p := player.NewPlayer(2, "alice", 1, []player.Factory{bag.NewManager})
	if s := p.GetService(bag.Type); s == nil {
		t.Fatal("GetService(bag) = nil")
	}
	if s := p.GetService(player.ServiceType("not_exist")); s != nil {
		t.Fatal("GetService(unknown) should be nil")
	}
}

// TestLoginDataCollect 验证统一登录返回：loginHandler 跑完流水线后，
// 收集各模块 LoginData（LoginDataProvider）按模块名组装进 LoginResp.modules
func TestLoginDataCollect(t *testing.T) {
	initConfig(t)
	p := player.NewPlayer(1001, "test", 1,
		[]player.Factory{attr.NewManager, bag.NewManager, task.NewManager})
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}

	// 模拟 loginHandler 的收集逻辑
	modules := make(map[string][]byte)
	for _, s := range p.Services() {
		if lp, ok := s.(player.LoginDataProvider); ok {
			data, err := lp.LoginData(p)
			if err != nil {
				t.Fatalf("login data %s: %v", s.Type(), err)
			}
			modules[string(s.Type())] = data
		}
	}

	// 三个模块都应提供登录数据
	if len(modules) != 3 {
		t.Fatalf("modules = %d (%v), want 3 (bag/task/player)", len(modules), modules)
	}

	// bag 块可解析为 3 件初始道具
	var bagResp logicv1.BagListResp
	if err := proto.Unmarshal(modules["bag"], &bagResp); err != nil {
		t.Fatalf("unmarshal bag module data: %v", err)
	}
	if len(bagResp.Items) != 3 {
		t.Fatalf("bag login items = %d, want 3", len(bagResp.Items))
	}

	// player 块可解析出属性
	var attrResp logicv1.PlayerAttrResp
	if err := proto.Unmarshal(modules["player"], &attrResp); err != nil {
		t.Fatalf("unmarshal player module data: %v", err)
	}
	if attrResp.Level != 1 || attrResp.Attack != 10 {
		t.Fatalf("player login attrs = level%d atk%d def%d, want level=1 atk=10",
			attrResp.Level, attrResp.Attack, attrResp.Defense)
	}

	// task 块可解析出任务列表
	var taskResp logicv1.TaskListResp
	if err := proto.Unmarshal(modules["task"], &taskResp); err != nil {
		t.Fatalf("unmarshal task module data: %v", err)
	}
	if len(taskResp.Tasks) != 2 {
		t.Fatalf("task login tasks = %d, want 2", len(taskResp.Tasks))
	}
}
