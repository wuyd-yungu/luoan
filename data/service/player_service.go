package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"luoan-data/entity"
)

// PlayerService 玩家服务：MongoDB 集合 players 持久化 + Redis 热数据缓存。
// 读取路径：Redis 缓存优先 → miss 则查 Mongo → 回填 Redis；写入：内存态定期/下线落 Mongo。
type PlayerService struct {
	coll      *mongo.Collection
	rdb       *redis.Client
	keyPrefix string // Redis key 前缀，如 player:{id}
}

// NewPlayerService 创建玩家服务
func NewPlayerService(db *mongo.Database, rdb *redis.Client) *PlayerService {
	return &PlayerService{
		coll:      db.Collection("players"),
		rdb:       rdb,
		keyPrefix: "luoan:player:",
	}
}

func (s *PlayerService) cacheKey(playerID int64) string {
	return fmt.Sprintf("%s%d", s.keyPrefix, playerID)
}

// Get 读取玩家档案：Redis 缓存优先，miss 回源 Mongo 并回填缓存
func (s *PlayerService) Get(ctx context.Context, playerID int64) (*entity.Player, error) {
	// 1. Redis 缓存
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, s.cacheKey(playerID)).Result(); err == nil && raw != "" {
			var p entity.Player
			if json.Unmarshal([]byte(raw), &p) == nil {
				return &p, nil
			}
		}
	}
	// 2. Mongo
	var p entity.Player
	err := s.coll.FindOne(ctx, bson.M{"player_id": playerID}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find player %d failed: %w", playerID, err)
	}
	// 3. 回填缓存
	s.cachePut(ctx, &p)
	return &p, nil
}

// GetOrCreate 读取玩家档案，不存在则创建初始档案（新玩家进游戏）
func (s *PlayerService) GetOrCreate(ctx context.Context, playerID int64) (*entity.Player, error) {
	p, err := s.Get(ctx, playerID)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	p = &entity.Player{
		PlayerID:  playerID,
		Name:      fmt.Sprintf("player-%d", playerID),
		Level:     1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if _, err := s.coll.InsertOne(ctx, p); err != nil {
		return nil, fmt.Errorf("create player %d failed: %w", playerID, err)
	}
	s.cachePut(ctx, p)
	return p, nil
}

// Save 落库（玩家数据变更后调用；内存态变更可定时批量落库）
func (s *PlayerService) Save(ctx context.Context, p *entity.Player) error {
	p.UpdatedAt = time.Now()
	if _, err := s.coll.ReplaceOne(ctx, bson.M{"player_id": p.PlayerID}, p); err != nil {
		return fmt.Errorf("save player %d failed: %w", p.PlayerID, err)
	}
	s.cachePut(ctx, p)
	return nil
}

// cachePut 写 Redis 缓存（JSON）
func (s *PlayerService) cachePut(ctx context.Context, p *entity.Player) {
	if s.rdb == nil {
		return
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return
	}
	_ = s.rdb.Set(ctx, s.cacheKey(p.PlayerID), string(raw), 24*time.Hour).Err()
}
