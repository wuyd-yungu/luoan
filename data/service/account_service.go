package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"

	"luoan-data/entity"
)

// ErrNotFound 数据不存在
var ErrNotFound = errors.New("data not found")

// AccountService 账号服务：MongoDB 集合 accounts 的读写 + 密码校验
type AccountService struct {
	coll *mongo.Collection
}

// NewAccountService 创建账号服务
func NewAccountService(db *mongo.Database) *AccountService {
	return &AccountService{coll: db.Collection("accounts")}
}

// GetByAccount 按账号查账号记录
func (s *AccountService) GetByAccount(ctx context.Context, account string) (*entity.Account, error) {
	var acc entity.Account
	err := s.coll.FindOne(ctx, bson.M{"account": account}).Decode(&acc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find account %s failed: %w", account, err)
	}
	return &acc, nil
}

// Create 创建账号（密码以 bcrypt 哈希存储）
func (s *AccountService) Create(ctx context.Context, account, pwd string, playerID int64) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password failed: %w", err)
	}
	doc := &entity.Account{
		Account:   account,
		PwdHash:   string(hash),
		PlayerID:  playerID,
		CreatedAt: time.Now(),
	}
	if _, err := s.coll.InsertOne(ctx, doc); err != nil {
		return fmt.Errorf("insert account %s failed: %w", account, err)
	}
	return nil
}

// MaxPlayerID 当前最大玩家 ID（按 player_id 降序取第一条；无数据返回 0）。
// 用于初始化自增计数器，避免新注册玩家 ID 与存量冲突。
func (s *AccountService) MaxPlayerID(ctx context.Context) (int64, error) {
	var acc entity.Account
	opt := options.FindOne().SetSort(bson.M{"player_id": -1})
	err := s.coll.FindOne(ctx, bson.M{}, opt).Decode(&acc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find max player id failed: %w", err)
	}
	return acc.PlayerID, nil
}

// VerifyPassword 校验密码是否匹配（bcrypt）
func (s *AccountService) VerifyPassword(acc *entity.Account, pwd string) bool {
	return bcrypt.CompareHashAndPassword([]byte(acc.PwdHash), []byte(pwd)) == nil
}
