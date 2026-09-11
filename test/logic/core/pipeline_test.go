// Package core_test core 框架黑盒测试（玩家容器/模块生命周期/状态机/注册表/在线表/登录编排）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"
	"luoan/internal/logic/module/attr"
	"luoan/internal/logic/module/bag"
	"luoan/internal/logic/module/task"

	"google.golang.org/protobuf/proto"
)

// writeCSV 在 dir 下写一张测试种子表
func writeCSV(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, content)
	}
}

// initConfig 用临时 CSV + MemoryStore 初始化全局配置单例（模块 OnInit/OnLogin 依赖）
func initConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeCSV(t, dir, "item.csv", "id,name,stack,appearance_type,appearance_id,duration_sec\n1001,金币,999999,0,0,0\n2001,低级强化石,999,0,0,0\n3001,回血药水,99,0,0,0\n4001,剑客头像(7天),1,1,1003,604800\n")
	writeCSV(t, dir, "init_bag.csv", "item_id,count\n1001,1000\n2001,50\n3001,10\n")
	writeCSV(t, dir, "task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n1002,金币富翁,2,1000,1001,500\n")
	writeCSV(t, dir, "level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n2,200,15,8\n")
	writeCSV(t, dir, "avatar.csv", "id,name\n1001,默认头像\n1002,侠客头像\n1003,剑客头像\n")
	writeCSV(t, dir, "frame.csv", "id,name\n2001,默认头像框\n2002,鎏金头像框\n")
	writeCSV(t, dir, "skin.csv", "id,name\n3001,默认形象\n3002,青衫侠客\n")

	m := config.InitConfigs(config.NewMemoryStore(), dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("init configs: %v", err)
	}
}

// TestLoginPipeline 验证玩家登录流水线：
// 创建容器 -> OnInit -> OnLogin（各模块按全局配置表加载）-> Ready -> 取模块 -> Logout 清理
func TestLoginPipeline(t *testing.T) {
	initConfig(t)
	p := core.NewPlayer(1001, "test", 1, []core.Factory{bag.NewManager, task.NewManager, attr.NewManager})

	// 登录前：Creating，未 Ready
	if p.State() != core.PlayerStateCreating {
		t.Fatalf("state before login = %s, want creating", p.State())
	}
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}
	if p.State() != core.PlayerStateReady {
		t.Fatalf("state after login = %s, want ready", p.State())
	}

	// 泛型取模块 + 验证按配置表加载的初始背包
	bm, ok := core.Get[*bag.Manager](p)
	if !ok {
		t.Fatal("bag manager not registered on player")
	}
	items := bm.Items()
	if len(items) != 3 {
		t.Fatalf("bag items = %d, want 3 (init_bag)", len(items))
	}

	// 模块间可通过容器互相访问（player 服务 + task 服务）
	if _, ok := core.Get[*task.Manager](p); !ok {
		t.Fatal("task manager not registered on player")
	}
	if _, ok := core.Get[*attr.Manager](p); !ok {
		t.Fatal("attr manager not registered on player")
	}

	// 下线：落库钩子 + 清理
	p.Logout()
	if p.State() != core.PlayerStateLogout {
		t.Fatalf("state after logout = %s, want logout", p.State())
	}
	if len(bm.Items()) != 0 {
		t.Error("bag should be cleared after logout")
	}
}

// TestPlayerLoginDataProvider 登录数据收集：模块实现 LoginDataProvider，
// 组装进统一 EnterGameResp.modules（按模块类型名）
func TestPlayerLoginDataProvider(t *testing.T) {
	initConfig(t)
	p := core.NewPlayer(1001, "test", 1, []core.Factory{bag.NewManager, task.NewManager})
	if err := p.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}

	modules := make(map[string][]byte)
	for _, s := range p.Services() {
		if lp, ok := s.(core.LoginDataProvider); ok {
			data, err := lp.LoginData(p)
			if err != nil {
				t.Fatalf("login data %s: %v", s.Type(), err)
			}
			modules[string(s.Type())] = data
		}
	}
	if len(modules) != 2 {
		t.Fatalf("modules = %d, want 2 (bag/task)", len(modules))
	}
	// bag 的登录数据可反序列化为 BagListResp
	var bagResp logicv1.BagListResp
	if err := proto.Unmarshal(modules["bag"], &bagResp); err != nil {
		t.Fatalf("unmarshal bag login data: %v", err)
	}
	if len(bagResp.Items) != 3 {
		t.Fatalf("bag login data items = %d, want 3", len(bagResp.Items))
	}
}

// TestPlayerGetServiceUnknown 未注册类型取模块：返回 nil
func TestPlayerGetServiceUnknown(t *testing.T) {
	initConfig(t)
	p := core.NewPlayer(1001, "test", 1, []core.Factory{bag.NewManager, task.NewManager, attr.NewManager})
	if s := p.GetService(core.ServiceType("not_exist")); s != nil {
		t.Fatalf("unknown service = %+v, want nil", s)
	}
}
