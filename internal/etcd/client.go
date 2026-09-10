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
