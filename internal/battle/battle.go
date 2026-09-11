// Package battle 战斗服务业务实现。
//
// 协议分发：帧头 cmd 即协议号（CMD_BATTLE_ENTER=1 / CMD_BATTLE_MOVE=2），按注册表分发。
// 战场模型：按 battle_id 分组，同号玩家在同一场；移动同步广播给同场其他玩家
// （后端主动推送：battle -> pusher.Push -> gate -> 目标玩家 WS 长连接）。
package battle

import (
	"context"
	"fmt"
	"log"
	"sync"

	battlev1 "luoan/api/battle/v1"
	pb "luoan/api/gate/v1"
	"luoan/internal/backend"

	"github.com/spf13/viper"
	"google.golang.org/protobuf/proto"
)

// 协议号常量（与 api/proto/battle/v1/battle.proto 的 Cmd 枚举一致）
const (
	CmdBattleEnter = uint32(battlev1.Cmd_CMD_BATTLE_ENTER) // 进入战斗
	CmdBattleMove  = uint32(battlev1.Cmd_CMD_BATTLE_MOVE)  // 移动同步
)

// HandlerFunc 单个协议的处理函数
type HandlerFunc func(ctx context.Context, playerID int64, body []byte) ([]byte, error)

// pos 战场内玩家位置
type pos struct{ X, Y int32 }

// BattleHandler 战斗服务业务处理器
type BattleHandler struct {
	handlers map[uint32]HandlerFunc
	pusher   *backend.Pusher // 后端主动推送（广播给同场玩家）

	mu           sync.RWMutex
	battles      map[int64]map[int64]struct{} // battleID -> 场内玩家集合
	playerBattle map[int64]int64              // playerID -> 所在战场
	playerPos    map[int64]pos                // playerID -> 位置
}

// New 创建处理器并注册协议
func New() *BattleHandler {
	h := &BattleHandler{
		handlers:     make(map[uint32]HandlerFunc),
		battles:      make(map[int64]map[int64]struct{}),
		playerBattle: make(map[int64]int64),
		playerPos:    make(map[int64]pos),
	}
	h.Register(CmdBattleEnter, h.enter)
	h.Register(CmdBattleMove, h.move)
	return h
}

func (h *BattleHandler) Register(cmd uint32, fn HandlerFunc) {
	if h.handlers == nil {
		h.handlers = make(map[uint32]HandlerFunc)
	}
	h.handlers[cmd] = fn
}

func (h *BattleHandler) ServiceName() string { return "battle" }

// Configure 战斗服务暂无持久化需求（示例阶段）
func (h *BattleHandler) Configure(v *viper.Viper) error { return nil }

// SetupPusher 框架注入推送器（实现 backend.PushAware）
func (h *BattleHandler) SetupPusher(p *backend.Pusher) {
	h.pusher = p
	log.Printf("[battle] pusher ready")
}

// Handle 按协议号分发（playerID 由 gate 会话绑定提供，已认证）
func (h *BattleHandler) Handle(ctx context.Context, playerID int64, cmd uint32, body []byte) ([]byte, error) {
	fn, ok := h.handlers[cmd]
	if !ok {
		return nil, fmt.Errorf("battle: unknown cmd %d", cmd)
	}
	log.Printf("[battle] dispatch cmd=%d player=%d body_len=%d", cmd, playerID, len(body))
	return fn(ctx, playerID, body)
}

// ============ 战场管理 ============

// joinBattle 玩家进入战场（原战场自动退出）
func (h *BattleHandler) joinBattle(playerID, battleID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.playerBattle[playerID]; ok && old != battleID {
		if m := h.battles[old]; m != nil {
			delete(m, playerID)
			if len(m) == 0 {
				delete(h.battles, old)
			}
		}
	}
	if h.battles[battleID] == nil {
		h.battles[battleID] = make(map[int64]struct{})
	}
	h.battles[battleID][playerID] = struct{}{}
	h.playerBattle[playerID] = battleID
}

// battleMembers 取战场玩家集合副本
func (h *BattleHandler) battleMembers(battleID int64) map[int64]struct{} {
	h.mu.RLock()
	defer h.mu.RUnlock()
	m := h.battles[battleID]
	if m == nil {
		return nil
	}
	cp := make(map[int64]struct{}, len(m))
	for k := range m {
		cp[k] = struct{}{}
	}
	return cp
}

// ============ 协议处理 ============

// enter cmd=1：进入战斗（按 battle_id 分组）
func (h *BattleHandler) enter(ctx context.Context, playerID int64, body []byte) ([]byte, error) {
	var req battlev1.BattleEnterReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("battle: bad enter body: %w", err)
	}
	if req.BattleId == 0 {
		req.BattleId = 1
	}
	h.joinBattle(playerID, req.BattleId)
	resp := &battlev1.BattleEnterResp{
		Code:        battlev1.BattleEnterResp_SUCCESS,
		Msg:         "enter battle ok",
		BattleId:    req.BattleId,
		MemberCount: int32(len(h.battleMembers(req.BattleId))),
	}
	log.Printf("[battle] player=%d enter battle=%d members=%d", playerID, req.BattleId, resp.MemberCount)
	return proto.Marshal(resp)
}

// move cmd=2：移动同步（广播给同场其他玩家）
func (h *BattleHandler) move(ctx context.Context, playerID int64, body []byte) ([]byte, error) {
	var req battlev1.BattleMoveReq
	if err := proto.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("battle: bad move body: %w", err)
	}
	battleID := req.BattleId
	if battleID == 0 {
		battleID = 1
	}
	h.joinBattle(playerID, battleID)

	h.mu.Lock()
	h.playerPos[playerID] = pos{X: req.X, Y: req.Y}
	h.mu.Unlock()

	// 广播给同场其他玩家
	pushBody, _ := proto.Marshal(&battlev1.BattlePushMove{
		BattleId: battleID,
		PlayerId: playerID,
		X:        req.X,
		Y:        req.Y,
	})
	others := 0
	for pid := range h.battleMembers(battleID) {
		if pid == playerID {
			continue
		}
		ctx2, cancel := backend.PushCtx()
		if err := h.pusher.Push(ctx2, pid, uint32(pb.MsgType_MSG_TYPE_NOTIFY), CmdBattleMove, pushBody); err != nil {
			log.Printf("[battle] push move to %d failed: %v", pid, err)
		} else {
			others++
		}
		cancel()
	}
	log.Printf("[battle] player=%d move (%d,%d) in battle=%d broadcast to %d others", playerID, req.X, req.Y, battleID, others)

	resp := &battlev1.BattleMoveResp{
		Code:     battlev1.BattleMoveResp_SUCCESS,
		Msg:      "move ok",
		BattleId: battleID,
		X:        req.X,
		Y:        req.Y,
	}
	return proto.Marshal(resp)
}
