package appearance

import (
	"errors"
	"log"
	"sort"
	"time"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"

	"google.golang.org/protobuf/proto"
)

// ErrNotOwned 未拥有该外观资源（含已过期）
var ErrNotOwned = errors.New("appearance: resource not owned")

// Kind 外观资源类型（与 item 表 appearance_type 列对齐）
type Kind int32

const (
	KindAvatar Kind = 1 // 头像
	KindFrame  Kind = 2 // 头像框
	KindSkin   Kind = 3 // 形象
)

// 默认穿戴与默认拥有（对应 avatar/frame/skin 表首个条目；表缺默认条目时自动取最小 ID）
const (
	defaultAvatarID int64 = 1001
	defaultFrameID  int64 = 2001
	defaultSkinID   int64 = 3001
)

// OwnedItem 外观资源拥有项：ID + 到期时间（0=永久）
type OwnedItem struct {
	ID       int64
	ExpireAt int64 // unix 秒；0 = 永久
}

// Manager 玩家外观：头像 / 头像框 / 形象，实现生命周期接口。
// 拥有来源两类：
//   - 默认资源（avatar/frame/skin 表首个条目）：登录时永久拥有
//   - 道具解锁（bag 使用 item 表 appearance_type/appearance_id/duration_sec 配置的
//     道具后调用 Activate）：支持限时，到期自动失效（查询过滤 + 穿戴置空）
//
// 真实项目：限时拥有与当前穿戴属于玩家动态数据，OnSave 写玩家档案，OnLogin 从 DB 读回；
// 当前演示 OnLogin 仅加载默认资源，限时项通过道具解锁（内存态，下线即失，符合演示语义）。
type Manager struct {
	owner *core.Player // 数据所有者（OnInit 注入；测试直建时可空）

	avatarEquipped int64
	avatarOwned    map[int64]int64 // id -> expire_at（0=永久）
	frameEquipped  int64
	frameOwned     map[int64]int64
	skinEquipped   int64
	skinOwned      map[int64]int64
}

// NewManager 外观模块工厂
func NewManager() core.Service { return &Manager{} }

// Type 模块标识
func (m *Manager) Type() core.ServiceType { return Type }

// OnInit Phase1：重置内存数据
func (m *Manager) OnInit(p *core.Player) error {
	m.owner = p
	m.avatarEquipped, m.avatarOwned = 0, make(map[int64]int64)
	m.frameEquipped, m.frameOwned = 0, make(map[int64]int64)
	m.skinEquipped, m.skinOwned = 0, make(map[int64]int64)
	return nil
}

// OnLogin Phase2：加载默认资源（永久拥有 + 穿戴）；真实项目在此从玩家档案读回限时拥有
func (m *Manager) OnLogin(p *core.Player) error {
	m.loadDefaultAvatar(p.ID())
	m.loadDefaultFrame(p.ID())
	m.loadDefaultSkin(p.ID())
	return nil
}

// loadDefaultAvatar 加载默认头像：默认 ID 永久拥有并穿戴；表缺默认时取最小 ID
func (m *Manager) loadDefaultAvatar(pid int64) {
	tab, ok := config.Of[config.CfgAvatar]()
	if !ok || len(tab.Avatars) == 0 {
		log.Printf("[appearance] player %d avatar table missing, owned=none", pid)
		return
	}
	id := defaultAvatarID
	if _, ok := tab.Avatars[id]; !ok {
		id = minKey(tab.Avatars)
	}
	m.avatarOwned[id] = 0 // 默认永久拥有
	m.avatarEquipped = id
}

// loadDefaultFrame 加载默认头像框
func (m *Manager) loadDefaultFrame(pid int64) {
	tab, ok := config.Of[config.CfgFrame]()
	if !ok || len(tab.Frames) == 0 {
		log.Printf("[appearance] player %d frame table missing, owned=none", pid)
		return
	}
	id := defaultFrameID
	if _, ok := tab.Frames[id]; !ok {
		id = minKey(tab.Frames)
	}
	m.frameOwned[id] = 0
	m.frameEquipped = id
}

// loadDefaultSkin 加载默认形象
func (m *Manager) loadDefaultSkin(pid int64) {
	tab, ok := config.Of[config.CfgSkin]()
	if !ok || len(tab.Skins) == 0 {
		log.Printf("[appearance] player %d skin table missing, owned=none", pid)
		return
	}
	id := defaultSkinID
	if _, ok := tab.Skins[id]; !ok {
		id = minKey(tab.Skins)
	}
	m.skinOwned[id] = 0
	m.skinEquipped = id
}

// Activate 解锁外观资源（bag 使用外观道具后调用）。
// 续期语义：已是永久不缩短；已有限时且新到期更晚则延长，否则保持原到期。
func (m *Manager) Activate(kind Kind, id, durationSec int64) {
	switch kind {
	case KindAvatar:
		m.activate(m.avatarOwned, id, durationSec)
	case KindFrame:
		m.activate(m.frameOwned, id, durationSec)
	case KindSkin:
		m.activate(m.skinOwned, id, durationSec)
	}
}

func (m *Manager) activate(owned map[int64]int64, id, durationSec int64) {
	if exp, ok := owned[id]; ok && exp == 0 {
		return // 已是永久，不缩短
	}
	if durationSec <= 0 {
		owned[id] = 0 // 永久
		m.markDirty()
		return
	}
	newExp := time.Now().Unix() + durationSec
	if exp, ok := owned[id]; ok && exp >= newExp {
		return // 已有更长有效期，不缩短
	}
	owned[id] = newExp
	m.markDirty()
}

