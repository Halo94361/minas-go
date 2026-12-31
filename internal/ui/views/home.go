// Package views 提供应用页面。
package views

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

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
	ui.Watch(sh.page.Get, func(page, prev string) {
		if page == "album" && prev != "album" {
			if m := sh.albumModel; m != nil {
				m.showAlbumPicker()
			}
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
						components.SideNav("主导航", navigationItems, sh.page)
					}, sh.cardGlassOptions()...)
				})
				ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Height(style.Fill)).Children(func() {
					ui.Show(func() bool { return sh.page.Get() == "overview" }, sh.overview, func() {
						ui.Show(func() bool { return sh.page.Get() == "album" }, sh.album, func() {
							ui.Show(func() bool { return sh.page.Get() == "files" }, sh.files, func() {
								ui.Show(func() bool { return sh.page.Get() == "tasks" }, sh.tasks, func() {
									ui.Show(func() bool { return sh.page.Get() == "settings" }, sh.settings, sh.placeholder)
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
