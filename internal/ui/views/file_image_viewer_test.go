package views

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type pagedViewerFileBackend struct {
	*fakeFileBackend
	mu      sync.Mutex
	full    []app.FileEntry
	pageLen int
}

func (b *pagedViewerFileBackend) List(ctx context.Context, q app.FileQuery) (app.FilePage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queries = append(b.queries, q)
	items := append([]app.FileEntry(nil), b.full...)
	sort.SliceStable(items, func(i, j int) bool {
		less := items[i].Name < items[j].Name
		if q.OrderBy == "size" {
			less = items[i].SizeBytes < items[j].SizeBytes
		}
		if q.Desc {
			return !less
		}
		return less
	})
	offset := 0
	if strings.TrimSpace(q.Token) != "" {
		if n, err := strconv.Atoi(q.Token); err == nil && n >= 0 {
			offset = n
		}
	}
	pageSize := b.pageLen
	if pageSize <= 0 {
		pageSize = len(items)
	}
	end := min(offset+pageSize, len(items))
	if offset > len(items) {
		offset = len(items)
		end = offset
	}
	nextToken := ""
	if end < len(items) {
		nextToken = strconv.Itoa(end)
	}
	out := append([]app.FileEntry(nil), items[offset:end]...)
	return app.FilePage{Entries: out, NextToken: nextToken, HasMore: nextToken != "", TotalSize: uint64(len(items))}, nil
}

func fileEntryButtonCenter(t *testing.T, tt *ui.Tester, name string) ui.Point {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name && a.Bounds.W > 0 && a.Bounds.H > 0 {
			return ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2}
		}
	}
	t.Fatalf("file entry button not found or not visible: %s", name)
	return ui.Point{}
}

func newPagedViewerShell(entries []app.FileEntry, pageLen int) (*Shell, *pagedViewerFileBackend, *fakeTransferBackend) {
	files := &pagedViewerFileBackend{fakeFileBackend: newFakeFileBackend(), full: entries, pageLen: pageLen}
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	return shell, files, transfer
}

