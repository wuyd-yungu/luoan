# 架构设计

## 工程结构

```
luoan/
├── api/                    # 协议定义（接口层）
│   ├── proto/gate/v1/      # proto 源文件（唯一手写源）
│   │   ├── gate.proto      # 帧格式 + GateService 转发 + GatePushService 推送
│   │   ├── login/v1/       # 登录协议
│   │   ├── logic/v1/       # 游戏逻辑协议
│   │   ├── chat/v1/        # 聊天协议
│   │   └── battle/v1/      # 战斗协议
│   ├── gate/v1/ …          # 生成代码（protoc 输出，勿手改）
│   └── script/             # protoc.exe + build.bat（重新生成 pb）
├── cmd/                    # 各服务入口（薄入口，只做装配）
│   ├── gate/ login/ logic/ chat/ battle/ main.go
│   └── protodoc/           # 从 proto 生成协议表文档
├── internal/               # 内部实现包（不对外部模块开放）
│   ├── backend/            # 后端服务框架：Handler 接口 + Pusher 推送
│   ├── gate/               # 网关：会话、路由、转发、JWT 校验、Push 服务
│   ├── login/              # 登录服务（HTTP /login + gRPC 兼容 + 注册 etcd）
│   ├── config/             # 策划配置表全局管理器（luoan-config 库 + 热刷新）
│   ├── logic/              # 游戏逻辑（玩家模块化容器 + 登录流水线 + 协议注册表）
│   ├── chat/               # 聊天服务（房间 + 广播推送）
│   ├── battle/             # 战斗服务（战场 + 移动同步推送）
│   ├── token/              # JWT 签发/校验（HS256）
│   └── etcd/               # etcd 客户端 + 注册 + 发现
├── data/                   # 独立数据访问库（module luoan-data，可被其他项目复用）
│   ├── entity/             # 数据库实体：Account / Player
│   └── service/            # Mongo/Redis 封装 + AccountService/PlayerService
├── configs/                # 集中配置（gate/login/logic/chat/battle）
│   └── tables/             # 策划表 CSV（首次启动播种到 luoan-config 库）
├── docs/                   # 文档（协议表、架构、贡献指南）
├── test/                   # 独立测试目录（镜像 internal 结构，黑盒测试）
├── docker-compose.yml      # 本地依赖（etcd；Mongo/Redis 见 QUICKSTART）
├── Makefile                # build / run / proto / proto-doc / vet / fmt
└── bin/                    # 构建产物（git 忽略）
```

## 服务职责

| 服务 | 职责 | 是否承载业务 |
| --- | --- | --- |
| gate | WS 长连接、JWT 校验、粘性路由、消息转发、后端推送入口 | 否（纯网关） |
| login | HTTP 登录（账号校验 + 签发 JWT）、gRPC 注册 etcd 供查询 | 是 |
| logic | 玩家进入游戏加载数据到内存、游戏逻辑 | 是 |
| chat | 房间管理、聊天消息广播 | 是 |
| battle | 战场管理、移动/行动同步 | 是 |

## 消息链路

### 请求-响应（客户端 → 后端）

```
client ──WS 帧(GateClientMsg: target_server+cmd+token)──► gate
   gate 校验 JWT → 粘性路由选实例 → gRPC Forward(GateToBackend)
   ──► 后端按 cmd 注册表分发处理 ──► BackendToGate 回包
   gate 按 seq/player_id 推回客户端
```

### 主动推送（后端 → 客户端，聊天广播/战斗同步）

```
后端业务（chat/battle）
   └─ pusher.Push(playerID, cmd, body)   internal/backend/pusher.go
        └─ gRPC GatePushService.Push     gate 从 etcd 被发现的 push 地址
             └─ Server.SendToClient      internal/gate/push_server.go
                  └─ 目标玩家 WS 连接 WriteMsg 一个帧
```

## 关键设计

### 登录与认证

- 客户端先 `POST http://<login>:9104/login` 换 JWT（账号密码走 MongoDB bcrypt 校验）
- 再连 gate WS，**首帧帧头 token 携带**；gate 本地校验 JWT（HS256，`auth.secret` 与 login 一致），
  以 token 内 `player_id` 绑定会话，**不信任客户端传值**
- 无效 token / 未认证消息：返回错误码 2 并断联

### 粘性路由

- 玩家首次向某服务发消息时，gate 从 etcd 随机选一个实例并记录 `player → 实例` 绑定
- 后续固定命中同一实例（断线自动清理）；玩家首次随机分布天然均衡
- 有玩家内存态的服务（logic 的 PlayerSession）依赖此机制

### 玩家内存态（模块化容器）

