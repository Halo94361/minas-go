package components

import (
	"context"
	"image"
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

var (
	glowPrimary = ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: theme.GlowPrimary, At: 0},
		{Color: s.Transparent, At: 1},
	}}
	glowSecondary = ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: theme.GlowSecondary, At: 0},
		{Color: s.Transparent, At: 1},
	}}
	glowTertiary = ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: theme.GlowTertiary, At: 0},
		{Color: s.Transparent, At: 1},
	}}
)

// Backdrop 根据外观配置绘制窗口背景，包括纯色、系统壁纸、自定义图片与极光光晕。
func Backdrop(settings func() app.AppearanceSettings, loadWallpaper func(context.Context, string) (image.Image, error), vibrant ui.Reader[bool]) ui.Element {
	return ui.Box().Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		s.Right(0),
		s.Bottom(0),
		s.Overflow(s.Clip),
	).PassThrough(true).Children(func() {
		// 底层底色在纯色、光晕与图片模式下铺满窗口；系统壁纸模式保持透明以透出窗口 Acrylic。
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				mode := settings().Background
				if mode == app.BackgroundSystem && (vibrant == nil || vibrant.Get()) {
					return s.Background(s.Transparent)
				}
				return s.Background(s.Palette.Background)
			}),
		).PassThrough(true)

		// 自定义壁纸图片层。
		ui.Show(func() bool {
			cfg := settings()
			return cfg.Background == app.BackgroundImage && cfg.Wallpaper != "" && loadWallpaper != nil
		}, func() {
			wallpaperLayer(settings, loadWallpaper)
		})

		// 极光光晕层。
		ui.Show(func() bool {
			cfg := settings()
			return cfg.Background == app.BackgroundGlow && cfg.GlowStrength > 0
		}, glowLayer(settings))

		// 全屏基础模糊层让卡片与侧栏之外的缝隙同样呈现磨砂质感。
		ui.Show(func() bool {
			cfg := settings()
			return cfg.Background != app.BackgroundSolid && cfg.BlurRadius+theme.BackdropBaseBlur > 0
		}, func() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Width(s.Fill),
				s.Height(s.Fill),
			).MaterialFunc(func() ui.Material {
				return glass.Blur{Radius: settings().BlurRadius + theme.BackdropBaseBlur}
			}).PassThrough(true)
		})

		// 顶部色调遮罩层。
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.Dynamic(func() s.Attr {
				cfg := settings()
				if cfg.Background == app.BackgroundSolid {
					return s.Background(s.Transparent)
				}
				return s.Background(s.Palette.Background.Alpha(clamp01(cfg.WashOpacity)))
			}),
		).PassThrough(true)
	})
}

type wallpaperImageResult struct {
	Img     image.Image
	ErrText string
}

func wallpaperLayer(settings func() app.AppearanceSettings, loadWallpaper func(context.Context, string) (image.Image, error)) {
	loaded := ui.NewAsync(func() string {
		return strings.TrimSpace(settings().Wallpaper)
	}, func(ctx context.Context, path string) (wallpaperImageResult, error) {
		if path == "" {
			return wallpaperImageResult{}, nil
		}
		img, err := loadWallpaper(ctx, path)
		if err != nil {
			return wallpaperImageResult{ErrText: err.Error()}, nil
		}
		return wallpaperImageResult{Img: img}, nil
	})
	bmSrc := ui.NewSignal[ui.ImageSource](nil)
	ui.WatchFunc(func() wallpaperImageResult { return loaded.Get() }, func(res wallpaperImageResult, _ wallpaperImageResult) {
		if res.ErrText != "" {
			Toast("壁纸图片加载失败：" + res.ErrText)
			return
		}
		if res.Img != nil {
			bmSrc.Set(ui.NewBitmap(res.Img))
		}
	}, nil)
	ui.Box().Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Top(0),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).PassThrough(true).Children(func() {
		ui.Image(bmSrc).Fit(ui.Cover).Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Width(s.Fill),
			s.Height(s.Fill),
		).PassThrough(true).ContentTransition(ui.ContentTransition{})
	})
}

func glowLayer(settings func() app.AppearanceSettings) func() {
	return func() {
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.Dynamic(func() s.Attr { return s.Opacity(clamp01(settings().GlowStrength)) }),
		).PassThrough(true).Children(func() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(-theme.BackdropGlowOffset),
				s.Top(-theme.BackdropGlowOffset),
				s.Width(theme.BackdropGlowLarge),
				s.Height(theme.BackdropGlowLarge),
				ui.GradientFill(glowPrimary),
			).PassThrough(true)
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Right(-theme.BackdropGlowRight),
				s.Top(theme.BackdropGlowOffset),
				s.Width(theme.BackdropGlowMedium),
				s.Height(theme.BackdropGlowMedium),
				ui.GradientFill(glowSecondary),
			).PassThrough(true)
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(theme.BackdropGlowOffset),
				s.Bottom(-theme.BackdropGlowBottom),
				s.Width(theme.BackdropGlowMedium),
				s.Height(theme.BackdropGlowMedium),
				ui.GradientFill(glowTertiary),
			).PassThrough(true)
		})
	}
}

// GlassPanel 绘制侧栏使用的毛玻璃面板。
func GlassPanel(content func(), options ...CardOption) ui.Element {
	cfg := resolveCardGlass(options)
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.PaddingPanel),
		s.Gap(theme.GapSection),
		s.Radius(theme.RadiusPanel),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(theme.CardBorder),
	).MaterialFunc(func() ui.Material {
		return frostedGlass{radius: cfg.blur(), opacity: cfg.opacity()}
	}).Children(content)
}

// GlassBar 绘制底部状态栏使用的毛玻璃横条。
func GlassBar(content func(), options ...CardOption) ui.Element {
	cfg := resolveCardGlass(options)
	return ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(theme.Space1, theme.Space4),
		s.Gap(theme.Space4),
		s.Align(s.Center),
		s.Radius(theme.RadiusPill),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(theme.CardBorder),
	).MaterialFunc(func() ui.Material {
		return frostedGlass{radius: cfg.blur(), opacity: cfg.opacity()}
	}).Children(content)
}
