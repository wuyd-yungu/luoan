// Package task 任务业务模块。
//
// 每个业务模块一个目录、一个包，包内按职责拆文件：
//   - register.go：模块注册（类型/工厂/协议），init 自注册进框架
//   - manager.go：Manager 玩家任务数据与业务操作（每玩家一份实例）+ 生命周期
//   - 协议：每协议一个文件（task_list.go），文件内 Cmd 常量 + 处理器（实现 player.Handler\[T\] 接口）
//     （经玩家容器取 Manager 执行）
//
// 模块间互访示例：领奖走玩家容器取背包模块 player.Get[*bag.Manager](p)。
package task
