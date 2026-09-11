// Package chat 聊天服务业务实现。
//
// 协议分发：帧头 cmd 即协议号（CMD_CHAT_JOIN=2 / CMD_CHAT_SEND=1），按注册表分发。
// 房间模型：玩家首次 send 时自动加入房间（按 room_id），发消息广播给同房间其他在线玩家。
// 广播走后端主动推送：chat -> pusher.Push -> gate（发现其实例）-> 目标玩家 WS 长连接。
// 玩家名从玩家档案读取（luoan-data PlayerService，Redis 缓存优先）。
package chat

import (
	"context"
	"fmt"
	"log"
	"sync"

	"luoan-data/service"
	chatv1 "luoan/api/chat/v1"
	pb "luoan/api/gate/v1"
	"luoan/internal/backend"

	"github.com/spf13/viper"
	"google.golang.org/protobuf/proto"
)

// 协议号常量（与 api/proto/chat/v1/chat.proto 的 Cmd 枚举一致）
const (
	CmdChatJoin = uint32(chatv1.Cmd_CMD_CHAT_JOIN) // 加入房间
	CmdChatSend = uint32(chatv1.Cmd_CMD_CHAT_SEND) // 发消息（广播）
)

// HandlerFunc 单个协议的处理函数
type HandlerFunc func(ctx context.Context, playerID int64, body []byte) ([]byte, error)

// ChatHandler 聊天服务业务处理器
type ChatHandler struct {
	handlers map[uint32]HandlerFunc
	pusher   *backend.Pusher // 后端主动推送（广播给其他玩家）
	players  *service.PlayerService

	mu         sync.RWMutex
	rooms      map[int64]map[int64]struct{} // roomID -> 房间内玩家集合
	playerRoom map[int64]int64              // playerID -> 所在房间
}

// New 创建处理器并注册协议
func New() *ChatHandler {
	h := &ChatHandler{
		handlers:   make(map[uint32]HandlerFunc),
		rooms:      make(map[int64]map[int64]struct{}),
		playerRoom: make(map[int64]int64),
	}
	h.Register(CmdChatJoin, h.join)
	h.Register(CmdChatSend, h.send)
	return h
}

func (h *ChatHandler) Register(cmd uint32, fn HandlerFunc) {
	if h.handlers == nil {
		h.handlers = make(map[uint32]HandlerFunc)
	}
	h.handlers[cmd] = fn
}

func (h *ChatHandler) ServiceName() string { return "chat" }

// Configure 读取 mongo/redis 配置初始化玩家数据服务（查询玩家名）。
// 初始化失败返回 error，由框架中止启动。
func (h *ChatHandler) Configure(v *viper.Viper) error {
	ctx := context.Background()
	mongoURI := v.GetString("mongo.uri")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	m, err := service.NewMongo(ctx, mongoURI, v.GetString("mongo.db"))
	if err != nil {
		return fmt.Errorf("[chat] init mongo failed: %w", err)
	}
	redisAddr := v.GetString("redis.addr")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	rdb, err := service.NewRedis(ctx, redisAddr, v.GetString("redis.password"), v.GetInt("redis.db"))
	if err != nil {
		return fmt.Errorf("[chat] init redis failed: %w", err)
	}
	h.players = service.NewPlayerService(m.DB(), rdb.Client())
	log.Printf("[chat] data ready mongo=%s redis=%s", mongoURI, redisAddr)
	return nil
}

// SetupPusher 框架注入推送器（实现 backend.PushAware）
func (h *ChatHandler) SetupPusher(p *backend.Pusher) {
	h.pusher = p
	log.Printf("[chat] pusher ready")
}

// Handle 按协议号分发（playerID 由 gate 会话绑定提供，已认证）
func (h *ChatHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	fn, ok := h.handlers[cmd]
	if !ok {
		return nil, fmt.Errorf("chat: unknown cmd %d", cmd)
	}
	log.Printf("[chat] dispatch cmd=%d player=%d body_len=%d", cmd, playerID, len(body))
	return fn(ctx, playerID, body)
}

// ============ 房间管理 ============

// addToRoom 玩家加入房间（原房间自动退出）
func (h *ChatHandler) addToRoom(playerID, roomID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.playerRoom[playerID]; ok && old != roomID {
		if m := h.rooms[old]; m != nil {
			delete(m, playerID)
			if len(m) == 0 {
				delete(h.rooms, old)
			}
		}
	}
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[int64]struct{})
	}
	h.rooms[roomID][playerID] = struct{}{}
	h.playerRoom[playerID] = roomID
}

// roomMembers 取房间玩家集合副本
func (h *ChatHandler) roomMembers(roomID int64) map[int64]struct{} {
	h.mu.RLock()
	defer h.mu.RUnlock()
	m := h.rooms[roomID]
	if m == nil {
		return nil
	}
	cp := make(map[int64]struct{}, len(m))
	for k := range m {
		cp[k] = struct{}{}
	}
	return cp
}

// roomCount 取房间人数
func (h *ChatHandler) roomCount(roomID int64) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[roomID])
}

// ============ 协议处理 ============

// join cmd=2：加入房间
func (h *ChatHandler) join(ctx context.Context, playerID int64, body []byte) ([]byte, error) {
	var req chatv1.ChatJoinReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("chat: bad join body: %w", err)
	}
	if req.RoomId == 0 {
		req.RoomId = 1
	}
	h.addToRoom(playerID, req.RoomId)
	resp := &chatv1.ChatJoinResp{
		Code:    chatv1.ChatJoinResp_SUCCESS,
		Msg:     "join ok",
		RoomId:  req.RoomId,
		Members: int32(h.roomCount(req.RoomId)),
	}
	return proto.Marshal(resp)
}

// send cmd=1：发消息并广播给同房间其他在线玩家
func (h *ChatHandler) send(ctx context.Context, playerID int64, body []byte) ([]byte, error) {
	var req chatv1.ChatSendReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("chat: bad send body: %w", err)
	}
	if req.RoomId == 0 {
		req.RoomId = 1
	}
	h.addToRoom(playerID, req.RoomId)

	// 玩家名：读玩家档案（luoan-data，Redis 缓存优先）
	name := fmt.Sprintf("player-%d", playerID)
	if p, err := h.players.Get(ctx, playerID); err == nil {
		name = p.Name
	}

	// 广播给同房间其他玩家（后端主动推送：chat -> gate -> 目标 WS 连接）
	pushBody, _ := proto.Marshal(&chatv1.ChatPushMsg{
		RoomId:   req.RoomId,
		PlayerId: playerID,
		Name:     name,
		Text:     req.Text,
	})
	others := 0
	for pid := range h.roomMembers(req.RoomId) {
		if pid == playerID {
			continue
		}
		ctx2, cancel := backend.PushCtx()
		if err := h.pusher.Push(ctx2, pid, uint32(pb.MsgType_MSG_TYPE_NOTIFY), CmdChatSend, pushBody); err != nil {
			log.Printf("[chat] push to %d failed: %v", pid, err)
		} else {
			others++
		}
		cancel()
	}
	log.Printf("[chat] room=%d player=%d(%s) msg=%q broadcast to %d others", req.RoomId, playerID, name, req.Text, others)

	resp := &chatv1.ChatSendResp{Code: chatv1.ChatSendResp_SUCCESS, Msg: "broadcast ok", RoomId: req.RoomId}
	return proto.Marshal(resp)
}