// LoginData 登录数据：modules["appearance"] = AppearanceInfoResp
func (m *Manager) LoginData(p *core.Player) ([]byte, error) {
	return proto.Marshal(&logicv1.AppearanceInfoResp{
		Code:           logicv1.AppearanceInfoResp_SUCCESS,
		AvatarEquipped: m.cleanEquipped(m.avatarOwned, &m.avatarEquipped),
		AvatarOwned:    m.AvatarProto(),
		FrameEquipped:  m.cleanEquipped(m.frameOwned, &m.frameEquipped),
		FrameOwned:     m.FrameProto(),
		SkinEquipped:   m.cleanEquipped(m.skinOwned, &m.skinEquipped),
		SkinOwned:      m.SkinProto(),
	})
}

// OnSave 下线/定时：演示钩子（真实项目在此把拥有列表（含到期）与当前穿戴写回玩家档案）
func (m *Manager) OnSave(p *core.Player) {}

// OnLogout 下线：清理内存
func (m *Manager) OnLogout(p *core.Player) {
	m.avatarOwned, m.frameOwned, m.skinOwned = nil, nil, nil
}

// Avatars 当前头像与拥有列表（过滤过期；穿戴项已过期自动置 0）
func (m *Manager) Avatars() (int64, []OwnedItem) {
	return m.cleanEquipped(m.avatarOwned, &m.avatarEquipped), ownedItems(m.avatarOwned)
}

// AvatarProto 头像拥有列表（proto，过滤过期项）
func (m *Manager) AvatarProto() []*logicv1.AppearanceItem { return ownedProto(m.avatarOwned) }

// SetAvatar 切换头像（未拥有/已过期返回 ErrNotOwned）
func (m *Manager) SetAvatar(id int64) error {
	if !m.isOwned(m.avatarOwned, id) {
		return ErrNotOwned
	}
	m.avatarEquipped = id
	m.markDirty()
	return nil
}

// Frames 当前头像框与拥有列表（过滤过期；穿戴项已过期自动置 0）
func (m *Manager) Frames() (int64, []OwnedItem) {
	return m.cleanEquipped(m.frameOwned, &m.frameEquipped), ownedItems(m.frameOwned)
}

// FrameProto 头像框拥有列表（proto，过滤过期项）
func (m *Manager) FrameProto() []*logicv1.AppearanceItem { return ownedProto(m.frameOwned) }

// SetFrame 切换头像框（未拥有/已过期返回 ErrNotOwned）
func (m *Manager) SetFrame(id int64) error {
	if !m.isOwned(m.frameOwned, id) {
		return ErrNotOwned
	}
	m.frameEquipped = id
	m.markDirty()
	return nil
}

// Skins 当前形象与拥有列表（过滤过期；穿戴项已过期自动置 0）
func (m *Manager) Skins() (int64, []OwnedItem) {
	return m.cleanEquipped(m.skinOwned, &m.skinEquipped), ownedItems(m.skinOwned)
}

// SkinProto 形象拥有列表（proto，过滤过期项）
func (m *Manager) SkinProto() []*logicv1.AppearanceItem { return ownedProto(m.skinOwned) }

// SetSkin 切换形象（未拥有/已过期返回 ErrNotOwned）
func (m *Manager) SetSkin(id int64) error {
	if !m.isOwned(m.skinOwned, id) {
		return ErrNotOwned
	}
	m.skinEquipped = id
	m.markDirty()
	return nil
}

// isOwned 是否拥有且未过期
func (m *Manager) isOwned(owned map[int64]int64, id int64) bool {
	exp, ok := owned[id]
	return ok && !expired(exp, now())
}

// cleanEquipped 穿戴项已过期则自动置 0（并标脏，等待统一落库）
func (m *Manager) cleanEquipped(owned map[int64]int64, equipped *int64) int64 {
	if *equipped != 0 && !m.isOwned(owned, *equipped) {
		*equipped = 0
		m.markDirty()
	}
	return *equipped
}

// markDirty 数据变更标记（挂载到玩家后生效；测试直建无 owner 时跳过）
func (m *Manager) markDirty() {
	if m.owner != nil {
		m.owner.MarkDirty()
	}
}

// now 当前 unix 秒（测试可替换）。
// 注意：必须是显式闭包——`time.Now().Unix` 作为方法值会绑定初始化时刻的时间戳。
var now = func() int64 { return time.Now().Unix() }

// expired 是否已过期：expireAt != 0 且当前时间 >= expireAt
func expired(expireAt, ts int64) bool {
	return expireAt != 0 && ts >= expireAt
}

// ownedItems 拥有列表（ID 升序，过滤过期项）
func ownedItems(owned map[int64]int64) []OwnedItem {
	ts := now()
	out := make([]OwnedItem, 0, len(owned))
	for _, id := range sortedKeys(owned) {
		if expired(owned[id], ts) {
			continue
		}
		out = append(out, OwnedItem{ID: id, ExpireAt: owned[id]})
	}
	return out
}

// ownedProto 拥有列表转 proto（ID 升序，过滤过期项）
func ownedProto(owned map[int64]int64) []*logicv1.AppearanceItem {
	ts := now()
	out := make([]*logicv1.AppearanceItem, 0, len(owned))
	for _, id := range sortedKeys(owned) {
		if expired(owned[id], ts) {
			continue
		}
		out = append(out, &logicv1.AppearanceItem{Id: id, ExpireAt: owned[id]})
	}
	return out
}

// minKey map 最小键
func minKey[T any](m map[int64]T) int64 {
	min := int64(0)
	first := true
	for id := range m {
		if first || id < min {
			min = id
			first = false
		}
	}
	return min
}

// sortedKeys map 键升序
func sortedKeys[T any](m map[int64]T) []int64 {
	out := make([]int64, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
