// Package appearance_test 外观模块（头像/头像框/形象）黑盒测试。
// 覆盖：默认资源加载、Activate 解锁（永久/限时）、Set 切换 + 标脏、
// 未拥有拒绝、到期自动失效、LoginData。
package appearance_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"
	"luoan/internal/logic/module/appearance"

	"google.golang.org/protobuf/proto"
)

// writeCSV 在 dir 下写一张测试种子表
func writeCSV(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// initConfig 用临时 CSV + MemoryStore 初始化全局配置单例（含外观三张表）
func initConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeCSV(t, dir, "item.csv", "id,name,stack,appearance_type,appearance_id,duration_sec\n1001,金币,999999,0,0,0\n4001,剑客头像(7天),1,1,1003,604800\n")
	writeCSV(t, dir, "init_bag.csv", "item_id,count\n1001,10\n4001,1\n")
	writeCSV(t, dir, "task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n")
	writeCSV(t, dir, "level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n")
	writeCSV(t, dir, "avatar.csv", "id,name\n1001,默认头像\n1002,侠客头像\n1003,剑客头像\n")
	writeCSV(t, dir, "frame.csv", "id,name\n2001,默认头像框\n2002,鎏金头像框\n")
	writeCSV(t, dir, "skin.csv", "id,name\n3001,默认形象\n3002,青衫侠客\n")

	m := config.InitConfigs(config.NewMemoryStore(), dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("init configs: %v", err)
	}
}

// newManager 挂载 manager 到玩家并跑 OnInit/OnLogin（与真实登录流水线一致）
func newManager(t *testing.T, pid int64) (*appearance.Manager, *core.Player) {
	t.Helper()
	p := core.NewPlayer(pid, "tester", 1, []core.Factory{appearance.NewManager})
	if err := p.Login(); err != nil {
		t.Fatalf("login pipeline: %v", err)
	}
	m, ok := core.Get[*appearance.Manager](p)
	if !ok {
		t.Fatalf("appearance manager not mounted")
	}
	return m, p
}

// TestOnLoginLoadsDefaults 验证登录仅默认资源永久拥有并穿戴（其余资源待道具解锁）
func TestOnLoginLoadsDefaults(t *testing.T) {
	initConfig(t)
	m, _ := newManager(t, 1001)

	eq, owned := m.Avatars()
	if eq != 1001 {
		t.Fatalf("default avatar = %d, want 1001", eq)
	}
	if len(owned) != 1 || owned[0].ID != 1001 || owned[0].ExpireAt != 0 {
		t.Fatalf("avatar owned = %v, want [1001(permanent)]", owned)
	}
	eq, owned = m.Frames()
	if eq != 2001 || len(owned) != 1 {
		t.Fatalf("frame equipped=%d owned=%v", eq, owned)
	}
	eq, owned = m.Skins()
	if eq != 3001 || len(owned) != 1 {
		t.Fatalf("skin equipped=%d owned=%v", eq, owned)
	}
}

// TestActivateUnlockAndSet 验证道具解锁：永久 + 限时，解锁后可穿戴并标脏
func TestActivateUnlockAndSet(t *testing.T) {
	initConfig(t)
	m, p := newManager(t, 1001)
	p.Save() // 落库清脏，从干净状态开始

	// 未解锁：穿戴被拒
	if err := m.SetAvatar(1003); err != appearance.ErrNotOwned {
		t.Fatalf("set locked avatar err = %v, want ErrNotOwned", err)
	}

	// 解锁永久形象（bag 使用道具后调用 Activate）
	m.Activate(appearance.KindSkin, 3002, 0)
	if err := m.SetSkin(3002); err != nil {
		t.Fatalf("set skin 3002: %v", err)
	}
	if eq, _ := m.Skins(); eq != 3002 {
		t.Fatalf("skin after set = %d, want 3002", eq)
	}
	if !p.IsDirty() {
		t.Fatalf("set should mark dirty")
	}

	// 解锁限时头像（7 天），拥有项带到期时间
	m.Activate(appearance.KindAvatar, 1003, 7*24*3600)
	eq, owned := m.Avatars()
	if eq != 1001 {
		t.Fatalf("avatar equipped = %d, want still 1001", eq)
	}
	if len(owned) != 2 {
		t.Fatalf("avatar owned = %v, want 2 items", owned)
	}
	var got *appearance.OwnedItem
	for i := range owned {
		if owned[i].ID == 1003 {
			got = &owned[i]
		}
	}
	if got == nil || got.ExpireAt <= time.Now().Unix() {
		t.Fatalf("avatar 1003 expire_at = %v, want future", got)
	}
	if err := m.SetAvatar(1003); err != nil {
		t.Fatalf("set avatar 1003: %v", err)
	}
	if eq, _ := m.Avatars(); eq != 1003 {
		t.Fatalf("avatar after set = %d, want 1003", eq)
	}
}

