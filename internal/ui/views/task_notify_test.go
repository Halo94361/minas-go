package views

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestTransferTransitionNotifierStates(t *testing.T) {
	n := newTransferTransitionNotifier([]app.FileTransferTask{
		{ID: "a", State: app.TransferStateRunning},
		{ID: "b", State: app.TransferStateFailed},
		{ID: "c", State: app.TransferStateCompleted},
	})
	if done, fail := n.observe([]app.FileTransferTask{
		{ID: "a", State: app.TransferStateRunning},
		{ID: "b", State: app.TransferStateFailed},
		{ID: "c", State: app.TransferStateCompleted},
	}); done != 0 || fail != 0 {
		t.Fatalf("initial unchanged states must not notify: %d %d", done, fail)
	}

	done, fail := n.observe([]app.FileTransferTask{
		{ID: "a", State: app.TransferStateCompleted},
		{ID: "b", State: app.TransferStateFailed},
		{ID: "c", State: app.TransferStateCompleted},
	})
	if done != 1 || fail != 0 {
		t.Fatalf("first transition = %d done %d fail, want 1/0", done, fail)
	}
	if done, fail = n.observe([]app.FileTransferTask{{ID: "a", State: app.TransferStateCompleted}}); done != 0 || fail != 0 {
		t.Fatalf("repeated completed state must not re-notify: %d %d", done, fail)
	}

	n.observe([]app.FileTransferTask{{ID: "a", State: app.TransferStateRunning}})
	if done, fail = n.observe([]app.FileTransferTask{{ID: "a", State: app.TransferStateFailed}}); done != 0 || fail != 1 {
		t.Fatalf("retry then fail should notify failure again: %d %d", done, fail)
	}

	title, body, ok := transferNotificationText(2, 1)
	if !ok || title == "" || !strings.Contains(body, "2") || !strings.Contains(body, "1") {
		t.Fatalf("mixed notification text = %q %q %v", title, body, ok)
	}
	if _, _, ok = transferNotificationText(0, 0); ok {
		t.Fatal("zero notification text should report ok=false")
	}
}

func TestSidebarBadgeAndCompletionNotification(t *testing.T) {
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{{
		ID: "t1", Kind: app.TransferKindDownload, Name: "a.bin", State: app.TransferStateRunning, TotalBytes: 100, DoneBytes: 30,
	}}}
	shell := NewShell(struct {
		app.DashboardService
		app.TransferService
	}{&fakeDashboardService{}, transfer})
	var mu sync.Mutex
	var notices []string
	shell.desktopNotifier = func(title, body string) {
		mu.Lock()
		notices = append(notices, title+"|"+body)
		mu.Unlock()
	}

	tt := ui.NewTester(shell.Home, 1280, 860)
	defer tt.Close()
	tt.Frame()
	if shell.taskActiveCount.Peek() != 1 || !tt.HasExactText("1") {
		t.Fatalf("initial sidebar badge expected 1, got signal=%d", shell.taskActiveCount.Peek())
	}

	transfer.mu.Lock()
	transfer.tasks[0].State = app.TransferStateCompleted
	transfer.tasks[0].DoneBytes = 100
	transfer.mu.Unlock()
	transfer.emitTransfers()
	waitCondition(t, tt, func() bool { return shell.taskActiveCount.Peek() == 0 }, 200*time.Millisecond, "badge cleared after completion")
	mu.Lock()
	gotNotices := len(notices)
	mu.Unlock()
	if gotNotices != 1 {
		t.Fatalf("expected 1 desktop completion notification, got %d: %v", gotNotices, notices)
	}
}

func TestQuitConfirmationDialogPausesTasksAndConfirmsQuit(t *testing.T) {
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{
		{ID: "q1", Kind: app.TransferKindDownload, Name: "q.bin", State: app.TransferStateRunning},
		{ID: "q2", Kind: app.TransferKindUpload, Name: "done.bin", State: app.TransferStateCompleted},
	}}
	shell := NewShell(struct {
		app.DashboardService
		app.TransferService
	}{&fakeDashboardService{}, transfer})
	quitCalls := 0
	shell.quitApp = func() { quitCalls++ }

	tt := ui.NewTester(shell.Home, 1280, 860)
	defer tt.Close()
	tt.Frame()

	shell.RequestQuitConfirmation(1)
	waitCondition(t, tt, func() bool { return shell.quitConfirmOpen.Peek() && tt.HasExactText("有任务正在传输") }, 100*time.Millisecond, "quit confirm dialog visible")
	if err := tt.Click("继续运行"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if quitCalls != 0 || shell.AllowQuit() || shell.quitConfirmOpen.Peek() {
		t.Fatal("continue running choice must keep app alive")
	}

	shell.RequestQuitConfirmation(1)
	waitCondition(t, tt, func() bool { return shell.quitConfirmOpen.Peek() }, 100*time.Millisecond, "quit dialog reopened")
	if err := tt.Click("暂停并退出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	transfer.mu.Lock()
	pausedRecorded := len(transfer.paused) == 1 && transfer.paused[0] == "q1" && transfer.tasks[0].State == app.TransferStatePaused
	transfer.mu.Unlock()
	if quitCalls != 1 || !shell.AllowQuit() || !pausedRecorded {
		t.Fatalf("confirm quit: calls=%d allow=%v pausedRecorded=%v", quitCalls, shell.AllowQuit(), pausedRecorded)
	}
}

type albumQueueCombinedService struct {
	*fakeAlbumBackend
	*fakeTransferBackend
}

func TestAlbumBatchDownloadEnqueuesIntoTransferQueue(t *testing.T) {
	albumBackend, _ := setupFakeAlbum(t)
	transfer := &fakeTransferBackend{}
	svc := &albumQueueCombinedService{fakeAlbumBackend: albumBackend, fakeTransferBackend: transfer}
	shell := NewShell(svc)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()
	tt.SetSystemMenus(true)

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.ensureAlbumModel()
	deadline := time.Now().Add(4 * time.Second)
	for len(m.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("day photos not loaded: %d", len(m.photos))
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已选 0 项")
	if err := tt.Click("全选已加载"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已选 3 项")
	if err := tt.Click("下载选中"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.downloadBatches) == 1 && len(transfer.downloadBatches[0]) == 3
	}, 200*time.Millisecond, "album batch download submitted to TransferService")
	if got := albumBackend.downloadedLen(); got != 0 {
		t.Fatalf("album legacy DownloadMany must not be used when transfer service present, got %d", got)
	}
}
