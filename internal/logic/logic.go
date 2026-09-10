// Package logic 游戏逻辑服务业务实现。
//
// 协议分发：帧头 cmd 即协议号，logic 按注册表分发到对应处理函数。
// 玩家内存态：登录换 JWT 后，客户端发 CMD_ENTER_GAME（cmd=4），logic 把玩家数据
// 加载进内存（PlayerSession）；gate 的粘性路由保证该玩家后续请求固定落在本实例，
// 之后所有协议直接从内存读取玩家数据，无需重新组装。
// 玩家数据持久化在 MongoDB（库 luoan，集合 players），热数据缓存 Redis，
// 数据访问复用独立库 luoan-data（data/service + data/entity）。
// 协议定义见 api/proto/logic/v1/logic.proto（协议号枚举 + 请求/响应结构体），
// body 为对应消息的 proto 序列化内容。
// 新增一个协议只需：写一个 (ctx, sess, body) 处理函数，在 New 里 Register 一行。
package logic

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	logicv1 "luoan/api/logic/v1"
	"luoan-data/service"

	"github.com/spf13/viper"
	"google.golang.org/protobuf/proto"
)

// 协议号常量（与 api/proto/logic/v1/logic.proto 的 Cmd 枚举一致）
const (
	CmdPlayerInfo = uint32(logicv1.Cmd_CMD_PLAYER_INFO) // 玩家信息
	CmdEcho       = uint32(logicv1.Cmd_CMD_ECHO)        // 通用回显（调试）
	CmdProbe      = uint32(logicv1.Cmd_CMD_PROBE)       // 链路探测
	CmdEnterGame  = uint32(logicv1.Cmd_CMD_ENTER_GAME)  // 进入游戏：加载玩家数据到内存
)

// PlayerSession 玩家内存会话：玩家进入游戏后驻留在本实例内存中的玩家数据。
// 所有需要玩家数据的协议直接从这里读，避免每次请求重新组装。
type PlayerSession struct {
	PlayerID int64
	Name     string
	Level    int32
	EnterAt  time.Time
}

// HandlerFunc 单个协议的处理函数；sess 为玩家内存会话（进入游戏后非 nil）
type HandlerFunc func(ctx context.Context, sess *PlayerSession, body []byte) ([]byte, error)

// LogicHandler 游戏逻辑服务业务处理器：协议号 -> 处理函数 注册表 + 玩家内存会话
type LogicHandler struct {
	handlers map[uint32]HandlerFunc
	players  *service.PlayerService // 玩家数据访问（Redis 缓存 + MongoDB，复用 luoan-data）

	mu       sync.RWMutex
	sessions map[int64]*PlayerSession // playerID -> 内存玩家数据
}

// New 创建处理器并注册内置协议
func New() *LogicHandler {
	h := &LogicHandler{
		handlers: make(map[uint32]HandlerFunc),
		sessions: make(map[int64]*PlayerSession),
	}
	h.Register(CmdPlayerInfo, h.playerInfo)
	h.Register(CmdEcho, h.echo)
	h.Register(CmdProbe, h.probe)
	h.Register(CmdEnterGame, h.enterGame)
	return h
}

// Register 注册协议号对应的处理函数；重复注册覆盖
func (h *LogicHandler) Register(cmd uint32, fn HandlerFunc) {
	if h.handlers == nil {
		h.handlers = make(map[uint32]HandlerFunc)
	}
	h.handlers[cmd] = fn
}

func (h *LogicHandler) ServiceName() string { return "logic" }

// Configure 读取 mongo/redis 配置并初始化玩家数据服务（框架回调）
func (h *LogicHandler) Configure(v *viper.Viper) {
	ctx := context.Background()

	mongoURI := v.GetString("mongo.uri")
	db := v.GetString("mongo.db")
	if mongoURI == "" {
		log.Fatalf("[logic] config mongo.uri missing")
	}
	m, err := service.NewMongo(ctx, mongoURI, db)
	if err != nil {
		log.Fatalf("[logic] init mongo failed: %v", err)
	}

	redisAddr := v.GetString("redis.addr")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	rdb, err := service.NewRedis(ctx, redisAddr, v.GetString("redis.password"), v.GetInt("redis.db"))
	if err != nil {
		log.Fatalf("[logic] init redis failed: %v", err)
	}

	h.players = service.NewPlayerService(m.DB(), rdb.Client())
	log.Printf("[logic] data ready mongo=%s db=%s redis=%s", mongoURI, db, redisAddr)
}

