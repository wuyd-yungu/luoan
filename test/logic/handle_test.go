// Package logic_test logic 服务门面黑盒测试：协议分发全链路（Handle）。
// 测试放在独立 test/ 目录，只通过导出 API 驱动（与生产代码物理隔离）。
package logic_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "luoan/api/gate/v1"
	logicv1 "luoan/api/logic/v1"
	"luoan/internal/backend"
	"luoan/internal/config"
	"luoan/internal/logic"
	"luoan/internal/logic/core"
	"luoan/internal/logic/handler"

	// 业务模块副作用导入：触发 init 自注册（logic.New 依赖模块注册表）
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
	writeCSV("item.csv", "id,name,stack,appearance_type,appearance_id,duration_sec\n1001,金币,999999,0,0,0\n2001,低级强化石,999,0,0,0\n3001,回血药水,99,0,0,0\n4001,剑客头像(7天),1,1,1003,604800\n")
	writeCSV("init_bag.csv", "item_id,count\n1001,1000\n2001,50\n3001,10\n")
	writeCSV("task.csv", "id,name,target_type,target,reward_item_id,reward_count\n1001,新手试炼,1,5,2001,10\n1002,金币富翁,2,1000,1001,500\n")
	writeCSV("level_attr.csv", "level,exp_need,attack,defense\n1,100,10,5\n2,200,15,8\n")
	writeCSV("avatar.csv", "id,name\n1001,默认头像\n1002,侠客头像\n1003,剑客头像\n")
	writeCSV("frame.csv", "id,name\n2001,默认头像框\n2002,鎏金头像框\n")
	writeCSV("skin.csv", "id,name\n3001,默认形象\n3002,青衫侠客\n")

	m := config.InitConfigs(config.NewMemoryStore(), dir)
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("init configs: %v", err)
	}
}

// pushRec 一条推送记录
type pushRec struct {
	msgType uint32
	cmd     uint32
	body    []byte
}

// pushChannel 内存推送通道：业务在玩家 goroutine 上异步推送，测试阻塞等待。
func pushChannel(h *logic.LogicHandler) chan pushRec {
	ch := make(chan pushRec, 16)
	h.SetLoginPusher(func(playerID int64) core.PushFunc {
		return func(ctx context.Context, msgType uint32, cmd uint32, body []byte) error {
			ch <- pushRec{msgType: msgType, cmd: cmd, body: body}
			return nil
		}
	})
	return ch
}

// nextPush 等待下一条推送（带超时，防止玩家 goroutine 卡死导致测试悬挂）
func nextPush(t *testing.T, ch chan pushRec) pushRec {
	t.Helper()
	select {
	case p := <-ch:
		return p
	case <-time.After(3 * time.Second):
		t.Fatalf("timeout waiting push")
		return pushRec{}
	}
}

// TestHandleNotReady 未登录玩家发业务消息：回错误码 102
func TestHandleNotReady(t *testing.T) {
	initConfig(t)
	h := logic.New()

	_, err := h.Handle(context.Background(), 4004, handler.CmdProbe, []byte(`{}`))
	if err == nil {
		t.Fatal("handle before enter should error")
	}
	if ec, ok := err.(*core.Error); !ok || ec.Code != core.ErrCodeNotReady {
		t.Fatalf("err = %v, want Error{Code:%d}", err, core.ErrCodeNotReady)
	}
}

// TestHandleUnknownCmd 未注册协议：回错误码 100
func TestHandleUnknownCmd(t *testing.T) {
	initConfig(t)
	h := logic.New()

	_, err := h.Handle(context.Background(), 4004, 9999, nil)
	if err == nil {
		t.Fatal("handle unknown cmd should error")
	}
	if ec, ok := err.(*core.Error); !ok || ec.Code != core.ErrCodeUnknownCmd {
		t.Fatalf("err = %v, want Error{Code:%d}", err, core.ErrCodeUnknownCmd)
	}
}

// TestHandleProbeAfterEnter 登录后业务消息放行：
// 注入内存 mock 推送（SetLoginPusher），进游戏推 RESP+4，probe 推 RESP+3 原样带回。
// 响应由玩家 goroutine 异步推送，测试经 pushChannel 阻塞等待。
func TestHandleProbeAfterEnter(t *testing.T) {
	initConfig(t)
	h := logic.New()
	pushes := pushChannel(h)

	// 先进游戏（占用一次推送），再发 PROBE
	if _, err := h.Handle(context.Background(), 5005, handler.CmdEnterGame, nil); err != nil && err != backend.ErrNoReply {
		t.Fatalf("enter: %v", err)
	}
	// 进入游戏：应推送 RESP + cmd=4（与请求共用协议号）
	p1 := nextPush(t, pushes)
	if p1.msgType != uint32(pb.MsgType_MSG_TYPE_RESP) || p1.cmd != handler.CmdEnterGame {
		t.Fatalf("after enter pushed = %+v, want one RESP EnterGame", p1)
	}

	reqBody, err := proto.Marshal(&logicv1.ProbeReq{Body: "hello"})
	if err != nil {
		t.Fatalf("marshal probe req: %v", err)
	}
	if _, err := h.Handle(context.Background(), 5005, handler.CmdProbe, reqBody); err == nil {
		t.Fatal("probe should return error (pushed, no reply body)")
	}
	// probe：应推送 RESP + cmd=3 且原样带回内容
	p2 := nextPush(t, pushes)
	if p2.msgType != uint32(pb.MsgType_MSG_TYPE_RESP) || p2.cmd != handler.CmdProbe {
		t.Fatalf("after probe pushed = %+v, want one RESP Probe", p2)
	}
	var resp logicv1.ProbeResp
	if err := proto.Unmarshal(p2.body, &resp); err != nil {
		t.Fatalf("unmarshal pushed probe resp: %v", err)
	}
	if resp.Body != "hello" {
		t.Fatalf("probe body = %q, want hello", resp.Body)
	}
}

// TestHandleEchoAfterEnter 分发验证：框架按协议号反序列化成强类型请求传入处理器，
// 处理器经 p.Respond 推送响应（RESP、cmd 与请求一致）。
func TestHandleEchoAfterEnter(t *testing.T) {
	initConfig(t)
	h := logic.New()
	pushes := pushChannel(h)

	// 先进游戏（占用一次推送），再发 ECHO
	if _, err := h.Handle(context.Background(), 6006, handler.CmdEnterGame, nil); err != nil && err != backend.ErrNoReply {
		t.Fatalf("enter: %v", err)
	}
	_ = nextPush(t, pushes) // 忽略 EnterGame 推送

	body, err := proto.Marshal(&logicv1.EchoReq{Text: "hello"})
	if err != nil {
		t.Fatalf("marshal echo req: %v", err)
	}
	if _, err := h.Handle(context.Background(), 6006, handler.CmdEcho, body); err == nil {
		t.Fatal("echo should return error (pushed, no reply body)")
	}
	p := nextPush(t, pushes)
	// 响应与请求共用协议号，msg_type 为 RESP
	if p.msgType != uint32(pb.MsgType_MSG_TYPE_RESP) {
		t.Fatalf("pushed msg_type = %d, want RESP", p.msgType)
	}
	if p.cmd != handler.CmdEcho {
		t.Fatalf("pushed cmd = %d, want %d (same as request)", p.cmd, handler.CmdEcho)
	}
	var resp logicv1.EchoResp
	if err := proto.Unmarshal(p.body, &resp); err != nil {
		t.Fatalf("unmarshal pushed body: %v", err)
	}
	if resp.Echo != "hello" {
		t.Fatalf("echo = %q, want hello", resp.Echo)
	}
}
