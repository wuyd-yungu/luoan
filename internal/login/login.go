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
package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"luoan-data/service"
	loginv1 "luoan/api/login/v1"
	"luoan/internal/token"

	"github.com/spf13/viper"
	"google.golang.org/protobuf/proto"
)

// LoginHandler 登录服务业务处理器
type LoginHandler struct {
	secret  string
	ttl     time.Duration
	accs    *service.AccountService // MongoDB 账号服务（复用 luoan-data）
	players *service.PlayerService  // 玩家档案服务（注册时建初始档案）
	ids     *service.IDService      // player_id 自增分配
	mongo   *service.Mongo
}

func (h *LoginHandler) ServiceName() string { return "login" }

// Configure 读取 auth/mongo 配置并初始化账号服务、灌入种子账号（框架回调）。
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
	h.mongo = m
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

// seedAccounts 开发种子账号：不存在才插入（test/123456 -> 1001, alice/pass -> 1002）
func (h *LoginHandler) seedAccounts(ctx context.Context) error {
	seed := map[string]struct {
		Pwd string
		Pid int64
	}{
		"test":  {Pwd: "123456", Pid: 1001},
		"alice": {Pwd: "pass", Pid: 1002},
	}
	for account, s := range seed {
		if _, err := h.accs.GetByAccount(ctx, account); err == nil {
			continue // 已存在
		} else if err != service.ErrNotFound {
			return fmt.Errorf("check account %s: %w", account, err)
		}
		if err := h.accs.Create(ctx, account, s.Pwd, s.Pid); err != nil {
			return fmt.Errorf("seed account %s: %w", account, err)
		}
		log.Printf("[login] seeded account=%s player=%d", account, s.Pid)
	}
	return nil
}

// loginByAccount 公共登录逻辑：MongoDB 校验账号密码，通过则签发 JWT。
// 供 HTTP 接口与 gRPC CMD_LOGIN 共用。
func (h *LoginHandler) loginByAccount(ctx context.Context, account, pwd string) (int64, string, error) {
	acc, err := h.accs.GetByAccount(ctx, account)
	if err != nil || !h.accs.VerifyPassword(acc, pwd) {
		return 0, "", fmt.Errorf("bad account or password")
	}
	pid := acc.PlayerID
	tk, err := token.Sign(h.secret, pid, h.ttl)
	if err != nil {
		return 0, "", fmt.Errorf("sign token failed: %w", err)
	}
	log.Printf("[login] login ok account=%s player=%d token_ttl=%v", account, pid, h.ttl)
	return pid, tk, nil
}

// registerByAccount 公共注册逻辑：账号查重 -> 分配 player_id -> 建账号（bcrypt）-> 建玩家档案
// -> 签发 JWT（注册即登录）。供 HTTP /register 与 gRPC CMD_REGISTER 共用。
func (h *LoginHandler) registerByAccount(ctx context.Context, account, pwd string) (int64, string, error) {
	if _, err := h.accs.GetByAccount(ctx, account); err == nil {
		return 0, "", fmt.Errorf("account exists")
	} else if !errors.Is(err, service.ErrNotFound) {
		return 0, "", fmt.Errorf("check account %s: %w", account, err)
	}

	pid, err := h.ids.Next(ctx, "player_id")
	if err != nil {
		return 0, "", fmt.Errorf("allocate player id: %w", err)
	}
	if err := h.accs.Create(ctx, account, pwd, pid); err != nil {
		return 0, "", fmt.Errorf("create account: %w", err)
	}
	// 建初始玩家档案（登录逻辑后续从 players 加载数据）
	if _, err := h.players.GetOrCreate(ctx, pid); err != nil {
		return 0, "", fmt.Errorf("create player profile: %w", err)
	}

	tk, err := token.Sign(h.secret, pid, h.ttl)
	if err != nil {
		return 0, "", fmt.Errorf("sign token failed: %w", err)
	}
	log.Printf("[login] register ok account=%s player=%d", account, pid)
	return pid, tk, nil
}

// ============ HTTP 登录接口 ============

// loginHTTPReq HTTP 登录/注册请求体
type loginHTTPReq struct {
	Account string `json:"account"`
	Pwd     string `json:"pwd"`
}

// loginHTTPResp HTTP 登录/注册响应体
type loginHTTPResp struct {
	Code     int32  `json:"code"`
	Msg      string `json:"msg"`
	PlayerID int64  `json:"player_id,omitempty"`
	Token    string `json:"token,omitempty"`
}

// ServeHTTP 实现 http.Handler：POST /login 账号密码登录、POST /register 账号注册（即登录），
// 成功均返回 JWT。客户端拿到 token 后连 gate WS 首帧携带。
func (h *LoginHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		writeJSON(w, loginHTTPResp{Code: 1, Msg: "method not allowed"})
		return
	}
	var req loginHTTPReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, loginHTTPResp{Code: 1, Msg: "bad request body"})
		return
	}
	if req.Account == "" || req.Pwd == "" {
		writeJSON(w, loginHTTPResp{Code: 1, Msg: "account and pwd required"})
		return
	}

	var (
		pid int64
		tk  string
		err error
	)
	switch r.URL.Path {
	case "/login":
		pid, tk, err = h.loginByAccount(r.Context(), req.Account, req.Pwd)
	case "/register":
		pid, tk, err = h.registerByAccount(r.Context(), req.Account, req.Pwd)
	default:
		writeJSON(w, loginHTTPResp{Code: 1, Msg: "unknown path"})
		return
	}
	if err != nil {
		log.Printf("[login] http %s failed account=%s: %v", r.URL.Path, req.Account, err)
		writeJSON(w, loginHTTPResp{Code: 1, Msg: err.Error()})
		return
	}
	writeJSON(w, loginHTTPResp{Code: 0, Msg: "ok", PlayerID: pid, Token: tk})
}

func writeJSON(w http.ResponseWriter, resp loginHTTPResp) {
	_ = json.NewEncoder(w).Encode(resp)
}

// ============ gRPC CMD_LOGIN / CMD_REGISTER（保留兼容） ============

// Handle gRPC 路径：body 为 LoginReq（proto），cmd=CMD_LOGIN 走登录、CMD_REGISTER 走注册，
// 校验通过后签发 JWT 返回 LoginResp（proto）。
func (h *LoginHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	var req loginv1.LoginReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("invalid login body: %w", err)
	}

	var (
		pid int64
		tk  string
		err error
	)
	switch cmd {
	case uint32(loginv1.Cmd_CMD_LOGIN):
		pid, tk, err = h.loginByAccount(ctx, req.Account, req.Pwd)
	case uint32(loginv1.Cmd_CMD_REGISTER):
		pid, tk, err = h.registerByAccount(ctx, req.Account, req.Pwd)
	default:
		return nil, fmt.Errorf("unknown login cmd %d", cmd)
	}
	if err != nil {
		log.Printf("[login] gRPC cmd=%d failed account=%s", cmd, req.Account)
		return nil, err
	}
	resp := &loginv1.LoginResp{
		Code:     0,
		Msg:      "ok",
		PlayerId: pid,
		Token:    tk,
	}
	return proto.Marshal(resp)
}
