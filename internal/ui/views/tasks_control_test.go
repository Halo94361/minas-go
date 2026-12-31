package views

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type devCtrlCall struct {
	IDs     []string
	Command string
}

func (f *fakeTransferBackend) CtrlDeviceTasks(ctx context.Context, ids []string, command string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devCtrlCalls = append(f.devCtrlCalls, devCtrlCall{IDs: append([]string(nil), ids...), Command: command})
	return nil
}

func (f *fakeTransferBackend) DeleteDeviceTaskHistory(ctx context.Context, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devDelHist = append(f.devDelHist, append([]string(nil), ids...))
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	kept := make([]app.DeviceTask, 0, len(f.deviceTasks))
	for _, t := range f.deviceTasks {
		if !remove[t.TaskID] {
			kept = append(kept, t)
		}
	}
	f.deviceTasks = kept
	return nil
}

func (f *fakeTransferBackend) ClearDeviceTaskHistory(ctx context.Context, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devClearHist = append(f.devClearHist, status)
	kept := make([]app.DeviceTask, 0, len(f.deviceTasks))
	for _, t := range f.deviceTasks {
		if status == "success" && deviceTaskSucceeded(t) {
			continue
		}
		if status == "failed" && deviceTaskFailedStatus(t.Status) {
			continue
		}
		kept = append(kept, t)
	}
	f.deviceTasks = kept
	return nil
}

func TestDeviceTaskControlAndHistoryCleanup(t *testing.T) {
	transfer := &fakeTransferBackend{
		deviceTasks: []app.DeviceTask{
			{TaskID: "a1", Action: "copy", Status: "running", Active: true, Progress: 40},
			{TaskID: "a2", Action: "move", Status: "paused", Active: true, Progress: 20},
			{TaskID: "a3", Action: "move2trashbin", Status: "running", Active: true, Progress: 10},
			{TaskID: "h1", Action: "copy", Status: "success", Progress: 100, ErrCode: 0, ErrMsg: "成功"},
			{TaskID: "h2", Action: "compress", Status: "partial error", Progress: 80, ErrCode: 3, ErrMsg: "部分文件失败"},
		},
	}
	shell := NewShell(struct {
		app.DashboardService
		app.TransferService
	}{&fakeDashboardService{}, transfer})
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("设备任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("暂停") && tt.HasExactText("继续") }, 200*time.Millisecond, "active device tasks with control buttons shown")

	// move2trashbin 不提供暂停，只有「取消任务」；暂停按钮对应 copy 任务。
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.devCtrlCalls) >= 1 && transfer.devCtrlCalls[0].IDs[0] == "a1" && transfer.devCtrlCalls[0].Command == "pause"
	}, 200*time.Millisecond, "pause ctrl sent for running copy task")

	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		for _, c := range transfer.devCtrlCalls {
			if len(c.IDs) == 1 && c.IDs[0] == "a2" && c.Command == "continue" {
				return true
			}
		}
		return false
	}, 200*time.Millisecond, "continue ctrl sent for paused task")

	if err := tt.Click("取消任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		found := false
		for _, c := range transfer.devCtrlCalls {
			if c.Command == "cancel" {
				found = true
			}
		}
		return found
	}, 200*time.Millisecond, "cancel ctrl sent")

	if err := tt.Click("历史记录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("部分失败") && tt.HasExactText("移除记录") }, 200*time.Millisecond, "history list with remove buttons and partial error label")
	if err := tt.Click("移除记录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.devDelHist) == 1 && transfer.devDelHist[0][0] == "h1"
	}, 200*time.Millisecond, "single history removal called with h1")

	if err := tt.Click("清除失败记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认清除失败"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.devClearHist) == 1 && transfer.devClearHist[0] == "failed"
	}, 200*time.Millisecond, "clear failed history confirmed")
}
