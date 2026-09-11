// Package attr 玩家基础属性业务模块。
//
// 每个业务模块一个目录、一个包，包内按职责拆文件：
//   - register.go：模块注册（类型/工厂/协议），init 自注册进框架
//   - manager.go：Manager 等级/经验/攻防数据与业务（每玩家一份实例）+ 生命周期
//   - 协议：每协议一个文件（player_info.go），文件内 Cmd 常量 + 处理器（实现 player.Handler\[T\] 接口）
//     （聚合本模块 + 背包数据）
//
// 模块类型标识为 "player"（登录返回 modules["player"]），包名 attr 避免与
// 玩家容器包 internal/logic/player 冲突。
package attr
