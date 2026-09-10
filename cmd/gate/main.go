package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "luoan/api/gate/v1"
	"luoan/internal/etcd"
	"luoan/internal/etcd/discovery"
	"luoan/internal/etcd/registry"
	"luoan/internal/gate"

	"github.com/spf13/viper"
	"google.golang.org/grpc"
)

var configPath = flag.String("config", "configs/gate/gate.yaml", "config file path")

type gateConfig struct {
	wsAddr          string
	pushAddr        string
	etcdAddr        string
	env             string
	authSecret      string
	forwardDefault  time.Duration
	forwardTimeouts map[pb.ServerType]time.Duration
}

// loadConfig 加载 gate 配置
func loadConfig(path string) *gateConfig {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		log.Fatalf("load gate config failed: %v", err)
	}

	cfg := &gateConfig{
		wsAddr:          v.GetString("ws.addr"),
		pushAddr:        v.GetString("push.addr"),
		etcdAddr:        v.GetString("etcd.addr"),
		env:             v.GetString("etcd.env"),
		authSecret:      v.GetString("auth.secret"),
		forwardDefault:  v.GetDuration("forward.timeout"),
		forwardTimeouts: make(map[pb.ServerType]time.Duration),
	}
	if cfg.forwardDefault <= 0 {
		cfg.forwardDefault = 3 * time.Second
	}
	for name, val := range v.GetStringMap("forward.timeouts") {
		d, err := time.ParseDuration(fmt.Sprint(val))
		if err != nil {
			log.Printf("ignore bad forward timeout %s=%v", name, val)
			continue
		}
		switch name {
		case "login":
			cfg.forwardTimeouts[pb.ServerType_SERVER_TYPE_LOGIN] = d
		case "logic":
			cfg.forwardTimeouts[pb.ServerType_SERVER_TYPE_LOGIC] = d
		case "chat":
			cfg.forwardTimeouts[pb.ServerType_SERVER_TYPE_CHAT] = d
		case "battle":
			cfg.forwardTimeouts[pb.ServerType_SERVER_TYPE_BATTLE] = d
		}
	}
	return cfg
}

func main() {
	flag.Parse()
	cfg := loadConfig(*configPath)

	// 1. 连接 etcd
	etcdCli, err := etcd.New(etcd.WithEndpoints([]string{cfg.etcdAddr}))
	if err != nil {
		log.Fatalf("connect etcd failed: %v", err)
	}
	defer etcdCli.Close()
	rawCli := etcdCli.GetRawClient()

	// 2. 注册 gate 自身（Addr 用 push 端口，后端据此发现并调用 GatePushService）
	reg := registry.NewEtcdRegistry(rawCli, cfg.env)
	defer reg.Close()
	instanceID := fmt.Sprintf("gate-%d", os.Getpid())
	if err := reg.Register(&etcd.ServiceInstance{
		InstanceID:  instanceID,
		ServiceName: "gate",
		Addr:        cfg.pushAddr,
		Weight:      1,
		Status:      "online",
	}, 10); err != nil {
		log.Fatalf("register gate failed: %v", err)
	}

	// 3. 监听后端服务实例变化
	disc := discovery.NewEtcdDiscovery(rawCli, cfg.env)
	defer disc.Close()
	for _, svc := range []string{"logic", "chat", "battle", "login"} {
		if err := disc.WatchService(svc); err != nil {
			log.Printf("watch service %s failed: %v", svc, err)
		}
	}

	// 4. 启动 WS 网关（gRPC 转发后端）
	forwarder := gate.NewGrpcForwarder()
	defer forwarder.Close()
	router := gate.NewRouter(disc, forwarder, cfg.forwardDefault, cfg.forwardTimeouts)
	svr := gate.NewServer(cfg.wsAddr, cfg.authSecret, router)
	if err := svr.Start(); err != nil {
		log.Fatalf("gate start failed: %v", err)
	}

	// 5. 启动 gRPC Push 服务（后端主动推送入口）
	if cfg.pushAddr == "" {
		log.Fatalf("gate config push.addr missing")
	}
	pushLis, err := net.Listen("tcp", cfg.pushAddr)
	if err != nil {
		log.Fatalf("listen push %s failed: %v", cfg.pushAddr, err)
	}
	pushGrpc := grpc.NewServer()
	pb.RegisterGatePushServiceServer(pushGrpc, gate.NewPushServer(svr))
	go func() {
		log.Printf("gate push grpc listen %s", cfg.pushAddr)
		if err := pushGrpc.Serve(pushLis); err != nil {
			log.Fatalf("gate push serve failed: %v", err)
		}
	}()

	log.Printf("gate server started, ws listen %s, push grpc %s, etcd=%s env=%s, forward_default=%v",
		cfg.wsAddr, cfg.pushAddr, cfg.etcdAddr, cfg.env, cfg.forwardDefault)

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
}
