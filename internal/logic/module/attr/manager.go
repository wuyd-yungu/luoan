package attr

import (
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"

	"google.golang.org/protobuf/proto"
)

// Manager 玩家基础属性：等级/经验/攻防，实现生命周期接口。
// OnLogin：按玩家等级从全局配置表 CfgLevelAttr 计算基础属性；
// 业务：AddExp 加经验，达阈值自动升级（演示模块内状态变更）。
type Manager struct {
	owner   *core.Player // 数据所有者（OnInit 注入；测试直建时可空）
	level   int32
	exp     int32
	attack  int32
	defense int32
}

// NewManager 玩家基础模块工厂
func NewManager() core.Service { return &Manager{} }

// Type 模块标识
func (m *Manager) Type() core.ServiceType { return Type }

// OnInit Phase1：等级来自玩家档案
func (m *Manager) OnInit(p *core.Player) error {
	m.owner = p
	m.level = p.Level()
	m.exp = 0
	m.attack = 0
	m.defense = 0
	return nil
}

// OnLogin Phase2：按等级从全局配置表加载基础属性
func (m *Manager) OnLogin(p *core.Player) error {
	tab, ok := config.Of[config.CfgLevelAttr]()
	if !ok {
		log.Printf("[player] level_attr table missing, use defaults")
		m.attack, m.defense = 10, 5
		return nil
	}
	if a, ok := tab.Attr(m.level); ok {
		m.attack, m.defense = a.Attack, a.Defense
	}
	log.Printf("[player] player %d attrs level=%d atk=%d def=%d", p.ID(), m.level, m.attack, m.defense)
	return nil
}

// LoginData 登录数据：modules["player"] = PlayerAttrResp
func (m *Manager) LoginData(p *core.Player) ([]byte, error) {
	return proto.Marshal(&logicv1.PlayerAttrResp{
		Level:   m.level,
		Exp:     m.exp,
		Attack:  m.attack,
		Defense: m.defense,
	})
}

// OnSave 下线/定时：演示钩子（真实项目在此把经验/等级写回玩家档案）
func (m *Manager) OnSave(p *core.Player) {}

// OnLogout 下线：清理内存
func (m *Manager) OnLogout(p *core.Player) {}

// Level 当前等级
func (m *Manager) Level() int32 { return m.level }

// Exp 当前经验
func (m *Manager) Exp() int32 { return m.exp }

// Attack 攻击力
func (m *Manager) Attack() int32 { return m.attack }

// Defense 防御力
func (m *Manager) Defense() int32 { return m.defense }

// markDirty 数据变更标记（挂载到玩家后生效；测试直建无 owner 时跳过）
func (m *Manager) markDirty() {
	if m.owner != nil {
		m.owner.MarkDirty()
	}
}

// AddExp 加经验并处理升级（演示：达到等级表经验阈值自动升级并重算属性）。
// 返回升级后的等级（未升级返回原等级）。
func (m *Manager) AddExp(delta int32) int32 {
	m.exp += delta
	m.markDirty()
	tab, ok := config.Of[config.CfgLevelAttr]()
	if !ok {
		return m.level
	}
	for {
		cur, ok := tab.Attr(m.level)
		if !ok || m.exp < cur.ExpNeed {
			return m.level
		}
		// 升级：扣经验、等级+1、按新等级重算属性
		m.exp -= cur.ExpNeed
		m.level++
		if a, ok := tab.Attr(m.level); ok {
			m.attack, m.defense = a.Attack, a.Defense
		}
		log.Printf("[player] level up -> %d (atk=%d def=%d)", m.level, m.attack, m.defense)
	}
}
