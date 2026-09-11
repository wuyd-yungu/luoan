package logic

import (
	"context"
	"testing"

	pb "luoan/api/gate/v1"
	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/logic/player"

	"google.golang.org/protobuf/proto"
)

// echoNoopHandler 测试用处理器：实现 player.Handler[T]，响应走 p.Respond 推送（RESP，cmd 与请求一致）
type echoNoopHandler struct{}

func (echoNoopHandler) Cmd() uint32 { return CmdEcho }
func (echoNoopHandler) NewReq() *logicv1.EchoReq {
	return &logicv1.EchoReq{}
}
func (echoNoopHandler) Handle(_ context.Context, p *player.Player, req *logicv1.EchoReq) error {
	return p.Respond(CmdEcho, &logicv1.EchoResp{Echo: req.Text})
}

// TestRegistryRegisterLookup 注册后可查找；重复注册覆盖
func TestRegistryRegisterLookup(t *testing.T) {
	r := NewRegistry()
	if r.Count() != 0 {
		t.Fatalf("count = %d, want 0", r.Count())
	}

	pr1 := player.NewProtocol(echoNoopHandler{})
	pr2 := player.NewProtocol(echoNoopHandler{})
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

// TestDispatchPush 分发验证：框架按协议号反序列化成强类型请求传入处理器，
// 处理器经 p.Respond 推送响应（msg_type=RESP、cmd 与请求一致），dispatch 返回 backend.ErrNoReply。
func TestDispatchPush(t *testing.T) {
	h := New()
	body, err := proto.Marshal(&logicv1.EchoReq{Text: "hello"})
	if err != nil {
		t.Fatalf("marshal req: %v", err)
	}

	// mock 推送：捕获 (msgType, cmd, body)
	var gotType uint32
	var gotCmd uint32
	var gotBody []byte
	mockPush := func(msgType uint32, cmd uint32, body []byte) error {
		gotType, gotCmd, gotBody = msgType, cmd, body
		return nil
	}

	p := player.NewPlayer(1, "t", 1, nil)
	p.SetPusher(mockPush)

	pr, ok := h.reg.Lookup(CmdEcho)
	if !ok {
		t.Fatal("lookup echo failed")
	}
	if err := h.dispatch(context.Background(), pr, p, body); err != backend.ErrNoReply {
		t.Fatalf("dispatch err = %v, want backend.ErrNoReply", err)
	}
	// 响应与请求共用协议号，msg_type 为 RESP
	if gotType != uint32(pb.MsgType_MSG_TYPE_RESP) {
		t.Fatalf("pushed msg_type = %d, want RESP", gotType)
	}
	if gotCmd != CmdEcho {
		t.Fatalf("pushed cmd = %d, want %d (same as request)", gotCmd, CmdEcho)
	}
	var resp logicv1.EchoResp
	if err := proto.Unmarshal(gotBody, &resp); err != nil {
		t.Fatalf("unmarshal pushed body: %v", err)
	}
	if resp.Echo != "hello" {
		t.Fatalf("echo = %q, want hello", resp.Echo)
	}
}
