package handler

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// echo.go 框架协议 cmd=2 通用回显（每协议一个文件）。

// CmdEcho 协议号：cmd=2 通用回显，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdEcho = uint32(logicv1.Cmd_CMD_ECHO)

// init 自注册框架协议（database/sql 风格）：logic.New 从 core.Frameworks() 收集，无需手动登记
func init() {
	core.RegisterFramework(core.NewProtocol(Echo{}))
}

// Echo cmd=2 通用回显
type Echo struct{}

func (Echo) Cmd() uint32 { return CmdEcho }
func (Echo) NewReq() *logicv1.EchoReq {
	return &logicv1.EchoReq{}
}
func (Echo) Handle(ctx context.Context, p *core.Player, req *logicv1.EchoReq) error {
	return p.Respond(ctx, CmdEcho, &logicv1.EchoResp{Code: logicv1.EchoResp_SUCCESS, Echo: req.Text})
}
