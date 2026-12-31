package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestWallEntryLazyLoadAndLeaveDestroy(t *testing.T) {
	svc := &fakeWebHostService{}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = svc
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()

	// 启动后默认在概览，不创建任何影视墙 WebView。
	tt.Frame()
	if len(handles) != 0 || svc.callCount() != 0 {
		t.Fatalf("wall webview created at app startup: handles=%d calls=%d", len(handles), svc.callCount())
	}
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return len(handles) == 1 && len(handles[0].loaded) == 1 && tt.HasExactText("刷新页面")
	}, 300*time.Millisecond, "wall webview created and loaded on entry")

	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !handles[0].closed || shell.wallWeb.mounted {
		t.Fatalf("wall webview not destroyed after leaving wall page: closed=%v mounted=%v", handles[0].closed, shell.wallWeb.mounted)
	}

	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 2 && len(handles[1].loaded) == 1 }, 300*time.Millisecond, "wall webview recreated on re-entry")
}

func TestWallOpenVideoBridgeStartsNativePlayerAndCloses(t *testing.T) {
	origOpen := openNativeVideoPlayer
	openedURLs := []string{}

	openNativeVideoPlayer = func(url string) (*ui.VideoPlayer, error) {
		openedURLs = append(openedURLs, url)
		return ui.NewVideoPlayer(&fakeVideoDecoder{})
	}
	t.Cleanup(func() { openNativeVideoPlayer = origOpen })

	wh := &fakeWebHostService{}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = wh
	shell.webViewFactory = func() (webViewHandle, error) { return newFakeWebViewHandle(), nil }
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return shell.wallWeb.handle != nil }, 200*time.Millisecond, "wall loaded")

	// 模拟桥接 openvideo 事件通过事件总线推到主窗口。
	wh.mu.Lock()
	listeners := append([]func(app.WebHostEvent){}, wh.listeners...)
	wh.mu.Unlock()
	for _, fn := range listeners {
		fn(app.WebHostEvent{
			Type: "openvideo", Source: "wall", Name: "星际穿越.mkv",
			MediaPath: "/home/u1/pool0/data/星际穿越.mkv", StreamURL: "http://127.0.0.1:19999/stream/abc.mkv",
			Index: 0, Total: 1,
		})
	}
	waitCondition(t, tt, func() bool {
		wp := shell.wallPlayer
		return wp != nil && wp.openSig.Peek() && wp.playerSig.Peek() != nil && wp.playerSig.Peek().IsPlaying()
	}, 300*time.Millisecond, "native player opened and playing")
	if len(openedURLs) != 1 || openedURLs[0] != "http://127.0.0.1:19999/stream/abc.mkv" {
		t.Fatalf("player opened URLs = %v", openedURLs)
	}
	if !tt.HasExactText("星际穿越.mkv") {
		t.Fatal("wall player title not shown")
	}

	// 暂停按钮切换播放状态。
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shell.wallPlayer.playerSig.Peek().IsPlaying() {
		t.Fatal("expected pause button to pause playback")
	}

	// Esc 关闭弹窗并停止声音/关闭播放器。
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool {
		return !shell.wallPlayer.openSig.Peek() && shell.wallPlayer.playerSig.Peek() == nil
	}, 200*time.Millisecond, "escape closes wall player and releases player")
}

func TestWallOpenMediaDirAndGoBackEvents(t *testing.T) {
	root := "/home/u1/pool0/data"
	files := newFakeFileBackend()
	files.dirEntries = map[string][]app.FileEntry{
		root + "/movies": {{Name: "a.mkv", Parent: root + "/movies", Path: root + "/movies/a.mkv", Category: "video"}},
	}
	wh := &fakeWebHostService{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
	}{files, files})
	shell.webHostService = wh
	shell.webViewFactory = func() (webViewHandle, error) { return newFakeWebViewHandle(), nil }
	tt := ui.NewTester(shell.Home, 1400, 900)
	defer tt.Close()
	tt.Frame()

	// 先去任务/概览再进影视墙，goback 应回到先前页面。
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return shell.wallWeb.handle != nil }, 200*time.Millisecond, "wall entered")

	wh.mu.Lock()
	listeners := append([]func(app.WebHostEvent){}, wh.listeners...)
	wh.mu.Unlock()
	for _, fn := range listeners {
		fn(app.WebHostEvent{Type: "goback", Source: "wall"})
	}
	waitCondition(t, tt, func() bool { return shell.page.Peek() == "files" }, 200*time.Millisecond, "goback returns to previous non-wall page")

	// 切回影视墙再触发 openMediaDir。
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return shell.wallWeb.handle != nil }, 200*time.Millisecond, "wall re-entered")
	for _, fn := range listeners {
		fn(app.WebHostEvent{Type: "openMediaDir", Source: "wall", MediaPath: root + "/movies/a.mkv"})
	}
	waitCondition(t, tt, func() bool {
		return shell.page.Peek() == "files" && shell.filesModel.path == root+"/movies" && tt.HasExactText("a.mkv")
	}, 300*time.Millisecond, "openMediaDir navigates to containing folder in files page")
}

func TestWallStepZoomAndPersistence(t *testing.T) {
	wh := &fakeWebHostService{zoom: 0.65}
	shell := NewShell(struct {
		app.DashboardService
		app.WebHostService
	}{&fakeDashboardService{}, wh})
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	// 启动读取持久化的 65%，未进入影视墙前不建 WebView。
	if shell.webZoomSig.Peek() != 0.65 {
		t.Fatalf("initial zoom from saved config = %v, want 0.65", shell.webZoomSig.Peek())
	}
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 1 && handles[0].lastZoom() == 0.65 }, 200*time.Millisecond, "saved 65 percent zoom applied on entry")
	if !tt.HasExactText("65%") {
		t.Fatal("zoom label should show 65%")
	}

	// 5% 步进：65 -> 60 -> 65 -> 70 -> 75，且依次持久化。
	if err := tt.Click("缩小"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return wh.savedZoomCount() == 1 && tt.HasExactText("60%") && handles[0].lastZoom() == 0.6 }, 200*time.Millisecond, "step down to 60% and persisted")

	for i := 0; i < 3; i++ {
		if err := tt.Click("放大"); err != nil {
			t.Fatal(err)
		}
	}
	waitCondition(t, tt, func() bool {
		return wh.savedZoomCount() == 4 && tt.HasExactText("75%") && handles[0].lastZoom() == 0.75
	}, 200*time.Millisecond, "three steps up to 75% persisted")

	// 离开再进入新 WebView 仍使用最后保存的 75%。
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 2 && handles[1].lastZoom() == 0.75 }, 200*time.Millisecond, "re-enter wall applies persisted 75% to new webview")
}
