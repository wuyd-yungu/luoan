// Package token 登录令牌：login 签发，gate 本地校验。
// 基于标准 JWT（HS256），玩家 id 放入 claims，gate 解析即可拿到 player id。
package token

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims JWT 载荷
type Claims struct {
	PlayerID int64 `json:"pid"` // 玩家 id，gate 据此绑定长连接
	jwt.RegisteredClaims
}

// Payload 校验通过后返回的解析结果（对外结构）
type Payload struct {
	PlayerID int64
	ExpireAt int64 // unix 秒
}

// Sign 签发 JWT
func Sign(secret string, playerID int64, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := Claims{
		PlayerID: playerID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

// Verify 校验签名、算法与有效期，返回解析结果；任何失败返回 error
func Verify(secret, tokenStr string) (*Payload, error) {
	claims := &Claims{}
	t, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !t.Valid {
		return nil, errors.New("invalid token")
	}
	return &Payload{
		PlayerID: claims.PlayerID,
		ExpireAt: claims.ExpiresAt.Time.Unix(),
	}, nil
}
