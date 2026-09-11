# 参与贡献

感谢关注！本项目欢迎一切形式的贡献：bug 报告、功能建议、代码、文档、示例客户端。

## 新增一个后端服务（3 步）

1. 建 `internal/{name}/{name}.go`，实现 `backend.Handler` 接口：

```go
type MyHandler struct{}

func (h *MyHandler) ServiceName() string { return "my" }

func (h *MyHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
    return body, nil // 业务逻辑
}
```

需要读取 yaml 配置时实现可选接口 `ConfigAware`；需要主动推送玩家时实现 `PushAware`：

```go
// ConfigAware（可选）
func (h *MyHandler) Configure(v *viper.Viper) { /* 读配置 */ }

// PushAware（可选，聊天/战斗等需要广播的服务）
func (h *MyHandler) SetupPusher(p *backend.Pusher) { h.pusher = p }
```

2. 建 `cmd/{name}/main.go` 薄入口 + `configs/{name}/{name}.yaml`：

```go
package main

import (
    "flag"
    "log"

    "luoan/internal/backend"
    "luoan/internal/my"
)

var configPath = flag.String("config", "configs/my/my.yaml", "config file path")

func main() {
    flag.Parse()
    if err := backend.New(&my.MyHandler{}).Run(*configPath); err != nil {
        log.Fatalf("%s server exit: %v", "my", err)
    }
}
```

3. gate 侧：`cmd/gate/main.go` 的 watch 列表加服务名、`configs/gate/gate.yaml`
   的 `forward.timeouts` 加该服务的转发超时（可选）。etcd 注册、gRPC 服务、优雅退出
   全部由框架完成。

## 新增一个逻辑模块（logic 内，如背包/任务/属性）

每个业务模块一个目录、一个包（`internal/logic/module/{name}/`），包内按职责拆文件；
**每个协议一个文件**（文件名 = 协议名，内容自包含：协议号常量 + 处理函数）：

```
internal/logic/module/bag/
├── register.go      # 模块注册：Type 常量 + init 里 core.RegisterModule（类型/工厂/协议列表）
├── manager.go       # Manager 玩家数据与业务操作（每玩家一份实例）+ 生命周期
├── bag_list.go      # cmd=11 背包列表：CmdBagList 常量 + handleBagList
├── item_use.go      # cmd=12 道具使用：CmdItemUse 常量 + handleItemUse
├── item_discard.go  # cmd=13 道具销毁：CmdItemDiscard 常量 + handleItemDiscard
└── manager_test.go  # 业务单测（可选）
```

步骤：

1. 在 `api/proto/logic/v1/logic.proto` 加协议号（本模块协议段）+ Req/Resp 结构体
2. `make proto` 重新生成 pb
3. 建 `internal/logic/module/{name}/`：
   - `register.go`：`const Type core.ServiceType = "{name}"` +
     `init()` 里 `core.RegisterModule(core.Module{Type, New: NewManager, Protocols: ...})`
   - `manager.go`：`Manager` 类型，实现生命周期 `Type()/OnInit/OnLogin/OnSave/OnLogout`，
     业务操作（Add/List/Claim...）挂 Manager；登录数据实现 `LoginData(ctx)`（可选）
   - 每个协议一个文件：`{协议名}.go`，文件内定义该协议的 Cmd 常量 + 处理器结构体
     （实现 `core.Handler[T]` 接口）
4. 不用改框架代码——模块 init 自注册，`logic.New()` 自动收集工厂与协议
5. `make proto-doc` 刷新协议表

给已有模块新增协议：新协议一个文件（Cmd 常量 + 处理器），再往 `register.go` 的
`Protocols` 列表加一行 `core.NewProtocol(xxxHandler{})`，框架零改动。

## 新增一个框架协议（logic 内，如进入游戏/回显/探测/配置刷新）

框架协议处理器统一放 `internal/logic/handler/`（**每个协议一个文件**），
与模块协议同构（实现 `core.Handler[T]`），通过 `init()` 自注册：

