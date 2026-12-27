package app

import (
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
		if task.ID == "t2" && task.State != TransferStateCanceled {
			t.Fatalf("canceled task state = %+v", task)
		}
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
