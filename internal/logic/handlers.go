package logic

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/config"
	"luoan/internal/logic/player"
)

// ============ 框架协议处理（每个协议一个处理器，实现 player.Handler[T]） ============

// enterGameHandler cmd=4 进入游戏：登录统一返回。
// 容器已由 Handle 经 LoginOrchestrator 就绪，这里收集各模块登录数据
// （LoginDataProvider）按模块名组装进 EnterGameResp.modules 并推送；新模块无需改本处理器。
type enterGameHandler struct{}

func (enterGameHandler) Cmd() uint32 { return CmdEnterGame }
func (enterGameHandler) NewReq() *logicv1.EnterGameReq {
	return &logicv1.EnterGameReq{}
}
func (enterGameHandler) Handle(ctx context.Context, p *player.Player, _ *logicv1.EnterGameReq) error {
	code := logicv1.EnterGameResp_SUCCESS
	msg := "login ok"
	if !p.Ready() {
		code = logicv1.EnterGameResp_LOGIN_FAILED
		msg = "login pipeline failed"
	}

	resp := &logicv1.EnterGameResp{
		Code:     code,
		Msg:      msg,
		PlayerId: p.ID(),
		Name:     p.Name(),
		Level:    p.Level(),
		Modules:  make(map[string][]byte),
	}
	for _, s := range p.Services() {
		if lp, ok := s.(player.LoginDataProvider); ok {
			data, err := lp.LoginData(p)
			if err != nil {
				log.Printf("[logic] player %d login data %s failed: %v", p.ID(), s.Type(), err)
				continue
			}
			resp.Modules[string(s.Type())] = data
		}
	}
	return p.Respond(CmdEnterGame, resp)
}

// echoHandler cmd=2 通用回显
type echoHandler struct{}

func (echoHandler) Cmd() uint32 { return CmdEcho }
func (echoHandler) NewReq() *logicv1.EchoReq {
	return &logicv1.EchoReq{}
}
func (echoHandler) Handle(_ context.Context, p *player.Player, req *logicv1.EchoReq) error {
	return p.Respond(CmdEcho, &logicv1.EchoResp{Code: logicv1.EchoResp_SUCCESS, Echo: req.Text})
}

// probeHandler cmd=3 链路探测：打印日志后原样回推（验证 gate->logic 全链路）
type probeHandler struct{}

func (probeHandler) Cmd() uint32 { return CmdProbe }
func (probeHandler) NewReq() *logicv1.ProbeReq {
	return &logicv1.ProbeReq{}
}
func (probeHandler) Handle(_ context.Context, p *player.Player, req *logicv1.ProbeReq) error {
	log.Printf("[logic] probe from player=%d name=%s body=%q", p.ID(), p.Name(), req.Body)
	return p.Respond(CmdProbe, &logicv1.ProbeResp{Code: logicv1.ProbeResp_SUCCESS, Msg: "probe ok", Body: req.Body})
}

// reloadConfigHandler cmd=6 配置热刷新（GM 入口）。
// 从 luoan-config 库重新加载指定表并原子替换内存；tables 为空则全量刷新。
type reloadConfigHandler struct{}

func (reloadConfigHandler) Cmd() uint32 { return CmdReloadConfig }
func (reloadConfigHandler) NewReq() *logicv1.ReloadConfigReq {
	return &logicv1.ReloadConfigReq{}
}
func (reloadConfigHandler) Handle(ctx context.Context, p *player.Player, req *logicv1.ReloadConfigReq) error {
	if err := config.Configs.Reload(ctx, req.Tables...); err != nil {
		log.Printf("[logic] reload config failed: %v", err)
		return p.Respond(CmdReloadConfig, &logicv1.ReloadConfigResp{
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
	log.Printf("[logic] config reloaded by player=%d tables=%v versions=%v", p.ID(), names, versions)
	return p.Respond(CmdReloadConfig, &logicv1.ReloadConfigResp{
		Code: logicv1.ReloadConfigResp_SUCCESS, Msg: "config reloaded",
	})
}

// 编译期断言：处理器实现 player.Handler[T]（T 为该协议的请求类型）
var (
	_ player.Handler[*logicv1.EnterGameReq]    = enterGameHandler{}
	_ player.Handler[*logicv1.EchoReq]         = echoHandler{}
	_ player.Handler[*logicv1.ProbeReq]        = probeHandler{}
	_ player.Handler[*logicv1.ReloadConfigReq] = reloadConfigHandler{}
)
