package gate

import (
	"fmt"
	"time"

	pb "luoan/api/gate/v1"

	"github.com/spf13/viper"
)

// Config gate 网关配置（由 cmd/gate 从 yaml 加载）
type Config struct {
	WSAddr          string
	PushAddr        string
	EtcdAddr        string
	Env             string
	AuthSecret      string
	ForwardDefault  time.Duration
	ForwardTimeouts map[pb.ServerType]time.Duration // 按服务类型分级转发超时
}

// LoadConfig 从 yaml 加载 gate 配置；解析失败返回 error（不直接退出进程）
func LoadConfig(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("load gate config failed: %w", err)
	}

	cfg := &Config{
		WSAddr:          v.GetString("ws.addr"),
		PushAddr:        v.GetString("push.addr"),
		EtcdAddr:        v.GetString("etcd.addr"),
		Env:             v.GetString("etcd.env"),
		AuthSecret:      v.GetString("auth.secret"),
		ForwardDefault:  v.GetDuration("forward.timeout"),
		ForwardTimeouts: make(map[pb.ServerType]time.Duration),
	}
	if cfg.WSAddr == "" || cfg.PushAddr == "" || cfg.EtcdAddr == "" || cfg.AuthSecret == "" {
		return nil, fmt.Errorf("gate config missing ws.addr/push.addr/etcd.addr/auth.secret")
	}
	if cfg.ForwardDefault <= 0 {
		cfg.ForwardDefault = 3 * time.Second
	}
	for name, val := range v.GetStringMap("forward.timeouts") {
		d, err := time.ParseDuration(fmt.Sprint(val))
		if err != nil {
			continue // 忽略非法超时配置
		}
		if st, ok := serverTypeByName(name); ok {
			cfg.ForwardTimeouts[st] = d
		}
	}
	return cfg, nil
}

// serverTypeByName 配置键名（小写）-> ServerType 枚举
func serverTypeByName(name string) (pb.ServerType, bool) {
	switch name {
	case "login":
		return pb.ServerType_SERVER_TYPE_LOGIN, true
	case "logic":
		return pb.ServerType_SERVER_TYPE_LOGIC, true
	case "chat":
		return pb.ServerType_SERVER_TYPE_CHAT, true
	case "battle":
		return pb.ServerType_SERVER_TYPE_BATTLE, true
	default:
		return 0, false
	}
}
