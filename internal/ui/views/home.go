// Package views 提供应用页面。
package views

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/brand"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

var navigationItems = []components.NavItem{
	{ID: "overview", Label: "概览", Icon: "layout-dashboard"},
	{ID: "album", Label: "相册", Icon: "image"},
	{ID: "files", Label: "文件", Icon: "folder"},
	{ID: "wall", Label: "影视墙", Icon: "film"},
	{ID: "tasks", Label: "任务", Icon: "list-checks"},
	{ID: "plugins", Label: "插件", Icon: "package"},
	{ID: "settings", Label: "设置", Icon: "settings"},
}

// Shell 保存页面共享依赖。
type Shell struct {
	service           app.DashboardService
	albumService      app.AlbumService
	accessService     app.AccessService
	fileService       app.FileService
	transferService   app.TransferService
	downloadDirPicker func(title, initialDir string) (string, bool, error)
	uploadDirPicker   func(title string) (string, bool, error)
	appearanceService app.AppearanceService
	appearance        *ui.Signal[app.AppearanceSettings]
	page              *ui.Signal[string]
	localFonts        []app.LocalFont
	fontFileFamilies  map[string]string
	localFontsLoaded  bool

	albumModel      *albumModel
	filesModel      *filesModel
	thumbBms        map[string]*ui.Bitmap
	thumbBmOrder    []string
	viewerOpen      *ui.Signal[bool]
	viewerIndex     *ui.Signal[int]
	viewerListVer   *ui.Signal[int]
	viewerPhotos    []app.PhotoItem
	viewerModel     *albumModel
	viewerGroupKeys []string
	viewerExpandSeq int
	viewerCanvasEl  ui.Element
	viewerStageEl   ui.Element

	fileViewerOpen   *ui.Signal[bool]
	fileViewerLaunch fileImageViewerLaunch

	taskActiveCount  *ui.Signal[int]
	quitConfirmOpen  *ui.Signal[bool]
	quitPendingCount *ui.Signal[int]
	quitAllowed      atomic.Bool
	postToUI         func(func())
	desktopNotifier  func(title, body string)
	quitApp          func()

	systemService   app.SystemService
	systemStatus    *ui.Signal[app.DeviceSystemStatus]
	powerActionBusy *ui.Signal[bool]

	win            *mygo.Window
	webHostService app.WebHostService
	webViewFactory webViewFactory
	wallWeb        *embeddedWebState
	pluginWeb      *embeddedWebState
	pluginKindSig  *ui.Signal[string]
	wallPlayer     *wallPlayerModel
	returnPage     string

	oauthOpenSig   *ui.Signal[bool]
	oauthKindSig   *ui.Signal[string]
	oauthWeb       *embeddedWebState
	pluginsInfoSig *ui.Signal[[]app.WebPluginInfo]
	webZoomSig     *ui.Signal[float64]
	afterUI        func(time.Duration, func())
	resizeToken    int
}

// NewShell 创建页面集合。
func NewShell(service app.DashboardService, appearanceServices ...app.AppearanceService) *Shell {
	var appearanceService app.AppearanceService
	if len(appearanceServices) > 0 {
		appearanceService = appearanceServices[0]
	}
	initial := app.DefaultAppearance()
	if appearanceService != nil {
		if loaded, err := appearanceService.Appearance(context.Background()); err == nil {
			initial = loaded
		}
	}
	sh := &Shell{
		service:           service,
		appearanceService: appearanceService,
		appearance:        ui.NewSignal(initial),
		page:              ui.NewSignal("overview"),
		taskActiveCount:   ui.NewSignal(0),
		quitConfirmOpen:   ui.NewSignal(false),
		quitPendingCount:  ui.NewSignal(0),
		systemStatus:      ui.NewSignal(app.DefaultDeviceSystemStatus()),
		powerActionBusy:   ui.NewSignal(false),
		pluginKindSig:     ui.NewSignal("xunlei"),
		returnPage:        "overview",
		oauthOpenSig:      ui.NewSignal(false),
		oauthKindSig:      ui.NewSignal("xunlei"),
		webZoomSig:        ui.NewSignal(defaultEmbeddedPageZoom),
	}
	if albumService, ok := service.(app.AlbumService); ok {
		sh.albumService = albumService
	}
	if accessService, ok := service.(app.AccessService); ok {
		sh.accessService = accessService
	}
	if fileService, ok := service.(app.FileService); ok {
		sh.fileService = fileService
	}
	if transferService, ok := service.(app.TransferService); ok {
		sh.transferService = transferService
		if transferService != nil {
			sh.taskActiveCount.Set(app.ActiveTransferCount(transferService.TransferTasks()))
		}
	}
	if systemService, ok := service.(app.SystemService); ok {
		sh.systemService = systemService
	}
	if webService, ok := service.(app.WebHostService); ok {
		sh.webHostService = webService
		if webService != nil {
			if z, err := webService.WebZoom(context.Background()); err == nil && z >= 0.5 && z <= 2.0 {
				sh.webZoomSig.Set(z)
			}
		}
	}
	return sh
}