// Handle 按协议号分发。
// CMD_ENTER_GAME：玩家数据加载进内存（已进入则幂等直接返回）；
// 其他协议：要求玩家已进入游戏（内存有数据），否则报错（框架回 ErrorCode=100）。
func (h *LogicHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	fn, ok := h.handlers[cmd]
	if !ok {
		return nil, fmt.Errorf("logic: unknown cmd %d", cmd)
	}

	if cmd == CmdEnterGame {
		sess := h.getSession(playerID)
		if sess == nil {
			sess = h.loadPlayer(ctx, playerID)
			h.setSession(sess)
			log.Printf("[logic] player %d enter game, data loaded: name=%s level=%d", playerID, sess.Name, sess.Level)
		} else {
			log.Printf("[logic] player %d already in game, reuse memory data", playerID)
		}
		return fn(ctx, sess, body)
	}

	sess := h.getSession(playerID)
	if sess == nil {
		return nil, fmt.Errorf("logic: player %d not in game, send CMD_ENTER_GAME first", playerID)
	}
	log.Printf("[logic] dispatch cmd=%d player=%d body_len=%d", cmd, playerID, len(body))
	return fn(ctx, sess, body)
}

// ============ 玩家内存态管理 ============

// loadPlayer 把玩家数据加载进内存：Redis 缓存优先，miss 回源 MongoDB（无则自动建档）
func (h *LogicHandler) loadPlayer(ctx context.Context, playerID int64) *PlayerSession {
	p, err := h.players.GetOrCreate(ctx, playerID)
	if err != nil {
		log.Printf("[logic] load player %d failed: %v", playerID, err)
		return &PlayerSession{
			PlayerID: playerID,
			Name:     fmt.Sprintf("player-%d", playerID),
			Level:    1,
			EnterAt:  time.Now(),
		}
	}
	return &PlayerSession{
		PlayerID: p.PlayerID,
		Name:     p.Name,
		Level:    p.Level,
		EnterAt:  time.Now(),
	}
}

func (h *LogicHandler) getSession(playerID int64) *PlayerSession {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.sessions[playerID]
}

func (h *LogicHandler) setSession(sess *PlayerSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessions[sess.PlayerID] = sess
}

// ============ 协议处理 ============

// enterGame cmd=4：返回进入游戏结果（玩家数据已加载）
func (h *LogicHandler) enterGame(ctx context.Context, sess *PlayerSession, body []byte) ([]byte, error) {
	resp := &logicv1.EnterGameResp{
		Code:     0,
		Msg:      "enter game ok",
		PlayerId: sess.PlayerID,
		Name:     sess.Name,
		Level:    sess.Level,
	}
	return proto.Marshal(resp)
}

// playerInfo cmd=1：从内存玩家数据返回玩家信息
func (h *LogicHandler) playerInfo(ctx context.Context, sess *PlayerSession, body []byte) ([]byte, error) {
	resp := &logicv1.PlayerInfoResp{
		PlayerId: sess.PlayerID,
		Name:     sess.Name,
		Level:    sess.Level,
		Info:     "player online",
	}
	return proto.Marshal(resp)
}

// echo cmd=2：原样回显
func (h *LogicHandler) echo(ctx context.Context, sess *PlayerSession, body []byte) ([]byte, error) {
	var req logicv1.EchoReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("logic: bad echo body: %w", err)
	}
	resp := &logicv1.EchoResp{Echo: req.Text}
	return proto.Marshal(resp)
}

// probe cmd=3：打印一条日志后把内容推回给玩家（验证 gate->logic 全链路）
func (h *LogicHandler) probe(ctx context.Context, sess *PlayerSession, body []byte) ([]byte, error) {
	var req logicv1.ProbeReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("logic: bad probe body: %w", err)
	}
	log.Printf("[logic] probe from player=%d name=%s body=%q", sess.PlayerID, sess.Name, req.Body)
	resp := &logicv1.ProbeResp{
		Code: 0,
		Msg:  "probe ok",
		Body: req.Body,
	}
	return proto.Marshal(resp)
}
