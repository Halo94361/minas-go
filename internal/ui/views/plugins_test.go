package views

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestPluginsLazyCreateSwitchAndLeaveDestroy(t *testing.T) {
	wh := &fakeWebHostService{pluginList: []app.WebPluginInfo{
		{Kind: app.WebPageKindXunlei, Name: "迅雷", Installed: true},
		{Kind: app.WebPageKindBaiduPan, Name: "百度网盘", Installed: true},
	}}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = wh
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()

	// 启动时不创建任何插件 WebView。
	if len(handles) != 0 {
		t.Fatal("plugin webview created at startup")
	}
	if err := tt.Click("插件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 1 && len(handles[0].loaded) == 1 }, 300*time.Millisecond, "xunlei loaded on entering plugins")

	clickRadioSegment(t, tt, "百度网盘")
	waitCondition(t, tt, func() bool { return len(handles) == 2 && len(handles[1].loaded) == 1 }, 300*time.Millisecond, "baidupan loaded after switching segment")
	if !handles[0].closed {
		t.Fatal("switching plugin must destroy previous plugin WebView")
	}

	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !handles[1].closed || shell.pluginWeb.mounted {
		t.Fatalf("leaving plugins page must destroy plugin WebView: closed=%v mounted=%v", handles[1].closed, shell.pluginWeb.mounted)
	}
}

func TestXunleiOAuthModalFlowAndInlineIntercept(t *testing.T) {
	wh := &fakeWebHostService{}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = wh
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("插件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 1 && handles[0].handleCountLoaded() == 1 }, 300*time.Millisecond, "xunlei main web loaded")
	mainHandle := handles[0]

	// 打开迅雷授权弹窗。
	if err := tt.Click("迅雷授权"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 2 && handles[1].handleCountLoaded() == 1 }, 200*time.Millisecond, "oauth modal webview created and loaded")
	oauthHandle := handles[1]
	oauthHandle.mu.Lock()
	authURL := oauthHandle.loaded[0]
	oauthHandle.mu.Unlock()
	if !strings.HasPrefix(authURL, "https://i.xunlei.com/") || !strings.Contains(authURL, "xiaomi.station.local") {
		t.Fatalf("unexpected xunlei oauth URL: %s", authURL)
	}

	// 模拟授权完成跳回 redirect_uri：必须阻止导航，延迟关闭授权窗口并回传 code 给主插件页。
	ev := newNavEventForTest("http://xiaomi.station.local/?code=xunlei-code-123&state=s1")
	oauthHandle.mu.Lock()
	onNav := oauthHandle.onNav
	oauthHandle.mu.Unlock()
	if onNav == nil {
		t.Fatal("oauth webview missing OnWillNavigate")
	}
	onNav(ev)
	if !ev.DefaultPrevented() {
		t.Fatal("oauth callback navigation must be prevented")
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	waitCondition(t, tt, func() bool {
		mainHandle.mu.Lock()
		defer mainHandle.mu.Unlock()
		return !shell.oauthOpenSig.Peek() && len(mainHandle.evalJS) == 1
	}, 200*time.Millisecond, "xunlei code delivered to plugin page via __minasPush")
	if !oauthHandle.closed {
		t.Fatal("oauth modal WebView must be destroyed after callback")
	}
	mainHandle.mu.Lock()
	js := mainHandle.evalJS[0]
	mainHandle.mu.Unlock()
	if !strings.Contains(js, "xunleiAuthorizeCode") || !strings.Contains(js, "xunlei-code-123") || !strings.Contains(js, "__minasPush") {
		t.Fatalf("unexpected delivered JS: %s", js)
	}

	// 主插件页内联跳转回调地址同样拦截处理。
	ev2 := newNavEventForTest("http://xiaomi.station.local/?code=inline-code-9")
	mainHandle.mu.Lock()
	mainOnNav := mainHandle.onNav
	mainHandle.mu.Unlock()
	mainOnNav(ev2)
	if !ev2.DefaultPrevented() {
		t.Fatal("inline oauth callback on main webview must be prevented")
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	waitCondition(t, tt, func() bool {
		mainHandle.mu.Lock()
		defer mainHandle.mu.Unlock()
		return len(mainHandle.evalJS) == 2
	}, 200*time.Millisecond, "inline xunlei code delivered")
}

func TestBaiduOAuthCallbackReloadsPluginWithTokenParam(t *testing.T) {
	wh := &fakeWebHostService{urls: map[string]string{
		app.WebPageKindBaiduPan: "http://127.0.0.1:18080/p_1/plugin/u1/baidupan/index.html#/baiduNetdisk_pc",
	}}
	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = wh
	handles := []*fakeWebViewHandle{}
	shell.webViewFactory = func() (webViewHandle, error) {
		h := newFakeWebViewHandle()
		handles = append(handles, h)
		return h, nil
	}
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("插件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) >= 1 && len(handles[0].loaded) >= 1 }, 300*time.Millisecond, "plugins page ready")
	clickRadioSegment(t, tt, "百度网盘")
	waitCondition(t, tt, func() bool { return len(handles) >= 2 && handles[1].handleCountLoaded() == 1 }, 300*time.Millisecond, "baidupan webview loaded")
	baiduMain := handles[1]

	if err := tt.Click("百度授权"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return len(handles) == 3 && handles[2].handleCountLoaded() == 1 }, 200*time.Millisecond, "baidu oauth modal loaded")
	oauthHandle := handles[2]
	oauthHandle.mu.Lock()
	oauthURL := oauthHandle.loaded[0]
	onNav := oauthHandle.onNav
	oauthHandle.mu.Unlock()
	if !strings.Contains(oauthURL, "openapi.baidu.com") || !strings.Contains(oauthURL, "redirect_uri=http://HSTest") {
		t.Fatalf("baidu oauth URL = %s", oauthURL)
	}

	ev := newNavEventForTest("http://HSTest/#access_token=BdTok.MixedCase99&expires_in=2592000")
	onNav(ev)
	if !ev.DefaultPrevented() {
		t.Fatal("baidu hstest callback must be prevented")
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	waitCondition(t, tt, func() bool {
		return oauthHandle.closed && baiduMain.handleCountLoaded() == 2
	}, 200*time.Millisecond, "baidu plugin reloaded with token query")
	baiduMain.mu.Lock()
	newLoaded := baiduMain.loaded[len(baiduMain.loaded)-1]
	baiduMain.mu.Unlock()
	if !strings.Contains(newLoaded, "token=BdTok.MixedCase99") || !strings.HasSuffix(newLoaded, "#/baiduNetdisk_pc") {
		t.Fatalf("baidu reload URL = %s", newLoaded)
	}
}

func newNavEventForTest(rawURL string) *mygo.NavigateEvent {
	return &mygo.NavigateEvent{URL: rawURL}
}
