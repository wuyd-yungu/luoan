package gate

import (
	"context"
	"log"

	pb "luoan/api/gate/v1"
)

// PushServer 后端 -> gate 的主动推送服务（gRPC）：
// 聊天广播、战斗状态同步等场景，后端通过 etcd 发现 gate 实例后调用 Push，
// gate 按 player_id 找到在线会话推 WS 帧给客户端。
type PushServer struct {
	pb.UnimplementedGatePushServiceServer
	server *Server
}

// NewPushServer 创建推送服务
func NewPushServer(server *Server) *PushServer {
	return &PushServer{server: server}
}

// Push 推送一条消息给指定玩家
func (p *PushServer) Push(ctx context.Context, req *pb.GatePushReq) (*pb.GatePushResp, error) {
	if req == nil || req.PlayerId == 0 {
		return &pb.GatePushResp{ErrorCode: 1, Msg: "invalid push req"}, nil
	}
	// 消息类型原样透传（RESP 响应 / NOTIFY 通知）；未指定时默认 RESP
	msgType := req.MsgType
	if msgType != pb.MsgType_MSG_TYPE_RESP && msgType != pb.MsgType_MSG_TYPE_NOTIFY {
		msgType = pb.MsgType_MSG_TYPE_RESP
	}
	msg := &pb.GateClientMsg{
		MsgType:  msgType,
		PlayerId: req.PlayerId,
		Cmd:      req.Cmd,
		Body:     req.Body,
		Seq:      req.Seq, // 请求上下文标识：RESP 推送时原样带回客户端，便于请求-响应匹配
	}
	if err := p.server.SendToClient(req.PlayerId, msg); err != nil {
		log.Printf("[gate-push] push player=%d type=%d cmd=%d seq=%s failed: %v", req.PlayerId, msgType, req.Cmd, req.Seq, err)
		return &pb.GatePushResp{ErrorCode: 1, Msg: "player not online or write failed"}, nil
	}
	log.Printf("[gate-push] pushed player=%d type=%d cmd=%d seq=%s body_len=%d", req.PlayerId, msgType, req.Cmd, req.Seq, len(req.Body))
	return &pb.GatePushResp{ErrorCode: 0, Msg: "ok"}, nil
}
