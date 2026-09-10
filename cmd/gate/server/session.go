package server

type ClientSession interface {
	ReadMsg() (*.GateClientPacket, error)
	WriteMsg(pkt *server_type.GateClientPacket) error
	Close() error
	PlayerID() uint64
}
