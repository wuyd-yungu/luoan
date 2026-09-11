package main

// 冒烟客户端：HTTP 登录 -> WS 连 gate（带 token）-> CMD_ENTER_GAME -> 收推送回包 -> CMD_PROBE -> 收推送回包。
// 验证 logic 的 p.ToClient 推送链路（logic -> gate -> 客户端）真实可用。
import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	pb "luoan/api/gate/v1"
	logicv1 "luoan/api/logic/v1"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

func main() {
	loginURL := flag.String("login", "http://127.0.0.1:9104/login", "login http url")
	wsURL := flag.String("ws", "ws://127.0.0.1:8080/ws", "gate ws url")
	account := flag.String("account", "test", "account")
	pwd := flag.String("pwd", "123456", "password")
	flag.Parse()

	// 1. HTTP 登录拿 JWT
	body, _ := json.Marshal(map[string]string{"account": *account, "pwd": *pwd})
	resp, err := http.Post(*loginURL, "application/json", strings.NewReader(string(body)))
	if err != nil {
		log.Fatalf("login http: %v", err)
	}
	var lr struct {
		Code     int32  `json:"code"`
		PlayerID int64  `json:"player_id"`
		Token    string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&lr)
	resp.Body.Close()
	if lr.Code != 0 || lr.Token == "" {
		log.Fatalf("login failed: %+v", lr)
	}
	log.Printf("[smoke] login ok player=%d", lr.PlayerID)

	// 2. WS 连 gate，首帧带 token
	u, _ := url.Parse(*wsURL)
	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		log.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))

	read := func() *pb.GateClientMsg {
		_, data, err := conn.ReadMessage()
		if err != nil {
			log.Fatalf("ws read: %v", err)
		}
		var pkt pb.GateClientMsg
		if err := proto.Unmarshal(data, &pkt); err != nil {
			log.Fatalf("ws unmarshal: %v", err)
		}
		return &pkt
	}
	send := func(pkt *pb.GateClientMsg) {
		data, err := proto.Marshal(pkt)
		if err != nil {
			log.Fatalf("ws marshal: %v", err)
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
			log.Fatalf("ws write: %v", err)
		}
	}
	// 每个请求带递增 seq（transId），并断言响应原样带回——验证 seq 全链路透传
	seqNo := 0
	sendReq := func(pkt *pb.GateClientMsg) string {
		seqNo++
		s := fmt.Sprintf("t%d", seqNo)
		pkt.Seq = s
		send(pkt)
		return s
	}
	expectSeq := func(pkt *pb.GateClientMsg, want string) {
		if pkt.Seq != want {
			log.Fatalf("resp seq=%q, want %q (transId not carried back)", pkt.Seq, want)
		}
	}

	// 3. CMD_ENTER_GAME（带 token 首帧完成认证）
	enterBody, _ := proto.Marshal(&logicv1.EnterGameReq{})
	s := sendReq(&pb.GateClientMsg{
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          uint32(logicv1.Cmd_CMD_ENTER_GAME),
		Body:         enterBody,
		Token:        lr.Token,
	})
	enterResp := read()
	expectSeq(enterResp, s)
	if enterResp.ErrorCode != 0 {
		log.Fatalf("enter game got error_code=%d", enterResp.ErrorCode)
	}
	// 响应：msg_type=RESP 且 cmd 与请求一致（4）
	if enterResp.MsgType != pb.MsgType_MSG_TYPE_RESP || enterResp.Cmd != uint32(logicv1.Cmd_CMD_ENTER_GAME) {
		log.Fatalf("enter resp type=%d cmd=%d, want RESP+%d", enterResp.MsgType, enterResp.Cmd, logicv1.Cmd_CMD_ENTER_GAME)
	}
	var eg logicv1.EnterGameResp
	if err := proto.Unmarshal(enterResp.Body, &eg); err != nil {
		log.Fatalf("unmarshal EnterGameResp: %v", err)
	}
	log.Printf("[smoke] ENTER_GAME ok pid=%d level=%d modules=%v",
		eg.PlayerId, eg.Level, keys(eg.Modules))
	if len(eg.Modules) != 3 {
		log.Fatalf("expected 3 login modules, got %v", keys(eg.Modules))
	}

	// 4. CMD_PROBE：验证业务请求 -> handler 强类型 -> p.Respond 推送回包（RESP + cmd=3）
	probeBody, _ := proto.Marshal(&logicv1.ProbeReq{Body: "smoke-probe"})
	s = sendReq(&pb.GateClientMsg{
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          uint32(logicv1.Cmd_CMD_PROBE),
		Body:         probeBody,
	})
	probeResp := read()
	expectSeq(probeResp, s)
	if probeResp.ErrorCode != 0 {
		log.Fatalf("probe got error_code=%d", probeResp.ErrorCode)
	}
	if probeResp.MsgType != pb.MsgType_MSG_TYPE_RESP || probeResp.Cmd != uint32(logicv1.Cmd_CMD_PROBE) {
		log.Fatalf("probe resp type=%d cmd=%d, want RESP+%d", probeResp.MsgType, probeResp.Cmd, logicv1.Cmd_CMD_PROBE)
	}
	var pr logicv1.ProbeResp
	if err := proto.Unmarshal(probeResp.Body, &pr); err != nil {
		log.Fatalf("unmarshal ProbeResp: %v", err)
	}
	if pr.Body != "smoke-probe" {
		log.Fatalf("probe echo = %q, want smoke-probe", pr.Body)
	}
	log.Printf("[smoke] PROBE ok echo=%q", pr.Body)

	// 5. CMD_BAG_LIST：模块协议 -> p.Respond 推送（RESP + cmd=11）
	bagBody, _ := proto.Marshal(&logicv1.BagListReq{})
	s = sendReq(&pb.GateClientMsg{
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          uint32(logicv1.Cmd_CMD_BAG_LIST),
		Body:         bagBody,
	})
	bagResp := read()
	expectSeq(bagResp, s)
	if bagResp.MsgType != pb.MsgType_MSG_TYPE_RESP || bagResp.Cmd != uint32(logicv1.Cmd_CMD_BAG_LIST) {
		log.Fatalf("bag resp type=%d cmd=%d, want RESP+%d", bagResp.MsgType, bagResp.Cmd, logicv1.Cmd_CMD_BAG_LIST)
	}
	var bl logicv1.BagListResp
	if err := proto.Unmarshal(bagResp.Body, &bl); err != nil {
		log.Fatalf("unmarshal BagListResp: %v", err)
	}
	log.Printf("[smoke] BAG_LIST ok items=%d", len(bl.Items))
	if len(bl.Items) != 3 {
		log.Fatalf("expected 3 bag items, got %d", len(bl.Items))
	}

	// 6. CMD_ITEM_USE：消耗道具并推送结果（RESP + cmd=12）
	useBody, _ := proto.Marshal(&logicv1.ItemUseReq{ItemId: 2001, Count: 1})
	s = sendReq(&pb.GateClientMsg{
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          uint32(logicv1.Cmd_CMD_ITEM_USE),
		Body:         useBody,
	})
	useResp := read()
	expectSeq(useResp, s)
	if useResp.MsgType != pb.MsgType_MSG_TYPE_RESP || useResp.Cmd != uint32(logicv1.Cmd_CMD_ITEM_USE) {
		log.Fatalf("use resp type=%d cmd=%d, want RESP+%d", useResp.MsgType, useResp.Cmd, logicv1.Cmd_CMD_ITEM_USE)
	}
	var iu logicv1.ItemUseResp
	if err := proto.Unmarshal(useResp.Body, &iu); err != nil {
		log.Fatalf("unmarshal ItemUseResp: %v", err)
	}
	log.Printf("[smoke] ITEM_USE ok item=%d remain=%d", iu.ItemId, iu.Remain)
	if iu.Code != logicv1.ItemUseResp_SUCCESS || iu.Remain != 49 {
		log.Fatalf("use result unexpected: code=%d remain=%d", iu.Code, iu.Remain)
	}

	// 7. CMD_ITEM_USE 失败路径：道具不存在 -> 枚举错误码 ITEM_NOT_FOUND（1）
	badBody, _ := proto.Marshal(&logicv1.ItemUseReq{ItemId: 9999, Count: 1})
	s = sendReq(&pb.GateClientMsg{
		MsgType:      pb.MsgType_MSG_TYPE_REQ,
		TargetServer: pb.ServerType_SERVER_TYPE_LOGIC,
		Cmd:          uint32(logicv1.Cmd_CMD_ITEM_USE),
		Body:         badBody,
	})
	badResp := read()
	expectSeq(badResp, s)
	var biu logicv1.ItemUseResp
	if err := proto.Unmarshal(badResp.Body, &biu); err != nil {
		log.Fatalf("unmarshal ItemUseResp(bad): %v", err)
	}
	if biu.Code != logicv1.ItemUseResp_ITEM_NOT_FOUND {
		log.Fatalf("bad use code = %d, want ITEM_NOT_FOUND(%d)", biu.Code, logicv1.ItemUseResp_ITEM_NOT_FOUND)
	}
	log.Printf("[smoke] ITEM_USE bad-path ok code=%s", biu.Code)

	fmt.Println("SMOKE OK: RESP pushed with same cmd as request (4/3/11/12) and transId(seq) carried back, enum code verified")
}

func keys(m map[string][]byte) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}
