# 文档索引

| 文档 | 说明 |
| --- | --- |
| [ARCHITECTURE.md](ARCHITECTURE.md) | 架构设计：服务职责、消息链路、粘性路由、推送通道、数据层 |
| [QUICKSTART.md](QUICKSTART.md) | 快速开始：依赖、启动、端口表、验证流程 |
| [PROTOCOL.md](PROTOCOL.md) | 业务协议表（`make proto-doc` 自动生成，与 proto 一致） |
| [protocol.csv](protocol.csv) | 协议表 CSV（Excel 导入，自动生成） |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 参与贡献：新增服务、新增协议、代码规范 |

> 协议表由 `cmd/protodoc` 从 `api/proto/` 自动生成，修改 proto 后执行 `make proto-doc` 刷新，勿手改。
