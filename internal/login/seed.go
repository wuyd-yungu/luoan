package login

import (
	"context"
	"fmt"
	"log"

	"luoan-data/service"
)

// seed.go 开发种子账号（单一职责）：仅 Configure 初始化时调用。
// 开发期固定账号 test/123456->1001、alice/pass->1002；上线可整体移除本文件。

// seedAccounts 种子账号：不存在才插入（幂等）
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
