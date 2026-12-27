package views

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestFilesDetailOnDemandCloseBreadcrumbAndHeaderSort(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "root entries not shown")
	if tt.HasExactText("文件详情") {
		t.Fatalf("detail panel should be hidden before selecting a file; texts=%q", tt.Texts())
	}

	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("文件详情") && tt.HasExactText("hello preview") }, 100*time.Millisecond, "detail panel did not open")
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return !tt.HasExactText("文件详情") }, 50*time.Millisecond, "detail panel did not close")

	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return !tt.HasExactText("修改时间") && tt.HasExactText("note.txt") }, 50*time.Millisecond, "grid view not active")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("列表"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("修改时间") }, 50*time.Millisecond, "list view not restored")

	if err := tt.Click("docs"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("inner.md") }, 100*time.Millisecond, "docs folder not opened")
	if err := tt.Click("存储空间"); err != nil {
		t.Fatalf("click breadcrumb root: %v", err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") && !tt.HasExactText("inner.md") }, 100*time.Millisecond, "breadcrumb did not navigate to root")

	files.mu.Lock()
	before := len(files.queries)
	files.mu.Unlock()
	if err := tt.Click("大小"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.queries) > before && strings.Contains(lastQueryOrder(files.queries), "size")
	}, 100*time.Millisecond, "size sort not applied")
}

func lastQueryOrder(queries []app.FileQuery) string {
	if len(queries) == 0 {
		return ""
	}
	return queries[len(queries)-1].OrderBy
}
