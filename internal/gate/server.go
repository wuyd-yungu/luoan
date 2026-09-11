// Package gate 网关服务：客户端唯一入口，负责长连接、认证与消息路由。
//
// 职责边界（无业务逻辑）：
//   - WS 长连接：连接管理（server.go）、会话读循环（ws_handler.go）
//   - 认证：JWT 本地校验（internal/token），通过后以 token 内 player_id 绑定连接
//   - 路由：心跳回包、按 target_server 粘性转发后端（router.go），gRPC 转发实现（forwarder.go）
//   - 推送：接收后端主动推送并下发玩家（push_server.go）
//   - 配置：LoadConfig（config.go）
package gate

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	pb "luoan/api/gate/v1"

	"luoan/internal/token"

	"github.com/gorilla/websocket"
)

// Server WS 网关：连接管理 + 认证 + 消息分发
type Server struct {
	addr       string
	authSecret string
	upgrader   websocket.Upgrader
	conns      map[int64]ClientSession // playerId -> session
	mu         sync.RWMutex
	httpSrv    *http.Server
	router     *Router
}

// NewServer 创建网关；router 提供路由能力（通常为 Router 实例）
func NewServer(addr, authSecret string, router *Router) *Server {
	mux := http.NewServeMux()
	s := &Server{
		addr:       addr,
		authSecret: authSecret,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     func(r *http.Request) bool { return true }, // 开发默认放行；生产建议按域名/来源校验
		},
		conns:  make(map[int64]ClientSession),
		router: router,
		httpSrv: &http.Server{
			Addr:    addr,
			Handler: mux,
		},
	}
	mux.HandleFunc("/ws", s.onWsConnect)
	return s
}

// Start 启动 WS 服务：先同步绑定端口（失败立即返回 error），再异步 Serve。
func (s *Server) Start() error {
	lis, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen %s failed: %w", s.addr, err)
	}
	go func() {
		log.Printf("ws server listen %s", s.addr)
		if err := s.httpSrv.Serve(lis); err != nil && err != http.ErrServerClosed {
			log.Printf("listen serve error: %v", err)
		}
	}()
	return nil
}

func (s *Server) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := s.httpSrv.Shutdown(ctx)
	if err != nil {
		return err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
	log.Println("all ws connections closed")
	return nil
}

func (s *Server) onWsConnect(w http.ResponseWriter, r *http.Request) {
	wsConn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade ws err: %v", err)
		return
	}
	sess := NewWSClientSession(wsConn)
	go HandleConn(sess, s, s.onSessionClose)
}

// HandleMessage 实现 MessageHandler：认证 → 绑定玩家 → 交给 Router
func (s *Server) HandleMessage(sess ClientSession, pkt *pb.GateClientMsg) {
	if pkt.Token != "" {
		// 带 token 的消息：本地校验签名与有效期，据此决定长连接是否有效
		pl, err := token.Verify(s.authSecret, pkt.Token)
		if err != nil {
			log.Printf("auth failed: %v player=%d seq=%s", err, sess.PlayerID(), pkt.Seq)
			_ = sess.WriteMsg(&pb.GateClientMsg{
				Seq:       pkt.Seq,
				MsgType:   pb.MsgType_MSG_TYPE_RESP,
				PlayerId:  sess.PlayerID(),
				ErrorCode: ErrCodeAuthFailed,
			})
			_ = sess.Close()
			return
		}
		// 以 token 解析出的 player_id 为准，不信任客户端传值
		if sess.PlayerID() != pl.PlayerID {
			sess.BindPlayer(pl.PlayerID)
			s.BindPlayerConn(pl.PlayerID, sess)
		}
	} else if pkt.MsgType == pb.MsgType_MSG_TYPE_REQ &&
		pkt.TargetServer != pb.ServerType_SERVER_TYPE_LOGIN &&
		sess.PlayerID() == 0 {
		// 未认证且不是登录请求：拒绝并断联（仅放行登录与心跳）
		log.Printf("unauthorized msg rejected player=%d seq=%s", sess.PlayerID(), pkt.Seq)
		_ = sess.WriteMsg(&pb.GateClientMsg{
			Seq:       pkt.Seq,
			MsgType:   pb.MsgType_MSG_TYPE_RESP,
			PlayerId:  sess.PlayerID(),
			ErrorCode: ErrCodeAuthFailed,
		})
		_ = sess.Close()
		return
	}

	s.router.HandleMessage(sess, pkt)
}

// onSessionClose 连接断开回调：清理玩家连接映射与服务绑定，
// 并通知各后端服务该玩家下线（回收玩家内存态）。
func (s *Server) onSessionClose(sess ClientSession) {
	if pid := sess.PlayerID(); pid != 0 {
		s.RemovePlayerConn(pid)
		bound := s.router.UnbindPlayer(pid)
		s.router.NotifyKicked(pid, bound)
	}
}

// SendToClient 向指定玩家下发消息（后端主动推送场景使用）
func (s *Server) SendToClient(playerId int64, msg *pb.GateClientMsg) error {
	s.mu.RLock()
	c, ok := s.conns[playerId]
	s.mu.RUnlock()
	if !ok {
		return nil
	}
	return c.WriteMsg(msg)
}

func (s *Server) BindPlayerConn(playerId int64, c ClientSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns[playerId] = c
	log.Printf("player %d bind connection", playerId)
}

func (s *Server) RemovePlayerConn(playerId int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, playerId)
	log.Printf("player %d connection removed", playerId)
}
