package gate

import (
	"context"
	"log"
	"sync"

	pb "luoan/api/gate/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// GrpcForwarder gRPC 转发实现：按实例地址缓存 ClientConn 复用连接。
// 实例选择由 Router 负责（粘性路由），本类只负责"发给哪个地址"。
// 重连策略：grpc ClientConn 自身带 backoff 自动重连（连接恢复后复用）；
// 当调用返回连接类错误时，将缓存连接剔除关闭，下次转发重新建立，避免持续命中坏连接。
type GrpcForwarder struct {
	mu    sync.Mutex
	conns map[string]*grpc.ClientConn // addr -> conn
}

func NewGrpcForwarder() *GrpcForwarder {
	return &GrpcForwarder{
		conns: make(map[string]*grpc.ClientConn),
	}
}

// ForwardTo 向指定实例地址转发（复用连接），调用 GateService.Forward
func (f *GrpcForwarder) ForwardTo(ctx context.Context, addr string, req *pb.GateToBackend) (*pb.BackendToGate, error) {
	conn, err := f.connFor(addr)
	if err != nil {
		return nil, err
	}
	resp, err := pb.NewGateServiceClient(conn).Forward(ctx, req)
	if err != nil {
		// 连接类错误：剔除坏连接，下次转发重建
		if isConnErr(err) {
			f.evict(addr)
		}
		return nil, err
	}
	return resp, nil
}

// connFor 按地址取复用连接，不存在则新建
func (f *GrpcForwarder) connFor(addr string) (*grpc.ClientConn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.conns[addr]; ok {
		return c, nil
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	f.conns[addr] = conn
	return conn, nil
}

// evict 剔除并关闭指定地址的缓存连接
func (f *GrpcForwarder) evict(addr string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.conns[addr]; ok {
		_ = c.Close()
		delete(f.conns, addr)
		log.Printf("[forwarder] evict broken conn addr=%s", addr)
	}
}

// Close 关闭全部缓存连接
func (f *GrpcForwarder) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for addr, c := range f.conns {
		_ = c.Close()
		delete(f.conns, addr)
	}
}

// KickPlayer 通知后端服务该玩家已断线（复用连接），触发后端回收玩家内存态。
// 失败仅记日志：断线清理不阻塞、不重试（后端侧还会由登录/超时兜底）。
func (f *GrpcForwarder) KickPlayer(ctx context.Context, addr string, playerID int64) {
	conn, err := f.connFor(addr)
	if err != nil {
		log.Printf("[forwarder] kick conn %s: %v", addr, err)
		return
	}
	if _, err := pb.NewGateServiceClient(conn).KickPlayer(ctx, &pb.KickPlayerReq{PlayerId: playerID}); err != nil {
		log.Printf("[forwarder] kick player=%d via %s failed: %v", playerID, addr, err)
	}
}

// isConnErr 判断是否为连接类错误（触发连接剔除）
func isConnErr(err error) bool {
	if err == nil {
		return false
	}
	switch status.Code(err) {
	case codes.Unavailable, codes.Internal, codes.DeadlineExceeded:
		return true
	}
	return false
}
