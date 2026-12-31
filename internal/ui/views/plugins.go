package views

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func pluginKindFromLabel(label string) string {
	if label == "百度网盘" {
		return app.WebPageKindBaiduPan
	}
	return app.WebPageKindXunlei
}

func pluginLabelFromKind(kind string) string {
	if kind == app.WebPageKindBaiduPan {
		return "百度网盘"
	}
	return "迅雷"
}

func (sh *Shell) plugins() {
	if sh.webHostService == nil {
		components.ErrorState("插件服务未初始化", "内嵌 Web 宿主后端未接入", "请检查程序启动配置", nil)
		return
	}
	c := ui.Current()
	st := sh.ensurePluginWebState()
	if sh.pluginsInfoSig == nil {
		sh.pluginsInfoSig = ui.NewSignalFunc[[]app.WebPluginInfo]([]app.WebPluginInfo{}, slices.Equal)
	}
	infoSig := sh.pluginsInfoSig
	guard := sh.pluginMainNavGuard(c)

	ui.Effect(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			infos, err := sh.webHostService.WebPlugins(ctx)
			if err != nil {
				return
			}
			c.Post(func() { infoSig.Set(infos) })
		}()
	})

	components.PageFill(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 1, RowSpan: 1}, func() {
			components.Panel(func() {
				selLabel := ui.NewSignal(pluginLabelFromKind(sh.pluginKindSig.Peek()))
				ui.Watch(sh.pluginKindSig.Get, func(kind string, _ string) {
					selLabel.Set(pluginLabelFromKind(kind))
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true), style.Gap(theme.Space3)).Children(func() {
					ui.Column().Style(style.Gap(theme.Space1)).Children(func() {
						ui.Text("插件").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
						ui.Text(func() string {
							kind := sh.pluginKindSig.Get()
							status := "进入才加载，切换或离开销毁释放内存"
							for _, info := range infoSig.Get() {
								if info.Kind == kind {
									if !info.Installed {
										status = "设备上尚未安装该插件，可在官方客户端应用中心安装"
									} else {
										status = "已安装 · 进入才加载 · 离开销毁释放内存"
									}
								}
							}
							return status
						}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					})
					ui.Box().Style(style.Grow(1))
					components.Segments("插件类型", []string{"迅雷", "百度网盘"}, selLabel, func() {
						next := pluginKindFromLabel(selLabel.Peek())
						if next != sh.pluginKindSig.Peek() {
							sh.switchPluginKind(st, next, guard)
						}
					})
					sh.webZoomControls()
					components.SecondaryButtonDynamic(func() string {
						if sh.pluginKindSig.Get() == app.WebPageKindBaiduPan {
							return "百度授权"
						}
						return "迅雷授权"
					}, func() {
						sh.openOAuthModal(sh.pluginKindSig.Peek(), guard)
					})
					components.SecondaryButton("刷新", func() {
						if st.handle != nil && st.urlSig.Peek() != "" {
							_ = st.handle.LoadURL(st.urlSig.Peek())
						}
					})
				})
			}, sh.cardGlassOptions()...).Style(style.Width(style.Fill))
		})
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 2, RowSpan: 1}, func() {
			components.Panel(func() {
				sh.renderEmbeddedWeb(st, func() string { return sh.pluginKindSig.Peek() }, guard)
			}, sh.cardGlassOptions()...).Style(style.Height(style.Fill), style.MinHeight(0))
		})
	})
}

func (sh *Shell) switchPluginKind(st *embeddedWebState, kind string, guard func(url string) bool) {
	sh.pluginKindSig.Set(kind)
	// startEmbeddedLoad 内部先销毁现有 WebView 再加载新页面，确保任意时刻最多只有一个插件 WebView 存活。
	sh.startEmbeddedLoad(st, kind, guard)
}

// pluginMainNavGuard 返回导航放行判断：拦截 OAuth 回调地址并在导航回调栈外异步处理结果。
func (sh *Shell) pluginMainNavGuard(c *ui.Context) func(url string) bool {
	return func(url string) bool {
		if code, ok := app.ParseXunleiOAuthCallback(url); ok {
			c.After(50*time.Millisecond, func() { sh.completeXunleiOAuth(code) })
			return false
		}
		if token, ok := app.ParseBaiduOAuthCallback(url); ok {
			c.After(50*time.Millisecond, func() { sh.completeBaiduOAuth(token) })
			return false
		}
		return true
	}
}
