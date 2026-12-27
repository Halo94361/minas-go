package views

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestTaskCancelOnceWhenProgressArrivesDuringPress(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{{
		ID: "p1", Kind: app.TransferKindDownload, Name: "big-model.bin", State: app.TransferStateRunning,
		TotalBytes: 10_000_000, DoneBytes: 1_000_000, BytesPerSecond: 1_000_000,
	}}}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("big-model.bin") }, 100*time.Millisecond, "task not shown")

	r := toolbarButtonRect(t, tt, "取消")
	center := r.Center()
	tt.PressButton(center, 0, 1)
	for i := 0; i < 6; i++ {
		transfer.mu.Lock()
		transfer.tasks[0].DoneBytes += 200_000
		transfer.tasks[0].BytesPerSecond += 100
		transfer.mu.Unlock()
		transfer.emitTransfers()
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	tt.ReleaseButton(center, 0)

	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.canceled) == 1 && transfer.canceled[0] == "p1" && !tt.HasExactText("big-model.bin")
	}, 50*time.Millisecond, "cancel click lost during progress updates")
}

func TestTaskClearRecordsButtonClearsOnlyFinished(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{
		{ID: "r1", Kind: app.TransferKindDownload, Name: "run.bin", State: app.TransferStateRunning},
		{ID: "p1", Kind: app.TransferKindDownload, Name: "pause.bin", State: app.TransferStatePaused},
		{ID: "c1", Kind: app.TransferKindDownload, Name: "done.bin", State: app.TransferStateCompleted},
		{ID: "f1", Kind: app.TransferKindDownload, Name: "fail.bin", State: app.TransferStateFailed},
		{ID: "s1", Kind: app.TransferKindDownload, Name: "skip.bin", State: app.TransferStateSkipped},
	}}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("done.bin") && tt.HasExactText("fail.bin") && tt.HasExactText("skip.bin")
	}, 100*time.Millisecond, "records not shown")

	if err := tt.Click("清空记录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		calls := transfer.clearHistoryCalls
		transfer.mu.Unlock()
		return calls == 1 && !tt.HasExactText("done.bin") && !tt.HasExactText("fail.bin") && !tt.HasExactText("skip.bin")
	}, 50*time.Millisecond, "finished records not cleared")
	if !tt.HasExactText("run.bin") || !tt.HasExactText("pause.bin") {
		t.Fatalf("active/paused tasks were cleared: %q", tt.Texts())
	}

	disabled := false
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "清空记录" {
			disabled = a.Disabled
		}
	}
	if !disabled {
		t.Fatal("clear records button should be disabled when no finished records remain")
	}
}

func TestTaskRenameNoteRenderedAndSummaryText(t *testing.T) {
	note := "本地已有同名但大小不同的文件，已自动重命名为 model (1).bin"
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{{
		ID: "n1", Kind: app.TransferKindDownload, Name: "model (1).bin", State: app.TransferStateRunning,
		TotalBytes: 100, DoneBytes: 10, Note: note,
	}}}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText(note) }, 100*time.Millisecond, "rename note not shown in task row")

	msg := downloadSubmitSummary(app.DownloadSubmitResult{
		Tasks: []app.FileTransferTask{{ID: "a"}, {ID: "b"}},
		Skipped: []app.DownloadSkippedItem{
			{Reason: app.DownloadSkipSameSize}, {Reason: app.DownloadSkipSameSize}, {Reason: app.DownloadSkipQueued},
		},
		Renamed: []app.DownloadRenamedItem{
			{OriginalName: "model.bin", NewName: "model (1).bin"}, {OriginalName: "other.bin", NewName: "other (1).bin"},
		},
	})
	for _, want := range []string{"新下载 2 个", "跳过同名同大小 2 个", "队列中已有 1 个", "重命名 2 个", "model.bin → model (1).bin"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("summary %q missing %q", msg, want)
		}
	}
	allSkipped := downloadSubmitSummary(app.DownloadSubmitResult{
		Skipped: []app.DownloadSkippedItem{{Reason: app.DownloadSkipSameSize}},
	})
	if !strings.Contains(allSkipped, "没有新文件需要下载") || !strings.Contains(allSkipped, "跳过同名同大小 1 个") {
		t.Fatalf("all-skipped summary = %q", allSkipped)
	}
}
