// Package core 玩家模块化容器框架（logic 服务核心）。
//
// 设计：Player 是挂在每个在线玩家上的容器，持有该玩家的一组 Service 实例
// （背包、属性、任务…），通过 GetService / 泛型 Get 取模块操作对象。
// 登录时由 Pipeline 按阶段编排各 Service 生命周期：
//
//	OnInit  （玩家对象新建时：初始化内存结构、引用配置表）
//	OnLogin （登录：从 DB / 配置表加载玩家数据）
//	OnSave  （下线/定时：落库）
//	OnLogout（下线：清理）
//
// 新增一个模块的步骤：
//  1. 在 module 包的 register.go 里定义 ServiceType 常量
//  2. 实现 Service 接口四个方法
//  3. 提供工厂函数 func() Service，在 init() 里 core.RegisterModule 注册
//  4. 业务代码里 core.Get[xxx.Service](p) 取模块
package core

// PlayerState 玩家登录状态机
type PlayerState int32

const (
	PlayerStateCreating PlayerState = iota // 容器创建
	PlayerStateIniting                     // Phase1：各 Service OnInit
	PlayerStateLoading                     // Phase2：各 Service OnLogin 加载数据
	PlayerStateReady                       // 就绪：放行业务消息
	PlayerStateFailed                      // 登录失败
	PlayerStateLogout                      // 已下线
)

func (s PlayerState) String() string {
	switch s {
	case PlayerStateCreating:
		return "creating"
	case PlayerStateIniting:
		return "initing"
	case PlayerStateLoading:
		return "loading"
	case PlayerStateReady:
		return "ready"
	case PlayerStateFailed:
		return "failed"
	case PlayerStateLogout:
		return "logout"
	}
	return "unknown"
}

// 合法状态迁移表：状态机只允许表中定义的迁移，
// 非法迁移（如 failed -> ready）在开发期直接暴露为错误。
var allowedTransitions = map[PlayerState][]PlayerState{
	PlayerStateCreating: {PlayerStateIniting},                    // 创建 -> 初始化
	PlayerStateIniting:  {PlayerStateLoading, PlayerStateFailed}, // 初始化 -> 加载 / 失败
	PlayerStateLoading:  {PlayerStateReady, PlayerStateFailed},   // 加载 -> 就绪 / 失败
	PlayerStateReady:    {PlayerStateLogout},                     // 就绪 -> 下线
	PlayerStateFailed:   {PlayerStateLogout},                     // 失败 -> 下线（回收）
	PlayerStateLogout:   {},                                      // 终态
}

// canTransition 判断 from -> to 是否为合法迁移
func canTransition(from, to PlayerState) bool {
	for _, s := range allowedTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}
