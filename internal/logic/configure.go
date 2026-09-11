package logic

import (
	"context"
	"fmt"
	"log"

	"luoan-data/service"
	"luoan/internal/config"

	"github.com/spf13/viper"
)

// configure.go 数据层装配（单一职责）：Mongo/Redis/配置表/玩家档案读取，仅 Configure 使用。

// Configure 读取配置并初始化数据层 + 配置表（backend.ConfigAware 回调）。
// 初始化失败返回 error，由框架中止启动（不直接退出进程）。
func (h *LogicHandler) Configure(v *viper.Viper) error {
	ctx := context.Background()

	mongoURI := v.GetString("mongo.uri")
	db := v.GetString("mongo.db")
	if mongoURI == "" {
		return fmt.Errorf("[logic] config mongo.uri missing")
	}
	m, err := service.NewMongo(ctx, mongoURI, db)
	if err != nil {
		return fmt.Errorf("[logic] init mongo failed: %w", err)
	}

	redisAddr := v.GetString("redis.addr")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	rdb, err := service.NewRedis(ctx, redisAddr, v.GetString("redis.password"), v.GetInt("redis.db"))
	if err != nil {
		return fmt.Errorf("[logic] init redis failed: %w", err)
	}

	// 策划配置表：全局单例，启动时从 luoan-config 库加载（集合为空时先播种 CSV）
	tablesDir := v.GetString("tables.dir")
	if tablesDir == "" {
		tablesDir = "configs/tables"
	}
	configDB := v.GetString("config_db")
	if configDB == "" {
		configDB = "luoan-config"
	}
	cstore := config.NewMongoStore(m.Database(configDB))
	config.InitConfigs(cstore, tablesDir)
	if err := config.Configs.Init(ctx); err != nil {
		return fmt.Errorf("[logic] load config tables failed: %w", err)
	}

	// 注入玩家档案读取（Redis 缓存优先，miss 回源 MongoDB，无则自动建档）
	players := service.NewPlayerService(m.DB(), rdb.Client())
	h.login.SetProfileLoader(func(ctx context.Context, playerID int64) (string, int32) {
		name, level := fmt.Sprintf("player-%d", playerID), int32(1)
		if p, err := players.GetOrCreate(ctx, playerID); err == nil {
			name, level = p.Name, p.Level
		} else {
			log.Printf("[logic] load player %d profile failed: %v, use defaults", playerID, err)
		}
		return name, level
	})

	log.Printf("[logic] data ready mongo=%s db=%s redis=%s config_db=%s tables=%s",
		mongoURI, db, redisAddr, configDB, tablesDir)
	return nil
}
