// Package entity 数据库实体（MongoDB 集合映射）。
// 独立成库：任何项目 import luoan-data/entity 即可复用同一套数据模型。
package entity

import "time"

// Account 账号（MongoDB 集合 accounts，库 luoan）。
// 密码只存 bcrypt 哈希，不存明文。
type Account struct {
	Account   string    `bson:"account"`    // 唯一账号
	PwdHash   string    `bson:"pwd_hash"`   // bcrypt 密码哈希
	PlayerID  int64     `bson:"player_id"`  // 关联玩家 ID
	CreatedAt time.Time `bson:"created_at"` // 创建时间
}
