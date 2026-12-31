package views

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type fakeWebViewHandle struct {
	tw     *ui.TestWebView
	mu     sync.Mutex
	loaded []string
	zooms  []float64
	closed bool
	evalJS []string
	onNav  func(e *mygo.NavigateEvent)
}

func newFakeWebViewHandle() *fakeWebViewHandle {
	return &fakeWebViewHandle{tw: &ui.TestWebView{}}
}

func (h *fakeWebViewHandle) NativeView() ui.NativeWebView { return h.tw }

func (h *fakeWebViewHandle) SetZoomFactor(f float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.zooms = append(h.zooms, f)
}

func (h *fakeWebViewHandle) lastZoom() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.zooms) == 0 {
		return 0
	}
	return h.zooms[len(h.zooms)-1]
}

func (h *fakeWebViewHandle) handleCountLoaded() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.loaded)
}
func (h *fakeWebViewHandle) LoadURL(url string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loaded = append(h.loaded, url)
	return nil
}
func (h *fakeWebViewHandle) OnWillNavigate(fn func(e *mygo.NavigateEvent)) func() {
	h.onNav = fn
	return func() { h.onNav = nil }
}
func (h *fakeWebViewHandle) EvalContext(ctx context.Context, code string) (any, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.evalJS = append(h.evalJS, code)
	return nil, nil
}
func (h *fakeWebViewHandle) Focus() {}
func (h *fakeWebViewHandle) Close() {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
}

type fakeWebHostService struct {
	mu         sync.Mutex
	calls      []string
	urls       map[string]string
	err        error
	blockCh    chan struct{}
	listeners  []func(app.WebHostEvent)
	pluginList []app.WebPluginInfo
	zoom       float64
	savedZooms []float64

	subTracks        map[string][]app.SubtitleTrack
	subTexts         map[string]string
	subTrackErr      error
	subTextErr       error
	onlineResults    []app.OnlineSubtitleResult
	onlineErr        error
	addOnlineResult  app.OnlineSubtitleAddResult
	addOnlineErr     error
	addOnlineReqs    []app.AddOnlineSubtitleRequest
	streamURLs       map[string]string
	preparedPaths    []string
	lastSearchKey    string
	lastSearchedPath string
}

func (f *fakeWebHostService) VideoSubtitleTracks(ctx context.Context, videoPath string) ([]app.SubtitleTrack, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subTrackErr != nil {
		return nil, f.subTrackErr
	}
	return f.subTracks[videoPath], nil
}

func (f *fakeWebHostService) ReadSubtitleText(ctx context.Context, subtitlePath string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subTextErr != nil {
		return "", f.subTextErr
	}
	return f.subTexts[subtitlePath], nil
}

func (f *fakeWebHostService) SearchOnlineSubtitles(ctx context.Context, videoPath, keyword string) ([]app.OnlineSubtitleResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastSearchKey = keyword
	f.lastSearchedPath = videoPath
	if f.onlineErr != nil {
		return nil, f.onlineErr
	}
	return f.onlineResults, nil
}

func (f *fakeWebHostService) AddOnlineSubtitle(ctx context.Context, req app.AddOnlineSubtitleRequest) (app.OnlineSubtitleAddResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addOnlineReqs = append(f.addOnlineReqs, req)
	if f.addOnlineErr != nil {
		return app.OnlineSubtitleAddResult{}, f.addOnlineErr
	}
	return f.addOnlineResult, nil
}

func (f *fakeWebHostService) PrepareWebVideoStream(ctx context.Context, videoPath, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.preparedPaths = append(f.preparedPaths, videoPath)
	if u := f.streamURLs[videoPath]; u != "" {
		return u, nil
	}
	return "http://127.0.0.1:19999/stream/" + name, nil
}

func (f *fakeWebHostService) WebZoom(ctx context.Context) (float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.zoom <= 0 {
		return 0.8, nil
	}
	return f.zoom, nil
}

func (f *fakeWebHostService) SaveWebZoom(ctx context.Context, ratio float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.zoom = ratio
	f.savedZooms = append(f.savedZooms, ratio)
	return nil
}

func (f *fakeWebHostService) savedZoomCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.savedZooms)
}

