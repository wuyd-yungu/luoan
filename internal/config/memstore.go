package config

import (
	"context"
	"sync"

	"go.mongodb.org/mongo-driver/bson"
)

// MemoryStore 内存行存储：本地调试/单测用（生产使用 MongoStore）。
// 与 MongoStore 实现同一 RowStore 接口，可无缝替换。
type MemoryStore struct {
	mu   sync.Mutex
	data map[string][]bson.M
}

// NewMemoryStore 创建空的内存行存储
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{data: make(map[string][]bson.M)}
}

// Load 返回表全部行（副本，防止外部修改内部数据）
func (s *MemoryStore) Load(ctx context.Context, table string) ([]bson.M, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]bson.M(nil), s.data[table]...), nil
}

// Count 表内行数
func (s *MemoryStore) Count(ctx context.Context, table string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.data[table])), nil
}

// Replace 全量覆盖
func (s *MemoryStore) Replace(ctx context.Context, table string, rows []bson.M) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[table] = append([]bson.M(nil), rows...)
	return nil
}
