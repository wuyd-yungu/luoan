package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"luoan/internal/etcd"
)

// EtcdRegistry 服务注册器，复用外部 etcd client
type EtcdRegistry struct {
	client     *clientv3.Client
	env        string
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	leaseID    clientv3.LeaseID
	serviceKey string
	instance   *etcd.ServiceInstance
	registered bool
}

func NewEtcdRegistry(rawCli *clientv3.Client, env string) *EtcdRegistry {
	ctx, cancel := context.WithCancel(context.Background())
	return &EtcdRegistry{
		client: rawCli,
		env:    env,
		ctx:    ctx,
		cancel: cancel,
	}
}

// Register 注册服务实例，ttl 单位秒，推荐 15~30
func (r *EtcdRegistry) Register(ins *etcd.ServiceInstance, ttl int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.registered {
		return errors.New("already registered")
	}
	if ttl < 5 {
		return errors.New("ttl must >=5s")
	}
	if ins.InstanceID == "" || ins.ServiceName == "" || ins.Addr == "" {
		return errors.New("instance info missing")
	}

	r.serviceKey = fmt.Sprintf("/micro/%s/services/%s/%s", r.env, ins.ServiceName, ins.InstanceID)
	r.instance = ins

	if err := r.doRegister(ttl); err != nil {
		return err
	}

	r.registered = true
	log.Printf("[registry] register success, key=%s addr=%s ttl=%d", r.serviceKey, ins.Addr, ttl)
	go r.keepAliveLoop(ttl)
	return nil
}

// doRegister 底层注册：Grant + Put，不启动协程（供 Register 和重注册共用）
func (r *EtcdRegistry) doRegister(ttl int64) error {
	// 创建租约
	leaseResp, err := r.client.Grant(r.ctx, ttl)
	if err != nil {
		return fmt.Errorf("grant lease err: %w", err)
	}
	r.leaseID = leaseResp.ID

	val, err := json.Marshal(r.instance)
	if err != nil {
		_, _ = r.client.Revoke(r.ctx, r.leaseID)
		return fmt.Errorf("marshal instance err: %w", err)
	}

	pCtx, pCancel := context.WithTimeout(r.ctx, 3*time.Second)
	defer pCancel()
	_, err = r.client.Put(pCtx, r.serviceKey, string(val), clientv3.WithLease(r.leaseID))
	if err != nil {
		_, _ = r.client.Revoke(r.ctx, r.leaseID)
		return fmt.Errorf("put service key err: %w", err)
	}
	return nil
}

// keepAliveLoop 续租循环，断线自动重注册（复用当前协程，不递归新开）
func (r *EtcdRegistry) keepAliveLoop(ttl int64) {
	retryDelay := time.Second
	for {
		select {
		case <-r.ctx.Done():
			log.Println("[registry] keepAlive loop exit, ctx canceled")
			return
		default:
		}

		ch, err := r.client.KeepAlive(r.ctx, r.leaseID)
		if err != nil {
			log.Printf("[registry] keepAlive create channel failed, retry after %v err=%v", retryDelay, err)
			time.Sleep(retryDelay)
			continue
		}

		aliveOk := r.listenKeepAliveChan(ch)
		if !aliveOk {
			log.Printf("[registry] lease disconnected, try re-register")
			r.mu.Lock()
			r.registered = false
			r.mu.Unlock()

			if err := r.doRegister(ttl); err != nil {
				log.Printf("[registry] re-register failed: %v, retry after %v", err, retryDelay)
				time.Sleep(retryDelay)
				continue
			}
			r.mu.Lock()
			r.registered = true
			r.mu.Unlock()
			log.Printf("[registry] re-register success key=%s", r.serviceKey)
		}
	}
}

func (r *EtcdRegistry) listenKeepAliveChan(ch <-chan *clientv3.LeaseKeepAliveResponse) bool {
	for {
		select {
		case <-r.ctx.Done():
			return true
		case _, ok := <-ch:
			if !ok {
				return false
			}
			// 正常续租，不打日志避免刷屏
		}
	}
}

// UnRegister 主动注销服务
func (r *EtcdRegistry) UnRegister() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.registered {
		return nil
	}

	revokeCtx, revokeCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer revokeCancel()
	_, err := r.client.Revoke(revokeCtx, r.leaseID)
	if err != nil {
		log.Printf("[registry] revoke lease warn: %v", err)
	}

	delCtx, delCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer delCancel()
	_, _ = r.client.Delete(delCtx, r.serviceKey)

	r.registered = false
	log.Printf("[registry] unregister ok key=%s", r.serviceKey)
	return nil
}

// Close 关闭注册器，停止续租，【不关闭底层 etcd client】
func (r *EtcdRegistry) Close() {
	_ = r.UnRegister()
	r.cancel()
	log.Println("[registry] registry closed")
}
