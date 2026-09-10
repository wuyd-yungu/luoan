package service

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis Redis 客户端封装：玩家热数据缓存、登录态等
type Redis struct {
	client *redis.Client
}

// NewRedis 连接 Redis 并验证连通性
func NewRedis(ctx context.Context, addr, password string, db int) (*Redis, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis failed: %w", err)
	}
	return &Redis{client: client}, nil
}

// Get 取字符串值（key 不存在返回空串）
func (r *Redis) Get(ctx context.Context, key string) (string, error) {
	return r.client.Get(ctx, key).Result()
}

// Set 写字符串值
func (r *Redis) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return r.client.Set(ctx, key, val, ttl).Err()
}

// Del 删除 key
func (r *Redis) Del(ctx context.Context, keys ...string) error {
	return r.client.Del(ctx, keys...).Err()
}

// Client 返回底层 redis.Client（供需要直接使用 go-redis API 的场景）
func (r *Redis) Client() *redis.Client { return r.client }

// Close 断开连接
func (r *Redis) Close() {
	if r.client != nil {
		_ = r.client.Close()
	}
}
