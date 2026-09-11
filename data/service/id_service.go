package service

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// IDService 自增 ID 服务：MongoDB 集合 counters（_id: key, seq: N）。
// 用于 player_id 等全局自增分配，FindOneAndUpdate 原子递增，多实例并发安全。
type IDService struct {
	coll *mongo.Collection
}

// NewIDService 创建自增 ID 服务
func NewIDService(db *mongo.Database) *IDService {
	return &IDService{coll: db.Collection("counters")}
}

// Next 取下一个自增值：原子 $inc 并返回递增后的值（key 不存在时从 1 开始）
func (s *IDService) Next(ctx context.Context, key string) (int64, error) {
	doc := struct {
		ID  string `bson:"_id"`
		Seq int64  `bson:"seq"`
	}{}
	opt := options.FindOneAndUpdate().
		SetUpsert(true).
		SetReturnDocument(options.After)
	err := s.coll.FindOneAndUpdate(ctx,
		bson.M{"_id": key},
		bson.M{"$inc": bson.M{"seq": 1}},
		opt,
	).Decode(&doc)
	if err != nil {
		return 0, fmt.Errorf("next id %s failed: %w", key, err)
	}
	return doc.Seq, nil
}

// Ensure 保证计数器不小于 min（如初始化到现有最大 player_id，避免与存量数据冲突）。
// 注意：不要用 {_id, seq:{$lt:min}} 双条件 + upsert —— 文档存在但不满足条件时，
// MongoDB 会尝试插入同 _id 的新文档导致 DuplicateKey；这里分两步处理。
func (s *IDService) Ensure(ctx context.Context, key string, min int64) error {
	if min <= 0 {
		return nil
	}
	var doc struct {
		ID  string `bson:"_id"`
		Seq int64  `bson:"seq"`
	}
	err := s.coll.FindOne(ctx, bson.M{"_id": key}).Decode(&doc)
	if err == nil {
		if doc.Seq >= min {
			return nil // 已满足
		}
		_, err = s.coll.UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$set": bson.M{"seq": min}})
		return err
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		// 不存在：upsert 插入（条件仅 _id，并发安全）
		_, err = s.coll.UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$set": bson.M{"seq": min}},
			options.Update().SetUpsert(true))
		return err
	}
	return fmt.Errorf("ensure id %s >= %d failed: %w", key, min, err)
}