func TestFilesDoubleClickImageViewerPagesAndZooms(t *testing.T) {
	root := "/home/u1/pool0/data"
	entries := []app.FileEntry{
		{Name: "a1.jpg", Parent: root, Path: root + "/a1.jpg", SizeBytes: 100, Category: "image"},
		{Name: "b.txt", Parent: root, Path: root + "/b.txt", SizeBytes: 20, Category: "text"},
		{Name: "c2.jpg", Parent: root, Path: root + "/c2.jpg", SizeBytes: 200, Category: "image"},
		{Name: "docs", Parent: root, Path: root + "/docs", IsDir: true, Category: "folder"},
		{Name: "d3.jpg", Parent: root, Path: root + "/d3.jpg", SizeBytes: 300, Category: "image"},
		{Name: "e4.jpg", Parent: root, Path: root + "/e4.jpg", SizeBytes: 400, Category: "image"},
	}
	shell, files, _ := newPagedViewerShell(entries, 2)
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("a1.jpg") && tt.HasExactText("b.txt") }, 100*time.Millisecond, "first page not shown")
	m := shell.filesModel

	// 单击只选中并打开右侧详情，不打开大图查看器。
	if err := tt.Click("a1.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("文件详情") }, 100*time.Millisecond, "single click detail panel missing")
	tt.Frame()
	if shell.fileViewerOpen.Peek() {
		t.Fatal("single click must not open image viewer")
	}

	// 双击打开查看器，并从后台分页汇总出目录全部 4 张图片（排除文本与文件夹）。
	center := fileEntryButtonCenter(t, tt, "a1.jpg")
	tt.ClickCount(center, 1)
	tt.ClickCount(center, 2)
	waitCondition(t, tt, func() bool { return shell.fileViewerOpen.Peek() && tt.HasExactText("第 1 / 4 张") }, 200*time.Millisecond, "double click viewer or full image list not ready")

	// 左右键与两侧按钮翻页，边界停住。
	tt.Key(0, ui.KeyRight)
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 2 / 4 张") }, 100*time.Millisecond, "KeyRight did not go next")
	if err := tt.Click("›"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 3 / 4 张") }, 100*time.Millisecond, "next button did not go next")
	tt.Key(0, ui.KeyEnd)
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 4 / 4 张") }, 100*time.Millisecond, "KeyEnd did not go last")
	tt.Key(0, ui.KeyRight)
	if !tt.HasExactText("第 4 / 4 张") {
		t.Fatalf("viewer should stop at last image; texts=%q", tt.Texts())
	}
	if err := tt.Click("‹"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 3 / 4 张") }, 100*time.Millisecond, "prev button did not go prev")
	tt.Key(0, ui.KeyHome)
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 1 / 4 张") }, 100*time.Millisecond, "KeyHome did not go first")
	tt.Key(0, ui.KeyLeft)
	if !tt.HasExactText("第 1 / 4 张") {
		t.Fatalf("viewer should stop at first image; texts=%q", tt.Texts())
	}

	// 查看器内翻页不改变背后的文件选中项。
	if got := m.detailSig.Peek().Entry.Path; got != root+"/a1.jpg" {
		t.Fatalf("background file selection changed while paging viewer: %s", got)
	}

	// 缩放按钮与双击画面复位。
	if err := tt.Click("放大"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("125%") }, 50*time.Millisecond, "zoom in did not update label")
	if err := tt.Click("缩小"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("100%") }, 50*time.Millisecond, "zoom out did not update label")

	// 查看器快捷键左右键不触发文件页选中移动。
	tt.Key(0, ui.KeyRight)
	waitCondition(t, tt, func() bool { return tt.HasExactText("第 2 / 4 张") }, 50*time.Millisecond, "KeyRight after zoom test failed")
	if got := m.detailSig.Peek().Entry.Path; got != root+"/a1.jpg" {
		t.Fatalf("file page consumed arrow key behind modal viewer: %s", got)
	}

	// Esc 关闭查看器。
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool { return !shell.fileViewerOpen.Peek() && !tt.HasExactText("适应窗口") }, 100*time.Millisecond, "Esc did not close and dispose viewer")

	// 网格视图双击第 4 张从对应索引打开（先把主列表分页加载完，让网格包含 e4.jpg）。
	for m.metaSig.Peek().HasMore {
		before := len(m.entriesSig.Peek())
		m.startLoadMore()
		waitCondition(t, tt, func() bool { return !m.metaSig.Peek().Loading && len(m.entriesSig.Peek()) > before }, 100*time.Millisecond, "load more page failed")
	}
	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return m.viewGridSig.Peek() && tt.HasExactText("e4.jpg") }, 100*time.Millisecond, "grid view not shown")
	c4 := fileEntryButtonCenter(t, tt, "e4.jpg")
	tt.ClickCount(c4, 1)
	tt.ClickCount(c4, 2)
	waitCondition(t, tt, func() bool { return shell.fileViewerOpen.Peek() && tt.HasExactText("第 4 / 4 张") }, 200*time.Millisecond, "grid double click did not open viewer at clicked image")
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool { return !shell.fileViewerOpen.Peek() && !tt.HasExactText("适应窗口") }, 100*time.Millisecond, "Esc did not close and dispose grid-opened viewer")

	// 右键菜单「打开大图」入口。
	if err := tt.RightClick("c2.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("打开大图") }, 50*time.Millisecond, "context menu 打开大图 missing")
	if err := tt.Click("打开大图"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return shell.fileViewerOpen.Peek() && tt.HasExactText("第 2 / 4 张") }, 200*time.Millisecond, "context menu 打开大图 did not open at c2.jpg")

	files.mu.Lock()
	calls := append([]string(nil), files.originalCalls...)
	files.mu.Unlock()
	if len(calls) == 0 {
		t.Fatal("viewer never requested OriginalImage")
	}
}

