package config

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// RowStore 配置表行存储：以"表名 = MongoDB 集合名"组织行数据
type RowStore interface {
	// Load 返回某表全部行（每行一个 bson.M 文档）
	Load(ctx context.Context, table string) ([]bson.M, error)
	// Count 表内行数（播种判空用）
	Count(ctx context.Context, table string) (int64, error)
	// Replace 全量覆盖某表（播种/整表刷新写库）
	Replace(ctx context.Context, table string, rows []bson.M) error
}

// MongoStore MongoDB 行存储：db 为配置库（如 luoan-config）句柄
type MongoStore struct {
	db *mongo.Database
}

// NewMongoStore 用配置库句柄创建行存储
func NewMongoStore(db *mongo.Database) *MongoStore {
	return &MongoStore{db: db}
}

// Load 读取集合全部行
func (s *MongoStore) Load(ctx context.Context, table string) ([]bson.M, error) {
	cur, err := s.db.Collection(table).Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []bson.M
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// Count 统计集合文档数
func (s *MongoStore) Count(ctx context.Context, table string) (int64, error) {
	return s.db.Collection(table).CountDocuments(ctx, bson.M{})
}

// Replace 清空并写入集合
func (s *MongoStore) Replace(ctx context.Context, table string, rows []bson.M) error {
	col := s.db.Collection(table)
	if _, err := col.DeleteMany(ctx, bson.M{}); err != nil {
		return fmt.Errorf("clear %s: %w", table, err)
	}
	if len(rows) == 0 {
		return nil
	}
	docs := make([]any, len(rows))
	for i, r := range rows {
		docs[i] = r
	}
	if _, err := col.InsertMany(ctx, docs); err != nil {
		return fmt.Errorf("insert %s: %w", table, err)
	}
	return nil
}
