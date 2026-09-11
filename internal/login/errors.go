package login

import (
	loginv1 "luoan/api/login/v1"
)

// errors.go 认证业务错误（单一职责）：业务失败用带语义码的错误表达，
// 入口层（HTTP/gRPC）据码组织响应，码值与 login.proto LoginResp.Code 枚举一致。

// AuthError 认证业务错误：携带 LoginResp.Code 枚举码 + 提示信息
type AuthError struct {
	Code loginv1.LoginResp_Code
	Msg  string
}

func (e *AuthError) Error() string { return e.Msg }

// 预定义业务错误（哨兵）：入口层 errors.Is / errors.As 取码
var (
	ErrBadAccountPassword = &AuthError{Code: loginv1.LoginResp_BAD_ACCOUNT_PASSWORD, Msg: "bad account or password"}
	ErrAccountExists      = &AuthError{Code: loginv1.LoginResp_ACCOUNT_EXISTS, Msg: "account exists"}
)

// authCode 从错误中提取业务码：认证业务错误返回其码，其他（内部故障）返回 -1
func authCode(err error) loginv1.LoginResp_Code {
	if ae, ok := err.(*AuthError); ok {
		return ae.Code
	}
	return -1
}
