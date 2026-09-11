package player

import "fmt"

// Login 登录流水线（模板方法模式）：按注册顺序分阶段执行各模块生命周期。
//
//	Phase1 Initing：每个模块 OnInit —— 初始化内存结构
//	Phase2 Loading：每个模块 OnLogin —— 加载玩家数据（DB/配置表）
//
// 完成进入 Ready，此后业务消息才被放行；任一阶段失败进入 Failed 并返回错误。
func (p *Player) Login() error {
	if err := p.transition(StateIniting); err != nil {
		return err
	}
	for _, s := range p.svcOrder {
		if err := s.OnInit(p); err != nil {
			return p.fail(fmt.Errorf("phase init %s: %w", s.Type(), err))
		}
	}

	if err := p.transition(StateLoading); err != nil {
		return err
	}
	for _, s := range p.svcOrder {
		if err := s.OnLogin(p); err != nil {
			return p.fail(fmt.Errorf("phase load %s: %w", s.Type(), err))
		}
	}
	return p.transition(StateReady)
}

// Logout 下线流水线：先全部 OnSave 落库，再全部 OnLogout 清理（幂等）
func (p *Player) Logout() {
	if p.State() == StateLogout {
		return
	}
	for _, s := range p.svcOrder {
		s.OnSave(p)
	}
	for _, s := range p.svcOrder {
		s.OnLogout(p)
	}
	_ = p.transition(StateLogout)
}

// fail 标记登录失败并返回原错误（Initing/Loading -> Failed）
func (p *Player) fail(err error) error {
	_ = p.transition(StateFailed)
	return err
}