// TestActivatePermanentNotShortened 验证已有永久拥有时，再解锁不缩短为限时
func TestActivatePermanentNotShortened(t *testing.T) {
	initConfig(t)
	m, _ := newManager(t, 1001)

	m.Activate(appearance.KindFrame, 2002, 0)     // 永久解锁
	m.Activate(appearance.KindFrame, 2002, 3600)  // 再解锁 1 小时
	_, owned := m.Frames()
	for _, o := range owned {
		if o.ID == 2002 && o.ExpireAt != 0 {
			t.Fatalf("frame 2002 expire_at = %d, want permanent(0)", o.ExpireAt)
		}
	}
}

// TestSetNotOwned 验证未拥有/未解锁资源被拒绝且不标脏
func TestSetNotOwned(t *testing.T) {
	initConfig(t)
	m, p := newManager(t, 1001)
	p.Save()

	if err := m.SetAvatar(1002); err != appearance.ErrNotOwned {
		t.Fatalf("set locked avatar err = %v, want ErrNotOwned", err)
	}
	if err := m.SetAvatar(9999); err != appearance.ErrNotOwned {
		t.Fatalf("set unknown avatar err = %v, want ErrNotOwned", err)
	}
	if p.IsDirty() {
		t.Fatalf("rejected set should not mark dirty")
	}
}

// TestExpiredAutoInvalid 验证限时资源到期后：列表过滤、穿戴置空、Set 拒绝
func TestExpiredAutoInvalid(t *testing.T) {
	initConfig(t)
	m, p := newManager(t, 1001)

	m.Activate(appearance.KindAvatar, 1002, 1) // 1 秒后到期
	if err := m.SetAvatar(1002); err != nil {
		t.Fatalf("set avatar 1002 before expire: %v", err)
	}
	time.Sleep(2 * time.Second)

	eq0, owned0 := m.Avatars()
	t.Logf("after sleep: equipped=%d owned=%v now=%d", eq0, owned0, time.Now().Unix())
	if err := m.SetAvatar(1002); err != appearance.ErrNotOwned {
		t.Fatalf("set expired avatar err = %v, want ErrNotOwned", err)
	}
	eq, owned := m.Avatars()
	if eq != 0 {
		t.Fatalf("expired equipped = %d, want 0", eq)
	}
	for _, o := range owned {
		if o.ID == 1002 {
			t.Fatalf("expired avatar 1002 still in owned: %v", owned)
		}
	}
	if !p.IsDirty() {
		t.Fatalf("expire cleanup should mark dirty")
	}
}

// TestLoginData 验证登录数据进 modules["appearance"]：默认 + 解锁项结构正确
func TestLoginData(t *testing.T) {
	initConfig(t)
	m, p := newManager(t, 1001)
	m.Activate(appearance.KindAvatar, 1002, 3600)

	info, err := m.LoginData(p)
	if err != nil {
		t.Fatalf("login data: %v", err)
	}
	var resp logicv1.AppearanceInfoResp
	if err := proto.Unmarshal(info, &resp); err != nil {
		t.Fatalf("unmarshal AppearanceInfoResp: %v", err)
	}
	if resp.Code != logicv1.AppearanceInfoResp_SUCCESS {
		t.Fatalf("code = %d, want SUCCESS", resp.Code)
	}
	if resp.AvatarEquipped != 1001 || len(resp.AvatarOwned) != 2 {
		t.Fatalf("avatar equipped=%d owned=%d, want 1001 + 2", resp.AvatarEquipped, len(resp.AvatarOwned))
	}
	var timed *logicv1.AppearanceItem
	for _, it := range resp.AvatarOwned {
		if it.Id == 1002 {
			timed = it
		}
	}
	if timed == nil || timed.ExpireAt <= time.Now().Unix() {
		t.Fatalf("avatar 1002 expire_at = %v, want future", timed)
	}
	if resp.FrameEquipped != 2001 || resp.SkinEquipped != 3001 {
		t.Fatalf("frame=%d skin=%d", resp.FrameEquipped, resp.SkinEquipped)
	}
}
