// Package logic 游戏逻辑服务（门面 + 装配）。
//
// 分层职责（单一职责，文件/目录即职责）：
//   - logic.go：装配（结构 + New 注册协议 + ServiceName）
//   - dispatch.go：协议分发门面（Handle/dispatch/KickPlayer，backend.Handler 实现）
//   - configure.go：数据层装配（Mongo/Redis/配置表/玩家档案读取）
//   - pusher.go：推送装配（SetupPusher，backend.PushAware 实现）
//   - core/：框架核心（玩家容器 + 模块生命周期 + 协议注册表 + 在线会话表 + 登录编排 + 错误码）
//   - handler/：框架协议处理器目录，每协议一个文件（进入游戏/回显/探测/配置刷新）
//   - module 包：业务模块目录（bag/task/attr），每个业务一个目录、一个包，
//     包内 register（注册）/manager（数据与业务）/每协议一个文件（Cmd 常量 + 处理函数）
//
// 协议来源：
//   - 框架协议（CMD_ENTER_GAME/CMD_ECHO/CMD_PROBE/CMD_RELOAD_CONFIG）：New 中注册（handler 包）
//   - 模块协议（CMD_PLAYER_INFO/CMD_TASK_LIST/CMD_BAG_LIST）：各模块 init 自注册后统一收集
//
// 登录链路：CMD_ENTER_GAME 由 Handle 特殊放行 -> Login.Enter
// 建容器并跑各模块 OnInit -> OnLogin，成功后登记在线表；handler.EnterGame 收集
// 各模块 LoginData 组装统一 EnterGameResp.modules。其余协议要求玩家已 Ready，
// 否则回错误码 102。gate 粘性路由保证玩家请求固定落在本实例。
//
// 新增一个模块：internal/logic/module 下建业务目录，init() 里 core.RegisterModule
// （类型 + 工厂 + 协议列表），框架零改动。
package logic

import (
	"log"

	"luoan/internal/backend"
	"luoan/internal/logic/core"
	// 业务模块副作用导入：触发各模块 init 自注册（类型/工厂/协议）
	_ "luoan/internal/logic/module/appearance"
	_ "luoan/internal/logic/module/attr"
	_ "luoan/internal/logic/module/bag"
	_ "luoan/internal/logic/module/task"
)

// LogicHandler 逻辑服务门面：协议分发 + 生命周期装配（backend.Handler 实现）
type LogicHandler struct {
	reg      *core.ProtocolRegistry // 协议注册表
	sessions *core.Players          // 在线玩家表
	login    *core.Login            // 登录编排
	pusher   *backend.Pusher        // 推送器（backend 注入，玩家响应/服务器主动推送走它）
}

// New 创建处理器：装配注册表、在线表、登录编排，注册框架协议 + 收集模块协议
func New() *LogicHandler {
	h := &LogicHandler{
		reg:      core.NewProtocolRegistry(),
		sessions: core.NewPlayers(),
	}

	// 模块清单：从注册表收集工厂与协议（各 svc 模块 init 已自注册）
	modules := core.Modules()
	factories := make([]core.Factory, 0, len(modules))
	for _, m := range modules {
		factories = append(factories, m.New)
	}
	h.login = core.NewLogin(h.sessions, factories)

	// 框架协议：handler 包各文件 init() 自注册（database/sql 风格），这里只收集；
	// 模块协议：各模块 init() 自注册（core.RegisterModule），同样只收集。装配层零改动。
	for _, pr := range core.Frameworks() {
		h.reg.Register(pr)
	}
	for _, m := range modules {
		for _, pr := range m.Protocols {
			h.reg.Register(pr)
		}
	}
	log.Printf("[logic] modules=%d framework=%d protocols=%d", len(modules), core.FrameworkCount(), h.reg.Count())
	return h
}

func (h *LogicHandler) ServiceName() string { return "logic" }
