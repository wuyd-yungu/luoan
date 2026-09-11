# luoan · 珞安

**为回合制、卡牌、休闲游戏而生的 Go 游戏服务器框架 —— 开箱即用，模块即插即用**

![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-blue)
![Status](https://img.shields.io/badge/status-alpha-orange)
![Arch](https://img.shields.io/badge/Arch-Actor%20per%20Player-6f42c1)
![Protocol](https://img.shields.io/badge/Protocol-Protobuf%20%2B%20WebSocket-6f42c1)
![Services](https://img.shields.io/badge/Services-5%20microservices-2ea44f)

一个完整可跑的 Go 游戏后端参考实现：**HTTP 登录换 JWT → WebSocket 长连接 → 业务服务即插即用**。
网关零业务（只做连接与转发），登录 / 逻辑 / 聊天 / 战斗独立微服务，etcd 服务发现，
MongoDB + Redis 数据层独立成库。新增一个后端服务只需 3 步，新增一个业务模块只需建目录 + 自注册。

> 正在做回合制 / 卡牌 / 休闲游戏的客户端，却不想从零搭服务器？这个项目就是你的一半工作量。

---

## 特性

- **完整可跑的链路**：登录认证 → JWT 长连接 → 粘性路由 → 业务处理 → 主动推送，开箱即用
- **网关零业务**：gate 只做 WS 长连接、JWT 校验、粘性路由、消息转发，业务全在后端服务，可整体替换
- **微服务架构**：gate / login / logic / chat / battle 独立进程，etcd 注册发现，水平扩容，互不阻塞
- **每玩家一条执行线程（actor 模型）**：从登录、业务到下线全在某玩家的专属 goroutine 上串行执行，
  模块数据零锁编写，天然无数据竞争
- **脏标记 + 统一落库**：业务改数据自动标脏，玩家线程任务结束统一 Save，下线兜底再落一次
- **seq 全链路追踪**：客户端 transId 从请求到响应贯穿每一跳日志（gate 转发 → logic 处理 → 推送回包），
  线上排查按一个 ID 串起整条链路
- **断线即回收**：gate 断连通知后端（KickPlayer），logic 在玩家线程上跑完下线流水线，无内存泄漏
- **后端主动推送**：聊天广播、战斗状态同步一行调用（`pusher.Push`），gate 自动路由到目标玩家长连接
- **协议驱动**：proto 即协议表（协议号 + 结构体），`msg_type` 区分方向（REQ/RESP/NOTIFY），
  请求与响应对同一业务共用协议号，新增协议 = 新建文件 + 一行自注册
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
    G -.->|断连 KickPlayer| LG
    CH -.->|pusher.Push 广播| G
    BT -.->|pusher.Push 同步| G
    LG -->|玩家档案| D[(MongoDB + Redis<br>luoan-data 独立库)]
    CH -->|玩家名| D
    L -->|账号校验| D
    E -.->|服务发现| G
```

1. 客户端 HTTP 登录换 JWT，再连 gate WS 首帧带 token；gate 校验通过即绑定玩家会话
2. 粘性路由：玩家首次发消息固定绑定某后端实例，玩家内存态天然落在同一实例
3. 后端主动推送：chat/battle 通过 `GatePushService` 把消息推到指定玩家的长连接

## 核心设计

### 1. 消息链路：一个 transId 贯穿全程

```
client --REQ(seq=t1)--> gate --Forward--> logic --Handle--> handler --p.Respond--> gate --> client RESP(seq=t1)
                      [seq 注入 ctx]      [日志 seq=t1]      [日志 seq=t1]   [gate-push seq=t1]
```

每个客户端请求携带 `seq`（transId），从 gate 收包、后端入口、协议分发、业务处理到推送回包，
每一跳日志都带 `seq=%s`。线上按一个 ID 即可串起一次请求的完整链路。

### 2. 并发模型：每玩家一条执行线程（actor）

```mermaid
flowchart TB
    subgraph player_goroutine[玩家专属 goroutine]
        T1[登录流水线] --> T2[业务消息 A] --> T3[业务消息 B] --> T4[下线清理]
    end
    G[gate 转发] -->|Enqueue 投递| player_goroutine
    K[断线通知 KickPlayer] -->|Enqueue 投递| player_goroutine
```

logic 内每个玩家一条专属 goroutine + mailbox（`chan func()`），该玩家的所有任务按序投递、
串行执行。玩家状态与模块数据只在这条线程上被访问，**业务代码不需要任何锁**；
处理不过来时阻塞投递自然背压到 gate，不丢消息。

### 3. 数据一致性：脏标记 + 统一落库

业务在玩家线程上修改数据后自动标脏（`MarkDirty`），玩家线程在**每条任务处理完**后统一
`Save`（按注册顺序调各模块 `OnSave` 落库并清脏）；下线时再做最后一次兜底落库。
只读任务零开销；保存失败可再次标脏等待下次重试。

### 4. 协议表：proto 即协议，方向在帧头

- `msg_type` 区分方向：REQ（客户端 → 服务端）/ RESP（服务端响应）/ NOTIFY（服务端主动通知）；
  请求与响应对同一业务**共用同一协议号**，NOTIFY 为独立协议号
- 所有响应消息用内部枚举 `Code`（`SUCCESS = 0` + 业务语义码），禁止魔法数字
- 协议表（协议号 + 结构体）由 `go run ./cmd/protodoc` 自动生成 `docs/PROTOCOL.md` + `protocol.csv`，
  客户端按同版本 proto 生成代码即可联调

## 快速开始

```bash
# 依赖：Go 1.24+、Docker（etcd）、MongoDB/Redis（本机或 docker compose）

docker compose up -d etcd          # 启动 etcd

make login & make logic & make chat & make battle & make gate    # 依次启动 5 个服务
```

```text
登录验证（HTTP）：
  POST http://localhost:9104/login  {"account":"test","pwd":"123456"}
  → {"code":0,"msg":"login ok","player_id":1001,"token":"<jwt>"}

连 gate（ws://localhost:8080/ws）首帧带 token 发 CMD_ENTER_GAME=4 进入游戏，
同房间聊天、同战场移动均有推送演示。端到端冒烟：go run ./cmd/smoke
```

完整步骤、端口表、客户端联调见 [docs/QUICKSTART.md](docs/QUICKSTART.md)。

## 服务一览

| 服务 | 端口 | 职责 |
| --- | --- | --- |
| gate | WS 8080 / Push 8081 | 长连接、JWT 校验、粘性路由、转发、推送入口、断连通知 |
| login | HTTP 9104 / gRPC 9102 | 登录认证（bcrypt + JWT）、注册、签发 token |
| logic | 9103 | 玩家内存态、游戏逻辑（actor 模型 + 模块化业务） |
| chat | 9105 | 房间聊天、广播推送 |
| battle | 9106 | 战场管理、移动/行动同步 |

## 目录结构

```text
luoan/
├── api/                # proto 定义（gate/logic/chat/battle） + 生成的 pb 代码
├── cmd/                # 服务入口：gate / login / logic / chat / battle / smoke / protodoc
├── internal/
│   ├── gate/           # 网关：WS 长连接、JWT 校验、粘性路由、gRPC 转发、推送服务
│   ├── backend/        # 后端服务框架：接入 gate 转发、推送器、断连通知（KickAware）
│   ├── logic/          # 逻辑服务
│   │   ├── core/       #   框架核心：玩家容器 + actor 线程 + 生命周期 + 协议注册表 + 登录编排
│   │   ├── handler/    #   框架协议（每协议一个文件，init 自注册）
│   │   └── module/     #   业务模块：bag（背包）/ task（任务）/ attr（属性）/ appearance（外观：头像/头像框/形象）
│   ├── config/         # 策划配置表：启动加载到内存，支持热刷新
│   ├── token/          # JWT 签发与校验
│   └── etcd/           # 服务注册 / 发现
├── data/               # luoan-data 独立数据层模块（MongoDB + Redis）
├── docs/               # 文档（架构 / 快速开始 / 协议表 / 贡献指南）
└── test/               # 独立测试目录，镜像 internal 结构，黑盒测试
```

## 为什么适合回合制 / 卡牌

- **回合制 / 卡牌节奏**：请求-响应为主，天然契合 `cmd` 协议 + seq 关联回包的模式
- **低频推送**：出牌、行动、结算等事件通过后端主动推送即可，无需帧同步
- **玩家状态内存化**：进游戏加载档案到内存，回合内高频读写零 DB 压力
- **房间 / 战场模型**：chat 房间、battle 战场已演示"按 ID 分组 + 广播"模式，
  可直接扩展为对战房间、匹配逻辑
- **客户端友好**：proto 定义协议表，Unity / TypeScript 等按表生成代码即可接入

## 路线图

- [x] 玩家下线会话回收（gate 通知 logic，玩家线程串行清理）
- [x] 玩家数据脏标记 + 任务结束统一落库
- [ ] 对战房间与匹配（创建房间、邀请、匹配池）
- [ ] 回合状态机与行动结算框架
- [ ] 卡牌 / 背包 / 商店数据模块
- [ ] 排行榜与赛季系统
- [ ] 定时批量落库（周期合并 Save，进一步降低 DB 压力）
- [ ] 示例 Unity / TypeScript 客户端
- [ ] CI（build + vet + test）

## 文档

| 文档 | 说明 |
| --- | --- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 架构设计：消息链路、粘性路由、推送通道、数据层 |
| [docs/QUICKSTART.md](docs/QUICKSTART.md) | 快速开始：依赖、启动、端口表、联调流程 |
| [docs/PROTOCOL.md](docs/PROTOCOL.md) | 业务协议表（proto 自动生成） |
| [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) | 参与贡献：新增服务 3 步、新增模块、并发模型、代码规范 |

## 参与贡献

欢迎一切形式的贡献：提 issue、修 bug、加模块、写文档、做示例客户端。
新增服务只需 3 步（写 Handler → 建入口 → gate 加 watch），新增业务模块只需建目录 + 自注册，
详见 [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md)。

## License

[MIT](LICENSE)（Copyright (c) 2026 wuyd）：可自由商用、修改、分发，需保留版权声明。
