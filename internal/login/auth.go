package login

import (
	"context"
	"errors"
	"fmt"
	"log"

	"luoan-data/service"
	"luoan/internal/token"
)

// auth.go 认证业务核心（单一职责）：账号密码校验、注册、JWT 签发。
// 不依赖任何入口（HTTP/gRPC），两个入口复用同一套业务逻辑。

// loginByAccount 账号密码登录：MongoDB 校验账号密码，通过则签发 JWT。
// 返回 (playerID, token, 业务错误码, 提示信息)。业务失败不返回 error，
// 由调用方按业务码组织响应；error 仅表示内部故障（存储/签发失败）。
func (h *LoginHandler) loginByAccount(ctx context.Context, account, pwd string) (int64, string, error) {
	acc, err := h.accs.GetByAccount(ctx, account)
	if err != nil || !h.accs.VerifyPassword(acc, pwd) {
		log.Printf("[login] login failed account=%s: bad account or password", account)
		return 0, "", ErrBadAccountPassword
	}
	pid := acc.PlayerID
	tk, err := token.Sign(h.secret, pid, h.ttl)
	if err != nil {
		return 0, "", fmt.Errorf("sign token failed: %w", err)
	}
	log.Printf("[login] login ok account=%s player=%d token_ttl=%v", account, pid, h.ttl)
	return pid, tk, nil
}

// registerByAccount 账号密码注册：查重 -> 分配 player_id -> 建账号（bcrypt）-> 建玩家档案
// -> 签发 JWT（注册即登录）。业务失败返回对应业务错误码，内部故障返回 error。
func (h *LoginHandler) registerByAccount(ctx context.Context, account, pwd string) (int64, string, error) {
	if _, err := h.accs.GetByAccount(ctx, account); err == nil {
		return 0, "", ErrAccountExists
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
