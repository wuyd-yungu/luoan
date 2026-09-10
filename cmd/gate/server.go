package main

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"luoan/api/proto/pb"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type Server struct {
	addr    string
	conns   map[int64]*Connection
	mu      sync.RWMutex
	httpSrv *http.Server
}

func NewServer(addr string) *Server {
	mux := http.NewServeMux()
	s := &Server{
		addr:  addr,
		conns: make(map[int64]*Connection),
		httpSrv: &http.Server{
			Addr:    addr,
			Handler: mux,
		},
	}
	mux.HandleFunc("/ws", s.onWsConnect)
	return s
}

func (s *Server) Start() error {
	go func() {
		log.Printf("ws server listen %s", s.addr)
		if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen serve error: %v", err)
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
	wsConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade ws err: %v", err)
		return
	}
	conn := NewConnection(wsConn, s)
	go conn.ReadLoop()
}

func (s *Server) SendToClient(playerId int64, msg *pb.GateClientMsg) error {
	s.mu.RLock()
	c, ok := s.conns[playerId]
	s.mu.RUnlock()
	if !ok {
		return nil
	}
	return c.WriteMsg(msg)
}

func (s *Server) BindPlayerConn(playerId int64, c *Connection) {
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
