package views

import (
	"context"
	"fmt"
	"math"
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
func (h *mygoWebHandle) SetZoomFactor(f float64) {
	if f <= 0 {
		return
	}
	// 值未变化时不重复下发 put_ZoomFactor，避免触发页面二次重排导致表格/滚动条合成层错位。
	if !zoomDiffers(h.v.Page().ZoomFactor(), f) {
		return
	}
	h.v.Page().SetZoomFactor(f)
}

func zoomDiffers(cur, target float64) bool {
	return math.Abs(cur-target) >= 0.001
}

// layoutRefreshScript 让 Element UI 表格重新测量表头/表体高度与偏移，并让自定义滚动条重算滑块位置。
const layoutRefreshScript = `(function(){try{window.dispatchEvent(new Event('resize'));window.dispatchEvent(new Event('scroll'));var w=document.querySelectorAll('.el-scrollbar__wrap');for(var i=0;i<w.length;i++){w[i].dispatchEvent(new Event('scroll'));}}catch(e){}})();`

func nudgeWebLayout(handles ...webViewHandle) {
	for _, h := range handles {
		handle := h
		if handle == nil {
			continue
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, _ = handle.EvalContext(ctx, layoutRefreshScript)
		}()
	}
}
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

	handle  webViewHandle
	offNav  func()
	mounted bool
	gen     int64
}

func newEmbeddedWebState() *embeddedWebState {
	return &embeddedWebState{
		loadingSig: ui.NewSignal(false),
		errSig:     ui.NewSignal(""),
		handleSig:  ui.NewSignal[webViewHandle](nil),
		urlSig:     ui.NewSignal(""),
	}
}

// defaultEmbeddedPageZoom 仅在配置尚未设置时使用的默认缩放；用户手动调整后以 config.json 的 web_zoom 为准。
const defaultEmbeddedPageZoom = 0.8

func (sh *Shell) applyEmbeddedZoom(handle webViewHandle) {
	if handle == nil || sh.webZoomSig == nil {
		return
	}
	if z := sh.webZoomSig.Peek(); z > 0 {
		handle.SetZoomFactor(z)
	}
}

func (sh *Shell) stepWebZoom(deltaPercent int) {
	if sh.webZoomSig == nil {
		return
	}
	curPct := int(math.Round(sh.webZoomSig.Peek() * 100))
	nextPct := curPct + deltaPercent
	if nextPct < 50 {
		nextPct = 50
	}
	if nextPct > 200 {
		nextPct = 200
	}
	if nextPct == curPct {
		return
	}
	z := float64(nextPct) / 100
	sh.webZoomSig.Set(z)
	var active []webViewHandle
	for _, st := range []*embeddedWebState{sh.wallWeb, sh.pluginWeb} {
		if st != nil && st.mounted && st.handle != nil {
			st.handle.SetZoomFactor(z)
			active = append(active, st.handle)
		}
	}
	if len(active) > 0 {
		sh.scheduleAfter(80*time.Millisecond, func() { nudgeWebLayout(active...) })
	}
	svc := sh.webHostService
	if svc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := svc.SaveWebZoom(ctx, z); err != nil && sh.postToUI != nil {
			sh.postToUI(func() { components.Toast("保存缩放配置失败：" + err.Error()) })
		}
	}()
}

func (sh *Shell) webZoomControls() ui.Element {
	return ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2), style.NoShrink(true)).Children(func() {
		components.SecondaryButton("缩小", func() { sh.stepWebZoom(-5) }).
			Disabled(func() bool { return sh.webZoomSig.Get() <= 0.5001 }).
			Tooltip("缩小 5%，并保存到本地配置")
		ui.Box().Style(style.Width(theme.WebZoomLabelWidth), style.NoShrink(true), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return zoomPercentLabel(sh.webZoomSig.Get()) }).Style(
				style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.SingleLine(true),
			)
		})
		components.SecondaryButton("放大", func() { sh.stepWebZoom(5) }).
			Disabled(func() bool { return sh.webZoomSig.Get() >= 1.999 }).
			Tooltip("放大 5%，并保存到本地配置")
	})
}

func zoomPercentLabel(z float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(z*100)))
}

func (sh *Shell) SetWindow(w *mygo.Window) {
	sh.win = w
	if w != nil {
		w.OnResize(sh.handleMainWindowResize)
	}
}

// scheduleAfter 在主线程延迟执行 fn；测试环境通过 afterUI 绑定 Tester 时钟。
func (sh *Shell) scheduleAfter(d time.Duration, fn func()) {
	if sh.afterUI != nil {
		sh.afterUI(d, fn)
		return
	}
	time.AfterFunc(d, fn)
}

// handleMainWindowResize 在主窗口最大化或尺寸变化后防抖刷新内嵌页面的布局测量。
func (sh *Shell) handleMainWindowResize() {
	sh.resizeToken++
	tok := sh.resizeToken
	sh.scheduleAfter(180*time.Millisecond, func() {
		if tok != sh.resizeToken {
			return
		}
		var active []webViewHandle
		for _, st := range []*embeddedWebState{sh.wallWeb, sh.pluginWeb} {
			if st != nil && st.mounted && st.handle != nil {
				sh.applyEmbeddedZoom(st.handle)
				active = append(active, st.handle)
			}
		}
		if len(active) > 0 {
			nudgeWebLayout(active...)
		}
	})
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
			sh.applyEmbeddedZoom(handle)
			if loadErr := handle.LoadURL(url); loadErr != nil {
				st.errSig.Set("加载页面失败：" + loadErr.Error())
			}
			// WebView2 首次布局或导航完成可能重置缩放，延迟再应用一次确保生效（值相同会被去重跳过）。
			c.After(300*time.Millisecond, func() {
				if st.mounted && st.handle == handle {
					sh.applyEmbeddedZoom(handle)
				}
			})
			// 首次样式/字体与表格高度稳定后再做一次表格/滚动条布局重测，避免大窗口下表头与行错位。
			c.After(650*time.Millisecond, func() {
				if st.mounted && st.handle == handle {
					nudgeWebLayout(handle)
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
	handle.SetZoomFactor(1.0)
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
		sh.wallWeb = newEmbeddedWebState()
	}
	return sh.wallWeb
}

func (sh *Shell) ensurePluginWebState() *embeddedWebState {
	if sh.pluginWeb == nil {
		sh.pluginWeb = newEmbeddedWebState()
	}
	return sh.pluginWeb
}
