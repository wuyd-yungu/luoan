// Package gate_test gate 路由黑盒测试（心跳/粘性路由/空回包/转发失败，独立 test/ 目录）。
package gate_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	pb "luoan/api/gate/v1"
	"luoan/internal/etcd"
	"luoan/internal/gate"
)

// ============ 测试替身 ============

// fakeSelector 内存实例选择器：固定返回一个实例，记录 SelectOne 调用次数
type fakeSelector struct {
	mu       sync.Mutex
	calls    int
	instance *etcd.ServiceInstance
	err      error
}

func (f *fakeSelector) WatchService(string) error { return nil }
func (f *fakeSelector) SelectOne(string) (*etcd.ServiceInstance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.instance, f.err
}
func (f *fakeSelector) selectCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeForwarder 记录转发请求，返回预设响应/错误
type fakeForwarder struct {
	mu   sync.Mutex
	reqs []*pb.GateToBackend
	resp *pb.BackendToGate
	err  error
}

func (f *fakeForwarder) ForwardTo(_ context.Context, addr string, req *pb.GateToBackend) (*pb.BackendToGate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, req)
	_ = addr
	return f.resp, f.err
}
func (f *fakeForwarder) KickPlayer(_ context.Context, _ string, _ int64) {
	// 测试桩：断连通知无额外断言
}
func (f *fakeForwarder) reqCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

// fakeSession 内存会话：记录写出的消息
type fakeSession struct {
	mu       sync.Mutex
	written  []*pb.GateClientMsg
	playerID int64
}

func (s *fakeSession) ReadMsg() (*pb.GateClientMsg, error) { return nil, errors.New("not used") }
func (s *fakeSession) WriteMsg(pkt *pb.GateClientMsg) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.written = append(s.written, pkt)
	return nil
}
func (s *fakeSession) Close() error         { return nil }
func (s *fakeSession) PlayerID() int64      { return s.playerID }
func (s *fakeSession) BindPlayer(pid int64) { s.playerID = pid }
func (s *fakeSession) lastMsg() *pb.GateClientMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.written) == 0 {
		return nil
	}
	return s.written[len(s.written)-1]
}

func newTestRouter(sel gate.InstanceSelector, f gate.Forwarder) *gate.Router {
	return gate.NewRouter(sel, f, time.Second, nil)
}

// ============ 测试用例 ============

// TestRouterPing 心跳：原样回 PONG
func TestRouterPing(t *testing.T) {
	sel := &fakeSelector{}
	r := newTestRouter(sel, &fakeForwarder{})
	sess := &fakeSession{}

	r.HandleMessage(sess, &pb.GateClientMsg{
		Version:  1,
		Seq:      "s1",
		MsgType:  pb.MsgType_MSG_TYPE_PING,
		PlayerId: 1001,
	})
	got := sess.lastMsg()
	if got == nil || got.MsgType != pb.MsgType_MSG_TYPE_PONG || got.Seq != "s1" {
		t.Fatalf("pong = %+v, want PONG seq=s1", got)
	}
}

// TestRouterStickyRoute 粘性路由：同一玩家第二次转发不再 SelectOne，复用绑定实例
func TestRouterStickyRoute(t *testing.T) {
	sel := &fakeSelector{instance: &etcd.ServiceInstance{InstanceID: "i1", Addr: "10.0.0.1:9103", Status: "online", Weight: 1}}
	fw := &fakeForwarder{resp: &pb.BackendToGate{Seq: "s1", PlayerId: 1001, Cmd: 1, Body: []byte("{}")}}
	r := newTestRouter(sel, fw)
	sess := &fakeSession{playerID: 1001}

	for i := 0; i < 2; i++ {
		r.HandleMessage(sess, &pb.GateClientMsg{
			Seq:          "s1",
			MsgType:      pb.MsgType_MSG_TYPE_REQ,
			TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
			Cmd:          1,
			Body:         []byte("{}"),
		})
	}
	if sel.selectCalls() != 1 {
		t.Fatalf("SelectOne calls = %d, want 1 (sticky)", sel.selectCalls())
	}
	if fw.reqCount() != 2 {
		t.Fatalf("forward calls = %d, want 2", fw.reqCount())
	}
	// 回包应推回客户端且携带后端回包
	got := sess.lastMsg()
	if got == nil || got.Cmd != 1 || got.PlayerId != 1001 {
		t.Fatalf("last msg = %+v, want cmd=1 player=1001", got)
	}
}

// TestRouterSkipEmptyReply 后端已自行推送（空回包：无 ErrorCode 且无 Body）：gate 不下发
func TestRouterSkipEmptyReply(t *testing.T) {
	sel := &fakeSelector{instance: &etcd.ServiceInstance{InstanceID: "i1", Addr: "10.0.0.1:9103", Status: "online", Weight: 1}}
	fw := &fakeForwarder{resp: &pb.BackendToGate{Seq: "s1", PlayerId: 1001, MsgType: pb.MsgType_MSG_TYPE_RESP}}
	r := newTestRouter(sel, fw)
	sess := &fakeSession{playerID: 1001}

	r.HandleMessage(sess, &pb.GateClientMsg{
		Seq:          "s1",
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          1,
		Body:         []byte("{}"),
	})
	if got := sess.lastMsg(); got != nil {
		t.Fatalf("empty reply should not be pushed, got %+v", got)
	}
}

// TestRouterForwardFailed 后端无实例：回错误码 ErrCodeForwardFailed 且不 panic
func TestRouterForwardFailed(t *testing.T) {
	sel := &fakeSelector{err: errors.New("no instance")}
	r := newTestRouter(sel, &fakeForwarder{})
	sess := &fakeSession{playerID: 1001}

	r.HandleMessage(sess, &pb.GateClientMsg{
		Seq:          "s1",
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_CHAT,
	})
	got := sess.lastMsg()
	if got == nil || got.ErrorCode != gate.ErrCodeForwardFailed {
		t.Fatalf("last msg = %+v, want error_code=%d", got, gate.ErrCodeForwardFailed)
	}
}

// TestRouterForwardBackendErr 后端调用失败：回错误码且不自动重试
func TestRouterForwardBackendErr(t *testing.T) {
	sel := &fakeSelector{instance: &etcd.ServiceInstance{InstanceID: "i1", Addr: "10.0.0.1:9103", Status: "online", Weight: 1}}
	fw := &fakeForwarder{err: errors.New("grpc unavailable")}
	r := newTestRouter(sel, fw)
	sess := &fakeSession{playerID: 1001}

	r.HandleMessage(sess, &pb.GateClientMsg{
		Seq:          "s1",
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
	})
	got := sess.lastMsg()
	if got == nil || got.ErrorCode != gate.ErrCodeForwardFailed {
		t.Fatalf("last msg = %+v, want error_code=%d", got, gate.ErrCodeForwardFailed)
	}
}
