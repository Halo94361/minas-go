package views

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

func TestToolbarButtonsAndSegmentsShareHeightAndAlignment(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{tasks: []app.FileTransferTask{{
		ID: "r1", Kind: app.TransferKindDownload, Name: "clip.bin", State: app.TransferStateRunning, TotalBytes: 100,
	}}}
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
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "files ready")
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	sortGroup := toolbarGroupRect(t, tt, "排序字段")
	viewGroup := toolbarGroupRect(t, tt, "视图方式")
	for _, label := range []string{"刷新", "回收站", "升序", "隐藏文件", "多选"} {
		r := toolbarButtonRect(t, tt, label)
		if math.Abs(float64(r.Y-sortGroup.Y)) > 0.5 || math.Abs(float64(r.H-sortGroup.H)) > 0.5 {
			t.Fatalf("row2 control %q misaligned with segments: button=%+v segments=%+v", label, r, sortGroup)
		}
	}
	if math.Abs(float64(viewGroup.Y-sortGroup.Y)) > 0.5 || math.Abs(float64(viewGroup.H-sortGroup.H)) > 0.5 {
		t.Fatalf("segments rows misaligned: sort=%+v view=%+v", sortGroup, viewGroup)
	}
	assertControlHeight(t, "sort segments", sortGroup)
	assertControlHeight(t, "view segments", viewGroup)

	backButton := toolbarButtonRect(t, tt, "后退")
	titleTextFound := false
	for _, a := range tt.AccessAll() {
		if a.Name == "共 4 个项目" && a.Bounds.W > 0 {
			gap := backButton.X - (a.Bounds.X + a.Bounds.W)
			if gap < 4 || gap > theme.Space4+2 {
				t.Fatalf("title to back-button gap = %v, expected natural toolbar spacing; title=%+v back=%+v", gap, a.Bounds, backButton)
			}
			titleTextFound = true
		}
	}
	if !titleTextFound {
		t.Fatal("title count text not found")
	}

	shell.page.Set("tasks")
	tt.Frame()
	waitCondition(t, tt, func() bool { return tt.HasExactText("clip.bin") }, 50*time.Millisecond, "tasks shown")
	taskSource := toolbarGroupRect(t, tt, "任务来源")
	refresh := toolbarButtonRect(t, tt, "刷新")
	if math.Abs(float64(taskSource.Y-refresh.Y)) > 0.5 || math.Abs(float64(taskSource.H-refresh.H)) > 0.5 {
		t.Fatalf("task header top-right controls misaligned: segments=%+v refresh=%+v", taskSource, refresh)
	}
	assertControlHeight(t, "task source segments", taskSource)
	assertControlHeight(t, "task refresh", refresh)

	tt.Resize(1042, 768)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	assertControlHeight(t, "narrow task source", toolbarGroupRect(t, tt, "任务来源"))
	assertControlHeight(t, "narrow task refresh", toolbarButtonRect(t, tt, "刷新"))

	shell.page.Set("files")
	tt.Resize(1042, 768)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	narrowSort := toolbarGroupRect(t, tt, "排序字段")
	for _, label := range []string{"刷新", "回收站", "升序", "隐藏文件", "多选"} {
		r := toolbarButtonRect(t, tt, label)
		if math.Abs(float64(r.Y-narrowSort.Y)) > 0.5 || math.Abs(float64(r.H-narrowSort.H)) > 0.5 {
			t.Fatalf("narrow row2 control %q wrapped or misaligned: button=%+v segments=%+v", label, r, narrowSort)
		}
	}
}

func toolbarButtonRect(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == label && a.Bounds.W > 0 {
			return a.Bounds
		}
	}
	t.Fatalf("button %q not found; texts=%q", label, tt.Texts())
	return ui.Rect{}
}

func toolbarGroupRect(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Name == label && !a.Segment && a.Role != ui.RoleButton && a.Bounds.W > 0 {
			return a.Bounds
		}
	}
	t.Fatalf("group %q not found; texts=%q", label, tt.Texts())
	return ui.Rect{}
}

func assertControlHeight(t *testing.T, label string, r ui.Rect) {
	t.Helper()
	if math.Abs(float64(r.H-theme.ControlHeight)) > 0.5 {
		t.Fatalf("%s height = %v, want %v", label, r.H, theme.ControlHeight)
	}
}
