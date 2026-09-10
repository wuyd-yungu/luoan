package etcd

// ServiceInstance 服务实例元信息，registry 与 discovery 共用
type ServiceInstance struct {
	InstanceID  string `json:"instance_id"`
	ServiceName string `json:"service_name"`
	Addr        string `json:"addr"`
	Weight      int    `json:"weight"`
	Status      string `json:"status"` // online / maintain
}
