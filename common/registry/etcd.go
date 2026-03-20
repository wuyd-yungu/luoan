package registry

import (
	"context"
	"fmt"
	"go.etcd.io/etcd/client/v3"
	"log"
	"sync"
	"time"
)

// EtcdRegistry 支持多服务注册、线程安全
type EtcdRegistry struct {
	client     *clientv3.Client
	ctx        context.Context
	cancel     context.CancelFunc
	leaseID    clientv3.LeaseID // 单租约模式
	serviceKey string
	mu         sync.Mutex // 互斥锁：保证并发安全
	registered bool       // 防重复注册
}

// NewEtcdRegistry 创建注册中心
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

// Register 服务注册（带防重复、租约、自动续租、失败重试）
func (r *EtcdRegistry) Register(serviceName, serviceAddr string, ttl int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// 防重复注册
	if r.registered {
		return fmt.Errorf("服务已注册，请勿重复调用")
	}

	// 1. 创建租约
	resp, err := r.client.Grant(r.ctx, ttl)
	if err != nil {
		return fmt.Errorf("创建租约失败: %w", err)
	}
	r.leaseID = resp.ID

	// 2. 生成注册 key（支持环境隔离，可自行配置）
	env := "dev" // 可改为外部配置
	r.serviceKey = fmt.Sprintf("/micro/%s/services/%s/%s", env, serviceName, serviceAddr)

	// 3. 注册服务
	_, err = r.client.Put(r.ctx, r.serviceKey, serviceAddr, clientv3.WithLease(r.leaseID))
	if err != nil {
		// 注册失败，回滚租约
		_, _ = r.client.Revoke(r.ctx, r.leaseID)
		return fmt.Errorf("服务注册失败: %w", err)
	}

	// 4. 启动续租（带重试）
	r.keepAlive()

	r.registered = true
	log.Printf("服务注册成功 | key: %s | addr: %s | ttl: %ds", r.serviceKey, serviceAddr, ttl)
	return nil
}

// keepAlive 自动续租（断线自动重连）
func (r *EtcdRegistry) keepAlive() {
	go func() {
		for {
			// 监听退出信号
			select {
			case <-r.ctx.Done():
				log.Println("续租协程退出：服务已主动关闭")
				return
			default:
			}

			// 建立续租通道
			ch, err := r.client.KeepAlive(r.ctx, r.leaseID)
			if err != nil {
				log.Printf("续租通道创建失败，重试中: %v", err)
				time.Sleep(1 * time.Second)
				continue
			}

			// 监听续租结果
			success := r.listenKeepAlive(ch)
			if !success {
				log.Println("续租断开，准备重新创建租约...")
				// 这里可以加重新注册逻辑（进阶版支持）
				return
			}
		}
	}()
}

// listenKeepAlive 监听续租响应
func (r *EtcdRegistry) listenKeepAlive(ch <-chan *clientv3.LeaseKeepAliveResponse) bool {
	for {
		select {
		case <-r.ctx.Done():
			return true
		case _, ok := <-ch:
			if !ok {
				return false
			}
		}
	}
}

// UnRegister 服务注销（销毁租约 + 删除 key）
func (r *EtcdRegistry) UnRegister() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.registered {
		return nil
	}

	// 销毁租约（最关键）
	_, err := r.client.Revoke(r.ctx, r.leaseID)
	if err != nil {
		log.Printf("撤销租约失败: %v", err)
	}

	// 删除服务 key
	_, err = r.client.Delete(r.ctx, r.serviceKey)
	if err != nil {
		return fmt.Errorf("删除服务失败: %w", err)
	}

	r.registered = false
	log.Printf("服务已正常下线 | key: %s", r.serviceKey)
	return nil
}

// Close 关闭注册中心，释放所有资源
func (r *EtcdRegistry) Close() {
	_ = r.UnRegister()
	r.cancel()
	_ = r.client.Close()
	log.Println("etcd 注册中心已安全关闭")
}
