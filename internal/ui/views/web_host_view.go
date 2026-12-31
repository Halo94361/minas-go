package views

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

// webViewHandle 抽象内嵌 WebView 以便测试注入替身；真实实现包装 *mygo.WebView。
type webViewHandle interface {
	NativeView() ui.NativeWebView
	LoadURL(url string) error
	SetZoomFactor(f float64)
	OnWillNavigate(fn func(e *mygo.NavigateEvent)) func()
	EvalContext(ctx context.Context, code string) (any, error)
	Focus()
	Close()
}

type mygoWebHandle struct {
	v     *mygo.WebView
	offFn func()
}

func (h *mygoWebHandle) NativeView() ui.NativeWebView { return h.v }
func (h *mygoWebHandle) LoadURL(url string) error     { return h.v.Page().LoadURL(url) }
func (h *mygoWebHandle) SetZoomFactor(f float64)      { h.v.Page().SetZoomFactor(f) }
func (h *mygoWebHandle) EvalContext(ctx context.Context, code string) (any, error) {
	return h.v.Page().EvalContext(ctx, code)
}
func (h *mygoWebHandle) OnWillNavigate(fn func(e *mygo.NavigateEvent)) func() {
	h.offFn = h.v.Page().OnWillNavigate(fn)
	return h.offFn
}
func (h *mygoWebHandle) Focus() { h.v.Focus() }
func (h *mygoWebHandle) Close() {
	if h.offFn != nil {
		h.offFn()
		h.offFn = nil
	}
	h.v.Destroy()
}

type webViewFactory func() (webViewHandle, error)

// embeddedWebState 管理一个按需创建、离开即销毁的内嵌 WebView 实例。
type embeddedWebState struct {
	loadingSig *ui.Signal[bool]
	errSig     *ui.Signal[string]
	handleSig  *ui.Signal[webViewHandle]
	urlSig     *ui.Signal[string]
	zoomSig    *ui.Signal[float64]

	handle  webViewHandle
	offNav  func()
	mounted bool
	gen     int64
}

func newEmbeddedWebState() *embeddedWebState {
	return newEmbeddedWebStateWithZoom(1.0)
}

func newEmbeddedWebStateWithZoom(zoom float64) *embeddedWebState {
	if zoom <= 0 {
		zoom = 1.0
	}
	return &embeddedWebState{
		loadingSig: ui.NewSignal(false),
		errSig:     ui.NewSignal(""),
		handleSig:  ui.NewSignal[webViewHandle](nil),
		urlSig:     ui.NewSignal(""),
		zoomSig:    ui.NewSignal(zoom),
	}
}

// defaultEmbeddedPageZoom 内嵌影视墙与插件页面默认缩放（80%，与官方内嵌页面缩放习惯一致）。
const defaultEmbeddedPageZoom = 0.8

func applyEmbeddedZoom(st *embeddedWebState, handle webViewHandle) {
	if handle == nil {
		return
	}
	if z := st.zoomSig.Peek(); z > 0 {
		handle.SetZoomFactor(z)
	}
}

func setEmbeddedZoom(st *embeddedWebState, z float64) {
	if z <= 0 {
		return
	}
	st.zoomSig.Set(z)
	if st.handle != nil {
		st.handle.SetZoomFactor(z)
	}
}

func cycleEmbeddedZoom(st *embeddedWebState) {
	steps := []float64{0.75, 0.8, 0.9, 1.0}
	current := st.zoomSig.Peek()
	for i, s := range steps {
		if current >= s-0.001 && current <= s+0.001 {
			setEmbeddedZoom(st, steps[(i+1)%len(steps)])
			return
		}
	}
	setEmbeddedZoom(st, defaultEmbeddedPageZoom)
}

func zoomPercentLabel(z float64) string {
	return fmt.Sprintf("缩放 %d%%", int(z*100+0.5))
}

func (sh *Shell) SetWindow(w *mygo.Window) {
	sh.win = w
}

func (sh *Shell) defaultWebViewFactory() (webViewHandle, error) {
	if sh.win == nil {
		return nil, fmt.Errorf("主窗口尚未初始化，无法创建内嵌 WebView")
	}
	v, err := sh.win.NewWebView(mygo.WebViewOptions{BackgroundColor: ""})
	if err != nil {
		return nil, err
	}
	return &mygoWebHandle{v: v}, nil
}

func (sh *Shell) makeWebView() (webViewHandle, error) {
	if sh.webViewFactory != nil {
		return sh.webViewFactory()
	}
	return sh.defaultWebViewFactory()
}

