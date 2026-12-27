package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

func TestFileCategoryAndFormattingHelpers(t *testing.T) {
	cases := []struct {
		name string
		dir  bool
		want string
	}{
		{"folder", true, "folder"},
		{"photo.JPG", false, "image"},
		{"movie.mkv", false, "video"},
		{"song.flac", false, "audio"},
		{"readme.md", false, "text"},
		{"report.pdf", false, "document"},
		{"archive.zip", false, "archive"},
		{"unknown.bin", false, "other"},
	}
	for _, tc := range cases {
		if got := fileCategory(tc.name, tc.dir); got != tc.want {
			t.Errorf("fileCategory(%q, %v) = %q, want %q", tc.name, tc.dir, got, tc.want)
		}
	}
	millis, at := parseMillisString(nas.FlexString("1797349169706"))
	if millis != 1797349169706 || at.IsZero() {
		t.Fatalf("parseMillisString = %d %v", millis, at)
	}
	if parseCountString(nas.FlexString("254")) != 254 {
		t.Fatalf("parseCountString failed")
	}
	if err := validateEntryName("bad/name"); err == nil {
		t.Fatal("validateEntryName accepted slash")
	}
	if err := validateEntryName("ok.txt"); err != nil {
		t.Fatalf("validateEntryName rejected valid name: %v", err)
	}
	if got := joinDevicePath("/home/u1/pool0/data/", "a.txt"); got != "/home/u1/pool0/data/a.txt" {
		t.Fatalf("joinDevicePath = %q", got)
	}
	root, ok := findRootForPath([]FileRoot{{Path: "/home/u1/pool0/data"}}, "/home/u1/pool0/data/a/b")
	if !ok || root.Path != "/home/u1/pool0/data" {
		t.Fatalf("findRootForPath = %+v %v", root, ok)
	}
	if _, ok := findRootForPath([]FileRoot{{Path: "/home/u1/pool0/data"}}, "/home/u1/pool0/data2"); ok {
		t.Fatal("findRootForPath accepted sibling prefix")
	}
	if got := uploadTempHash("/home/u1/pool0/data/a.txt", 100, 20); len(got) != 10 {
		t.Fatalf("uploadTempHash = %q", got)
	}
}

func TestTransferStatePersistenceAndCancel(t *testing.T) {
	dir := t.TempDir()
	svc := &Services{paths: config.Paths{Root: dir}}
	st := svc.transferState()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	st.mu.Lock()
	st.now = func() time.Time { return now }
	st.appendLocked(FileTransferTask{
		ID: "t1", Kind: TransferKindDownload, Name: "a.txt", State: TransferStateRunning,
		LocalPath: filepath.Join(dir, "download", "a.txt"), TotalBytes: 10, DoneBytes: 4,
		CreatedAt: now, UpdatedAt: now,
	})
	st.appendLocked(FileTransferTask{
		ID: "t2", Kind: TransferKindUpload, Name: "b.txt", State: TransferStatePending,
		SourcePath: "local", CreatedAt: now, UpdatedAt: now,
	})
	st.mu.Unlock()
	if _, err := os.Stat(filepath.Join(dir, transferTasksFileName)); err != nil {
		t.Fatalf("tasks.json not written: %v", err)
	}

	reloaded := newTransferState(dir)
	snapshot := reloaded.snapshot()
	if len(snapshot) != 2 {
		t.Fatalf("reloaded tasks = %d, want 2", len(snapshot))
	}
	if snapshot[0].State != TransferStateFailed || !strings.Contains(snapshot[0].ErrorText, "上次任务未完成") {
		t.Fatalf("reloaded task state = %+v", snapshot[0])
	}
	if snapshot[1].State != TransferStateFailed {
		t.Fatalf("reloaded pending state = %+v", snapshot[1])
	}

	if err := svc.CancelTransfer("t2"); err != nil {
		t.Fatalf("CancelTransfer error = %v", err)
	}
	for _, task := range svc.TransferTasks() {
		if task.ID == "t2" {
			t.Fatalf("canceled task still visible = %+v", task)
		}
	}
}

