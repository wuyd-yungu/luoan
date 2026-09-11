// Command gate 网关服务入口。
//
// 职责装配（无业务逻辑）：
//  1. 加载配置（internal/gate.LoadConfig）
//  2. 连接 etcd，注册 gate 自身（push 端口，供后端发现并推送）
//  3. 监听后端服务实例变化（logic/chat/battle/login）
//  4. 启动 WS 网关（认证 + 粘性路由 + gRPC 转发后端）
//  5. 启动 gRPC Push 服务（后端主动推送入口）
//  6. 等待信号优雅退出
package main

import (
	"flag"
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
	"luoan/internal/gate"

	"google.golang.org/grpc"
)

var configPath = flag.String("config", "configs/gate/gate.yaml", "config file path")

func main() {
	flag.Parse()
	cfg, err := gate.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}
	if err := run(cfg); err != nil {
		log.Fatalf("gate server exit: %v", err)
	}
}

func run(cfg *gate.Config) error {
	// 1. 连接 etcd
	etcdCli, err := etcd.New(etcd.WithEndpoints([]string{cfg.EtcdAddr}))
	if err != nil {
		return fmt.Errorf("connect etcd failed: %w", err)
	}
	defer etcdCli.Close()
	rawCli := etcdCli.GetRawClient()

	// 2. 注册 gate 自身（Addr 用 push 端口，后端据此发现并调用 GatePushService）
	reg := registry.NewEtcdRegistry(rawCli, cfg.Env)
	defer reg.Close()
	if err := reg.Register(&etcd.ServiceInstance{
		InstanceID:  fmt.Sprintf("gate-%d", os.Getpid()),
		ServiceName: "gate",
		Addr:        cfg.PushAddr,
		Weight:      1,
		Status:      "online",
	}, 10); err != nil {
		return fmt.Errorf("register gate failed: %w", err)
	}

	// 3. 监听后端服务实例变化
	disc := discovery.NewEtcdDiscovery(rawCli, cfg.Env)
	defer disc.Close()
	for _, svc := range []string{"logic", "chat", "battle", "login"} {
		if err := disc.WatchService(svc); err != nil {
			log.Printf("watch service %s failed: %v", svc, err)
		}
	}

	// 4. 启动 WS 网关（gRPC 转发后端）
	forwarder := gate.NewGrpcForwarder()
	defer forwarder.Close()
	router := gate.NewRouter(disc, forwarder, cfg.ForwardDefault, cfg.ForwardTimeouts)
	svr := gate.NewServer(cfg.WSAddr, cfg.AuthSecret, router)
	if err := svr.Start(); err != nil {
		return fmt.Errorf("gate start failed: %w", err)
	}

	// 5. 启动 gRPC Push 服务（后端主动推送入口）
	pushLis, err := net.Listen("tcp", cfg.PushAddr)
	if err != nil {
		return fmt.Errorf("listen push %s failed: %w", cfg.PushAddr, err)
	}
	pushGrpc := grpc.NewServer()
	pb.RegisterGatePushServiceServer(pushGrpc, gate.NewPushServer(svr))
	go func() {
		log.Printf("gate push grpc listen %s", cfg.PushAddr)
		if err := pushGrpc.Serve(pushLis); err != nil {
			log.Fatalf("gate push serve failed: %v", err)
		}
	}()

	log.Printf("gate server started, ws listen %s, push grpc %s, etcd=%s env=%s, forward_default=%v",
		cfg.WSAddr, cfg.PushAddr, cfg.EtcdAddr, cfg.Env, cfg.ForwardDefault)

	// 6. 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutdown gate server ...")
	pushGrpc.GracefulStop()

	if err := svr.Stop(); err != nil {
		log.Printf("gate stop err: %v", err)
	}
	log.Println("gate server exit success")
	return nil
}
