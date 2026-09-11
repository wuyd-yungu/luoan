package task

import (
	"context"

	logicv1 "luoan/api/logic/v1"
	"luoan/internal/logic/core"
)

// CmdTaskList 协议号：cmd=5 任务列表，与 api/proto/logic/v1/logic.proto 枚举一致
const CmdTaskList = uint32(logicv1.Cmd_CMD_TASK_LIST)

// taskListHandler 任务列表协议处理器：从玩家容器取任务模块返回列表并推送
type taskListHandler struct{}

func (taskListHandler) Cmd() uint32 { return CmdTaskList }
func (taskListHandler) NewReq() *logicv1.TaskListReq {
	return &logicv1.TaskListReq{}
}
func (taskListHandler) Handle(ctx context.Context, p *core.Player, _ *logicv1.TaskListReq) error {
	resp := &logicv1.TaskListResp{Code: logicv1.TaskListResp_SUCCESS, Msg: "ok"}
	m, ok := core.Get[*Manager](p)
	if !ok {
		resp.Code, resp.Msg = logicv1.TaskListResp_MODULE_NOT_READY, "task module not ready"
		return p.Respond(ctx, CmdTaskList, resp)
	}
	for _, t := range m.List() {
		resp.Tasks = append(resp.Tasks, toProto(t))
	}
	return p.Respond(ctx, CmdTaskList, resp)
}
