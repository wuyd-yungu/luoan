// Package core_test core 框架黑盒测试（玩家容器/模块生命周期/状态机/注册表/在线表/登录编排）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package core_test

import (
	"context"
	"testing"

	pb "luoan/api/gate/v1"
	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"

	"google.golang.org/protobuf/proto"
)

// echoNoopHandler 测试用处理器：实现 core.Handler[T]，响应走 p.Respond 推送（RESP，cmd 与请求一致）
type echoNoopHandler struct{}

func (echoNoopHandler) Cmd() uint32 { return 2 }
func (echoNoopHandler) NewReq() *logicv1.EchoReq {
	return &logicv1.EchoReq{}
}
func (echoNoopHandler) Handle(ctx context.Context, p *core.Player, req *logicv1.EchoReq) error {
	return p.Respond(ctx, 2, &logicv1.EchoResp{Echo: req.Text})
}

// TestProtocolRegistryRegisterLookup 注册后可查找；重复注册覆盖
func TestProtocolRegistryRegisterLookup(t *testing.T) {
	r := core.NewProtocolRegistry()
	if r.Count() != 0 {
		t.Fatalf("count = %d, want 0", r.Count())
	}

	pr1 := core.NewProtocol(echoNoopHandler{})
	pr2 := core.NewProtocol(echoNoopHandler{})
	// 不同 cmd 的测试条目
	pr1.Cmd, pr2.Cmd = 1, 2

	r.Register(pr1)
	r.Register(pr2)
	if r.Count() != 2 {
		t.Fatalf("count = %d, want 2", r.Count())
	}
	if _, ok := r.Lookup(1); !ok {
		t.Fatal("lookup cmd=1 should hit")
	}
	if _, ok := r.Lookup(99); ok {
		t.Fatal("lookup cmd=99 should miss")
	}

	// 覆盖注册：Count 不增长
	r.Register(pr1)
	if r.Count() != 2 {
		t.Fatalf("count after override = %d, want 2", r.Count())
	}
}

// TestProtocolDispatch 协议分发：Protocol.Do 把 body 反序列化成强类型请求传入处理器，
// 处理器经 p.Respond 推送响应（msg_type=RESP、cmd 与请求一致）。
func TestProtocolDispatch(t *testing.T) {
	pr := core.NewProtocol(echoNoopHandler{})

	var gotType uint32
	var gotCmd uint32
	var gotBody []byte
	mockPush := func(ctx context.Context, msgType uint32, cmd uint32, body []byte) error {
		gotType, gotCmd, gotBody = msgType, cmd, body
		return nil
	}

	p := core.NewPlayer(1, "t", 1, nil)
	p.SetPusher(mockPush)

	// 模拟框架分发：New() 出请求实例 -> 填入请求 -> Do（处理器内强转回 T 并推送）
	req := pr.New().(*logicv1.EchoReq)
	req.Text = "hello"
	if err := pr.Do(context.Background(), p, req); err != nil {
		t.Fatalf("do: %v", err)
	}
	// 响应与请求共用协议号，msg_type 为 RESP
	if gotType != uint32(pb.MsgType_MSG_TYPE_RESP) {
		t.Fatalf("pushed msg_type = %d, want RESP", gotType)
	}
	if gotCmd != 2 {
		t.Fatalf("pushed cmd = %d, want 2 (same as request)", gotCmd)
	}
	var resp logicv1.EchoResp
	if err := proto.Unmarshal(gotBody, &resp); err != nil {
		t.Fatalf("unmarshal pushed body: %v", err)
	}
	if resp.Echo != "hello" {
		t.Fatalf("echo = %q, want hello", resp.Echo)
	}
}