func (f *fakeWebHostService) WebPageURL(ctx context.Context, kind string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, kind)
	b := f.blockCh
	u := f.urls[kind]
	err := f.err
	f.mu.Unlock()
	if b != nil {
		select {
		case <-b:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if err != nil {
		return "", err
	}
	if u == "" {
		return "http://127.0.0.1:18080/p_1/" + kind, nil
	}
	return u, nil
}

func (f *fakeWebHostService) WebPlugins(ctx context.Context) ([]app.WebPluginInfo, error) {
	return f.pluginList, nil
}
func (f *fakeWebHostService) SubscribeWebHostEvents(fn func(app.WebHostEvent)) func() {
	f.mu.Lock()
	f.listeners = append(f.listeners, fn)
	f.mu.Unlock()
	return func() {}
}

func (f *fakeWebHostService) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func TestEmbeddedWebLazyCreateAndDestroyOnLeave(t *testing.T) {
	svc := &fakeWebHostService{}
	handles := []*fakeWebViewHandle{}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = svc
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	show := ui.NewSignal(false)
	st := newEmbeddedWebState()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(800), style.Height(600)).Children(func() {
			ui.Show(show.Get, func() {
				shell.renderEmbeddedWeb(st, func() string { return "wall" }, nil)
			})
		})
	}, 800, 600)
	defer tt.Close()
	tt.Frame()

	// 未进入页面前不拉取也不创建任何 WebView。
	if svc.callCount() != 0 || len(handles) != 0 {
		t.Fatalf("created at startup before entering: calls=%d handles=%d", svc.callCount(), len(handles))
	}

	show.Set(true)
	tt.Frame()
	waitCondition(t, tt, func() bool { return len(handles) == 1 && len(handles[0].loaded) == 1 }, 200*time.Millisecond, "web view created and loaded on entry")

	show.Set(false)
	tt.Frame()
	if !handles[0].closed || st.mounted {
		t.Fatalf("web view should be closed on unmount: closed=%v mounted=%v", handles[0].closed, st.mounted)
	}

	// 再次进入创建全新实例。
	show.Set(true)
	tt.Frame()
	waitCondition(t, tt, func() bool { return len(handles) == 2 && len(handles[1].loaded) == 1 }, 200*time.Millisecond, "second entry creates fresh web view")
	if handles[1] == handles[0] || handles[1].closed {
		t.Fatal("second entry must use a new live handle")
	}
}

func TestEmbeddedWebDiscardsStaleResultAfterLeave(t *testing.T) {
	release := make(chan struct{})
	svc := &fakeWebHostService{blockCh: release}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = svc
	created := 0
	shell.webViewFactory = func() (webViewHandle, error) {
		created++
		return newFakeWebViewHandle(), nil
	}
	show := ui.NewSignal(false)
	st := newEmbeddedWebState()
	tt := ui.NewTester(func() {
		ui.Show(show.Get, func() { shell.renderEmbeddedWeb(st, func() string { return "wall" }, nil) })
	}, 800, 600)
	defer tt.Close()
	tt.Frame()

	show.Set(true)
	tt.Frame()
	waitCondition(t, tt, func() bool { return svc.callCount() == 1 }, 100*time.Millisecond, "URL fetch started")
	show.Set(false)
	tt.Frame()
	close(release)
	tt.Advance(50 * time.Millisecond)
	tt.Frame()

	if created != 0 || st.handle != nil {
		t.Fatalf("stale async result after leave created a WebView: created=%d", created)
	}
}

func TestEmbeddedWebKindSwitchAndNavigationGuard(t *testing.T) {
	svc := &fakeWebHostService{}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = svc
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	kind := ui.NewSignal("xunlei")
	onNavGuard := func(url string) bool { return !strings.Contains(url, "xiaomi.station.local") }
	st := newEmbeddedWebState()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(800), style.Height(600)).Children(func() {
			ui.Button("切换插件").OnClick(func() {
				kind.Set("baidupan")
				shell.startEmbeddedLoad(st, "baidupan", onNavGuard)
			})
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
				ui.Show(func() bool { return kind.Get() != "" }, func() {
					shell.renderEmbeddedWeb(st, func() string { return kind.Get() }, onNavGuard)
				})
			})
		})
	}, 800, 600)
	defer tt.Close()
	tt.Frame()
	waitCondition(t, tt, func() bool { return len(handles) == 1 && len(handles[0].loaded) == 1 }, 200*time.Millisecond, "xunlei web view loaded")

	if err := tt.Click("切换插件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 2 && len(handles[1].loaded) == 1 }, 200*time.Millisecond, "baidupan web view loaded")
	if !handles[0].closed {
		t.Fatal("switching kind must close previous handle")
	}

	h2 := handles[1]
	if h2.onNav == nil {
		t.Fatal("navigation hook missing")
	}
	ev := &mygo.NavigateEvent{URL: "http://xiaomi.station.local/?code=abc"}
	h2.onNav(ev)
	if !ev.DefaultPrevented() {
		t.Fatal("expected navigation to xiaomi.station.local to be prevented")
	}
	okEv := &mygo.NavigateEvent{URL: "http://127.0.0.1:18080/p_1/baidupan"}
	h2.onNav(okEv)
	if okEv.DefaultPrevented() {
		t.Fatal("local plugin navigation should be allowed")
	}
}

func TestZoomDiffers(t *testing.T) {
	if zoomDiffers(0.8, 0.8005) || zoomDiffers(1.0, 1.0) {
		t.Fatal("nearly identical zoom should be treated as unchanged")
	}
	if !zoomDiffers(0.8, 0.85) {
		t.Fatal("0.8 -> 0.85 should differ")
	}
}
