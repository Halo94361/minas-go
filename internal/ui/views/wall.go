package views

import (
	"path"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

// wall 渲染独立的影视墙页面：只在进入本页时创建 WebView 并拉取页面，切走时销毁释放内存。
func (sh *Shell) wall() {
	if sh.webHostService == nil {
		components.ErrorState("影视墙服务未初始化", "内嵌 Web 宿主后端未接入", "请检查程序启动配置", nil)
		return
	}
	st := sh.ensureWallWebState()
	components.PageFill(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 1, RowSpan: 1}, func() {
			components.Panel(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
						ui.Text("影视墙").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
						ui.Text("使用设备影视页面 · 点击播放用本机原生解码播放 · 切走页面自动释放 WebView 内存").Style(
							style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true),
						)
					})
					components.SecondaryButtonDynamic(func() string {
						return zoomPercentLabel(st.zoomSig.Get())
					}, func() { cycleEmbeddedZoom(st) }).Tooltip("切换内嵌页面缩放比例（75% / 80% / 90% / 100%）")
					components.SecondaryButton("刷新页面", func() {
						st.gen++
						st.loadingSig.Set(true)
						if st.handle != nil {
							_ = st.handle.LoadURL(st.urlSig.Peek())
						}
						st.loadingSig.Set(false)
					})
				})
			}, sh.cardGlassOptions()...).Style(style.Width(style.Fill))
		})
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 2, RowSpan: 1}, func() {
			components.Panel(func() {
				sh.renderEmbeddedWeb(st, func() string { return app.WebPageKindWall }, nil)
			}, sh.cardGlassOptions()...).Style(style.Height(style.Fill), style.MinHeight(0))
		})
	})
}

func (sh *Shell) handleWebHostEvent(ev app.WebHostEvent) {
	switch ev.Type {
	case "openvideo":
		if ev.StreamURL == "" {
			components.Toast("未能创建本地视频流，请重试播放")
			return
		}
		wp := sh.ensureWallPlayer()
		wp.itemSig.Set(wallPlayItem{
			Name: ev.Name, Path: ev.MediaPath, StreamURL: ev.StreamURL, Index: ev.Index, Total: ev.Total,
		})
		wp.openSig.Set(true)
	case "openMediaDir":
		cleaned := path.Clean(ev.MediaPath)
		if cleaned == "" || cleaned == "." || cleaned == "/" {
			return
		}
		dir := path.Dir(cleaned)
		m := sh.ensureFilesModel()
		m.openPath(dir)
		sh.page.Set("files")
		components.Toast("已跳转到所在目录：" + dir)
	case "download":
		summary := downloadSubmitSummary(ev.Summary)
		components.ToastAction(summary, "查看任务", func() {
			sh.page.Set("tasks")
		})
	case "openTaskList":
		sh.page.Set("tasks")
	case "xunleiAuthorize":
		sh.openOAuthModal(app.WebPageKindXunlei, sh.pluginMainNavGuard(ui.Current()))
	case "baiduAuthorize":
		sh.openOAuthModal(app.WebPageKindBaiduPan, sh.pluginMainNavGuard(ui.Current()))
	case "goback":
		target := sh.returnPage
		if target == "" || target == "wall" {
			target = "overview"
		}
		sh.page.Set(target)
	}
}
