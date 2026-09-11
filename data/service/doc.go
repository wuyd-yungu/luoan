// Package service 数据访问层（独立库 luoan-data，可被任意 Go 项目 import）。
//
// 与 MongoDB / Redis 交互的领域服务，只做数据读写与缓存，不包含任何业务逻辑：
//   - Mongo/Redis：连接封装（NewMongo / NewRedis），Mongo 支持同连接切库
//   - AccountService：accounts 集合读写 + bcrypt 密码校验（登录服务用）
//   - PlayerService：players 集合持久化 + Redis 缓存优先回源回填（logic/chat 用）
//
// 实体定义见 luoan-data/entity，游戏侧通过 replace 引用（go.mod: replace luoan-data => ./data）。
package service
