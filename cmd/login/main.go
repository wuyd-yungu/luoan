package main

import (
	"flag"
	"log"
	"net/http"

	"luoan/internal/backend"
	"luoan/internal/login"

	"github.com/spf13/viper"
)

var configPath = flag.String("config", "configs/login/login.yaml", "config file path")

func main() {
	flag.Parse()

	h := &login.LoginHandler{}

	// 先初始化业务（账号服务等），并启动 HTTP 接口
	v := viper.New()
	v.SetConfigFile(*configPath)
	if err := v.ReadInConfig(); err != nil {
		log.Fatalf("load %s config failed: %v", *configPath, err)
	}
	if err := h.Configure(v); err != nil {
		log.Fatalf("configure login failed: %v", err)
	}

	// 启动 HTTP 登录/注册接口（POST /login、POST /register）
	httpAddr := v.GetString("http.addr")
	if httpAddr != "" {
		go func() {
			log.Printf("[login] http listen %s (POST /login, /register)", httpAddr)
			if err := http.ListenAndServe(httpAddr, h); err != nil {
				log.Fatalf("login http exit: %v", err)
			}
		}()
	}

	// 启动 gRPC 服务（注册 etcd，其他服务可发现/查询）；Configure 幂等，重复调用无副作用
	if err := backend.New(h).Run(*configPath); err != nil {
		log.Fatalf("login server exit: %v", err)
	}
}
