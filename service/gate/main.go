package main

import (
	"fmt"
	"github.com/spf13/viper"
	"log"
	"luoan/common/registry"
)

func main() {
	// 1. 加载配置
	v := viper.New()
	v.SetConfigName("gate")
	v.SetConfigType("yaml")
	v.AddConfigPath("./service/gate/config")
	if err := v.ReadInConfig(); err != nil {
		log.Fatal("gate配置加载失败：", err)
	}

	log.Println(v.GetString("tcp_port"))

	etcdAddr := v.GetString("etcd.addr")
	reg, err := registry.NewEtcdRegistry(etcdAddr)
	if err != nil {
		log.Fatal("etcd连接失败：", err)
	}
	defer reg.Close()

	serviceAddr := fmt.Sprintf("0.0.0.0:%d", v.GetInt("grpc_port"))

	// 4. 注册gate服务到etcd（10秒租约）
	err = reg.Register("gate", serviceAddr, 10)
	if err != nil {
		log.Fatal("gate服务注册失败：", err)
	}

	log.Println("Gate服务启动成功，已接入etcd注册中心")

	select {}
}
