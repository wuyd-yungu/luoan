// Package handler logic 框架协议处理器（单一职责）：每个协议一个文件。
// 与业务模块（module/*）里的协议处理器同构，只是属于框架自身协议
// （进入游戏/回显/探测/配置刷新）。协议号常量随文件走，logic 门面引用本包注册。
package handler

import (
	"context"
	"log"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/logic/core"
)

// enter_game.go 框架协议 cmd=4 进入游戏（每协议一个文件）。

// CmdEnterGame 协议号：cmd=4 进入游戏，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdEnterGame = uint32(logicv1.Cmd_CMD_ENTER_GAME)

// init 自注册框架协议（database/sql 风格）：logic.New 从 core.Frameworks() 收集，无需手动登记
func init() {
	core.RegisterFramework(core.NewProtocol(EnterGame{}))
}

// EnterGame cmd=4 进入游戏：登录统一返回。
// 容器已由 Handle 经 core.Login 编排就绪，这里收集各模块登录数据
// （LoginDataProvider）按模块名组装进 EnterGameResp.modules 并推送；新模块无需改本处理器。
type EnterGame struct{}

func (EnterGame) Cmd() uint32 { return CmdEnterGame }
func (EnterGame) NewReq() *logicv1.EnterGameReq {
	return &logicv1.EnterGameReq{}
}
func (EnterGame) Handle(ctx context.Context, p *core.Player, _ *logicv1.EnterGameReq) error {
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
		if lp, ok := s.(core.LoginDataProvider); ok {
			data, err := lp.LoginData(p)
			if err != nil {
				log.Printf("[logic] player %d login data %s failed seq=%s: %v", p.ID(), s.Type(), backend.SeqFrom(ctx), err)
				continue
			}
			resp.Modules[string(s.Type())] = data
		}
	}
	return p.Respond(ctx, CmdEnterGame, resp)
}
