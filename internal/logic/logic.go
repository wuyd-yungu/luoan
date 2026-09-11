// Package logic 游戏逻辑服务（门面 + 装配）。
//
// 分层职责：
//   - LogicHandler（本文件）：门面。实现 backend.Handler，负责装配与协议分发，无业务细节
//   - Registry：协议注册表（协议号 -> 处理函数）
//   - SessionManager：在线玩家表
//   - LoginOrchestrator：登录编排（建容器、跑流水线、上下线）
//   - handlers.go：框架协议处理（进入游戏/回显/探测/配置刷新）
//   - player 包：玩家容器 + 模块生命周期 + 模块注册表
//   - module 包：业务模块目录（bag/task/attr），每个业务一个目录、一个包，
//     包内 register（注册）/manager（数据与业务）/每协议一个文件（Cmd 常量 + 处理函数）
//
// 协议来源：
//   - 框架协议（CMD_ENTER_GAME/CMD_ECHO/CMD_PROBE/CMD_RELOAD_CONFIG）：本文件注册
//   - 模块协议（CMD_PLAYER_INFO/CMD_TASK_LIST/CMD_BAG_LIST）：各模块 init 自注册后统一收集
//
// 登录链路：CMD_ENTER_GAME 由 Handle 特殊放行 -> LoginOrchestrator.Enter
// 建容器并跑各模块 OnInit -> OnLogin，成功后登记在线表；handleEnterGame 收集
// 各模块 LoginData 组装统一 EnterGameResp.modules。其余协议要求玩家已 Ready，
// 否则回错误码 102。gate 粘性路由保证玩家请求固定落在本实例。
//
// 新增一个模块：internal/logic/module 下建业务目录，init() 里 player.RegisterModule
// （类型 + 工厂 + 协议列表），框架零改动。
package logic

import (
	"context"
	"fmt"
	"log"

	"luoan-data/service"
	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/config"
	"luoan/internal/logic/player"

	// 业务模块副作用导入：触发各模块 init 自注册（类型/工厂/协议）
	_ "luoan/internal/logic/module/attr"
	_ "luoan/internal/logic/module/bag"
	_ "luoan/internal/logic/module/task"

	"github.com/spf13/viper"
	"google.golang.org/protobuf/proto"
)

// 框架协议号常量（与 api/proto/logic/v1/logic.proto 的 Cmd 枚举一致）。
// 请求与响应对同一业务共用同一个协议号，方向/语义由帧头 msg_type 区分
// （REQ 请求 / RESP 响应 / NOTIFY 通知）。
const (
	CmdEnterGame    = uint32(logicv1.Cmd_CMD_ENTER_GAME)    // 进入游戏：创建玩家并加载数据
	CmdEcho         = uint32(logicv1.Cmd_CMD_ECHO)          // 通用回显（调试）
	CmdProbe        = uint32(logicv1.Cmd_CMD_PROBE)         // 链路探测
	CmdReloadConfig = uint32(logicv1.Cmd_CMD_RELOAD_CONFIG) // 配置热刷新（GM）
)

// LogicHandler 逻辑服务门面：协议分发 + 生命周期装配（backend.Handler 实现）
type LogicHandler struct {
	reg      *Registry          // 协议注册表
	sessions *SessionManager    // 在线玩家表
	login    *LoginOrchestrator // 登录编排
	pusher   *backend.Pusher    // 推送器（backend 注入，玩家响应/服务器主动推送走它）
}

// New 创建处理器：装配注册表、在线表、登录编排，注册框架协议 + 收集模块协议
func New() *LogicHandler {
	h := &LogicHandler{
		reg:      NewRegistry(),
		sessions: NewSessionManager(),
	}

	// 模块清单：从注册表收集工厂与协议（各 svc 模块 init 已自注册）
	modules := player.Modules()
	factories := make([]player.Factory, 0, len(modules))
	for _, m := range modules {
		factories = append(factories, m.New)
	}
	h.login = NewLoginOrchestrator(h.sessions, factories)

	// 框架协议
	h.reg.Register(player.NewProtocol(enterGameHandler{}))
	h.reg.Register(player.NewProtocol(echoHandler{}))
	h.reg.Register(player.NewProtocol(probeHandler{}))
	h.reg.Register(player.NewProtocol(reloadConfigHandler{}))

	// 模块协议：注册表收集，模块间协议号互不冲突
	for _, m := range modules {
		for _, pr := range m.Protocols {
			h.reg.Register(pr)
		}
	}
	log.Printf("[logic] modules=%d protocols=%d", len(modules), h.reg.Count())
	return h
}

func (h *LogicHandler) ServiceName() string { return "logic" }

