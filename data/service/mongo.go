// Package service 数据访问服务层：封装 MongoDB / Redis 读写。
// 独立成库：不同项目 import luoan-data/service 即可复用同一套数据访问逻辑。
package service

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Mongo MongoDB 客户端封装：持有连接与目标库（默认库名 luoan）
type Mongo struct {
	client *mongo.Client
	db     *mongo.Database
}

// NewMongo 连接 MongoDB 并选择数据库；uri 形如 mongodb://localhost:27017
func NewMongo(ctx context.Context, uri, dbName string) (*Mongo, error) {
	if dbName == "" {
		dbName = "luoan"
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("connect mongo failed: %w", err)
	}
	// 启动时验证连通性
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		_ = client.Disconnect(pingCtx)
		return nil, fmt.Errorf("ping mongo failed: %w", err)
	}
	return &Mongo{client: client, db: client.Database(dbName)}, nil
}

// DB 返回目标数据库
func (m *Mongo) DB() *mongo.Database { return m.db }

// Database 在同一连接上取另一个库（如配置库 luoan-config），复用连接不新建 client
func (m *Mongo) Database(name string) *mongo.Database { return m.client.Database(name) }

// Collection 按集合名取句柄
func (m *Mongo) Collection(name string) *mongo.Collection { return m.db.Collection(name) }

// Close 断开连接
func (m *Mongo) Close() {
	if m.client != nil {
		_ = m.client.Disconnect(context.Background())
	}
}
