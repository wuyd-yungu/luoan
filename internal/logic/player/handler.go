package player

import (
	"context"

	"google.golang.org/protobuf/proto"
)

// Handler 协议处理器接口：模块按协议实现该接口并注册。
// 泛型参数 T 为该协议的请求类型（proto 消息）：
//   - Cmd()    协议号（每个处理器必须实现，注册表按它分发）
//   - NewReq() 请求类型（框架据此把收到的 body 反序列化成 T）
//   - Handle() 处理强类型请求 req（已由框架按 Cmd 找到本处理器并反序列化）
//
// 响应不回传：处理器内用 p.ToClient(cmd, resp) 主动推送（logic -> gate -> 客户端），
// 返回 nil 表示已处理并推送（框架不再回包）；返回 error 表示失败（框架回错误码）。
type Handler[T proto.Message] interface {
	// Cmd 协议号（与 proto Cmd 枚举一致）
	Cmd() uint32
	// NewReq 返回一个新的请求实例（每次分发调用，接收 body 反序列化）
	NewReq() T
	// Handle 处理请求：响应经 p.ToClient 推送，nil 表示已推送成功
	Handle(ctx context.Context, p *Player, req T) error
}

// Protocol 注册表条目（Handler 泛型擦除后的可存形式）。
// 框架流程：New() 出请求实例 -> Unmarshal body -> Do(ctx, p, req)。
type Protocol struct {
	Cmd uint32
	New func() proto.Message // 请求工厂：协议号对应的具体请求类型
	Do  func(ctx context.Context, p *Player, req proto.Message) error
}

// NewProtocol 把 Handler[T] 适配成 Protocol：请求类型在 Do 内强转回 T。
// 用法：NewProtocol(itemUseHandler{})，T 由处理器 NewReq 的返回类型推断。
func NewProtocol[T proto.Message](h Handler[T]) Protocol {
	return Protocol{
		Cmd: h.Cmd(),
		New: func() proto.Message { return h.NewReq() },
		Do: func(ctx context.Context, p *Player, req proto.Message) error {
			return h.Handle(ctx, p, req.(T))
		},
	}
}
