package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"luoan/internal/etcd"
)

type EtcdDiscovery struct {
	client     *clientv3.Client
	env        string
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.RWMutex
	serviceMap map[string]map[string]*etcd.ServiceInstance // serviceName -> instanceId -> instance
}

func NewEtcdDiscovery(rawCli *clientv3.Client, env string) *EtcdDiscovery {
	ctx, cancel := context.WithCancel(context.Background())
	return &EtcdDiscovery{
		client:     rawCli,
		env:        env,
		ctx:        ctx,
		cancel:     cancel,
		serviceMap: make(map[string]map[string]*etcd.ServiceInstance),
	}
}

// WatchService 监听指定服务：拉取初始实例 + 开启 watch
func (d *EtcdDiscovery) WatchService(serviceName string) error {
	prefix := fmt.Sprintf("/micro/%s/services/%s/", d.env, serviceName)

	// 初始化内存 map
	d.mu.Lock()
	if _, ok := d.serviceMap[serviceName]; !ok {
		d.serviceMap[serviceName] = make(map[string]*etcd.ServiceInstance)
	}
	instMap := d.serviceMap[serviceName]
	for k := range instMap {
		delete(instMap, k)
	}
	d.mu.Unlock()

	// 1. 一次性拉取全部实例
	getCtx, getCancel := context.WithTimeout(d.ctx, 3*time.Second)
	resp, err := d.client.Get(getCtx, prefix, clientv3.WithPrefix())
	getCancel()
	if err != nil {
		return fmt.Errorf("get service prefix failed: %w", err)
	}

	for _, kv := range resp.Kvs {
		var ins etcd.ServiceInstance
		if err := json.Unmarshal(kv.Value, &ins); err != nil {
			log.Printf("[discovery] unmarshal instance failed key=%s err=%v", string(kv.Key), err)
			continue
		}
		d.mu.Lock()
		instMap[ins.InstanceID] = &ins
		d.mu.Unlock()
	}
	log.Printf("[discovery] init service=%s, instance count=%d", serviceName, len(resp.Kvs))

	// 2. 启动 watch 协程
	go d.watchLoop(prefix, serviceName)
	return nil
}

func (d *EtcdDiscovery) watchLoop(prefix, serviceName string) {
	retryDelay := time.Second
	for {
		select {
		case <-d.ctx.Done():
			log.Printf("[discovery] watch loop exit service=%s", serviceName)
			return
		default:
		}

		watchChan := d.client.Watch(d.ctx, prefix, clientv3.WithPrefix())
		ok := d.handleWatchEvent(watchChan, serviceName)
		if !ok {
			log.Printf("[discovery] watch disconnected service=%s retry after %v", serviceName, retryDelay)
			time.Sleep(retryDelay)
		}
	}
}

func (d *EtcdDiscovery) handleWatchEvent(watchChan clientv3.WatchChan, serviceName string) bool {
	for wResp := range watchChan {
		if wResp.Err() != nil {
			log.Printf("[discovery] watch error service=%s err=%v", serviceName, wResp.Err())
			return false
		}
		for _, ev := range wResp.Events {
			var ins etcd.ServiceInstance
			switch ev.Type {
			case clientv3.EventTypePut:
				if err := json.Unmarshal(ev.Kv.Value, &ins); err != nil {
					log.Printf("[discovery] put unmarshal fail key=%s err=%v", string(ev.Kv.Key), err)
					continue
				}
				d.mu.Lock()
				d.serviceMap[serviceName][ins.InstanceID] = &ins
				d.mu.Unlock()
				log.Printf("[discovery] instance online service=%s id=%s addr=%s", serviceName, ins.InstanceID, ins.Addr)
			case clientv3.EventTypeDelete:
				instanceID := string(ev.Kv.Key)[len(fmt.Sprintf("/micro/%s/services/%s/", d.env, serviceName)):]
				d.mu.Lock()
				delete(d.serviceMap[serviceName], instanceID)
				d.mu.Unlock()
				log.Printf("[discovery] instance offline service=%s id=%s", serviceName, instanceID)
			}
		}
	}
	return false
}

// SelectOne 权重随机负载均衡，过滤非 online 节点
func (d *EtcdDiscovery) SelectOne(serviceName string) (*etcd.ServiceInstance, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	instMap, exist := d.serviceMap[serviceName]
	if !exist || len(instMap) == 0 {
		return nil, errors.New("no available instances for " + serviceName)
	}

	var list []*etcd.ServiceInstance
	totalWeight := 0
	for _, ins := range instMap {
		if ins.Status != "online" {
			continue
		}
		list = append(list, ins)
		totalWeight += ins.Weight
	}
	if len(list) == 0 {
		return nil, errors.New("all instance is maintain")
	}

	r := rand.Intn(totalWeight)
	var cur int
	for _, item := range list {
		cur += item.Weight
		if r < cur {
			return item, nil
		}
	}
	return list[0], nil
}

// ListAll 获取某服务全部实例（只读）
func (d *EtcdDiscovery) ListAll(serviceName string) ([]*etcd.ServiceInstance, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	instMap, ok := d.serviceMap[serviceName]
	if !ok {
		return nil, errors.New("service not watched")
	}
	res := make([]*etcd.ServiceInstance, 0, len(instMap))
	for _, v := range instMap {
		res = append(res, v)
	}
	return res, nil
}

// Close 停止所有 watch，【不关闭底层 etcd client】
func (d *EtcdDiscovery) Close() {
	d.cancel()
	log.Println("[discovery] discovery closed")
}