func (sh *Shell) currentAppearance() app.AppearanceSettings {
	return sh.appearance.Get()
}

func (sh *Shell) cardGlassOptions() []components.CardOption {
	return []components.CardOption{components.WithCardGlass(
		func() float32 { return sh.appearance.Get().CardOpacity },
		func() float32 { return sh.appearance.Get().BlurRadius },
	)}
}

func (sh *Shell) loadWallpaper(ctx context.Context, path string) (image.Image, error) {
	if sh.appearanceService == nil {
		return nil, errors.New("外观服务未初始化")
	}
	return sh.appearanceService.LoadWallpaper(ctx, path)
}

// registerFontFile 在主线程读取并注册一个字体文件，重复路径直接复用已注册名称。
func (sh *Shell) registerFontFile(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("字体文件路径为空")
	}
	key := strings.ToLower(trimmed)
	if sh.fontFileFamilies == nil {
		sh.fontFileFamilies = make(map[string]string)
	}
	if family, ok := sh.fontFileFamilies[key]; ok {
		return family, nil
	}
	if sh.appearanceService == nil {
		return "", errors.New("外观服务未初始化")
	}
	res, err := sh.appearanceService.ReadFontFile(context.Background(), trimmed)
	if err != nil {
		return "", err
	}
	if err := ui.RegisterFont(res.Data, res.Family); err != nil {
		return "", fmt.Errorf("注册字体失败: %w", err)
	}
	sh.fontFileFamilies[key] = res.Family
	return res.Family, nil
}

func (sh *Shell) registerLocalFonts() {
	if sh.localFontsLoaded {
		return
	}
	sh.localFontsLoaded = true
	if sh.appearanceService == nil {
		return
	}
	locals, err := sh.appearanceService.ListLocalFonts(context.Background())
	if err == nil {
		sh.localFonts = locals
		for _, item := range locals {
			_, _ = sh.registerFontFile(item.Path)
		}
	}
	if extra := sh.appearance.Peek().FontFile; extra != "" {
		_, _ = sh.registerFontFile(extra)
	}
}