func TestTransferPauseResumeAndCancelLifecycle(t *testing.T) {
	dir := t.TempDir()
	svc := &Services{paths: config.Paths{Root: dir}}
	st := svc.transferState()
	for i := 0; i < cap(st.downSem); i++ {
		st.downSem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(st.downSem); i++ {
			<-st.downSem
		}
	}()

	partPath := filepath.Join(dir, "download", "clip.mp4.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, make([]byte, 40), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	st.mu.Lock()
	st.appendLocked(FileTransferTask{
		ID: "t1", Kind: TransferKindDownload, Name: "clip.mp4", LocalPath: filepath.Join(dir, "download", "clip.mp4"),
		TotalBytes: 100, DoneBytes: 40, State: TransferStatePending, CreatedAt: now, UpdatedAt: now,
	})
	st.mu.Unlock()
	go svc.runTransferTask("t1")

	waitTransferCondition(t, func() bool {
		return taskStateOf(svc, "t1") == TransferStateRunning
	}, "worker did not enter running state")

	if err := svc.PauseTransfer("t1"); err != nil {
		t.Fatalf("PauseTransfer error = %v", err)
	}
	if got := taskStateOf(svc, "t1"); got != TransferStatePaused {
		t.Fatalf("state after pause = %s", got)
	}
	st.mu.Lock()
	firstDone := st.findLocked("t1").workerDone
	st.mu.Unlock()
	waitClosed(t, firstDone, "paused worker did not exit")

	if err := os.WriteFile(partPath, make([]byte, 55), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResumeTransfer(context.Background(), "t1"); err != nil {
		t.Fatalf("ResumeTransfer error = %v", err)
	}
	waitTransferCondition(t, func() bool {
		return taskStateOf(svc, "t1") == TransferStateRunning
	}, "resumed worker did not enter running state")
	st.mu.Lock()
	resumed := st.findLocked("t1")
	secondDone := resumed.workerDone
	doneBytes := resumed.task.DoneBytes
	st.mu.Unlock()
	if secondDone == firstDone {
		t.Fatal("resume reused previous worker channel")
	}
	if doneBytes != 55 {
		t.Fatalf("resumed DoneBytes = %d, want 55", doneBytes)
	}

	if err := svc.PauseTransfer("t1"); err != nil {
		t.Fatalf("second PauseTransfer error = %v", err)
	}
	waitClosed(t, secondDone, "second paused worker did not exit")
	if err := svc.CancelTransfer("t1"); err != nil {
		t.Fatalf("CancelTransfer on paused error = %v", err)
	}
	if got := svc.TransferTasks(); len(got) != 0 {
		t.Fatalf("visible tasks after cancel = %+v", got)
	}
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("part file still exists after cancel: %v", err)
	}
	reloaded := newTransferState(dir)
	if got := reloaded.snapshot(); len(got) != 0 {
		t.Fatalf("reloaded visible tasks after cancel = %+v", got)
	}
}

func TestTransferResumeWaitsForPreviousWorkerAndCancelHidesImmediately(t *testing.T) {
	dir := t.TempDir()
	svc := &Services{paths: config.Paths{Root: dir}}
	st := svc.transferState()
	for i := 0; i < cap(st.downSem); i++ {
		st.downSem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(st.downSem); i++ {
			<-st.downSem
		}
	}()

	partPath := filepath.Join(dir, "download", "resume.mp4.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, make([]byte, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	prevDone := make(chan struct{})
	now := time.Now()
	st.mu.Lock()
	st.appendLocked(FileTransferTask{
		ID: "t2", Kind: TransferKindDownload, Name: "resume.mp4", LocalPath: filepath.Join(dir, "download", "resume.mp4"),
		TotalBytes: 100, DoneBytes: 10, State: TransferStatePaused, CreatedAt: now, UpdatedAt: now,
	})
	st.findLocked("t2").workerDone = prevDone
	st.mu.Unlock()

	if err := svc.ResumeTransfer(context.Background(), "t2"); err != nil {
		t.Fatalf("ResumeTransfer error = %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if got := taskStateOf(svc, "t2"); got != TransferStatePending {
		t.Fatalf("resumed worker started before previous worker exited: %s", got)
	}

	close(prevDone)
	waitTransferCondition(t, func() bool {
		return taskStateOf(svc, "t2") == TransferStateRunning
	}, "resumed worker did not claim after previous worker exited")

	if err := svc.CancelTransfer("t2"); err != nil {
		t.Fatalf("CancelTransfer on active resumed task error = %v", err)
	}
	if got := svc.TransferTasks(); len(got) != 0 {
		t.Fatalf("active canceled task still visible = %+v", got)
	}
	waitTransferCondition(t, func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.findLocked("t2") == nil
	}, "canceled tombstone was not cleaned up")
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("part file still exists after active cancel: %v", err)
	}
}

func TestTransferPersistenceKeepsPausedAndDropsCanceled(t *testing.T) {
	dir := t.TempDir()
	partPath := filepath.Join(dir, "download", "paused.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, make([]byte, 30), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newTransferState(dir)
	st.mu.Lock()
	st.appendLocked(FileTransferTask{ID: "paused", Kind: TransferKindDownload, Name: "paused.bin", LocalPath: filepath.Join(dir, "download", "paused.bin"), TotalBytes: 100, State: TransferStatePaused})
	st.appendLocked(FileTransferTask{ID: "canceled", Kind: TransferKindDownload, Name: "canceled.bin", State: TransferStateCanceled})
	st.mu.Unlock()

	reloaded := newTransferState(dir)
	snapshot := reloaded.snapshot()
	if len(snapshot) != 1 || snapshot[0].ID != "paused" || snapshot[0].State != TransferStatePaused || snapshot[0].DoneBytes != 30 {
		t.Fatalf("reloaded paused snapshot = %+v", snapshot)
	}
	data, err := os.ReadFile(filepath.Join(dir, transferTasksFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "canceled.bin") {
		t.Fatalf("persisted tasks still contain canceled task: %s", data)
	}
}

func taskStateOf(svc *Services, id string) string {
	for _, task := range svc.TransferTasks() {
		if task.ID == id {
			return task.State
		}
	}
	return ""
}

func waitTransferCondition(t *testing.T, cond func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(message)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitClosed(t *testing.T, ch <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal(message)
	}
}

func TestUniqueLocalDownloadPathAvoidsExistingAndQueued(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "clip.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newTransferState("")
	st.mu.Lock()
	first := uniqueLocalDownloadPath(dir, "clip.mp4", st)
	st.appendLocked(FileTransferTask{
		ID: "t1", Kind: TransferKindDownload, Name: "clip.mp4", LocalPath: first, State: TransferStatePending,
	})
	second := uniqueLocalDownloadPath(dir, "clip.mp4", st)
	st.mu.Unlock()
	if first != filepath.Join(dir, "clip (1).mp4") || second != filepath.Join(dir, "clip (2).mp4") {
		t.Fatalf("paths = %q, %q", first, second)
	}
}

func TestTransferHelpers(t *testing.T) {
	if normalizeConflict("") != TransferConflictRename || normalizeConflict("bad") != TransferConflictRename {
		t.Fatal("normalizeConflict default should be rename")
	}
	if got := transferPercent(FileTransferTask{TotalBytes: 100, DoneBytes: 25}); got != 25 {
		t.Fatalf("transferPercent = %d", got)
	}
	if got := formatTransferSpeed(1536); !strings.Contains(got, "KB/s") {
		t.Fatalf("formatTransferSpeed = %q", got)
	}
}
