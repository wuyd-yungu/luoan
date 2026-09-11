package backend

import "context"

// 请求上下文标识：seq（客户端 transId）随请求链路透传。
// gate 转发 -> backend Forward 注入 ctx -> 业务 Handle/日志/推送全链路可取，
// 让一次"客户端请求"的日志可跨服务串起来（日志里统一打 seq=%s）。

type ctxKey struct{}

// WithSeq 把请求 seq（transId）注入 ctx。gate 转发链路在 Forward 入口调用。
func WithSeq(ctx context.Context, seq string) context.Context {
	if seq == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, seq)
}

// SeqFrom 从 ctx 取请求 seq；无则返回空串（日志里打印空即可）。
func SeqFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if s, ok := ctx.Value(ctxKey{}).(string); ok {
		return s
	}
	return ""
}