func TestFilesArrowKeysMoveSelectionWithoutCanvasScroll(t *testing.T) {
	root := "/home/u1/pool0/data"
	entries := make([]app.FileEntry, 40)
	for i := range entries {
		name := fmt.Sprintf("item-%02d.txt", i)
		entries[i] = app.FileEntry{
			Name: name, Parent: root, Path: root + "/" + name,
			SizeBytes: uint64(100 + i), Category: "text",
		}
	}
	shell, _, _ := newPagedViewerShell(entries, len(entries))
	tt := ui.NewTester(shell.Home, 1200, 800)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("item-00.txt") }, 100*time.Millisecond, "list entries not shown")
	m := shell.filesModel

	// 刚点进「文件」页（焦点未点过任何条目）直接按方向键就应移动文件选中框，而不是侧栏焦点或画布。
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if got := m.detailSig.Peek().Entry.Path; got != entries[0].Path {
		t.Fatalf("KeyDown right after entering files selected %s, want %s", got, entries[0].Path)
	}
	tt.Key(0, ui.KeyUp)

	if err := tt.Click("item-00.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("文件详情") }, 100*time.Millisecond, "detail panel not open")
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	r0Before, ok := tt.Find("item-00.txt")
	if !ok {
		t.Fatal("item-00 not found")
	}

	// 列表上下与左右移动选中框，可见范围内 ScrollView 不自行滚动。
	tt.Key(0, ui.KeyDown)
	if got := m.detailSig.Peek().Entry.Path; got != entries[1].Path {
		t.Fatalf("KeyDown selected %s, want %s", got, entries[1].Path)
	}
	tt.Key(0, ui.KeyDown)
	if got := m.detailSig.Peek().Entry.Path; got != entries[2].Path {
		t.Fatalf("second KeyDown selected %s, want %s", got, entries[2].Path)
	}
	tt.Key(0, ui.KeyUp)
	if got := m.detailSig.Peek().Entry.Path; got != entries[1].Path {
		t.Fatalf("KeyUp selected %s, want %s", got, entries[1].Path)
	}
	tt.Key(0, ui.KeyRight)
	if got := m.detailSig.Peek().Entry.Path; got != entries[2].Path {
		t.Fatalf("KeyRight selected %s, want %s", got, entries[2].Path)
	}
	tt.Key(0, ui.KeyLeft)
	if got := m.detailSig.Peek().Entry.Path; got != entries[1].Path {
		t.Fatalf("KeyLeft selected %s, want %s", got, entries[1].Path)
	}
	r0After, _ := tt.Find("item-00.txt")
	if diff := r0After.Y - r0Before.Y; diff < -0.5 || diff > 0.5 {
		t.Fatalf("canvas scrolled by %.1f while moving selection within visible rows", diff)
	}

	// 连续向下移出首屏，选中项自动滚动到可见区域。
	for i := 0; i < 25; i++ {
		tt.Key(0, ui.KeyDown)
	}
	if got := m.detailSig.Peek().Entry.Path; got != entries[26].Path {
		t.Fatalf("after 25 more KeyDown selected %s, want %s", got, entries[26].Path)
	}
	waitCondition(t, tt, func() bool {
		r, ok := tt.Find("item-26.txt")
		return ok && r.W > 0 && r.Y > 150 && r.Y < 740
	}, 50*time.Millisecond, "keyboard selection did not scroll into view")

	// 网格模式：点选卡片后，左右步进 1 张，上下步进列数。
	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return m.viewGridSig.Peek() && m.gridWidthSig.Peek() > 0 }, 50*time.Millisecond, "grid view switch failed")
	tt.Frame()
	const anchor = 5
	m.revealPathSig.Set(entries[anchor].Path)
	tt.Frame()
	tt.ClickAt(fileEntryButtonCenter(t, tt, entries[anchor].Name))
	waitCondition(t, tt, func() bool { return m.detailSig.Peek().Entry.Path == entries[anchor].Path }, 50*time.Millisecond, "grid card click did not select")
	cols := fileGridColumns(m.gridWidthSig.Peek())
	if cols < 2 {
		t.Fatalf("expected multiple grid columns, got %d (width=%.1f)", cols, m.gridWidthSig.Peek())
	}
	tt.Key(0, ui.KeyDown)
	if got := m.detailSig.Peek().Entry.Path; got != entries[anchor+cols].Path {
		t.Fatalf("grid KeyDown selected %s, want index %d (%s)", got, anchor+cols, entries[anchor+cols].Path)
	}
	tt.Key(0, ui.KeyRight)
	if got := m.detailSig.Peek().Entry.Path; got != entries[anchor+cols+1].Path {
		t.Fatalf("grid KeyRight selected %s, want %s", got, entries[anchor+cols+1].Path)
	}
	tt.Key(0, ui.KeyLeft)
	if got := m.detailSig.Peek().Entry.Path; got != entries[anchor+cols].Path {
		t.Fatalf("grid KeyLeft selected %s, want %s", got, entries[anchor+cols].Path)
	}
	tt.Key(0, ui.KeyUp)
	if got := m.detailSig.Peek().Entry.Path; got != entries[anchor].Path {
		t.Fatalf("grid KeyUp selected %s, want %s", got, entries[anchor].Path)
	}

	// 重命名模态框打开期间，方向键留给输入框/弹窗，不移动文件选中项。
	beforeRenameKeys := m.detailSig.Peek().Entry.Path
	shell.filePromptRename(m, entries[0])
	waitCondition(t, tt, func() bool { return m.nameOpen.Peek() && tt.HasExactText("重命名") }, 50*time.Millisecond, "rename dialog not open")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyLeft)
	if got := m.detailSig.Peek().Entry.Path; got != beforeRenameKeys {
		t.Fatalf("modal rename dialog leaked arrow keys to file list: before=%s after=%s", beforeRenameKeys, got)
	}
}

func TestDecodeFileViewerImageSourceSupportsBitmapAndSVG(t *testing.T) {
	src, w, h, err := decodeFileViewerImageSource(testPNG)
	if err != nil || src == nil || w != 4 || h != 3 {
		t.Fatalf("decode PNG got (%T, %d, %d, %v), want 4x3 bitmap", src, w, h, err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80"><rect width="120" height="80" fill="#26a66b"/></svg>`)
	src2, w2, h2, err2 := decodeFileViewerImageSource(svg)
	if err2 != nil || src2 == nil || w2 != 120 || h2 != 80 {
		t.Fatalf("decode SVG got (%T, %d, %d, %v), want 120x80 source", src2, w2, h2, err2)
	}
}
