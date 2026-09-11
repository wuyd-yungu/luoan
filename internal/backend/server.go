// Package backend 后端服务框架：实现 GateService，接入 gate 转发链路。
//
// 新增一个后端服务只需：
//  1. 实现 Handler 接口（ServiceName + Handle）
//  2. 提供 configs/{name}/{name}.yaml 配置
//  3. 入口一行 backend.New(h).Run(configPath)
//
// etcd 注册、gRPC 服务、消息编解码、优雅退出全部由框架完成。
package backend

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "luoan/api/gate/v1"
	"luoan/internal/etcd"
	"luoan/internal/etcd/discovery"
	"luoan/internal/etcd/registry"

	"github.com/spf13/viper"
	"google.golang.org/grpc"
)

// 错误码约定（与 gate 侧一致）：
// 0 成功；1-99 网关层错误；>=100 后端业务错误
const (
	// ErrCodeBackendInternal 后端处理失败（Handle 返回 error）
	ErrCodeBackendInternal = 100
)

// Handler 后端业务处理器：实现该接口即可接入 gate 转发链路。
// 新增一个后端服务 = 实现 Handler + 提供配置，其余由框架完成。
type Handler interface {
	// ServiceName 服务名：注册到 etcd 的键，gate 按 target_server 路由到它
	ServiceName() string
	// Handle 处理一条由 gate 转发来的客户端消息，返回业务回包体。
	// cmd 是协议号（帧头透传，由业务层定义含义），body 为业务消息体。
	Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error)
}

// ConfigAware 可选接口：Handler 需要读取自己的 yaml 配置时实现，
// 框架在启动时把已加载的 viper 实例传给它；返回 error 时框架中止启动。
type ConfigAware interface {
	Configure(v *viper.Viper) error
}

// KickAware 可选接口：Handler 需要感知玩家断线（回收内存态）时实现。
// gate 检测到客户端断开会调用 KickPlayer 通知后端；未实现的服务（如无状态
// 的 chat/battle）由框架直接返回成功，无需处理。
type KickAware interface {
	KickPlayer(ctx context.Context, playerID int64)
}

// Server 后端服务框架：包装 gRPC 服务 + etcd 注册 + 优雅退出
type Server struct {
	handler Handler
	srv     *grpc.Server
	pb.UnimplementedGateServiceServer
}

func New(handler Handler) *Server {
	return &Server{handler: handler}
}

// Run 加载配置并启动服务，阻塞直到 gRPC 服务退出；configPath 指向 yaml 配置文件
func (s *Server) Run(configPath string) error {
	cfg, v, err := s.loadConfig(configPath)
	if err != nil {
		return err
	}

	// 业务 Handler 自定义配置回调
	if ca, ok := s.handler.(ConfigAware); ok {
		if err := ca.Configure(v); err != nil {
			return fmt.Errorf("configure %s failed: %w", s.handler.ServiceName(), err)
		}
	}

	// 1. 连接 etcd
	etcdCli, err := etcd.New(etcd.WithEndpoints([]string{cfg.ETCDAddr}))
	if err != nil {
		return fmt.Errorf("connect etcd failed: %w", err)
	}
	defer etcdCli.Close()

	// 2. 注册服务实例
	reg := registry.NewEtcdRegistry(etcdCli.GetRawClient(), cfg.Env)
	defer reg.Close()
	instanceID := fmt.Sprintf("%s-%d", s.handler.ServiceName(), os.Getpid())
	if err := reg.Register(&etcd.ServiceInstance{
		InstanceID:  instanceID,
		ServiceName: s.handler.ServiceName(),
		Addr:        cfg.RegisterAddr,
		Weight:      1,
		Status:      "online",
	}, cfg.TTL); err != nil {
		return fmt.Errorf("register %s failed: %w", s.handler.ServiceName(), err)
	}

	// 3. 建立到 gate 的推送通道（Handler 实现 PushAware 时注入 Pusher）
	disc := discovery.NewEtcdDiscovery(etcdCli.GetRawClient(), cfg.Env)
	defer disc.Close()
	pusher := EnsurePusher(s.handler, disc)
	defer pusher.Close()

	// 4. 启动 gRPC 服务
	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen %s failed: %w", cfg.GRPCAddr, err)
	}
	s.srv = grpc.NewServer()
	pb.RegisterGateServiceServer(s.srv, s)
	log.Printf("[%s] backend started, grpc listen %s, registered as %s@%s",
		s.handler.ServiceName(), cfg.GRPCAddr, s.handler.ServiceName(), cfg.RegisterAddr)

	// 4. 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-quit
		log.Printf("[%s] shutdown ...", s.handler.ServiceName())
		s.srv.GracefulStop()
	}()
	return s.srv.Serve(lis)
}

