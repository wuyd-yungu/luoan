package task

import (
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/core"
	"luoan/internal/logic/module/bag"

	"google.golang.org/protobuf/proto"
)

// 任务状态
const (
	StateUnaccepted int32 = iota // 未接
	StateDoing                   // 进行中
	StateDone                    // 已完成未领奖
	StateRewarded                // 已领奖
)

// Task 玩家任务（内存态，登录时按 task 配置表加载）
type Task struct {
	ID           int64
	Name         string
	Target       int32 // 目标值（配置表）
	Progress     int32 // 当前进度
	State        int32 // State*
	RewardItemID int64
	RewardCount  int32
}

// Manager 玩家任务：持有该玩家的任务数据，实现生命周期接口。
// OnLogin：按全局配置表 CfgTask 把全部任务接入（State=Doing，进度 0）；
// 业务：AddProgress 推进进度，达标自动置 Done；Claim 领奖（演示钩子，入背包）。
type Manager struct {
	owner *core.Player // 数据所有者（OnInit 注入；测试直建时可空）
	tasks []Task
}

// NewManager 任务模块工厂
func NewManager() core.Service { return &Manager{} }

// Type 模块标识
func (m *Manager) Type() core.ServiceType { return Type }

// OnInit Phase1：初始化内存结构
func (m *Manager) OnInit(p *core.Player) error {
	m.owner = p
	m.tasks = make([]Task, 0, 8)
	return nil
}

// OnLogin Phase2：按全局任务配置表加载初始任务
func (m *Manager) OnLogin(p *core.Player) error {
	taskTab, ok := config.Of[config.CfgTask]()
	if !ok {
		log.Printf("[task] player %d: task table missing, no tasks", p.ID())
		return nil
	}
	// 演示：把配置表任务全部接入（真实项目可按解锁条件/玩家等级筛选）
	for _, cfg := range taskTab.Tasks {
		m.tasks = append(m.tasks, Task{
			ID:           cfg.ID,
			Name:         cfg.Name,
			Target:       cfg.Target,
			Progress:     0,
			State:        StateDoing,
			RewardItemID: cfg.RewardItemID,
			RewardCount:  cfg.RewardCount,
		})
	}
	log.Printf("[task] player %d: loaded %d tasks from config", p.ID(), len(m.tasks))
	return nil
}

// LoginData 登录数据：modules["task"] = TaskListResp
func (m *Manager) LoginData(p *core.Player) ([]byte, error) {
	resp := &logicv1.TaskListResp{Code: logicv1.TaskListResp_SUCCESS, Msg: "ok"}
	for _, t := range m.tasks {
		resp.Tasks = append(resp.Tasks, toProto(t))
	}
	return proto.Marshal(resp)
}

// OnSave 下线/定时：演示钩子
func (m *Manager) OnSave(p *core.Player) {}

// OnLogout 下线：清理内存
func (m *Manager) OnLogout(p *core.Player) {
	m.tasks = nil
}

// markDirty 数据变更标记（挂载到玩家后生效；测试直建无 owner 时跳过）
func (m *Manager) markDirty() {
	if m.owner != nil {
		m.owner.MarkDirty()
	}
}

// List 玩家任务列表（只读快照）
func (m *Manager) List() []Task { return m.tasks }

// Get 按任务 ID 取任务
func (m *Manager) Get(id int64) (*Task, bool) {
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			return &m.tasks[i], true
		}
	}
	return nil, false
}

// AddProgress 推进任务进度；达到目标值自动置为 Done（已完成未领奖）。
// 返回是否由任务达标触发（可用于后续奖励通知/成就判定）。
func (m *Manager) AddProgress(id int64, delta int32) bool {
	t, ok := m.Get(id)
	if !ok || t.State != StateDoing {
		return false
	}
	t.Progress += delta
	if t.Progress >= t.Target {
		t.Progress = t.Target
		t.State = StateDone
		m.markDirty()
		return true
	}
	m.markDirty()
	return false
}

// Claim 领取任务奖励（演示钩子：真实项目在此落库）
func (m *Manager) Claim(p *core.Player, id int64) bool {
	t, ok := m.Get(id)
	if !ok || t.State != StateDone {
		return false
	}
	t.State = StateRewarded
	m.markDirty()
	if bagM, ok := core.Get[*bag.Manager](p); ok {
		bagM.Add(t.RewardItemID, "", t.RewardCount)
	}
	log.Printf("[task] player %d claim task %d reward item=%d count=%d",
		p.ID(), id, t.RewardItemID, t.RewardCount)
	return true
}

// toProto 内存任务 -> 协议消息
func toProto(t Task) *logicv1.TaskInfo {
	return &logicv1.TaskInfo{
		TaskId:       t.ID,
		Name:         t.Name,
		Target:       t.Target,
		Progress:     t.Progress,
		State:        t.State,
		RewardItemId: t.RewardItemID,
		RewardCount:  t.RewardCount,
	}
}
