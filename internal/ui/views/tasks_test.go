package views

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestTaskStatusProgressAndFilterHelpers(t *testing.T) {
	if got := deviceTaskErrorText(app.DeviceTask{Status: "success", ErrMsg: "成功", ErrCode: 0}); got != "" {
		t.Fatalf("success err text = %q", got)
	}
	if got := deviceTaskErrorText(app.DeviceTask{Status: "failed", ErrMsg: "空间不足", ErrCode: 10}); got != "空间不足" {
		t.Fatalf("failed err text = %q", got)
	}
	if got := deviceTaskErrorText(app.DeviceTask{Status: "stop", ErrMsg: "用户暂停"}); got != "" {
		t.Fatalf("stopped non-error msg rendered as error = %q", got)
	}
	if !isActiveDeviceTask(app.DeviceTask{Status: "running", Active: true, Progress: 20}) {
		t.Fatal("running device task not classified active")
	}
	if isActiveDeviceTask(app.DeviceTask{Status: "success", Active: true, Progress: 100}) {
		t.Fatal("success status with Active=true classified active")
	}
	if deviceTaskStateLabel(app.DeviceTask{Status: "success"}) != "成功" {
		t.Fatal("success status label not localized")
	}
	if got := taskSubtitleText(app.FileTransferTask{Kind: app.TransferKindUpload, State: app.TransferStatePaused}); !strings.Contains(got, "断点续传") {
		t.Fatalf("paused upload subtitle = %q", got)
	}
	meta := taskProgressMeta(app.FileTransferTask{Kind: app.TransferKindDownload, State: app.TransferStateRunning, TotalBytes: 10_000_000, DoneBytes: 5_000_000, BytesPerSecond: 1_000_000})
	if !strings.Contains(meta, "50%") || !strings.Contains(meta, "剩余") {
		t.Fatalf("progress meta = %q", meta)
	}

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	tasks := []app.FileTransferTask{
		{ID: "done", State: app.TransferStateCompleted, UpdatedAt: now},
		{ID: "canceled", State: app.TransferStateCanceled},
		{ID: "paused", State: app.TransferStatePaused},
		{ID: "running", State: app.TransferStateRunning},
	}
	all := filterLocalTransferTasks(tasks, "全部")
	if len(all) != 3 || all[0].ID != "running" || all[1].ID != "paused" || all[2].ID != "done" {
		t.Fatalf("filtered all order = %+v", all)
	}
	if got := filterLocalTransferTasks(tasks, "已暂停"); len(got) != 1 || got[0].ID != "paused" {
		t.Fatalf("paused filter = %+v", got)
	}
	if got := filterLocalTransferTasks(tasks, "已结束"); len(got) != 1 || got[0].ID != "done" {
		t.Fatalf("ended filter = %+v", got)
	}
}

