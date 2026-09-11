package login

import (
	"context"
	"fmt"
	"log"

	loginv1 "luoan/api/login/v1"

	"google.golang.org/protobuf/proto"
)

// grpc.go gRPC 入口（单一职责）：协议编解码 + 业务码组织。
// 业务逻辑委托 auth.go；失败返回 LoginResp + 业务码（客户端可精确区分原因），
// 仅内部故障（存储/签发失败）返回 error 走框架错误码。

// Handle gRPC 路径：body 为 LoginReq（proto），cmd=CMD_LOGIN 走登录、CMD_REGISTER 走注册
func (h *LoginHandler) Handle(ctx context.Context, _ int64, cmd uint32, body []byte) ([]byte, error) {
	var req loginv1.LoginReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("invalid login body: %w", err)
	}
	if req.Account == "" || req.Pwd == "" {
		return marshalLoginResp(&loginv1.LoginResp{
			Code: loginv1.LoginResp_BAD_REQUEST, Msg: "account and pwd required",
		})
	}

	resp := &loginv1.LoginResp{Code: loginv1.LoginResp_SUCCESS, Msg: "ok"}
	var err error
	switch cmd {
	case uint32(loginv1.Cmd_CMD_LOGIN):
		resp.PlayerId, resp.Token, err = h.loginByAccount(ctx, req.Account, req.Pwd)
	case uint32(loginv1.Cmd_CMD_REGISTER):
		resp.PlayerId, resp.Token, err = h.registerByAccount(ctx, req.Account, req.Pwd)
	default:
		return marshalLoginResp(&loginv1.LoginResp{
			Code: loginv1.LoginResp_BAD_REQUEST, Msg: fmt.Sprintf("unknown login cmd %d", cmd),
		})
	}
	if err != nil {
		log.Printf("[login] gRPC cmd=%d failed account=%s: %v", cmd, req.Account, err)
		// 认证业务失败：回业务码；内部故障：交框架回通用错误码
		if code := authCode(err); code >= 0 {
			return marshalLoginResp(&loginv1.LoginResp{Code: code, Msg: err.Error()})
		}
		return nil, err
	}
	return marshalLoginResp(resp)
}

func marshalLoginResp(resp *loginv1.LoginResp) ([]byte, error) {
	return proto.Marshal(resp)
}
