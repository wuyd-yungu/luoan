package entity

import "time"

// Player 玩家档案（MongoDB 集合 players，库 luoan）。
// 进入游戏时加载进内存（PlayerSession），热数据可缓存到 Redis。
type Player struct {
	PlayerID  int64     `bson:"player_id"`  // 玩家 ID（与 JWT 中一致）
	Name      string    `bson:"name"`       // 玩家名
	Level     int32     `bson:"level"`      // 等级
	Exp       int64     `bson:"exp"`        // 经验
	Gold      int64     `bson:"gold"`       // 金币
	CreatedAt time.Time `bson:"created_at"` // 创建时间
	UpdatedAt time.Time `bson:"updated_at"` // 最后更新时间
}
