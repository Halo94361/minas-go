package views

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type favoriteAction struct {
	Paths    []string
	Favorite bool
}

func (f *fakeFileBackend) Favorites(ctx context.Context, query app.FileQuery) (app.FilePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := append([]app.FileEntry(nil), f.favoriteItems...)
	return app.FilePage{Entries: items, TotalSize: uint64(len(items))}, nil
}

func (f *fakeFileBackend) SetFavorite(ctx context.Context, paths []string, favorite bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.favActions = append(f.favActions, favoriteAction{Paths: append([]string(nil), paths...), Favorite: favorite})
	return nil
}

func (f *fakeFileBackend) SearchHistory(ctx context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.searchHistory...), nil
}

func (f *fakeFileBackend) ClearSearchHistory(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clearHistoryN++
	f.searchHistory = nil
	return nil
}

func (f *fakeFileBackend) OpenHistory(ctx context.Context) ([]app.FileEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]app.FileEntry(nil), f.openHistory...), nil
}

func (f *fakeFileBackend) DeleteOpenHistory(ctx context.Context, paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delOpenCalls = append(f.delOpenCalls, append([]string(nil), paths...))
	remove := map[string]bool{}
	for _, p := range paths {
		remove[p] = true
	}
	kept := make([]app.FileEntry, 0, len(f.openHistory))
	for _, item := range f.openHistory {
		if !remove[item.Path] {
			kept = append(kept, item)
		}
	}
	f.openHistory = kept
	return nil
}

func clickRadioSegment(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRadio && a.Name == label && a.Bounds.W > 0 {
			tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			tt.Frame()
			return
		}
	}
	t.Fatalf("radio segment %q not found", label)
}

func newFilesSearchShell(files *fakeFileBackend) (*Shell, *fakeTransferBackend) {
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	return shell, transfer
}

func TestFilesSearchFlowTypeScopeAndHistory(t *testing.T) {
	files := newFakeFileBackend()
	files.searchHistory = []string{"季度报表"}
	files.searchResult = app.FilePage{
		Entries:   []app.FileEntry{{Name: "invoice-report.pdf", Path: "/home/u1/pool0/data/invoice-report.pdf", Category: "document", SizeBytes: 20}},
		TotalSize: 1,
	}
	shell, _ := newFilesSearchShell(files)
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")

	if err := tt.Click("搜索文件输入框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("invoice")
	waitCondition(t, tt, func() bool { return shell.filesModel.searchInput.Peek() == "invoice" }, 100*time.Millisecond, "keyword typed")
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return shell.filesModel.searchActiveSig.Peek() && len(files.searchCalls) >= 1 && tt.HasExactText("invoice-report.pdf")
	}, 200*time.Millisecond, "search results shown")
	files.mu.Lock()
	first := files.searchCalls[len(files.searchCalls)-1]
	files.mu.Unlock()
	if first.Keyword != "invoice" || first.Type != app.FileSearchTypeAll || first.ScopeCurrent {
		t.Fatalf("first search query = %+v", first)
	}

	clickRadioSegment(t, tt, "文档")
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.searchCalls) >= 2 && files.searchCalls[len(files.searchCalls)-1].Type == app.FileSearchTypeDocument
	}, 200*time.Millisecond, "type filter switched to document")

	if err := tt.Click("仅当前目录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return files.searchCalls[len(files.searchCalls)-1].ScopeCurrent &&
			files.searchCalls[len(files.searchCalls)-1].Parent == "/home/u1/pool0/data"
	}, 200*time.Millisecond, "scope current toggled")

	waitCondition(t, tt, func() bool { return tt.HasExactText("清空搜索历史") }, 100*time.Millisecond, "history clear button visible")
	if err := tt.Click("清空搜索历史"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return files.clearHistoryN == 1 && len(shell.filesModel.searchHistorySig.Peek()) == 0
	}, 200*time.Millisecond, "search history cleared")

	if err := tt.Click("退出搜索"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return !shell.filesModel.searchActiveSig.Peek() && tt.HasExactText("note.txt") }, 200*time.Millisecond, "exited search back to browse")
}

func TestFilesFavoriteModeAndContextToggle(t *testing.T) {
	files := newFakeFileBackend()
	root := "/home/u1/pool0/data"
	files.favoriteItems = []app.FileEntry{{
		Name: "starred.txt", Parent: root, Path: root + "/starred.txt", Category: "text", Favorite: true, SizeBytes: 9,
	}}
	shell, _ := newFilesSearchShell(files)
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")

	clickRadioSegment(t, tt, "收藏")
	waitCondition(t, tt, func() bool {
		return shell.filesModel.sourceModeSig.Peek() == "favorite" && tt.HasExactText("starred.txt")
	}, 200*time.Millisecond, "favorite list loaded")

	if err := tt.RightClick("starred.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.favActions) == 1 && !files.favActions[0].Favorite && !tt.HasExactText("starred.txt")
	}, 200*time.Millisecond, "unfavorite removed row from favorite mode")

	clickRadioSegment(t, tt, "文件")
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") && tt.HasExactText("photo.jpg") }, 200*time.Millisecond, "back to file browse")
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加收藏"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.favActions) == 2 && files.favActions[1].Favorite
	}, 200*time.Millisecond, "favorite added from context menu")
}

func TestFilesRecentOpenClearAndRemove(t *testing.T) {
	files := newFakeFileBackend()
	root := "/home/u1/pool0/data"
	files.openHistory = []app.FileEntry{
		{Name: "recent-a.txt", Parent: root, Path: root + "/recent-a.txt", Category: "text", AccessMillis: 200},
		{Name: "recent-b.txt", Parent: root, Path: root + "/recent-b.txt", Category: "text", AccessMillis: 100},
	}
	shell, _ := newFilesSearchShell(files)
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")

	clickRadioSegment(t, tt, "最近")
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("recent-a.txt") && tt.HasExactText("recent-b.txt")
	}, 200*time.Millisecond, "recent list loaded")

	if err := tt.RightClick("recent-b.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("从最近打开移除"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return !tt.HasExactText("recent-b.txt") && tt.HasExactText("recent-a.txt") }, 200*time.Millisecond, "single recent removed")

	if err := tt.Click("清空打开记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认清空记录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.openHistory) == 0 && len(shell.filesModel.entriesSig.Peek()) == 0
	}, 200*time.Millisecond, "all recent records cleared")
}
