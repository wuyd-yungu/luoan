package bag

import (
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/player"

	"google.golang.org/protobuf/proto"
)

// Item 背包物品（内存态，登录时从配置表加载；真实项目玩家自定义数据落 DB）
type Item struct {
	ID    int64
	Name  string
	Count int32
}

// Manager 玩家背包：持有该玩家的背包数据，实现生命周期接口。
// OnInit：初始化内存结构；OnLogin：按全局配置表 CfgBag + CfgItem 加载初始背包；
// OnSave/OnLogout：演示钩子。真实项目可在此扩展读写 DB（luoan-data）。
type Manager struct {
	items []Item
}

// NewManager 背包模块工厂：玩家创建时由框架调用，每玩家一份实例
func NewManager() player.Service { return &Manager{} }

// Type 模块标识
func (m *Manager) Type() player.ServiceType { return Type }

// OnInit Phase1：初始化内存结构
func (m *Manager) OnInit(p *player.Player) error {
	m.items = make([]Item, 0, 8)
	return nil
}

// OnLogin Phase2：按全局配置表加载初始背包（静态配置 + 玩家数据分离）
func (m *Manager) OnLogin(p *player.Player) error {
	initBag, ok := config.Of[config.CfgBag]()
	if !ok {
		log.Printf("[bag] player %d: init_bag table missing, empty bag", p.ID())
		return nil
	}
	items, ok := config.Of[config.CfgItem]()
	if !ok {
		log.Printf("[bag] player %d: item table missing", p.ID())
		return nil
	}
	for _, row := range initBag.Rows {
		item, ok := items.Item(row.ItemID)
		if !ok {
			log.Printf("[bag] player %d: item %d not found in item table, skip", p.ID(), row.ItemID)
			continue
		}
		m.items = append(m.items, Item{ID: item.ID, Name: item.Name, Count: row.Count})
	}
	log.Printf("[bag] player %d: loaded %d items from config", p.ID(), len(m.items))
	return nil
}

// LoginData 登录数据：modules["bag"] = BagListResp
func (m *Manager) LoginData(p *player.Player) ([]byte, error) {
	resp := &logicv1.BagListResp{}
	for _, it := range m.items {
		resp.Items = append(resp.Items, &logicv1.BagItem{ItemId: it.ID, Name: it.Name, Count: it.Count})
	}
	return proto.Marshal(resp)
}

// OnSave 下线/定时：演示钩子（真实项目在此把背包写入 MongoDB/Redis）
func (m *Manager) OnSave(p *player.Player) {}

// OnLogout 下线：清理内存
func (m *Manager) OnLogout(p *player.Player) {
	m.items = nil
}

// Items 当前背包（只读快照）
func (m *Manager) Items() []Item { return m.items }

// Add 给玩家加物品（演示业务操作；真实项目需加数量上限/堆叠逻辑）
func (m *Manager) Add(id int64, name string, count int32) {
	for i := range m.items {
		if m.items[i].ID == id {
			m.items[i].Count += count
			return
		}
	}
	m.items = append(m.items, Item{ID: id, Name: name, Count: count})
}

// Count 查某道具当前数量（不存在返回 0）
func (m *Manager) Count(id int64) int32 {
	for _, it := range m.items {
		if it.ID == id {
			return it.Count
		}
	}
	return 0
}

// Consume 消耗道具：数量不足返回 (false, 剩余)；够则扣减，堆叠归零从背包移除。
// 供 Use（使用）/Discard（销毁）共用；真实项目在此追加落库/效果结算。
func (m *Manager) Consume(id int64, count int32) (bool, int32) {
	if count <= 0 {
		return false, m.Count(id)
	}
	for i := range m.items {
		if m.items[i].ID != id {
			continue
		}
		if m.items[i].Count < count {
			return false, m.items[i].Count
		}
		m.items[i].Count -= count
		if m.items[i].Count == 0 {
			// 堆叠为空：从背包移除（保持切片有序）
			m.items = append(m.items[:i], m.items[i+1:]...)
		}
		log.Printf("[bag] consume item=%d count=%d remain=%d", id, count, m.Count(id))
		return true, m.Count(id)
	}
	return false, 0 // 道具不存在
}
