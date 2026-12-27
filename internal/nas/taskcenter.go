package nas

import (
	"context"
	"fmt"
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
