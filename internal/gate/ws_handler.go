package gate

import (
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	pb "luoan/api/gate/v1"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

const (
	writeWait  = 10 * time.Second // 每次写超时
	pongWait   = 60 * time.Second // 读超时：客户端须周期性发心跳
	sendBufLen = 1024             // 发送队列容量
)

// WSClientSession 基于 websocket 的会话实现。
// 写路径：所有消息投递到 send channel，由独立 writer goroutine 串行写出，
// 避免 gorilla/websocket 并发写导致的数据竞争（心跳回包、后端回包可能同时触发写）。
// playerID 用原子变量：读 goroutine 写（BindPlayer），推送 goroutine 并发读（日志/路由）。
type WSClientSession struct {
	conn      *websocket.Conn
	playerID  atomic.Int64
	send      chan []byte
	closed    chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup // 等 writer goroutine 排空发送队列后退出
}

func NewWSClientSession(conn *websocket.Conn) *WSClientSession {
	s := &WSClientSession{
		conn:   conn,
		send:   make(chan []byte, sendBufLen),
		closed: make(chan struct{}),
	}
	s.wg.Add(1)
	go s.writePump()
	return s
}

func (s *WSClientSession) ReadMsg() (*pb.GateClientMsg, error) {
	_ = s.conn.SetReadDeadline(time.Now().Add(pongWait))
	_, data, err := s.conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	var pkt pb.GateClientMsg
	if err := proto.Unmarshal(data, &pkt); err != nil {
		return nil, err
	}
	return &pkt, nil
}

// WriteMsg 投递消息给 writer goroutine；队列满说明客户端消费不过来，直接断开连接
func (s *WSClientSession) WriteMsg(pkt *pb.GateClientMsg) error {
	data, err := proto.Marshal(pkt)
	if err != nil {
		return err
	}
	select {
	case s.send <- data:
		return nil
	default:
		log.Printf("send channel full, close connection player=%d", s.playerID.Load())
		s.Close()
		return errors.New("send channel full")
	}
}

// writePump 串行写循环：收到关闭信号后排空剩余消息再退出
func (s *WSClientSession) writePump() {
	defer s.wg.Done()
	for {
		select {
		case msg, ok := <-s.send:
			if !ok {
				return
			}
			if err := s.writeMsgSync(msg); err != nil {
				log.Printf("write msg err: %v", err)
				return // 写失败直接退出，连接关闭由读循环收尾，避免自锁
			}
		case <-s.closed:
			// 排空已投递的消息（如认证失败的错误码回包）后再退出
			for {
				select {
				case msg := <-s.send:
					if err := s.writeMsgSync(msg); err != nil {
						return
					}
				default:
					return
				}
			}
		}
	}
}

func (s *WSClientSession) writeMsgSync(msg []byte) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return s.conn.WriteMessage(websocket.BinaryMessage, msg)
}

// Close 关闭会话：通知 writer 排空队列并退出，再关闭底层连接
func (s *WSClientSession) Close() error {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.wg.Wait()
	})
	return s.conn.Close()
}

func (s *WSClientSession) PlayerID() int64 {
	return s.playerID.Load()
}

func (s *WSClientSession) BindPlayer(playerID int64) {
	s.playerID.Store(playerID)
}

// MessageHandler 单条消息处理器（由上层 Server 实现）
type MessageHandler interface {
	HandleMessage(sess ClientSession, pkt *pb.GateClientMsg)
}

// HandleConn 单连接读循环：读消息 → 交给 handler；连接断开时回调 onClose
func HandleConn(sess ClientSession, h MessageHandler, onClose func(ClientSession)) {
	defer func() {
		_ = sess.Close()
		if onClose != nil {
			onClose(sess)
		}
	}()
	for {
		pkt, err := sess.ReadMsg()
		if err != nil {
			log.Printf("read msg err: %v", err)
			return
		}
		h.HandleMessage(sess, pkt)
	}
}