// Home 渲染主窗口布局与当前页面。
func (sh *Shell) Home() {
	c := ui.Current()
	theme.SetBaseFontWeightSource(func() (int, string) {
		s := sh.appearance.Get()
		return app.NormalizeFontWeight(s.FontWeight), theme.ResolveFontStack(s.FontFamily)
	})
	sh.registerLocalFonts()
	sh.postToUI = c.Post
	sh.afterUI = func(d time.Duration, fn func()) { c.After(d, fn) }
	if sh.transferService != nil {
		notifier := newTransferTransitionNotifier(sh.transferService.TransferTasks())
		unsub := sh.transferService.SubscribeTransfers(func(tasks []app.FileTransferTask) {
			snapshot := append([]app.FileTransferTask(nil), tasks...)
			c.Post(func() {
				sh.taskActiveCount.Set(app.ActiveTransferCount(snapshot))
				completed, failed := notifier.observe(snapshot)
				title, body, ok := transferNotificationText(completed, failed)
				if !ok {
					return
				}
				components.Toast(body)
				sh.sendDesktopNotification(title, body)
			})
		})
		ui.OnCleanup(unsub)
	}
	light, dark := theme.LightTheme(), theme.DarkTheme()
	light.Font = theme.ResolveFontStack(sh.appearance.Peek().FontFamily)
	dark.Font = light.Font
	c.SetThemes(light, dark)
	ui.Effect(func() {
		settings := sh.appearance.Get()
		stack := theme.ResolveFontStack(settings.FontFamily)
		currentLight := theme.LightTheme()
		currentLight.Font = stack
		currentDark := theme.DarkTheme()
		currentDark.Font = stack
		c.SetThemes(currentLight, currentDark)
		switch settings.ThemeMode {
		case app.ThemeModeDark:
			c.SetTheme(currentDark)
		case app.ThemeModeLight:
			c.SetTheme(currentLight)
		}
	})
	if sh.systemService != nil {
		unsubSys := sh.systemService.SubscribeSystemStatus(func(snap app.DeviceSystemStatus) {
			c.Post(func() { sh.systemStatus.Set(snap) })
		})
		ui.OnCleanup(unsubSys)
		sh.refreshSystemStatusAsync()
	}
	if sh.webHostService != nil {
		unsubWeb := sh.webHostService.SubscribeWebHostEvents(func(ev app.WebHostEvent) {
			c.Post(func() { sh.handleWebHostEvent(ev) })
		})
		ui.OnCleanup(unsubWeb)
	}
	ui.Watch(sh.page.Get, func(page, prev string) {
		if page != prev && page != "wall" && page != "plugins" {
			sh.returnPage = page
		}
		if page == "album" && prev != "album" {
			if m := sh.albumModel; m != nil {
				m.showAlbumPicker()
			}
		}
		if page != prev && sh.systemService != nil {
			sh.refreshSystemStatusAsync()
		}
	})
	vibrant := c.Vibrancy()
	c.Root().Style(style.Dynamic(func() style.Attr {
		stack := theme.ResolveFontStack(sh.appearance.Get().FontFamily)
		weight := theme.MapFontWeightForStack(app.NormalizeFontWeight(sh.appearance.Get().FontWeight), stack)
		if vibrant.Get() {
			return style.Of(style.Background(style.Transparent), style.Font(stack), style.FontWeight(weight))
		}
		return style.Of(style.Background(style.Palette.Background), style.Font(stack), style.FontWeight(weight))
	}))
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Overflow(style.Clip),
	).Children(func() {
		components.Backdrop(sh.currentAppearance, sh.loadWallpaper, vibrant)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(theme.Space3),
			style.Gap(theme.Space3),
		).Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(theme.Space3),
				style.Align(style.Stretch),
			).Children(func() {
				ui.Column().Style(
					style.Width(theme.SidebarWidth),
					style.Height(style.Fill),
					style.NoShrink(true),
				).Children(func() {
					components.GlassPanel(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
							ui.Image(brand.IconSVG()).Fit(ui.Contain).Style(
								style.Width(theme.AppIconSize),
								style.Height(theme.AppIconSize),
								style.NoShrink(true),
							)
							ui.Text(theme.AppName).Style(
								style.FontSize(theme.FontTitle),
								theme.EmphasisWeight(style.Bold),
								style.LetterSpacing(theme.BrandLetterSpacing),
							)
						})
						components.SideNavBadged("主导航", navigationItems, sh.page, func(id string) string {
							if id != "tasks" {
								return ""
							}
							if n := sh.taskActiveCount.Get(); n > 0 {
								return strconv.Itoa(n)
							}
							return ""
						})
					}, sh.cardGlassOptions()...)
				})
				ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Height(style.Fill), style.Gap(theme.Space3)).Children(func() {
					sh.deviceGlobalBanner()
					ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0), style.MinHeight(0)).Children(func() {
						ui.Show(func() bool { return sh.page.Get() == "overview" }, sh.overview, func() {
							ui.Show(func() bool { return sh.page.Get() == "album" }, sh.album, func() {
								ui.Show(func() bool { return sh.page.Get() == "files" }, sh.files, func() {
									ui.Show(func() bool { return sh.page.Get() == "wall" }, sh.wall, func() {
										ui.Show(func() bool { return sh.page.Get() == "tasks" }, sh.tasks, func() {
											ui.Show(func() bool { return sh.page.Get() == "plugins" }, sh.plugins, func() {
												ui.Show(func() bool { return sh.page.Get() == "settings" }, sh.settings, sh.placeholder)
											})
										})
									})
								})
							})
						})
					})
				})
			})
			sh.statusBar()
		})
		sh.viewerLayer()
		sh.fileImageViewerLayer()
		sh.wallPlayerLayer()
		sh.oauthLayer()
		ui.AlertDialog(sh.quitConfirmOpen, "有任务正在传输", func() string {
			return fmt.Sprintf("当前有 %d 个上传或下载任务正在进行。退出前会暂停这些任务并保留进度，下次启动后可继续。", sh.quitPendingCount.Get())
		}, ui.AlertButton{Label: "继续运行", OnClick: func() { sh.quitConfirmOpen.Set(false) }},
			ui.AlertButton{Label: "暂停并退出", OnClick: sh.confirmPauseAndQuit})
	})
}

