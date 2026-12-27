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

func TestFilesNarrowWindowToolbarBreadcrumbAndHeaderNoOverlap(t *testing.T) {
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
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "files ready")
	m := shell.filesModel
	root := "/home/u1/pool0/data"
	deep := root + "/BACKUP_DATA/WindowsImageBackup/PC-BACKUP-DEMO/Backup 2026-11-14 165117"
	files.mu.Lock()
	files.dirEntries = map[string][]app.FileEntry{
		deep: {
			{Name: "11111111-2222-4333-8444-555555555555_Writer4dc.xml", Parent: deep, Path: deep + "/a.xml", SizeBytes: 17970, Category: "text"},
			{Name: "a1b2c3d4-e5f6-4a5b-8c6d-0e1f2a3b4c5d.vhdx", Parent: deep, Path: deep + "/b.vhdx", SizeBytes: 848000000, Category: "file"},
		},
	}
	files.mu.Unlock()

	m.openPath(deep)
	waitCondition(t, tt, func() bool { return m.metaSig.Peek().Ready && m.path == deep }, 100*time.Millisecond, "deep path loaded")
	m.setDetail(m.entries[0])

	overlapX := func(a, b ui.Rect) bool {
		return a.X < b.X+b.W-0.5 && b.X < a.X+a.W-0.5
	}
	unclippedByName := func(name string, onlyButton bool) []ui.Rect {
		var out []ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Name == name && (!onlyButton || a.Role == ui.RoleButton) {
				out = append(out, a.UnclippedBounds)
			}
		}
		return out
	}

	for _, width := range []float32{1240, 1120, 1042, 960, 880} {
		tt.Resize(width, 900)
		for i := 0; i < 4; i++ {
			tt.Frame()
		}

		// 列表表头按钮（含极窄时的 0 宽名称轨道）完整盒两两不重叠，也不与「标记」表头文本重叠。
		var headers []ui.Rect
		for _, label := range []string{"名称", "大小", "修改时间"} {
			rs := unclippedByName(label, true)
			if len(rs) != 1 {
				t.Fatalf("width %.0f: expected 1 header button %q, got %d", width, label, len(rs))
			}
			headers = append(headers, rs[0])
		}
		for i := 0; i < len(headers); i++ {
			for j := i + 1; j < len(headers); j++ {
				if overlapX(headers[i], headers[j]) {
					t.Fatalf("width %.0f: header buttons overlap: %+v vs %+v", width, headers[i], headers[j])
				}
			}
		}
		markR, ok := tt.Find("标记")
		if !ok {
			t.Fatalf("width %.0f: 标记 header not found", width)
		}
		if overlapX(headers[len(headers)-1], markR) {
			t.Fatalf("width %.0f: 修改时间 overlaps 标记: %+v vs %+v", width, headers[len(headers)-1], markR)
		}

		// 工具栏：面包屑所有可见段（含 ›、… 与末级文本）两两不重叠，且不侵入 上传/后退 按钮。
		upload := unclippedByName("上传", true)[0]
		back := unclippedByName("后退", true)[0]
		crumbNames := map[string]bool{
			"存储空间": true, "BACKUP_DATA": true, "WindowsImageBackup": true,
			"PC-BACKUP-DEMO": true, "Backup 2026-11-14 165117": true, "›": true, "…": true,
		}
		var crumbs []ui.Rect
		for _, a := range tt.AccessAll() {
			if !crumbNames[a.Name] {
				continue
			}
			r := a.UnclippedBounds
			if r.Y >= back.Y-10 && r.Y <= back.Y+back.H+10 {
				crumbs = append(crumbs, r)
			}
		}
		if len(crumbs) < 2 {
			t.Fatalf("width %.0f: breadcrumb segments missing; crumbs=%d", width, len(crumbs))
		}
		for i, cr := range crumbs {
			if overlapX(cr, upload) || overlapX(cr, back) {
				t.Fatalf("width %.0f: breadcrumb segment %+v overlaps toolbar buttons (back=%+v upload=%+v)", width, cr, back, upload)
			}
			for j := i + 1; j < len(crumbs); j++ {
				if overlapX(cr, crumbs[j]) {
					t.Fatalf("width %.0f: breadcrumb segments overlap: %+v vs %+v", width, cr, crumbs[j])
				}
			}
		}
	}

	// 路径切换后 crumb 重新渲染且可点击：点根目录 crumb 回到根目录。
	m.openPath(root)
	tt.Frame()
	if err := tt.Click("存储空间"); err != nil {
		t.Fatalf("click root crumb: %v", err)
	}
	m.openPath(deep)
	tt.Frame()
	if err := tt.Click("BACKUP_DATA"); err != nil {
		t.Fatalf("click BACKUP_DATA crumb: %v", err)
	}
	waitCondition(t, tt, func() bool { return m.path == root+"/BACKUP_DATA" }, 100*time.Millisecond, "BACKUP_DATA crumb did not navigate, path="+m.path)
}