// SetupPusher 框架注入推送器（实现 backend.PushAware）：
// 进游戏时绑定到玩家，业务 handler 的 p.Respond / p.Notify 走它推给 gate。
func (h *LogicHandler) SetupPusher(p *backend.Pusher) {
	h.pusher = p
	h.login.SetPusher(func(playerID int64) player.PushFunc {
		return func(msgType uint32, cmd uint32, body []byte) error {
			ctx, cancel := backend.PushCtx()
			defer cancel()
			return p.Push(ctx, playerID, msgType, cmd, body)
		}
	})
	log.Printf("[logic] pusher ready")
}

// Configure 读取配置并初始化数据层 + 配置表（框架回调）。
// 初始化失败返回 error，由框架中止启动（不直接退出进程）。
func (h *LogicHandler) Configure(v *viper.Viper) error {
	ctx := context.Background()

	mongoURI := v.GetString("mongo.uri")
	db := v.GetString("mongo.db")
	if mongoURI == "" {
		return fmt.Errorf("[logic] config mongo.uri missing")
	}
	m, err := service.NewMongo(ctx, mongoURI, db)
	if err != nil {
		return fmt.Errorf("[logic] init mongo failed: %w", err)
	}

	redisAddr := v.GetString("redis.addr")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	rdb, err := service.NewRedis(ctx, redisAddr, v.GetString("redis.password"), v.GetInt("redis.db"))
	if err != nil {
		return fmt.Errorf("[logic] init redis failed: %w", err)
	}

	// 策划配置表：全局单例，启动时从 luoan-config 库加载（集合为空时先播种 CSV）
	tablesDir := v.GetString("tables.dir")
	if tablesDir == "" {
		tablesDir = "configs/tables"
	}
	configDB := v.GetString("config_db")
	if configDB == "" {
		configDB = "luoan-config"
	}
	cstore := config.NewMongoStore(m.Database(configDB))
	config.InitConfigs(cstore, tablesDir)
	if err := config.Configs.Init(ctx); err != nil {
		return fmt.Errorf("[logic] load config tables failed: %w", err)
	}

	// 注入玩家档案读取（Redis 缓存优先，miss 回源 MongoDB，无则自动建档）
	players := service.NewPlayerService(m.DB(), rdb.Client())
	h.login.SetProfileLoader(func(ctx context.Context, playerID int64) (string, int32) {
		name, level := fmt.Sprintf("player-%d", playerID), int32(1)
		if p, err := players.GetOrCreate(ctx, playerID); err == nil {
			name, level = p.Name, p.Level
		} else {
			log.Printf("[logic] load player %d profile failed: %v, use defaults", playerID, err)
		}
		return name, level
	})

	log.Printf("[logic] data ready mongo=%s db=%s redis=%s config_db=%s tables=%s",
		mongoURI, db, redisAddr, configDB, tablesDir)
	return nil
}

// Handle 按协议号分发（backend.Handler 实现）。
// CMD_ENTER_GAME：经 LoginOrchestrator 登录（已在线幂等复用），失败回错误码 101；
// 其他协议：要求玩家已 Ready，否则回错误码 102。
// 分发统一：按 Cmd 找到 Protocol -> New() 出请求实例 -> Unmarshal body -> Do(ctx, p, req)
// （处理器内拿到强类型请求，响应经 p.ToClient 推送，不返回回包体）。
// 成功且已推送返回 backend.ErrNoReply（框架回空包，gate 不下发）；失败返回 error。
func (h *LogicHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	pr, ok := h.reg.Lookup(cmd)
	if !ok {
		return nil, NewError(ErrCodeUnknownCmd, "unknown cmd %d", cmd)
	}

	if cmd == CmdEnterGame {
		p, err := h.login.Enter(ctx, playerID)
		if err != nil {
			return nil, NewError(ErrCodeEnterFailed, "enter game: %v", err)
		}
		return nil, h.dispatch(ctx, pr, p, body)
	}

	p := h.sessions.Get(playerID)
	if p == nil || !p.Ready() {
		return nil, NewError(ErrCodeNotReady, "player %d not ready, send CMD_ENTER_GAME first", playerID)
	}
	log.Printf("[logic] dispatch cmd=%d player=%d body_len=%d", cmd, playerID, len(body))
	return nil, h.dispatch(ctx, pr, p, body)
}

// dispatch 统一分发：按协议声明的请求类型反序列化，调用处理器（处理器自行推送响应）。
// 返回 nil 表示已推送成功，由 Handle 转成 backend.ErrNoReply。
func (h *LogicHandler) dispatch(ctx context.Context, pr player.Protocol, p *player.Player, body []byte) error {
	req := pr.New()
	if err := proto.Unmarshal(body, req); err != nil {
		return fmt.Errorf("cmd %d: bad body: %w", pr.Cmd, err)
	}
	if err := pr.Do(ctx, p, req); err != nil {
		return err
	}
	return backend.ErrNoReply
}

// KickPlayer 玩家下线：委托登录编排器（OnSave 落库 -> OnLogout 清理）并移出在线表。
// 由 gate 断连通知/空闲超时回收等触发。
func (h *LogicHandler) KickPlayer(ctx context.Context, playerID int64) {
	h.login.Kick(ctx, playerID)
}
