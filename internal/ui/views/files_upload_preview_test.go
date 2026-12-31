package views

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestFilesDropUploadAndFolderPickerFlow(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")
	m := shell.filesModel
	m.dropHoverSig.Set(false)

	r, ok := tt.Find("note.txt")
	if !ok {
		t.Fatal("note.txt row not found")
	}
	// 从列表空白区域拖拽与落下，避免点在行按钮上触发其它事件。
	point := ui.Point{X: r.X + 120, Y: r.Y + r.H + 180}
	if !tt.DragFiles(point) {
		t.Fatal("expected element to accept file drag over files page")
	}
	tt.Frame()
	if !m.dropHoverSig.Peek() || !tt.HasExactText("松开鼠标上传文件到当前目录") {
		t.Fatal("drag over banner not shown")
	}
	tmpFile := filepath.Join(t.TempDir(), "drop-me.bin")
	if err := os.WriteFile(tmpFile, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !tt.DropFiles(point, tmpFile) {
		t.Fatal("expected file drop to be handled")
	}
	waitCondition(t, tt, func() bool { return m.uploadOpen.Peek() }, 100*time.Millisecond, "upload conflict dialog opened on drop")
	if m.dropHoverSig.Peek() {
		t.Fatal("drop hover flag should reset after drop")
	}
	if err := tt.Click("自动重命名"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.uploads) == 1 && len(transfer.uploads[0]) == 1 && transfer.uploads[0][0] == tmpFile
	}, 200*time.Millisecond, "dropped file submitted to upload queue")
	transfer.mu.Lock()
	if transfer.destDir != "/home/u1/pool0/data" || transfer.uploadPolicy != app.TransferConflictRename {
		t.Errorf("drop upload dest=%q policy=%q", transfer.destDir, transfer.uploadPolicy)
	}
	transfer.mu.Unlock()

	folderPath := t.TempDir()
	shell.uploadDirPicker = func(title string) (string, bool, error) {
		return folderPath, true, nil
	}
	if err := tt.Click("上传文件夹"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return m.uploadOpen.Peek() }, 200*time.Millisecond, "folder picker result opens conflict dialog")
	waitCondition(t, tt, func() bool { return len(m.uploadPaths) == 1 && m.uploadPaths[0] == folderPath }, 100*time.Millisecond, "picked folder stored in uploadPaths")
	if err := tt.Click("同名跳过"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.uploads) == 2 && len(transfer.uploads[1]) == 1 && transfer.uploads[1][0] == folderPath && transfer.uploadPolicy == app.TransferConflictSkip
	}, 200*time.Millisecond, "folder upload submitted")
}

func TestFilesDocumentOpenWithSystemButton(t *testing.T) {
	files := newFakeFileBackend()
	root := "/home/u1/pool0/data"
	files.dirEntries = map[string][]app.FileEntry{
		root: {{Name: "manual.pdf", Parent: root, Path: root + "/manual.pdf", Category: "document", SizeBytes: 2048}},
	}
	files.previewByName = map[string]app.FilePreview{
		"manual.pdf": {Kind: "document", Name: "manual.pdf", Path: root + "/manual.pdf", MimeType: "application/pdf"},
	}
	shell, _ := newFilesSearchShell(files)
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("manual.pdf") }, 200*time.Millisecond, "pdf listed")
	if err := tt.Click("manual.pdf"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("用系统程序打开") && tt.HasExactText("文档文件，可用系统默认程序打开查看")
	}, 200*time.Millisecond, "document preview hint and button shown")
	if err := tt.Click("用系统程序打开"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.systemOpened) == 1 && files.systemOpened[0] == root+"/manual.pdf"
	}, 200*time.Millisecond, "OpenWithSystemApp called for pdf")
}
