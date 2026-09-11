package logic

import "fmt"

// 业务错误码约定（与 gate/backend 一致：>=100 为后端业务错误）：
// 100 后端内部错误（未注册协议等，backend 默认值）；101+ 各服务自定义
const (
	ErrCodeUnknownCmd  int32 = 100 // 未注册协议
	ErrCodeEnterFailed int32 = 101 // 登录/进入游戏失败
	ErrCodeNotReady    int32 = 102 // 玩家未登录/未就绪，业务消息被拒
)

// Error 带错误码的业务错误：Handle 返回后由 backend 映射到 ErrorCode 回给客户端。
// 实现 ErrorCode() 供 backend 识别（接口匹配，无额外依赖）。
type Error struct {
	Code int32
	Msg  string
}

func (e *Error) Error() string    { return e.Msg }
func (e *Error) ErrorCode() int32 { return e.Code }

// NewError 构造带错误码的错误
func NewError(code int32, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}