func TestTasksPageLifecycleAndDeviceHistory(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{
		tasks: []app.FileTransferTask{
			{ID: "t-run", Kind: app.TransferKindDownload, Name: "trip.mp4", State: app.TransferStateRunning, TotalBytes: 10_000, DoneBytes: 4_000, BytesPerSecond: 2_000, CreatedAt: now.Add(30 * time.Minute), UpdatedAt: now},
			{ID: "t-pause", Kind: app.TransferKindDownload, Name: "notes.pdf", State: app.TransferStatePaused, TotalBytes: 5_000, DoneBytes: 2_000, CreatedAt: now.Add(20 * time.Minute), UpdatedAt: now},
			{ID: "t-fail", Kind: app.TransferKindUpload, Name: "broken.zip", State: app.TransferStateFailed, ErrorText: "网络连接中断", TotalBytes: 8_000, DoneBytes: 1_000, CreatedAt: now.Add(10 * time.Minute), UpdatedAt: now},
			{ID: "t-cancel", Kind: app.TransferKindDownload, Name: "canceled.mp4", State: app.TransferStateCanceled, TotalBytes: 100, CreatedAt: now},
			{ID: "t-done", Kind: app.TransferKindDownload, Name: "done.zip", State: app.TransferStateCompleted, TotalBytes: 100, DoneBytes: 100, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Minute)},
		},
		deviceTasks: []app.DeviceTask{
			{TaskID: "d-active", Action: "copy", Status: "running", Active: true, Progress: 40, HandledFiles: 2, TotalFiles: 5, Source: "/home/u1/pool0/data/a", CreateAt: now},
			{TaskID: "d-history", Action: "move2trashbin", Status: "success", Active: true, Progress: 100, ErrMsg: "成功", DoneAt: now.Add(-time.Minute)},
			{TaskID: "d-history", Action: "move2trashbin", Status: "success", Active: false, Progress: 100, ErrMsg: "成功", HandledFiles: 1, TotalFiles: 1, DoneAt: now.Add(-time.Minute)},
			{TaskID: "d-fail", Action: "remove", Status: "failed", Active: false, Progress: 30, ErrCode: 1301, ErrMsg: "磁盘空间不足", HandledFiles: 1, TotalFiles: 3, DoneAt: now.Add(-2 * time.Minute)},
		},
	}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()

	waitCondition(t, tt, func() bool { return tt.HasExactText("传输中 1") }, 50*time.Millisecond, "status bar active count not shown")
	if err := tt.Click("传输中 1"); err != nil {
		t.Fatalf("click status bar transfer entry: %v", err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("trip.mp4") && tt.HasExactText("notes.pdf") }, 100*time.Millisecond, "local tasks not shown")
	if !tt.HasExactText("broken.zip") || !tt.HasExactText("done.zip") {
		t.Fatalf("expected finished/failed local tasks; texts=%q", tt.Texts())
	}
	if tt.HasExactText("canceled.mp4") || tt.HasExactText("已取消") || tt.HasExactText("success") {
		t.Fatalf("canceled or raw status leaked; texts=%q", tt.Texts())
	}
	runningBadge, okBadgeRun := tt.Find("进行中")
	failedBadge, okBadgeFail := tt.Find("失败")
	resumeButton, okResume := tt.Find("继续")
	retryButton, okRetry := tt.Find("重试")
	if !okBadgeRun || !okBadgeFail || math.Abs(float64(runningBadge.X-failedBadge.X)) > 0.5 {
		t.Fatalf("status badges not vertically aligned: run=%+v fail=%+v", runningBadge, failedBadge)
	}
	if !okResume || !okRetry || math.Abs(float64(resumeButton.X-retryButton.X)) > 0.5 {
		t.Fatalf("primary action buttons not vertically aligned: resume=%+v retry=%+v", resumeButton, retryButton)
	}

	if err := tt.Click("继续"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.resumed) == 1 && transfer.resumed[0] == "t-pause"
	}, 50*time.Millisecond, "resume did not target paused task")

	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.paused) == 1 && transfer.paused[0] == "t-run" && tt.HasExactText("已暂停 · 继续后从断点续传")
	}, 50*time.Millisecond, "pause did not target running task")

	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.canceled) == 1 && transfer.canceled[0] == "t-pause" && !tt.HasExactText("notes.pdf")
	}, 50*time.Millisecond, "cancel did not remove task immediately")

	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.retried) == 1 && transfer.retried[0] == "t-fail" && !tt.HasExactText("网络连接中断")
	}, 50*time.Millisecond, "retry did not restart failed task")

	if err := tt.Click("设备任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("复制") }, 100*time.Millisecond, "active device task not shown")
	if tt.HasExactText("移入回收站") || tt.HasExactText("success") {
		t.Fatalf("device history shown in active tab; texts=%q", tt.Texts())
	}

	if err := tt.Click("历史记录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("成功") && tt.HasExactText("移入回收站") && tt.HasExactText("磁盘空间不足")
	}, 100*time.Millisecond, "device history not shown")
	if tt.HasExactText("success") {
		t.Fatalf("raw success leaked in history; texts=%q", tt.Texts())
	}
	if count := countExactTexts(tt.Texts(), "成功"); count != 1 {
		t.Fatalf("duplicate device history tasks or success labels: count=%d texts=%q", count, tt.Texts())
	}
}

func countExactTexts(texts []string, target string) int {
	count := 0
	for _, text := range texts {
		if text == target {
			count++
		}
	}
	return count
}
