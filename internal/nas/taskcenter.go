package nas

import (
	"context"
	"fmt"
	"strings"
)

// TaskSelector 是任务中心查询的筛选条件。
type TaskSelector struct {
	Key   string   `json:"key"`
	Value []string `json:"value"`
}

// TaskCenterStatus 是任务中心各状态任务数量。
type TaskCenterStatus struct {
	FailedCnt  int `json:"failed_cnt"`
	RunningCnt int `json:"running_cnt"`
	StopCnt    int `json:"stop_cnt"`
	SuccessCnt int `json:"success_cnt"`
}

// TaskCenterDetail 是任务的执行详情。
type TaskCenterDetail struct {
	ErrCode      int    `json:"err_code"`
	ErrMsg       string `json:"err_msg"`
	HandledFiles int    `json:"handled_files"`
	TotalFiles   int    `json:"total_files"`
	Progress     int    `json:"progress"`
}

// TaskCenterTask 是设备任务中心的一个任务条目。
type TaskCenterTask struct {
	TaskID     string           `json:"task_id"`
	Module     string           `json:"module"`
	Action     string           `json:"action"`
	Status     string           `json:"status"`
	Src        []string         `json:"src"`
	SrcType    string           `json:"src_type"`
	Dst        string           `json:"dst"`
	CreateTime FlexString       `json:"create_time"`
	DoneTime   FlexString       `json:"done_time"`
	Detail     TaskCenterDetail `json:"detail"`
}

// TaskCenterPage 是任务中心分页信息。
type TaskCenterPage struct {
	Size      int `json:"size"`
	TotalPage int `json:"total_page"`
	TotalTask int `json:"total_task"`
}

// TaskCenterInfo 是任务中心任务列表的返回结构。
type TaskCenterInfo struct {
	Info []TaskCenterTask `json:"info"`
	Page TaskCenterPage   `json:"page"`
}

// GetTaskStatus 查询文件任务的状态计数。
func (c *Client) GetTaskStatus(ctx context.Context) (TaskCenterStatus, error) {
	body := map[string]any{
		"selector": []TaskSelector{{Key: "module", Value: []string{"filemgr"}}},
	}
	var status TaskCenterStatus
	if err := c.DoRead(ctx, "/cgi-bin/luci/taskcenter/get_task_status", body, &status); err != nil {
		return TaskCenterStatus{}, fmt.Errorf("读取任务状态: %w", err)
	}
	return status, nil
}

// GetTaskInfo 查询文件任务列表，taskType 取值 active 或 history。
func (c *Client) GetTaskInfo(ctx context.Context, taskType string, pageIndex, pageSize int) (TaskCenterInfo, error) {
	if taskType == "" {
		taskType = "history"
	}
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	body := map[string]any{
		"selector": []TaskSelector{
			{Key: "module", Value: []string{"filemgr"}},
			{Key: "type", Value: []string{taskType}},
		},
		"page": map[string]any{"size": pageSize, "id": pageIndex},
	}
	var info TaskCenterInfo
	if err := c.DoRead(ctx, "/cgi-bin/luci/taskcenter/get_taskinfo", body, &info); err != nil {
		return TaskCenterInfo{}, fmt.Errorf("读取任务列表: %w", err)
	}
	if info.Info == nil {
		info.Info = []TaskCenterTask{}
	}
	return info, nil
}

// 设备任务控制命令（与官方前端 taskcenter/ctrl_task 一致）。
const (
	TaskCmdPause    = "pause"
	TaskCmdContinue = "continue"
	TaskCmdCancel   = "cancel"
)

// CtrlTask 控制设备侧任务，command 取值为 pause、continue 或 cancel。
func (c *Client) CtrlTask(ctx context.Context, taskIDs []string, command string) error {
	switch command {
	case TaskCmdPause, TaskCmdContinue, TaskCmdCancel:
	default:
		return fmt.Errorf("不支持的设备任务控制命令: %q", command)
	}
	clean := cleanDevicePathIDs(taskIDs)
	if len(clean) == 0 {
		return fmt.Errorf("设备任务 ID 列表为空")
	}
	body := map[string]any{"task_id": clean, "command": command}
	if err := c.Do(ctx, "/cgi-bin/luci/taskcenter/ctrl_task", body, nil); err != nil {
		return fmt.Errorf("控制设备任务失败: %w", err)
	}
	return nil
}

// DeleteTaskHistory 删除设备任务历史；taskIDs 非空时删除指定任务，否则按 status（success 或 failed）清除全部同类历史。
func (c *Client) DeleteTaskHistory(ctx context.Context, taskIDs []string, status string) error {
	var selector []TaskSelector
	if clean := cleanDevicePathIDs(taskIDs); len(clean) > 0 {
		selector = []TaskSelector{{Key: "task_id", Value: clean}}
	} else {
		if status != "success" && status != "failed" {
			return fmt.Errorf("清除设备历史的状态参数非法: %q", status)
		}
		selector = []TaskSelector{
			{Key: "module", Value: []string{"filemgr"}},
			{Key: "status", Value: []string{status}},
		}
	}
	if err := c.Do(ctx, "/cgi-bin/luci/taskcenter/delete_history", map[string]any{"selector": selector}, nil); err != nil {
		return fmt.Errorf("删除设备任务历史失败: %w", err)
	}
	return nil
}

func cleanDevicePathIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
