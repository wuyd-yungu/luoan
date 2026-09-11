// Package etcd etcd 基础设施：连接封装、服务注册（registry）、服务发现（discovery）。
//
// 服务注册路径：/micro/{env}/services/{serviceName}/{instanceID}，TTL 租约自动续期，
// 断线自动重注册；服务发现 watch 实例变化并按权重随机选实例（过滤非 online）。
// 连接被 registry/discovery 共享复用（GetRawClient），由调用方统一关闭。
package etcd

import (
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type Client struct {
	raw *clientv3.Client
}

type Option func(cfg *clientv3.Config)

func WithEndpoints(eps []string) Option {
	return func(cfg *clientv3.Config) {
		cfg.Endpoints = eps
	}
}

func WithDialTimeout(d time.Duration) Option {
	return func(cfg *clientv3.Config) {
		cfg.DialTimeout = d
	}
}

func New(opts ...Option) (*Client, error) {
	cfg := clientv3.Config{DialTimeout: 3 * time.Second}
	for _, o := range opts {
		o(&cfg)
	}
	rawCli, err := clientv3.New(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{raw: rawCli}, nil
}

func (c *Client) GetRawClient() *clientv3.Client {
	return c.raw
}

func (c *Client) Close() error {
	return c.raw.Close()
}
