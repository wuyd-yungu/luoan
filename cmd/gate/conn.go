package main

import (
	"log"

	"luoan/api/proto/pb"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

type Connection struct {
	ws       *websocket.Conn
	server   *Server
	playerId int64
}

func NewConnection(ws *websocket.Conn, srv *Server) *Connection {
	return &Connection{
		ws:     ws,
		server: srv,
	}
}

func (c *Connection) ReadLoop() {
	defer c.Close()
	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			log.Printf("read msg err: %v", err)
			return
		}
		var pkt pb.GateClientMsg
		err = proto.Unmarshal(data, &pkt)
		if err != nil {
			log.Printf("unmarshal proto err: %v", err)
			continue
		}
		c.onRecvPacket(&pkt)
	}
}

func (c *Connection) WriteMsg(pkt *pb.GateClientMsg) error {
	data, err := proto.Marshal(pkt)
	if err != nil {
		return err
	}
	return c.ws.WriteMessage(websocket.BinaryMessage, data)
}

func (c *Connection) Close() {
	_ = c.ws.Close()
	if c.playerId != 0 {
		c.server.RemovePlayerConn(c.playerId)
	}
}

func (c *Connection) onRecvPacket(pkt *pb.GateClientMsg) {
	if pkt.PlayerId != 0 && c.playerId == 0 {
		c.playerId = pkt.PlayerId
		c.server.BindPlayerConn(c.playerId, c)
	}

	switch pkt.MsgType {
	case pb.MSG_TYPE_PING:
		pong := &pb.GateClientMsg{
			Version:  pkt.Version,
			Seq:      pkt.Seq,
			MsgType:  pb.MSG_TYPE_PONG,
			PlayerId: pkt.PlayerId,
		}
		_ = c.WriteMsg(pong)
	case pb.MSG_TYPE_TO_SERVICE:
		log.Printf("recv client msg, targetServer=%v player=%d seq=%s", pkt.TargetServer, pkt.PlayerId, pkt.Seq)
	default:
		log.Printf("unknown msg type:%v", pkt.MsgType)
	}
}
