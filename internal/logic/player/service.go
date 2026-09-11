package player

// ServiceType 模块标识，注册表 key。
// 模块类型常量由各业务模块包自行定义（如 module/bag 的 Type），
// 不在框架包维护，避免跨模块耦合。
type ServiceType string

// Factory 模块工厂：玩家创建时按工厂实例化一份（每玩家一份，不跨玩家共享）
type Factory func() Service

// Service 玩家模块统一生命周期接口。
// 所有挂在 Player 上的业务模块实现该接口，框架按流水线阶段调用：
//
//	OnInit   模块初始化（玩家容器新建时一次）：初始化内存结构
//	OnLogin  模块登录加载（玩家登录时）：从 DB / 配置表把玩家数据加载进内存
//	OnSave   模块数据落库（下线/定时）
//	OnLogout 模块清理（下线）
//
// 方法直接收 *Player（模块所属玩家），不另包上下文对象。
type Service interface {
	// Type 模块标识，用于注册表与 GetService 查找
	Type() ServiceType
	// OnInit 玩家对象新建时调用一次
	OnInit(p *Player) error
	// OnLogin 登录阶段调用：加载该模块的玩家数据
	OnLogin(p *Player) error
	// OnSave 下线/定时调用：把内存数据落库
	OnSave(p *Player)
	// OnLogout 下线调用：清理内存，回收引用
	OnLogout(p *Player)
}
