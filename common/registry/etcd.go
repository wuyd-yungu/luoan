package registry

import (
	"context"
	"fmt"
	"go.etcd.io/etcd/client/v3"
	"log"
	"time"
)

type EtcdRegistry struct {
	client     *clientv3.Client
	leaseID    clientv3.LeaseID
	serviceKey string
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewEtcdRegistry(etcdAddr string) (*EtcdRegistry, error) {
	ctx, cancel := context.WithCancel(context.Background())
	client, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{etcdAddr},
		DialTimeout: 3 * time.Second,
		Context:     ctx,
	})
	if err != nil {
		cancel()
		return nil, err
	}
	return &EtcdRegistry{
		client: client,
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

func (r *EtcdRegistry) Register(serviceName, serviceAddr string, ttl int64) error {
	// 1. 创建租约
	resp, err := r.client.Grant(r.ctx, ttl)
	if err != nil {
		return err
	}
	r.leaseID = resp.ID

	// 2. 注册服务
	r.serviceKey = fmt.Sprintf("/services/%s/%s", serviceName, serviceAddr)
	_, err = r.client.Put(r.ctx, r.serviceKey, serviceAddr, clientv3.WithLease(r.leaseID))
	if err != nil {
		return err
	}

	// 3. 启动续租（关键修复：使用长上下文）
	ch, err := r.client.KeepAlive(r.ctx, r.leaseID)
	if err != nil {
		return err
	}

	// 续租协程（修复：无限监听 + 不退出）
	go func() {
		log.Println("etcd 续租协程已启动")
		for {
			select {
			case <-r.ctx.Done():
				log.Println("etcd 注册中心已关闭")
				return
			case _, ok := <-ch:
				if !ok {
					// 通道关闭 = 续租失败
					log.Println("etcd 续租断开，服务已下线")
					return
				}
				// 续租成功，不打印日志避免刷屏
			}
		}
	}()

	log.Printf("服务注册成功：%s，地址：%s\n", serviceName, serviceAddr)
	return nil
}

func (r *EtcdRegistry) UnRegister() error {
	_, err := r.client.Delete(r.ctx, r.serviceKey)
	return err
}

func (r *EtcdRegistry) Close() {
	r.cancel()
	_ = r.client.Close()
}
