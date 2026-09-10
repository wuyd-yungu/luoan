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

## 新增一个协议

1. 在对应 `api/proto/{svc}/v1/{svc}.proto` 加枚举值 + Req/Resp message
2. `make proto` 重新生成 pb
3. 在 `internal/{svc}/{svc}.go` 写处理函数并 `Register(cmd, fn)` 一行
4. `make proto-doc` 刷新协议表文档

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

## 代码规范

- 遵循标准 Go 布局（api/cmd/internal/configs/data/docs）
- 接口层改动只改 `api/proto/` 源文件，生成物勿手改
- 服务实现遵循 `internal/backend` 的 Handler/ConfigAware/PushAware 契约
- 提交前 `make vet && make fmt && make build`
- 提交说明建议遵循 Conventional Commits（feat/fix/docs/refactor/test 前缀）