func (sh *Shell) statusBar() {
	c := ui.Current()
	options := sh.cardGlassOptions()
	components.GlassBar(func() {
		ui.Text("局域网模式").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Text(func() string { return "当前页面: " + pageLabel(sh.page.Get()) }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		if sh.transferService != nil {
			tasks := ui.NewSignalFunc[[]app.FileTransferTask](sh.transferService.TransferTasks(), func(a, b []app.FileTransferTask) bool {
				if len(a) != len(b) {
					return false
				}
				for i := range a {
					if a[i].ID != b[i].ID || a[i].State != b[i].State {
						return false
					}
				}
				return true
			})
			unsubscribe := sh.transferService.SubscribeTransfers(func(next []app.FileTransferTask) {
				snapshot := append([]app.FileTransferTask(nil), next...)
				c.Post(func() { tasks.Set(snapshot) })
			})
			ui.OnCleanup(unsubscribe)
			ui.Box().Style(style.Grow(1))
			label := func() string { return fmt.Sprintf("传输中 %d", activeLocalTransferCount(tasks.Get())) }
			ui.Show(func() bool { return activeLocalTransferCount(tasks.Get()) > 0 }, func() {
				ui.ButtonBase().Label(label).Style(
					style.Padding(theme.Space1, theme.Space2),
					style.Radius(theme.RadiusPill),
					style.BorderWidth(theme.BorderWidthThin),
					style.BorderColor(theme.AccentPillBorder),
					style.Background(theme.AccentPillBg),
					style.Hover(style.Background(theme.AccentPillHoverBg)),
				).OnClick(func() { sh.page.Set("tasks") }).Children(func() {
					ui.Text(label).Style(style.FontSize(theme.FontCaption), theme.EmphasisWeight(style.Bold), style.TextColor(theme.AccentPillText))
				})
			})
		}
	}, options...)
}

func (sh *Shell) placeholder() {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(theme.Space2),
		style.Padding(theme.Space6),
	).Children(func() {
		ui.Text(func() string { return pageLabel(sh.page.Get()) }).Style(style.FontSize(theme.FontMetric), theme.EmphasisWeight(style.Bold))
		components.Lead("该模块在后续里程碑接入")
	})
}

func pageLabel(id string) string {
	switch id {
	case "overview":
		return "概览"
	case "album":
		return "相册"
	case "files":
		return "文件"
	case "wall":
		return "影视墙"
	case "tasks":
		return "任务"
	case "plugins":
		return "插件"
	case "settings":
		return "设置"
	default:
		return id
	}
}
