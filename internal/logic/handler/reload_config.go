package handler

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/config"
	"luoan/internal/logic/core"
)

// reload_config.go 框架协议 cmd=6 配置热刷新（每协议一个文件）。

// CmdReloadConfig 协议号：cmd=6 配置热刷新，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdReloadConfig = uint32(logicv1.Cmd_CMD_RELOAD_CONFIG)

// init 自注册框架协议（database/sql 风格）：logic.New 从 core.Frameworks() 收集，无需手动登记
func init() {
	core.RegisterFramework(core.NewProtocol(ReloadConfig{}))
}

// ReloadConfig cmd=6 配置热刷新（GM 入口）。
// 从 luoan-config 库重新加载指定表并原子替换内存；tables 为空则全量刷新。
type ReloadConfig struct{}

func (ReloadConfig) Cmd() uint32 { return CmdReloadConfig }
func (ReloadConfig) NewReq() *logicv1.ReloadConfigReq {
	return &logicv1.ReloadConfigReq{}
}
func (ReloadConfig) Handle(ctx context.Context, p *core.Player, req *logicv1.ReloadConfigReq) error {
	if err := config.Configs.Reload(ctx, req.Tables...); err != nil {
		log.Printf("[logic] reload config failed seq=%s: %v", backend.SeqFrom(ctx), err)
		return p.Respond(ctx, CmdReloadConfig, &logicv1.ReloadConfigResp{
			Code: logicv1.ReloadConfigResp_RELOAD_FAILED, Msg: err.Error(),
		})
	}
	names := req.Tables
	if len(names) == 0 {
		names = config.Configs.Names()
	}
	versions := make(map[string]int64, len(names))
	for _, n := range names {
		versions[n] = config.Configs.Version(n)
	}
	log.Printf("[logic] config reloaded by player=%d seq=%s tables=%v versions=%v", p.ID(), backend.SeqFrom(ctx), names, versions)
	return p.Respond(ctx, CmdReloadConfig, &logicv1.ReloadConfigResp{
		Code: logicv1.ReloadConfigResp_SUCCESS, Msg: "config reloaded",
	})
}