```go
// internal/logic/handler/my_proto.go
package handler

// CmdMyProto 协议号：与 api/proto/logic/v1/logic.proto 枚举一致
const CmdMyProto = uint32(logicv1.Cmd_CMD_MY_PROTO)

// init 自注册框架协议（database/sql 风格）：logic.New 从 core.Frameworks() 收集，装配零改动
func init() {
	core.RegisterFramework(core.NewProtocol(MyProto{}))
}

type MyProto struct{}

func (MyProto) Cmd() uint32     { return CmdMyProto }
func (MyProto) NewReq() *logicv1.MyProtoReq { return &logicv1.MyProtoReq{} }
func (MyProto) Handle(ctx context.Context, p *core.Player, req *logicv1.MyProtoReq) error {
	return p.Respond(ctx, CmdMyProto, &logicv1.MyProtoResp{Code: logicv1.MyProtoResp_SUCCESS})
}
```

不用改 `logic.New()`——框架协议与模块协议一样，init 自注册后由装配层统一收集。

模块协议处理器约定（实现 `core.Handler[T]` 接口，业务状态在 Manager 实例上，
处理器经容器取模块执行，不持有实例状态；响应用 `p.Respond` 推送，不返回回包体）：

```go
// 处理器必须实现三个方法：Cmd（协议号）、NewReq（请求类型）、Handle（强类型请求处理）
type bagListHandler struct{}

func (bagListHandler) Cmd() uint32 { return CmdBagList }
func (bagListHandler) NewReq() *logicv1.BagListReq { return &logicv1.BagListReq{} }
func (bagListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.BagListReq) error {
    resp := &logicv1.BagListResp{}
    m, ok := core.Get[*bag.Manager](p)
    if !ok {
        return p.Respond(ctx, CmdBagList, resp)
    }
    // m.Add(...) / m.Items() ...
    return p.Respond(ctx, CmdBagList, resp) // 推送即回参；nil 表示已推送，框架不再回包
}
```

请求已由框架按协议号反序列化成强类型 `*Req` 传入；**响应不回传**——处理器内
`p.Respond(ctx, cmd, resp)` 主动推送（ctx 携带请求 seq/transId，透传到客户端帧便于请求-响应匹配；logic -> gate -> 客户端），返回 nil 表示已推送
（框架回空包，gate 不下发）；返回 error 表示失败（框架回错误码）。
注册用 `core.NewProtocol(bagListHandler{})` 适配（请求类型由 `NewReq` 返回类型推断）。

### 协议号与消息类型（帧头 cmd + msg_type，与 gate.proto 的 MsgType 一致）

| msg_type | 方向 | 语义 |
|---|---|---|
| `MSG_TYPE_REQ` | 客户端 -> 服务端 | 请求：携带 cmd + 请求体 |
| `MSG_TYPE_RESP` | 服务端 -> 客户端 | 请求的响应：**cmd 与请求一致**（同一业务来回配对） |
| `MSG_TYPE_NOTIFY` | 服务端 -> 客户端 | 主动通知：无对应请求，cmd 由服务自定独立号 |

请求/响应对同一业务**共用协议号**，靠 msg_type 区分方向；NOTIFY 是独立的
消息类型（聊天广播、战斗同步等），协议号不与请求对应。

- 请求响应：处理器内 `p.Respond(ctx, cmd, resp)`（msg_type=RESP，seq 从 ctx 透传带回）
- 主动通知：`p.Notify(cmd, msg)`（msg_type=NOTIFY）
- 新协议两步：① proto 里定义一个 Cmd 枚举值 + Req/Resp 消息；
  ② 协议文件定义 `CmdXxx` 常量，`Handle` 内 `p.Respond(ctx, CmdXxx, resp)`；
  ③ `go run ./cmd/protodoc` 刷新 docs/PROTOCOL.md 与 docs/protocol.csv。

### 响应消息的错误码：内部枚举 Code

所有响应消息（`XxxResp`）的 `code` 字段必须是**消息内部定义的枚举**（不是 int32）：

```proto
message ItemUseResp {
  Code code = 1;        // 业务码：0 成功；非 0 失败
  string msg = 2;       // 提示信息
  int64 item_id = 3;    // 道具 ID
  int32 remain = 4;     // 剩余数量

  enum Code {           // 该业务专属错误码，随消息走，客户端按消息类型取值
    SUCCESS = 0;
    ITEM_NOT_FOUND = 1;
    NOT_ENOUGH = 2;
    MODULE_NOT_READY = 3;
  }
}
```

