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

func TestWallDefaultZoomAndCycleButton(t *testing.T) {
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = &fakeWebHostService{}
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 1 && handles[0].lastZoom() == defaultEmbeddedPageZoom }, 200*time.Millisecond, "default 80 percent zoom applied to wall webview")
	if !tt.HasExactText("缩放 80%") {
		t.Fatal("zoom button label should show 缩放 80%")
	}
	if err := tt.Click("缩放 80%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shell.wallWeb.zoomSig.Peek() != 0.9 || handles[0].lastZoom() != 0.9 || !tt.HasExactText("缩放 90%") {
		t.Fatalf("zoom cycle to 90%% failed: sig=%v handle=%v", shell.wallWeb.zoomSig.Peek(), handles[0].lastZoom())
	}
}
