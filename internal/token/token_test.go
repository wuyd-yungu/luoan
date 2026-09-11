package token

import (
	"strings"
	"testing"
	"time"
)

const testSecret = "test-secret"

// TestSignVerify 签发后可正常校验，PlayerID 一致
func TestSignVerify(t *testing.T) {
	tk, err := Sign(testSecret, 1001, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	pl, err := Verify(testSecret, tk)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if pl.PlayerID != 1001 {
		t.Fatalf("player id = %d, want 1001", pl.PlayerID)
	}
	if pl.ExpireAt <= time.Now().Unix() {
		t.Fatalf("expire_at %d not in future", pl.ExpireAt)
	}
}

// TestVerifyWrongSecret 错误密钥校验失败
func TestVerifyWrongSecret(t *testing.T) {
	tk, _ := Sign(testSecret, 1, time.Hour)
	if _, err := Verify("other-secret", tk); err == nil {
		t.Fatal("verify with wrong secret should fail")
	}
}

// TestVerifyExpired 过期 token 校验失败
func TestVerifyExpired(t *testing.T) {
	tk, err := Sign(testSecret, 1, -time.Minute)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := Verify(testSecret, tk); err == nil {
		t.Fatal("verify expired token should fail")
	}
}

// TestVerifyTampered 篡改 payload 校验失败
func TestVerifyTampered(t *testing.T) {
	tk, _ := Sign(testSecret, 1001, time.Hour)
	// 把 player id 改为 9999 后重新签名会产生合法 token，但直接改 payload 不重签应失败
	parts := strings.Split(tk, ".")
	if len(parts) != 3 {
		t.Fatalf("token parts = %d", len(parts))
	}
	// 修改签名部分使其无效
	tampered := parts[0] + "." + parts[1] + "." + "c2lnbmF0dXJl"
	if _, err := Verify(testSecret, tampered); err == nil {
		t.Fatal("verify tampered token should fail")
	}
}

// TestVerifyGarbage 非 JWT 输入不 panic 且返回 error
func TestVerifyGarbage(t *testing.T) {
	if _, err := Verify(testSecret, "not-a-jwt"); err == nil {
		t.Fatal("verify garbage should fail")
	}
	if _, err := Verify(testSecret, ""); err == nil {
		t.Fatal("verify empty should fail")
	}
}
