package gate

import (
	pb "luoan/api/gate/v1"
)

// ClientSession 客户端会话抽象：gate 与单个客户端连接的交互面
type ClientSession interface {
	// ReadMsg 读取一条客户端消息
	ReadMsg() (*pb.GateClientMsg, error)
	// WriteMsg 下发一条消息给客户端
	WriteMsg(pkt *pb.GateClientMsg) error
	// Close 关闭会话
	Close() error
	// PlayerID 当前绑定的玩家 ID，0 表示未绑定
	PlayerID() int64
	// BindPlayer 绑定玩家 ID（登录后调用）
	BindPlayer(playerID int64)
}
