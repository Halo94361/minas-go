package views

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func newXunleiOAuthState() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return time.Now().Format("20060102150405") + "_" + hex.EncodeToString(b[:])
}

func (sh *Shell) ensureOAuthWebState() *embeddedWebState {
	if sh.oauthWeb == nil {
		sh.oauthWeb = newEmbeddedWebState()
	}
	return sh.oauthWeb
}

func (sh *Shell) openOAuthModal(kind string, guard func(url string) bool) {
	if kind != app.WebPageKindXunlei && kind != app.WebPageKindBaiduPan {
		return
	}
	sh.oauthKindSig.Set(kind)
	sh.oauthOpenSig.Set(true)
	target := app.BuildBaiduOAuthURL()
	if kind == app.WebPageKindXunlei {
		target = app.BuildXunleiOAuthURL(newXunleiOAuthState())
	}
	st := sh.ensureOAuthWebState()
	sh.startDirectURLLoad(st, target, guard)
}

func (sh *Shell) closeOAuthModal() {
	sh.oauthOpenSig.Set(false)
	if sh.oauthWeb != nil {
		sh.stopEmbeddedWeb(sh.oauthWeb)
	}
}

func (sh *Shell) oauthLayer() {
	if sh.oauthOpenSig == nil {
		return
	}
	st := sh.ensureOAuthWebState()
	ui.OnCleanup(func() {
		sh.stopEmbeddedWeb(st)
	})
	ui.DialogBase(sh.oauthOpenSig, func(backdrop, panel ui.Element) {
		pal := sh.viewerPalette()
		backdrop.Style(style.Background(func() style.Color { return pal().Backdrop }))
		panel.Style(
			style.Width(480), style.Height(760),
			style.Background(style.Palette.Surface), style.Radius(theme.RadiusCard),
			style.Padding(theme.Space3), style.Gap(theme.Space2),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
				ui.Text(func() string {
					if sh.oauthKindSig.Get() == app.WebPageKindBaiduPan {
						return "百度网盘授权登录"
					}
					return "迅雷授权登录"
				}).Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold), style.Grow(1))
				components.SecondaryButton("关闭", sh.closeOAuthModal)
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border)).Children(func() {})
			ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				ui.Show(func() bool { return st.errSig.Get() != "" && st.handleSig.Get() == nil }, func() {
					ui.Dynamic(func() {
						ui.Text("授权页加载失败："+st.errSig.Get()).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
					})
				})
				ui.Dynamic(func() {
					h := st.handleSig.Get()
					if h == nil || h.NativeView() == nil {
						ui.Text("正在打开授权页面…").Style(style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted))
						return
					}
					ui.WebView(h.NativeView()).Style(style.Width(style.Fill), style.Height(style.Fill), style.Grow(1))
				})
			})
		})
	})
}

func (sh *Shell) completeXunleiOAuth(code string) {
	if code == "" {
		return
	}
	sh.closeOAuthModal()
	st := sh.pluginWeb
	if st == nil || !st.mounted || st.handle == nil || sh.pluginKindSig.Peek() != app.WebPageKindXunlei {
		components.Toast("已获取迅雷授权码，但当前不在迅雷页面，请回到迅雷页签重新授权")
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"cmd":                 "xunleiAuthorize",
		"xunleiAuthorizeCode": code,
	})
	script := "window.__minasPush && window.__minasPush(" + string(payload) + ");"
	handle := st.handle
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := handle.EvalContext(ctx, script)
		if err != nil && sh.postToUI != nil {
			sh.postToUI(func() { components.Toast("授权结果回传页面失败：" + err.Error()) })
		}
	}()
	components.Toast("已获取迅雷授权码并回传给插件页面")
}

func (sh *Shell) completeBaiduOAuth(token string) {
	if token == "" {
		return
	}
	sh.closeOAuthModal()
	st := sh.pluginWeb
	if st == nil || !st.mounted || st.handle == nil || sh.pluginKindSig.Peek() != app.WebPageKindBaiduPan {
		components.Toast("已获取百度网盘授权 token，请回到百度网盘页签重试")
		return
	}
	base := st.urlSig.Peek()
	newURL := app.BaiduURLWithToken(base, token, time.Now().UnixMilli())
	_ = st.handle.LoadURL(newURL)
	st.urlSig.Set(newURL)
	components.Toast("百度网盘授权成功，正在重新加载插件")
}