// KickPlayer 实现 GateService：gate 断连通知，转发给业务 Handler（若实现 KickAware）。
// 异步语义：返回成功即表示已受理（玩家回收在玩家线程上执行），gate 无需等待。
func (s *Server) KickPlayer(ctx context.Context, req *pb.KickPlayerReq) (*pb.KickPlayerResp, error) {
	if ka, ok := s.handler.(KickAware); ok {
		ka.KickPlayer(ctx, req.PlayerId)
	}
	return &pb.KickPlayerResp{ErrorCode: 0}, nil
}

// errorCoder 可选错误接口：Handle 返回的 error 实现 ErrorCode() 时，
// 框架用该码回给客户端；否则使用默认 ErrCodeBackendInternal。
type errorCoder interface {
	ErrorCode() int32
}

// ErrNoReply 哨兵：Handler 已自行推送响应给客户端（p.ToClient），无需框架回包。
// Handler.Handle 成功且响应已推送时返回它，Forward 会返回空回包（gate 侧不下发）。
var ErrNoReply = errors.New("handler replied via push, no reply body")

// Forward 实现 GateService：把消息交给业务 Handler，组装回包
func (s *Server) Forward(ctx context.Context, req *pb.GateToBackend) (*pb.BackendToGate, error) {
	log.Printf("[%s] recv player=%d seq=%s cmd=%d body=%q", s.handler.ServiceName(), req.PlayerId, req.Seq, req.Cmd, req.Body)
	// seq（transId）注入 ctx：业务 Handle 与后续日志/推送全链路可取
	ctx = WithSeq(ctx, req.Seq)
	body, err := s.handler.Handle(ctx, req.PlayerId, req.Cmd, req.Body)
	if errors.Is(err, ErrNoReply) {
		// 已推送：返回空回包（MsgType 标记 + 空 Body/ErrorCode，gate 侧不下发）
		return &pb.BackendToGate{
			Seq:      req.Seq,
			PlayerId: req.PlayerId,
			MsgType:  pb.MsgType_MSG_TYPE_RESP,
		}, nil
	}
	if err != nil {
		log.Printf("[%s] handle err: %v player=%d seq=%s cmd=%d", s.handler.ServiceName(), err, req.PlayerId, req.Seq, req.Cmd)
		code := int32(ErrCodeBackendInternal)
		if ec, ok := err.(errorCoder); ok {
			code = ec.ErrorCode()
		}
		return &pb.BackendToGate{
			Seq:       req.Seq,
			PlayerId:  req.PlayerId,
			MsgType:   pb.MsgType_MSG_TYPE_RESP,
			Cmd:       req.Cmd,
			ErrorCode: code,
		}, nil
	}
	return &pb.BackendToGate{
		Seq:      req.Seq,
		PlayerId: req.PlayerId,
		MsgType:  pb.MsgType_MSG_TYPE_RESP,
		Cmd:      req.Cmd,
		Body:     body,
	}, nil
}

// config 服务配置
type config struct {
	GRPCAddr     string
	RegisterAddr string
	ETCDAddr     string
	Env          string
	TTL          int64
}

// loadConfig 从指定 yaml 文件加载配置
func (s *Server) loadConfig(path string) (*config, *viper.Viper, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, nil, fmt.Errorf("load %s config failed: %w", path, err)
	}
	cfg := &config{
		GRPCAddr:     v.GetString("grpc.addr"),
		RegisterAddr: v.GetString("register.addr"),
		ETCDAddr:     v.GetString("etcd.addr"),
		Env:          v.GetString("etcd.env"),
		TTL:          v.GetInt64("ttl"),
	}
	if cfg.TTL == 0 {
		cfg.TTL = 10
	}
	if cfg.GRPCAddr == "" || cfg.RegisterAddr == "" || cfg.ETCDAddr == "" {
		return nil, nil, fmt.Errorf("%s config missing grpc.addr/register.addr/etcd.addr", s.handler.ServiceName())
	}
	return cfg, v, nil
}
