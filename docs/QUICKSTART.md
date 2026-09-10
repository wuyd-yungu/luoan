# 快速开始

## 环境依赖

| 依赖 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.24+ | 编译运行（本项目 go.mod 锁定 `go 1.24`） |
| Docker | 任意 | 本地 etcd（可选，Mongo/Redis 见下） |
| MongoDB | 7.x | 账号/玩家持久化（`localhost:27017`） |
| Redis | 7.x | 玩家热数据缓存（`localhost:6379`） |

> Windows 开发机上若 WSL 内已运行 MongoDB/Redis（经 wslrelay 转发到 localhost），
> 可直接使用，无需额外安装；否则在 `docker-compose.yml` 取消 mongo/redis 注释后
> `docker compose up -d mongo redis`。

## 启动

```bash
# 1. 启动 etcd
docker compose up -d etcd

# 2. 分别启动服务（另开终端，顺序无强依赖）
make login
make logic
make chat
make battle
make gate
```

Windows PowerShell 注意：给原生程序传 `-config=路径\xxx.yaml` 时请加引号
（`go run ./cmd/gate "-config=configs\gate\gate.yaml"`），否则 `.yaml` 会被拆成独立参数。

## 端口表

| 端口 | 服务 | 协议 | 说明 |
| --- | --- | --- | --- |
| 8080 | gate | WS | 客户端长连接 `/ws` |
| 8081 | gate | gRPC | 后端主动推送入口（GatePushService） |
| 9102 | login | gRPC | 注册 etcd（兼容转发） |
| 9104 | login | HTTP | 登录接口 `POST /login` |
| 9103 | logic | gRPC | 游戏逻辑 |
| 9105 | chat | gRPC | 聊天 |
| 9106 | battle | gRPC | 战斗 |
| 2379 | etcd | - | 服务注册发现 |

## 验证流程（客户端联调）

```text
1. HTTP 登录拿 token
   POST http://localhost:9104/login  {"account":"test","pwd":"123456"}
   → {"code":0,"msg":"login ok","player_id":1001,"token":"<jwt>"}

2. WS 连接 gate（ws://localhost:8080/ws），首帧帧头带 token
   发 CMD_ENTER_GAME=4（target=LOGIC）→ 进入游戏

3. 聊天：CMD_CHAT_JOIN=2 / CMD_CHAT_SEND=1（target=CHAT）
   同房间玩家会收到 ChatPushMsg 推送

4. 战斗：CMD_BATTLE_ENTER=1 / CMD_BATTLE_MOVE=2（target=BATTLE）
   同场玩家会收到 BattlePushMove 推送
```

协议号与消息结构见 [PROTOCOL.md](PROTOCOL.md)（proto 定义见 `api/proto/`）。

## 常用命令

```bash
make build      # 全量编译
make proto      # 重新生成 pb（或双击 api/script/build.bat）
make proto-doc  # 刷新 docs/PROTOCOL.md + docs/protocol.csv
make vet        # 静态检查
make fmt        # gofmt 格式化
```
