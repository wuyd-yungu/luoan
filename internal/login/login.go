// Package login 登录服务业务实现（独立认证服务）。
//
// 对外提供两类入口（登录 / 注册，注册成功即登录）：
//  1. HTTP 登录接口（推荐，客户端主路径）：
//     POST /login     body: {"account":"test","pwd":"123456"}
//     POST /register  body: {"account":"newbie","pwd":"123456"}（注册新账号，成功即登录）
//     响应: {"code":0,"msg":"login ok","player_id":1001,"token":"<jwt>"}
//     拿到 token 后，客户端连 gate WS，首帧帧头 token 字段携带即可通过认证。
//  2. gRPC CMD_LOGIN=1 / CMD_REGISTER=2（保留兼容，gate 仍可转发，供旧客户端/内部调用）。
//
// 账号数据在 MongoDB（库 luoan，集合 accounts），密码存 bcrypt 哈希，
// 玩家档案集合 players；数据访问复用独立库 luoan-data（data/service + data/entity）。
// player_id 由计数器集合 counters 自增分配（并发安全）。
// 本服务保持 gRPC 注册到 etcd，其他服务可通过 etcd 发现它查询/调用。
//
// 文件职责（单一职责）：
//   - login.go：装配（结构 + Configure 初始化依赖）
//   - auth.go：认证业务核心（登录/注册/JWT，入口无关，HTTP 与 gRPC 共用）
//   - http.go：HTTP 入口（路由 + 参数解析 + 响应组织）
//   - grpc.go：gRPC 入口（协议编解码 + 业务码组织）
//   - seed.go：开发种子账号
//   - errors.go：认证业务错误（携带 LoginResp.Code 业务码）
package login

import (
	"context"
	"fmt"
	"log"
	"time"

	"luoan-data/service"

	"github.com/spf13/viper"
)

// LoginHandler 登录服务业务处理器：持有认证所需依赖（由 Configure 装配注入）
type LoginHandler struct {
	secret  string
	ttl     time.Duration
	accs    *service.AccountService // MongoDB 账号服务（复用 luoan-data）
	players *service.PlayerService  // 玩家档案服务（注册时建初始档案）
	ids     *service.IDService      // player_id 自增分配
}

func (h *LoginHandler) ServiceName() string { return "login" }

// Configure 读取 auth/mongo 配置并初始化依赖（框架回调）：
// 账号/档案/ID 服务装配 + 种子账号 + 自增计数器对齐现有最大 player_id。
// 幂等：cmd 入口为启动 HTTP 可能先调用一次，backend.Run 会再调用一次。
// 初始化失败返回 error，由调用方决定是否中止启动。
func (h *LoginHandler) Configure(v *viper.Viper) error {
	if h.accs != nil {
		return nil // 已初始化
	}
	h.secret = v.GetString("auth.secret")
	h.ttl = v.GetDuration("auth.ttl")
	if h.ttl <= 0 {
		h.ttl = 24 * time.Hour
	}

	uri := v.GetString("mongo.uri")
	db := v.GetString("mongo.db")
	if uri == "" {
		return fmt.Errorf("[login] config mongo.uri missing")
	}
	ctx := context.Background()
	m, err := service.NewMongo(ctx, uri, db)
	if err != nil {
		return fmt.Errorf("[login] init mongo failed: %w", err)
	}
	h.accs = service.NewAccountService(m.DB())
	h.players = service.NewPlayerService(m.DB(), nil)
	h.ids = service.NewIDService(m.DB())

	if err := h.seedAccounts(ctx); err != nil {
		return fmt.Errorf("[login] seed accounts failed: %w", err)
	}
	// 自增计数器初始化为当前最大 player_id，避免新注册 ID 与种子/存量冲突
	maxID, err := h.accs.MaxPlayerID(ctx)
	if err != nil {
		return fmt.Errorf("[login] max player id failed: %w", err)
	}
	if err := h.ids.Ensure(ctx, "player_id", maxID); err != nil {
		return fmt.Errorf("[login] init id counter failed: %w", err)
	}

	log.Printf("[login] auth ttl=%v secret set=%v mongo=%s db=%s max_player_id=%d",
		h.ttl, h.secret != "", uri, db, maxID)
	return nil
}
