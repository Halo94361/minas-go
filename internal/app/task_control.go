package app

import (
	"context"
	"errors"
	"strings"
)

// ActiveTransferCount 返回本机队列中处于运行或排队状态的任务数量。
func ActiveTransferCount(tasks []FileTransferTask) int {
	count := 0
	for _, task := range tasks {
		if task.State == TransferStateRunning || task.State == TransferStatePending {
			count++
		}
	}
	return count
}

// CtrlDeviceTasks 向设备任务中心发送 pause、continue 或 cancel 控制命令。
func (s *Services) CtrlDeviceTasks(ctx context.Context, taskIDs []string, command string) error {
	clean := cleanTaskIDs(taskIDs)
	if len(clean) == 0 {
		return wrapAppError(errors.New("设备任务 ID 为空"), "TASK_CTRL", "请选择要操作的设备任务")
	}
	switch command {
	case "pause", "continue", "cancel":
	default:
		return wrapAppError(errors.New("不支持的控制命令"), "TASK_CTRL", "不支持的设备任务控制命令")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.CtrlTask(ctx, clean, command); err != nil {
		return wrapAppError(err, "TASK_CTRL", "控制设备任务失败")
	}
	return nil
}

// DeleteDeviceTaskHistory 删除指定设备任务历史记录（只删记录，不修改源文件）。
func (s *Services) DeleteDeviceTaskHistory(ctx context.Context, taskIDs []string) error {
	clean := cleanTaskIDs(taskIDs)
	if len(clean) == 0 {
		return wrapAppError(errors.New("设备任务 ID 为空"), "TASK_HISTORY", "请选择要移除的历史记录")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.DeleteTaskHistory(ctx, clean, ""); err != nil {
		return wrapAppError(err, "TASK_HISTORY", "删除设备历史记录失败")
	}
	return nil
}

// ClearDeviceTaskHistory 按终态清除设备任务历史；status 仅允许 success 或 failed。
func (s *Services) ClearDeviceTaskHistory(ctx context.Context, status string) error {
	if status != "success" && status != "failed" {
		return wrapAppError(errors.New("非法的历史清理状态"), "TASK_HISTORY", "只能清除已完成成功或失败的设备历史记录")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.DeleteTaskHistory(ctx, nil, status); err != nil {
		return wrapAppError(err, "TASK_HISTORY", "清除设备历史记录失败")
	}
	return nil
}

func cleanTaskIDs(ids []string) []string {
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