- 成功码统一 `SUCCESS = 0`；失败码按业务语义在该消息枚举内扩展（错误名即语义，客户端无需查表）
- Go 侧引用生成的常量：`logicv1.ItemUseResp_SUCCESS` / `logicv1.ItemUseResp_NOT_ENOUGH`（消息名 + 枚举值名）
- handler 里禁止写魔法数字，失败分支必须赋语义化的枚举值

## 客户端生成代码

客户端拿到 `api/proto/` 下的 `.proto` 文件，用 protoc 生成任意语言：

```bash
# C#（Unity 常用）
protoc -I. --csharp_out=./client_cs api/proto/gate/v1/gate.proto api/proto/login/v1/login.proto api/proto/logic/v1/logic.proto api/proto/chat/v1/chat.proto api/proto/battle/v1/battle.proto

# TypeScript
protoc -I. --ts_out=./client_ts api/proto/gate/v1/gate.proto api/proto/login/v1/login.proto api/proto/logic/v1/logic.proto api/proto/chat/v1/chat.proto api/proto/battle/v1/battle.proto
```

发消息：帧用 `GateClientMsg`（Marshal 成二进制），`body` 填对应 Req 的 Marshal 结果，
`cmd` 填协议号，`target_server` 填目标服务。详见 [PROTOCOL.md](PROTOCOL.md)。


## 并发模型（actor：每玩家一条执行线程）

logic 内**每个玩家一条专属 goroutine**（player goroutine）：从登录流水线、业务消息处理到下线清理，全部经 `Player.Enqueue` 投递到该玩家的 mailbox（`chan func()`）由其串行执行。

- 玩家状态与模块数据只在该线程上被访问，**业务代码无需加锁**；并发访问统一变成"投递任务"（Go 惯例：不要通过共享内存通信，而是通过通信共享内存）。
- `Handle`（gate 转发入口）只做"查协议 + 投递"，立即返回；业务在玩家线程上异步执行并经 `p.Respond` 推送响应。
- `core.Login.Enter` 等待登录流水线在玩家线程上的执行结果（失败回错误码 101，成功后才放行业务消息）；已在线幂等复用容器。
- 下线：gate 断线调用 `KickPlayer` RPC → `Login.Kick` 投递下线任务（OnSave -> OnLogout -> 线程退出），与业务串行。
- 新模块/新 handler 无需关心线程模型：`Handle(ctx, p, req)` 里的 ctx 即当前请求上下文（携带 seq/transId）。

## 脏标记与统一落库（dirty + Save）

业务在玩家线程上修改玩家数据后调用 `p.MarkDirty()`；玩家线程在**每条任务处理完后**统一 `p.Save()`（按注册顺序调各模块 `OnSave` 落库并清脏）。

- 模块持有数据所有者的引用（`OnInit` 时注入 `m.owner = p`），改数据的操作内部自动标脏（如 `bag.Consume` / `task.AddProgress` / `attr.AddExp`），业务 handler 无需关心保存时机。
- 只读任务不标脏，不触发保存；登录流水线（OnLogin 加载数据）不算变更。
- 下线时 `Logout` 仍做最后一次兜底落库（OnSave 全部模块），随后清脏。
- 真实项目在模块 `OnSave` 内写 DB（luoan-data）；保存失败需模块自行处理（可再次 MarkDirty 等待下次重试）。
## 代码规范

- 遵循标准 Go 布局（api/cmd/internal/configs/data/docs/test）
- 测试放独立总目录 `test/`（镜像 internal 结构，如 `test/logic/core/`、`test/gate/`），
  与被测代码物理隔离；测试包用外部包名（`xxx_test`），只通过导出 API 驱动
- 接口层改动只改 `api/proto/` 源文件，生成物勿手改
- 服务实现遵循 `internal/backend` 的 Handler/ConfigAware/PushAware 契约
- 提交前 `make vet && make fmt && make build && make test`
- 提交说明建议遵循 Conventional Commits（feat/fix/docs/refactor/test 前缀）
