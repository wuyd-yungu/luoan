package handler

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/logic/core"
)

// probe.go 框架协议 cmd=3 链路探测（每协议一个文件）。

// CmdProbe 协议号：cmd=3 链路探测，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdProbe = uint32(logicv1.Cmd_CMD_PROBE)

// init 自注册框架协议（database/sql 风格）：logic.New 从 core.Frameworks() 收集，无需手动登记
func init() {
	core.RegisterFramework(core.NewProtocol(Probe{}))
}

// Probe cmd=3 链路探测：打印日志后原样回推（验证 gate->logic 全链路）
type Probe struct{}

func (Probe) Cmd() uint32 { return CmdProbe }
func (Probe) NewReq() *logicv1.ProbeReq {
	return &logicv1.ProbeReq{}
}
func (Probe) Handle(ctx context.Context, p *core.Player, req *logicv1.ProbeReq) error {
	log.Printf("[logic] probe from player=%d seq=%s name=%s body=%q", p.ID(), backend.SeqFrom(ctx), p.Name(), req.Body)
	return p.Respond(ctx, CmdProbe, &logicv1.ProbeResp{Code: logicv1.ProbeResp_SUCCESS, Msg: "probe ok", Body: req.Body})
}
