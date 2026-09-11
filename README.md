# luoan · 珞安

**为回合制、卡牌、休闲游戏而生的 Go 游戏服务器框架**

![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-blue)
![Status](https://img.shields.io/badge/status-alpha-orange)
![Protocol](https://img.shields.io/badge/Protocol-Protobuf%20%2B%20WebSocket-6f42c1)

一个开箱即用的完整游戏后端：**HTTP 登录换 JWT → WebSocket 长连接 → 业务服务即插即用**。
网关只做连接与转发（零业务），登录 / 逻辑 / 聊天 / 战斗独立部署，etcd 注册发现，
MongoDB + Redis 数据层独立成库，新增服务只需 3 步。

---

## 特性

- **完整可跑的链路**：登录认证、JWT 长连接、消息转发、聊天广播、战斗同步，开箱即用
- **网关零业务**：gate 只做 WS 长连接、JWT 校验、粘性路由、消息转发，业务全在后端服务
- **微服务架构**：gate / login / logic / chat / battle 独立进程，etcd 服务注册发现，水平扩容
- **后端主动推送**：聊天广播、战斗状态同步一行调用（`pusher.Push`），gate 自动路由到目标玩家长连接
- **协议驱动**：proto 即协议表（协议号 + 结构体），客户端按同版本 proto 生成代码，服务端注册表分发，新增协议 = 写函数 + 注册一行
- **独立数据层**：`luoan-data` 库（MongoDB 持久化 + Redis 缓存），多服务复用，不重复造轮子
- **为回合制 / 卡牌优化**：请求-响应为主 + 低频推送，无帧同步复杂度，天然契合回合制玩法

## 架构总览

```mermaid
flowchart LR
    C[客户端] -->|WS 长连接<br>首帧带 JWT| G[gate 网关]
    C -.->|HTTP POST /login| L[login 登录]
    L -->|签发 JWT| C
    L -.->|注册 etcd| E[(etcd)]
    G -->|gRPC 转发| LG[logic 逻辑]
    G -->|gRPC 转发| CH[chat 聊天]
    G -->|gRPC 转发| BT[battle 战斗]
    CH -.->|pusher.Push 广播| G
    BT -.->|pusher.Push 同步| G
    LG -->|玩家档案| D[(MongoDB + Redis<br>luoan-data 独立库)]
    CH -->|玩家名| D
    L -->|账号校验| D
    E -.->|服务发现| G
```

- 客户端先 HTTP 登录换 JWT，再连 gate WS 首帧带 token；gate 校验通过即绑定玩家会话
- 粘性路由：玩家首次发消息固定绑定某后端实例，内存态服务天然均衡
- 后端主动推送：chat/battle 通过 `GatePushService` 把消息推到指定玩家的长连接

## 快速开始

```bash
# 依赖：Go 1.24+、Docker（etcd）、MongoDB/Redis（本机或 docker compose）

docker compose up -d etcd     # 启动 etcd

make login & make logic & make chat & make battle & make gate   # 依次启动 5 个服务
```

```text
登录验证（HTTP）：
  POST http://localhost:9104/login  {"account":"test","pwd":"123456"}
  → {"code":0,"msg":"login ok","player_id":1001,"token":"<jwt>"}

连 gate（ws://localhost:8080/ws）首帧带 token 发 CMD_ENTER_GAME=4 进入游戏，
同房间聊天、同战场移动均有推送演示。
```

完整步骤、端口表、客户端联调见 [docs/QUICKSTART.md](docs/QUICKSTART.md)。

## 服务一览

| 服务 | 端口 | 职责 |
| --- | --- | --- |
| gate | WS 8080 / Push 8081 | 长连接、JWT 校验、粘性路由、转发、推送入口 |
| login | HTTP 9104 / gRPC 9102 | 登录认证（bcrypt + JWT），注册 etcd |
| logic | 9103 | 玩家内存态、游戏逻辑 |
| chat | 9105 | 房间聊天、广播推送 |
| battle | 9106 | 战场管理、移动/行动同步 |

## 为什么适合回合制 / 卡牌

- **回合制 / 卡牌节奏**：请求-响应为主，天然契合 `cmd` 协议 + seq 关联回包的模式
- **低频推送**：出牌、行动、结算等事件通过后端主动推送即可，无需帧同步
- **玩家状态内存化**：进游戏加载档案到内存，回合内高频读写零 DB 压力
- **房间/战场模型**：chat 房间、battle 战场已演示"按 ID 分组 + 广播"模式，
  可直接扩展为对战房间、匹配逻辑
- **客户端友好**：proto 定义协议表，Unity/TS 等按表生成代码即可接入

## 路线图

- [ ] 对战房间与匹配（创建房间、邀请、匹配池）
- [ ] 回合状态机与行动结算框架
- [ ] 卡牌 / 背包 / 商店数据模块
- [ ] 排行榜与赛季系统
- [ ] 玩家下线会话回收（gate 通知 logic）
- [ ] 玩家数据定时落库（脏数据批量写）
- [ ] 示例 Unity / TypeScript 客户端
- [ ] CI（build + vet + test）

## 文档

| 文档 | 说明 |
| --- | --- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 架构设计：消息链路、粘性路由、推送通道、数据层 |
| [docs/QUICKSTART.md](docs/QUICKSTART.md) | 快速开始：依赖、启动、端口表、联调流程 |
| [docs/PROTOCOL.md](docs/PROTOCOL.md) | 业务协议表（proto 自动生成） |
| [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) | 参与贡献：新增服务 3 步、新增协议、代码规范 |

## 参与贡献

欢迎一切形式的贡献。新增服务只需 3 步（写 Handler → 建入口 → gate 加 watch），
详见 [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md)。

## License

[MIT](LICENSE)（Copyright (c) 2026 wuyd）：可自由商用、修改、分发，需保留版权声明。
