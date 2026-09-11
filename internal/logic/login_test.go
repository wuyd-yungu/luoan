package logic

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	pb "luoan/api/gate/v1"
	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/config"
	"luoan/internal/logic/player"

	// 业务模块副作用导入：触发 init 自注册
	_ "luoan/internal/logic/module/attr"
	_ "luoan/internal/logic/module/bag"
	_ "luoan/internal/logic/module/task"

	"google.golang.org/protobuf/proto"
)

// initConfig 用临时 CSV + MemoryStore 初始化全局配置单例（模块 OnInit 依赖）
func initConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeCSV := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	writeCSV("item.csv", "id,name,stack\n1001,金币,999999\n2001,低级强化石,999\n3001,回血药水,99\n")
	writeCSV("init_bag.csv", "item_id,count\n1001,1000\n2001,50\n3001,10\n")
	writeCSV("task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n1002,金币富翁,2,1000,1001,500\n")
	writeCSV("level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n2,200,15,8\n")

	m := config.InitConfigs(config.NewMemoryStore(), dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("init configs: %v", err)
	}
}

// TestLoginOrchestratorEnter 首次进入：建容器跑流水线并入在线表
func TestLoginOrchestratorEnter(t *testing.T) {
	initConfig(t)
	h := New() // 从模块注册表装配（svc 三模块）

	p, err := h.login.Enter(context.Background(), 1001)
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	if p == nil || !p.Ready() {
		t.Fatalf("player not ready: %+v", p)
	}
	if h.sessions.Count() != 1 {
		t.Fatalf("online count = %d, want 1", h.sessions.Count())
	}
	// 模块齐全（player/bag/task）
	if got := p.Services(); len(got) != 3 {
		t.Fatalf("services = %d, want 3", len(got))
	}
}

// TestLoginOrchestratorEnterReuse 已在线：幂等复用同一容器，不重复登录
func TestLoginOrchestratorEnterReuse(t *testing.T) {
	initConfig(t)
	h := New()

	p1, err := h.login.Enter(context.Background(), 2002)
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	p2, err := h.login.Enter(context.Background(), 2002)
	if err != nil {
		t.Fatalf("enter again: %v", err)
	}
	if p1 != p2 {
		t.Fatal("enter should reuse the same container")
	}
	if h.sessions.Count() != 1 {
		t.Fatalf("online count = %d, want 1", h.sessions.Count())
	}
}

// TestLoginOrchestratorKick 下线：移出在线表
func TestLoginOrchestratorKick(t *testing.T) {
	initConfig(t)
	h := New()

	if _, err := h.login.Enter(context.Background(), 3003); err != nil {
		t.Fatalf("enter: %v", err)
	}
	h.login.Kick(context.Background(), 3003)
	if h.sessions.Count() != 0 {
		t.Fatalf("online count after kick = %d, want 0", h.sessions.Count())
	}
	// 重复 Kick 幂等
	h.login.Kick(context.Background(), 3003)
}

// TestHandleNotReady 未登录玩家发业务消息：回错误码 102
func TestHandleNotReady(t *testing.T) {
	initConfig(t)
	h := New()

	_, err := h.Handle(context.Background(), 4004, CmdProbe, []byte(`{}`))
	if err == nil {
		t.Fatal("handle before enter should error")
	}
	if ec, ok := err.(*Error); !ok || ec.Code != ErrCodeNotReady {
		t.Fatalf("err = %v, want Error{Code:%d}", err, ErrCodeNotReady)
	}
}

// TestHandleUnknownCmd 未注册协议：回错误码 100
func TestHandleUnknownCmd(t *testing.T) {
	initConfig(t)
	h := New()

	_, err := h.Handle(context.Background(), 4004, 9999, nil)
	if err == nil {
		t.Fatal("handle unknown cmd should error")
	}
	if ec, ok := err.(*Error); !ok || ec.Code != ErrCodeUnknownCmd {
		t.Fatalf("err = %v, want Error{Code:%d}", err, ErrCodeUnknownCmd)
	}
}

// TestHandleProbeAfterEnter 登录后业务消息放行：probe 经 p.Respond 推送回包（RESP + 共用协议号）
func TestHandleProbeAfterEnter(t *testing.T) {
	initConfig(t)
	h := New()

	// 注入 mock 推送：记录 (msgType, cmd, body)，模拟 logic -> gate 推送
	type push struct {
		msgType uint32
		cmd     uint32
		body    []byte
	}
	var pushed []push
	mockPush := func(msgType uint32, cmd uint32, body []byte) error {
		pushed = append(pushed, push{msgType: msgType, cmd: cmd, body: body})
		return nil
	}
	h.login.SetPusher(func(playerID int64) player.PushFunc {
		return mockPush
	})

	if _, err := h.Handle(context.Background(), 5005, CmdEnterGame, nil); err != nil && err != backend.ErrNoReply {
		t.Fatalf("enter: %v", err)
	}
	// 进入游戏：应推送 RESP + cmd=4（与请求共用协议号）
	if len(pushed) != 1 || pushed[0].msgType != uint32(pb.MsgType_MSG_TYPE_RESP) || pushed[0].cmd != CmdEnterGame {
		t.Fatalf("after enter pushed = %+v, want one RESP EnterGame", pushed)
	}

	reqBody, err := proto.Marshal(&logicv1.ProbeReq{Body: "hello"})
	if err != nil {
		t.Fatalf("marshal probe req: %v", err)
	}
	_, err = h.Handle(context.Background(), 5005, CmdProbe, reqBody)
	if err != backend.ErrNoReply {
		t.Fatalf("probe err = %v, want backend.ErrNoReply (pushed)", err)
	}
	// probe：应推送 RESP + cmd=3 且原样带回内容
	if len(pushed) != 2 || pushed[1].msgType != uint32(pb.MsgType_MSG_TYPE_RESP) || pushed[1].cmd != CmdProbe {
		t.Fatalf("after probe pushed = %+v, want one RESP Probe", pushed)
	}
	var resp logicv1.ProbeResp
	if err := proto.Unmarshal(pushed[1].body, &resp); err != nil {
		t.Fatalf("unmarshal pushed probe resp: %v", err)
	}
	if resp.Body != "hello" {
		t.Fatalf("probe body = %q, want hello", resp.Body)
	}
}
