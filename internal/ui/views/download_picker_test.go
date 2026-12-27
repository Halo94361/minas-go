package views

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type pickerReply struct {
	dir string
	ok  bool
}

func newPickerScript(replies ...pickerReply) (picker func(title, initial string) (string, bool, error), initialDirs func() []string) {
	var mu sync.Mutex
	seen := make([]string, 0, len(replies))
	index := 0
	picker = func(title, initial string) (string, bool, error) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, initial)
		if index >= len(replies) {
			return "", false, nil
		}
		reply := replies[index]
		index++
		return reply.dir, reply.ok, nil
	}
	initialDirs = func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
	return picker, initialDirs
}

func TestFileDownloadPickerRemembersAndCancelDoesNotSubmit(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{downloadDir: "D:/InitialDefault"}
	picker, initialDirs := newPickerScript(
		pickerReply{dir: "D:/DownloadsA", ok: true},
		pickerReply{dir: "D:/DownloadsB", ok: true},
		pickerReply{ok: false},
	)
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	shell.downloadDirPicker = picker
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "entries not shown")

	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("hello preview") }, 50*time.Millisecond, "detail 1 not shown")
	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return !shell.filesModel.downloadPicking.Peek() && len(transfer.savedDownloadDirSnapshot()) == 1
	}, 100*time.Millisecond, "first download flow not finished")

	if err := tt.Click("photo.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(transfer.downloadDestsSnapshot()) == 1 }, 50*time.Millisecond, "first download submitted")
	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return !shell.filesModel.downloadPicking.Peek() && len(transfer.savedDownloadDirSnapshot()) == 2
	}, 100*time.Millisecond, "second download flow not finished")

	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return !shell.filesModel.downloadPicking.Peek() && len(initialDirs()) == 3 }, 100*time.Millisecond, "cancel picker flow not finished")

	initials := initialDirs()
	if initials[0] != "D:/InitialDefault" || initials[1] != "D:/DownloadsA" || initials[2] != "D:/DownloadsB" {
		t.Fatalf("picker initial dirs do not follow remembered location: %v", initials)
	}
	dests := transfer.downloadDestsSnapshot()
	if len(dests) != 2 || dests[0] != "D:/DownloadsA" || dests[1] != "D:/DownloadsB" {
		t.Fatalf("submit dest dirs = %v, want [D:/DownloadsA D:/DownloadsB]", dests)
	}
	if len(transfer.savedDownloadDirSnapshot()) != 2 {
		t.Fatal("canceled dialog should not overwrite remembered dir")
	}
}

func TestFolderAndMixedDownloadEntryPoints(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	picker, initialDirs := newPickerScript(
		pickerReply{dir: "D:/FolderTarget", ok: true},
		pickerReply{dir: "D:/MixedTarget", ok: true},
		pickerReply{ok: false},
	)
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	shell.downloadDirPicker = picker
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("docs") }, 100*time.Millisecond, "folder entry not shown")

	if err := tt.RightClick("docs"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下载"); err != nil {
		t.Fatalf("click context menu download: %v", err)
	}
	waitCondition(t, tt, func() bool {
		return !shell.filesModel.downloadPicking.Peek() && len(transfer.downloadBatchesSnapshot()) == 1
	}, 100*time.Millisecond, "folder context download not submitted")
	if batch := transfer.downloadBatchesSnapshot()[0]; len(batch) != 1 || !batch[0].IsDir || batch[0].Name != "docs" {
		t.Fatalf("context download did not pass folder spec: %+v", batch)
	}

	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("docs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("已选 2 项") }, 50*time.Millisecond, "mixed selection count missing")
	if err := tt.Click("下载选中"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return !shell.filesModel.downloadPicking.Peek() && len(transfer.downloadBatchesSnapshot()) == 2
	}, 100*time.Millisecond, "mixed batch download not submitted")
	secondBatch := transfer.downloadBatchesSnapshot()[1]
	if len(secondBatch) != 2 {
		t.Fatalf("mixed batch spec count = %d, want 2: %+v", len(secondBatch), secondBatch)
	}
	seenFolder, seenFile := false, false
	for _, spec := range secondBatch {
		if spec.Name == "docs" && spec.IsDir {
			seenFolder = true
		}
		if spec.Name == "note.txt" && !spec.IsDir {
			seenFile = true
		}
	}
	if !seenFolder || !seenFile {
		t.Fatalf("mixed batch lost folder or file flag: %+v", secondBatch)
	}

	if err := tt.Click("退出多选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("docs"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("详情"); err != nil {
		t.Fatalf("open folder detail: %v", err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("打开文件夹") && tt.HasExactText("文件夹详情") }, 100*time.Millisecond, "folder detail actions not shown")
	if err := tt.Click("下载"); err != nil {
		t.Fatalf("click folder detail download: %v", err)
	}
	waitCondition(t, tt, func() bool { return !shell.filesModel.downloadPicking.Peek() && len(initialDirs()) == 3 }, 100*time.Millisecond, "detail folder download flow not finished")

	initials := initialDirs()
	if initials[1] != "D:/FolderTarget" || initials[2] != "D:/MixedTarget" {
		t.Fatalf("remembered dir not reused across folder entry points: %v", initials)
	}
	if len(transfer.downloadBatchesSnapshot()) != 2 {
		t.Fatalf("cancelled detail download submitted tasks: %d batches", len(transfer.downloadBatchesSnapshot()))
	}
}

func (f *fakeTransferBackend) downloadDestsSnapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.downloadDests...)
}

func (f *fakeTransferBackend) savedDownloadDirSnapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.savedDownloadDir...)
}

func (f *fakeTransferBackend) downloadBatchesSnapshot() [][]app.FileDownloadSpec {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]app.FileDownloadSpec, len(f.downloadBatches))
	for i, batch := range f.downloadBatches {
		out[i] = append([]app.FileDownloadSpec(nil), batch...)
	}
	return out
}