- `CMD_ENTER_GAME`（cmd=4）时 logic 创建 `core.Player` 容器：按工厂列表实例化一组
  Service（PlayerService/BagService/TaskService），分阶段跑登录流水线
  （`OnInit` 初始化内存 → `OnLogin` 从 DB/配置表加载玩家数据），完成后进入 Ready 态
- 业务代码通过 `core.Get[*svc.BagService](p)` 泛型取模块，模块间可通过容器互相访问
  （如任务领奖调背包加道具）
- 未进入游戏的其他协议被拒绝（ErrorCode=102）；重复 EnterGame 幂等复用内存容器

### 并发模型：每玩家一条执行线程（actor）

- 每个玩家一条专属 goroutine + mailbox（`chan func()`，容量 256）：登录流水线、业务消息、
  下线清理全部经 `Player.Enqueue` 投递，按序串行执行（FIFO）
- 玩家状态与模块数据只在该线程上被访问，**业务代码无需加锁**；阻塞投递自带背压
  （玩家处理不过来时自然阻塞到 gate 转发，不丢消息）
- 单条任务 panic 被隔离（recover），不跨任务传播；玩家线程退出后 Enqueue 返回
  `ErrPlayerStopped` 快速失败

### 数据一致性：脏标记 + 统一落库

- 业务在玩家线程上修改数据后自动标脏（模块 `OnInit` 注入 owner，改数据操作内部
  `p.MarkDirty()`，如 `bag.Consume` / `task.AddProgress` / `attr.AddExp`）
- 玩家线程在**每条任务处理完**后检查脏标记，有则统一 `Save`（按注册顺序调各模块
  `OnSave` 落库并清脏）；只读任务零开销
- 下线时 `Logout` 再做最后一次兜底落库；保存失败由模块自行处理（可再次标脏重试）

### 断线回收（gate 通知后端）

- gate 检测到客户端断开：清理会话与粘性路由绑定后，逐个通知该玩家绑定过的后端实例
  （`GateService.KickPlayer` RPC）
- 后端框架提供可选接口 `backend.KickAware`：logic 实现后，Kick 投递下线任务到玩家线程
  （OnSave 兜底 → OnLogout 清理 → 线程退出），与业务串行、无并发竞争；未实现的服务自动忽略

### seq 全链路追踪（transId）

- 客户端每请求携带 `seq`（帧头字段，所有帧统一带）；gate 转发、后端入口将其注入 ctx
  （`backend.WithSeq/SeqFrom`），logic 内部日志（分发、登录、handler）统一打 `seq=%s`
- 响应推送（`GatePushReq.seq`）原样带回客户端帧，客户端按 transId 匹配请求-响应

### 策划配置表（全局共享 + 热刷新）

- 配置表是所有玩家共用的**静态数据**，与玩家动态数据完全分离
- 启动时 logic 从 MongoDB 的 **`luoan-config` 库**加载全部表进内存（集合名 = 表名，
  每行一个文档）；首次启动集合为空时自动从 `configs/tables/*.csv` 播种
- 任何代码通过全局单例类型化读取：`tab, ok := config.Of[config.CfgTask]()`
- **GM 热刷新**：发 `CMD_RELOAD_CONFIG`（cmd=6，tables 为空则全量），logic 从库重载
  对应表并原子替换内存（读锁保护，旧引用安全），`config.Configs.Version(name)` 可查刷新次数

### 协议分发

- 帧头 `cmd` 即协议号；logic/chat/battle 用注册表分发
- 新增协议 = 写一个处理函数 + `Register(cmd, fn)` 一行

### 错误码

| 码 | 含义 |
| --- | --- |
| 0 | 成功 |
| 1 | gate 转发失败（后端无实例/连接失败/超时） |
| 2 | 认证失败（无效 token / 未认证） |
| 100 | 后端内部错误（未注册协议号等） |
| 101 | logic 登录失败（登录流水线未通过） |
| 102 | logic 未就绪（玩家未进入游戏 / 不在线） |

## 数据层（独立库 luoan-data）

账号与玩家数据统一走独立数据访问库 `data/`（module `luoan-data`，主模块 `replace` 引用），
其他项目 import `luoan-data/entity`、`luoan-data/service` 即可复用。

| 存储 | 用途 | 说明 |
| --- | --- | --- |
| MongoDB（库 `luoan`） | 玩家数据持久化 | `accounts`（bcrypt 哈希）、`players`（玩家档案） |
| MongoDB（库 `luoan-config`） | 策划配置表 | 集合 = 表名，每行一个文档；GM 刷新从此库重载 |
| Redis | 热数据缓存 | `luoan:player:{id}`（24h TTL），miss 回源 Mongo 并回填 |

- login 启动时灌入种子账号（`test/123456`→1001、`alice/pass`→1002，不存在才插入）
- logic `GetOrCreate` 自动为新玩家建档；chat 查玩家名走同一库（Redis 优先）
