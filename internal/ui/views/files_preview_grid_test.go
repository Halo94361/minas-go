package views

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

func TestFilesContextMenuPreviewKeepsLoadedDetailAndPreview(t *testing.T) {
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
	waitCondition(t, tt, func() bool { return tt.HasExactText("photo.jpg") && tt.HasExactText("note.txt") }, 100*time.Millisecond, "root entries not shown")
	m := shell.filesModel

	if err := tt.Click("photo.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		p := m.previewSig.Peek()
		return p.Kind == "image" && p.Bitmap != nil && !p.Loading && !m.detailSig.Peek().Loading && tt.HasExactText("u1")
	}, 100*time.Millisecond, "image detail and preview did not load")

	if err := tt.RightClick("photo.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("查看预览") }, 50*time.Millisecond, "context menu not shown")
	if err := tt.Click("查看预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p := m.previewSig.Peek(); p.Loading || p.Kind != "image" || p.Bitmap == nil || m.detailSig.Peek().Loading {
		t.Fatalf("re-preview on selected image stuck in loading: preview=%+v detailLoading=%v", p, m.detailSig.Peek().Loading)
	}
	for i := 0; i < 10; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if tt.HasExactText("正在加载预览…") || tt.HasExactText("正在读取详细信息…") || !tt.HasExactText("u1") {
		t.Fatalf("image preview broke after context menu 查看预览; texts=%q", tt.Texts())
	}

	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		p := m.previewSig.Peek()
		return p.Kind == "text" && p.Text == "hello preview" && !p.Loading && !m.detailSig.Peek().Loading
	}, 100*time.Millisecond, "text detail and preview did not load")

	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("查看预览") }, 50*time.Millisecond, "text context menu not shown")
	if err := tt.Click("查看预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasExactText("正在加载预览…") || tt.HasExactText("正在读取详细信息…") || !tt.HasExactText("hello preview") {
		t.Fatalf("text preview broke after context menu 查看预览; texts=%q", tt.Texts())
	}
	for i := 0; i < 10; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if m.previewSig.Peek().Loading || m.detailSig.Peek().Loading || !tt.HasExactText("hello preview") {
		t.Fatalf("text preview stuck after settling; preview=%+v", m.previewSig.Peek())
	}
}

func TestFilesGridCardsStretchToFillRow(t *testing.T) {
	files := newFakeFileBackend()
	root := "/home/u1/pool0/data"
	names := make([]string, 13)
	entries := make([]app.FileEntry, 0, len(names))
	for i := range names {
		name := fmt.Sprintf("item-%02d.txt", i)
		names[i] = name
		entries = append(entries, app.FileEntry{
			Name: name, Parent: root, Path: path.Join(root, name),
			SizeBytes: 128, ModifiedMillis: 1700000000000, Category: "text",
		})
	}
	files.dirEntries = map[string][]app.FileEntry{root: entries}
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
	waitCondition(t, tt, func() bool { return tt.HasExactText(names[0]) }, 100*time.Millisecond, "custom entries not shown")
	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}

	assertFill := func(label string) {
		t.Helper()
		for i := 0; i < 6; i++ {
			tt.Frame()
		}
		type itemBox struct {
			x, y, w float32
		}
		boxes := make([]itemBox, 0, len(names))
		for _, name := range names {
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("%s: card %s not found", label, name)
			}
			if r.W < theme.FileGridCardMinWidth-0.5 || r.W > theme.FileGridCardMaxWidth+0.5 {
				t.Fatalf("%s: card %s width %.1f outside [%.1f, %.1f]", label, name, r.W, theme.FileGridCardMinWidth, theme.FileGridCardMaxWidth)
			}
			boxes = append(boxes, itemBox{x: r.X, y: r.Y, w: r.W})
		}
		sort.Slice(boxes, func(i, j int) bool {
			if math.Abs(float64(boxes[i].y-boxes[j].y)) > 4 {
				return boxes[i].y < boxes[j].y
			}
			return boxes[i].x < boxes[j].x
		})
		var rows [][]itemBox
		for _, b := range boxes {
			if len(rows) == 0 || math.Abs(float64(b.y-rows[len(rows)-1][0].y)) > 4 {
				rows = append(rows, []itemBox{b})
			} else {
				rows[len(rows)-1] = append(rows[len(rows)-1], b)
			}
		}
		if len(rows) < 2 {
			t.Fatalf("%s: expected multiple grid rows, got %d", label, len(rows))
		}
		first, last := rows[0], rows[len(rows)-1]
		if len(last) >= len(first) {
			t.Fatalf("%s: last row (%d items) not partial relative to first row (%d items)", label, len(last), len(first))
		}
		if math.Abs(float64(first[0].x-last[0].x)) > 1.5 {
			t.Fatalf("%s: rows left edges differ: first=%.1f last=%.1f", label, first[0].x, last[0].x)
		}
		// 未满的末行卡片应比整行卡片更宽（弹簧拉伸），直到触及最大宽度上限。
		if last[0].w < first[0].w-0.5 {
			t.Fatalf("%s: partial last row card width %.1f narrower than full row %.1f", label, last[0].w, first[0].w)
		}
		// 卡片较少且总宽未超上限时，整排保持左对齐、卡片等宽，右侧留空由未填满的轨道决定。
		for i := 1; i < len(first); i++ {
			if math.Abs(float64(first[i].w-first[0].w)) > 0.5 {
				t.Fatalf("%s: first row cards have unequal widths: %v", label, first)
			}
		}
	}

	assertFill("default width")
	for _, w := range []float32{1240, 1080, 980, 1320} {
		tt.Resize(w, 900)
		assertFill(fmt.Sprintf("width %.0f", w))
	}
}

func TestFilesLargeTextPreviewBoundedOnResize(t *testing.T) {
	bigText := strings.Repeat("WriterMetadata preview line 0123456789 abcdefghijklmnopqrstuvwxyz\n", 6000)
	files := newFakeFileBackend()
	files.previewByName = map[string]app.FilePreview{
		"note.txt": {Kind: "text", Name: "note.txt", Path: "/home/u1/pool0/data/note.txt", Text: bigText, Truncated: true},
	}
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
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "note.txt not shown")
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("文本内容较长，仅显示前 256 KB") && tt.HasExactText(bigText)
	}, 100*time.Millisecond, "large text preview did not load")

	checkBounded := func(label string) {
		t.Helper()
		tt.Frame()
		titleRect, ok := tt.Find("文件详情")
		if !ok {
			t.Fatalf("%s: detail title not found", label)
		}
		noteRect, ok := tt.Find("文本内容较长，仅显示前 256 KB")
		if !ok {
			t.Fatalf("%s: truncation note not found", label)
		}
		if delta := noteRect.Y - titleRect.Y; delta < theme.FilePreviewHeight || delta > 340 {
			t.Fatalf("%s: preview box pushed truncation note %.1f below title (expanded beyond fixed height?)", label, delta)
		}
	}
	checkBounded("initial")

	widths := []float32{1360, 1280, 1440, 1180, 1320, 1240, 1400}
	start := time.Now()
	for round := 0; round < 5; round++ {
		for _, w := range widths {
			tt.Resize(w, 900)
			checkBounded(fmt.Sprintf("resize %.0f", w))
		}
	}
	t.Logf("35 large-text preview resize frames took %s total (%.2f ms/frame)", time.Since(start), float64(time.Since(start).Microseconds())/1000/35)
}