// startEmbeddedLoad 在 UI 线程（Effect 或点击回调）调用：异步解析本地代理地址，回到主线程后才创建 WebView 并加载。
func (sh *Shell) startEmbeddedLoad(st *embeddedWebState, kind string, onNavigate func(url string) bool) {
	st.mounted = true
	st.gen++
	gen := st.gen
	sh.teardownEmbeddedHandle(st)
	st.loadingSig.Set(true)
	st.errSig.Set("")

	svc := sh.webHostService
	if svc == nil {
		st.loadingSig.Set(false)
		st.errSig.Set("内嵌 Web 服务未初始化，请检查程序启动状态。")
		return
	}
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		url, err := svc.WebPageURL(ctx, kind)
		c.Post(func() {
			if !st.mounted || st.gen != gen {
				return
			}
			if err != nil {
				st.loadingSig.Set(false)
				st.errSig.Set(err.Error())
				return
			}
			handle, factoryErr := sh.makeWebView()
			if factoryErr != nil {
				st.loadingSig.Set(false)
				st.errSig.Set("创建内嵌浏览器失败：" + factoryErr.Error())
				return
			}
			if onNavigate != nil {
				off := handle.OnWillNavigate(func(e *mygo.NavigateEvent) {
					if !onNavigate(e.URL) {
						e.PreventDefault()
					}
				})
				st.offNav = off
			}
			st.handle = handle
			st.handleSig.Set(handle)
			st.urlSig.Set(url)
			st.loadingSig.Set(false)
			applyEmbeddedZoom(st, handle)
			if loadErr := handle.LoadURL(url); loadErr != nil {
				st.errSig.Set("加载页面失败：" + loadErr.Error())
			}
			// WebView2 首次布局或导航完成可能重置缩放，延迟再应用一次确保生效。
			c.After(300*time.Millisecond, func() {
				if st.mounted && st.handle == handle {
					applyEmbeddedZoom(st, handle)
				}
			})
		})
	}()
}

// startDirectURLLoad 直接加载外部 URL（用于 OAuth 授权弹窗，不走本地设备反向代理），必须在主线程调用。
func (sh *Shell) startDirectURLLoad(st *embeddedWebState, targetURL string, onNavigate func(url string) bool) {
	st.mounted = true
	st.gen++
	sh.teardownEmbeddedHandle(st)
	st.loadingSig.Set(true)
	st.errSig.Set("")

	handle, err := sh.makeWebView()
	if err != nil {
		st.loadingSig.Set(false)
		st.errSig.Set("创建内嵌浏览器失败：" + err.Error())
		return
	}
	if onNavigate != nil {
		st.offNav = handle.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !onNavigate(e.URL) {
				e.PreventDefault()
			}
		})
	}
	st.handle = handle
	st.handleSig.Set(handle)
	st.urlSig.Set(targetURL)
	st.loadingSig.Set(false)
	applyEmbeddedZoom(st, handle)
	if loadErr := handle.LoadURL(targetURL); loadErr != nil {
		st.errSig.Set("加载授权页面失败：" + loadErr.Error())
	}
}

func (sh *Shell) teardownEmbeddedHandle(st *embeddedWebState) {
	st.offNav = nil
	if st.handle != nil {
		st.handle.Close()
		st.handle = nil
	}
}

// stopEmbeddedWeb 在页面离开或组件卸载时调用：立即作废未完成的异步回调并销毁 WebView 释放内存。
func (sh *Shell) stopEmbeddedWeb(st *embeddedWebState) {
	st.mounted = false
	st.gen++
	sh.teardownEmbeddedHandle(st)
}

// renderEmbeddedWeb 渲染按需内嵌页面：挂载时才开始拉取，卸载时销毁 WebView。
// kindFn 返回当前要加载的页面类型（影视墙固定为 wall，插件页可为当前选中的插件类型）。
func (sh *Shell) renderEmbeddedWeb(st *embeddedWebState, kindFn func() string, onNavigate func(url string) bool) {
	ui.Effect(func() {
		kind := kindFn()
		if kind != "" {
			sh.startEmbeddedLoad(st, kind, onNavigate)
		}
	})
	ui.OnCleanup(func() {
		sh.stopEmbeddedWeb(st)
	})

	ui.Box().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Grow(1),
		style.MinWidth(0), style.MinHeight(0), style.Overflow(style.Clip),
	).Children(func() {
		ui.Show(func() bool { return st.errSig.Get() != "" && st.handleSig.Get() == nil }, func() {
			ui.Dynamic(func() {
				components.ErrorState("页面加载失败", st.errSig.Get(), "确认设备在线、插件已安装且局域网可访问后重试。", func() {
					sh.startEmbeddedLoad(st, kindFn(), onNavigate)
				})
			})
		}, func() {
			ui.Show(func() bool { return st.handleSig.Get() == nil }, func() {
				components.LoadingState("正在加载页面", "进入页面时才加载内嵌视图，离开后会销毁并释放内存")
			}, func() {
				ui.Dynamic(func() {
					h := st.handleSig.Get()
					if h == nil || h.NativeView() == nil {
						return
					}
					ui.WebView(h.NativeView()).Style(
						style.Width(style.Fill), style.Height(style.Fill), style.Grow(1), style.MinHeight(0),
						style.Radius(theme.RadiusMedium),
					)
				})
			})
		})
	})
}

func (sh *Shell) ensureWallWebState() *embeddedWebState {
	if sh.wallWeb == nil {
		sh.wallWeb = newEmbeddedWebStateWithZoom(defaultEmbeddedPageZoom)
	}
	return sh.wallWeb
}

func (sh *Shell) ensurePluginWebState() *embeddedWebState {
	if sh.pluginWeb == nil {
		sh.pluginWeb = newEmbeddedWebStateWithZoom(defaultEmbeddedPageZoom)
	}
	return sh.pluginWeb
}
