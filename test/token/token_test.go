// Package token_test JWT 签发/校验黑盒测试（独立 test/ 目录）。
package token_test

import (
	"strings"
	"testing"
	"time"

	"luoan/internal/token"
)

const testSecret = "test-secret"

// TestSignVerify 签发后可正常校验，PlayerID 一致
func TestSignVerify(t *testing.T) {
	tk, err := token.Sign(testSecret, 1001, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	pl, err := token.Verify(testSecret, tk)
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
	tk, err := token.Sign(testSecret, 1001, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := token.Verify("wrong-secret", tk); err == nil {
		t.Fatal("verify with wrong secret should fail")
	}
}

// TestVerifyExpired 过期 token 校验失败
func TestVerifyExpired(t *testing.T) {
	tk, err := token.Sign(testSecret, 1001, -time.Minute)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := token.Verify(testSecret, tk); err == nil {
		t.Fatal("verify expired token should fail")
	}
}

// TestVerifyTampered 篡改 token 校验失败
func TestVerifyTampered(t *testing.T) {
	tk, err := token.Sign(testSecret, 1001, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	tampered := tk + "x"
	if _, err := token.Verify(testSecret, tampered); err == nil {
		t.Fatal("verify tampered token should fail")
	}
}

// TestVerifyMalformed 非 token 字符串校验失败
func TestVerifyMalformed(t *testing.T) {
	if _, err := token.Verify(testSecret, "not-a-token"); err == nil {
		t.Fatal("verify malformed should fail")
	}
	if _, err := token.Verify(testSecret, strings.Repeat("a", 400)); err == nil {
		t.Fatal("verify oversized payload should fail")
	}
}
