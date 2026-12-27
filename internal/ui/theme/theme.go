package theme

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DefaultFontStack 是应用默认字体栈，优先使用本地 MiSans，回退 Noto Sans SC 与微软雅黑 UI。
const DefaultFontStack = "MiSans, Noto Sans SC, Microsoft YaHei UI"

var fontFallbackChain = []string{"MiSans", "Noto Sans SC", "Microsoft YaHei UI"}

// ResolveFontStack 把配置中的字体族或字体栈解析为有效的字体栈。
func ResolveFontStack(family string) string {
	family = strings.TrimSpace(family)
	if family == "" {
		return DefaultFontStack
	}
	return family
}

// BuildFontStack 为单个字体族补上中文字体回退，逗号列表按原栈返回。
func BuildFontStack(primary string) string {
	primary = strings.TrimSpace(primary)
	if primary == "" {
		return DefaultFontStack
	}
	if strings.Contains(primary, ",") || strings.EqualFold(primary, "system-ui") {
		return primary
	}
	families := []string{primary}
	lowerPrimary := strings.ToLower(primary)
	for _, fallback := range fontFallbackChain {
		if strings.ToLower(fallback) == lowerPrimary {
			continue
		}
		families = append(families, fallback)
	}
	return strings.Join(families, ", ")
}

// 背景光晕颜色 tokens，分别提供浅色与深色取值。
var (
	GlowPrimary   = style.LightDark(style.RGBA(56, 132, 255, 0.42), style.RGBA(59, 130, 246, 0.34))
	GlowSecondary = style.LightDark(style.RGBA(20, 184, 166, 0.32), style.RGBA(45, 212, 191, 0.24))
	GlowTertiary  = style.LightDark(style.RGBA(168, 85, 247, 0.28), style.RGBA(192, 132, 252, 0.22))
)

// 毛玻璃表面的色调基色与描边颜色。
var (
	CardTintLight = style.RGB(255, 255, 255)
	CardTintDark  = style.RGB(22, 30, 46)
	CardBorder    = style.LightDark(style.RGBA(15, 23, 42, 0.16), style.RGBA(255, 255, 255, 0.16))
	HealthTrack   = style.LightDark(style.RGBA(15, 23, 42, 0.1), style.RGBA(255, 255, 255, 0.12))

	ChartDownload = style.LightDark(style.RGB(37, 99, 235), style.RGB(96, 165, 250))
	ChartUpload   = style.LightDark(style.RGB(22, 163, 74), style.RGB(74, 222, 128))

	ThumbPlaceholder = style.LightDark(style.RGBA(148, 163, 184, 0.24), style.RGBA(148, 163, 184, 0.16))
	ViewerBackdrop   = style.RGBA(8, 12, 22, 0.92)
	ViewerChipBg     = style.RGBA(20, 28, 44, 0.78)
	ViewerChipText   = style.RGB(241, 245, 249)
	ViewerChipMuted  = style.RGBA(226, 232, 240, 0.82)
	ViewerBorder     = style.RGBA(255, 255, 255, 0.18)
	SelectCheckColor = style.RGB(255, 255, 255)

	DangerBtnBg      = style.RGB(210, 38, 38)
	DangerBtnHoverBg = style.RGB(178, 24, 24)
	DangerBtnText    = style.RGB(255, 255, 255)

	// 强调色软按钮与选中胶囊的底色、文字与描边：浅色模式浅蓝底深字，深色模式深蓝底亮字。
	AccentPillBg      = style.LightDark(accentPillBgLight, accentPillBgDark)
	AccentPillHoverBg = style.LightDark(accentPillHoverBgLight, accentPillHoverBgDark)
	AccentPillText    = style.LightDark(accentPillTextLight, accentPillTextDark)
	AccentPillBorder  = style.LightDark(style.RGBA(37, 99, 235, 0.35), style.RGBA(147, 197, 253, 0.38))
)

var (
	accentPillBgLight      = style.RGB(224, 236, 255)
	accentPillHoverBgLight = style.RGB(210, 226, 255)
	accentPillTextLight    = style.RGB(25, 63, 168)
	accentPillBgDark       = style.RGB(22, 42, 84)
	accentPillHoverBgDark  = style.RGB(30, 56, 108)
	accentPillTextDark     = style.RGB(165, 204, 255)
)

var (
	deltaUpBgLight      = style.RGBA(220, 252, 231, 0.96)
	deltaUpFgLight      = style.RGB(21, 115, 51)
	deltaDownBgLight    = style.RGBA(254, 226, 226, 0.96)
	deltaDownFgLight    = style.RGB(185, 28, 28)
	deltaUpBgDark       = style.RGBA(20, 83, 45, 0.96)
	deltaUpFgDark       = style.RGB(134, 239, 172)
	deltaDownBgDark     = style.RGBA(127, 29, 29, 0.96)
	deltaDownFgDark     = style.RGB(252, 165, 165)
	warningBadgeBgLight = style.RGB(254, 243, 199)
	warningBadgeFgLight = style.RGB(146, 64, 14)
	warningBadgeBgDark  = style.RGB(69, 26, 3)
	warningBadgeFgDark  = style.RGB(252, 211, 77)

	DeltaUpBg        = style.LightDark(deltaUpBgLight, deltaUpBgDark)
	DeltaUpText      = style.LightDark(deltaUpFgLight, deltaUpFgDark)
	DeltaDownBg      = style.LightDark(deltaDownBgLight, deltaDownBgDark)
	DeltaDownText    = style.LightDark(deltaDownFgLight, deltaDownFgDark)
	WarningBadgeBg   = style.LightDark(warningBadgeBgLight, warningBadgeBgDark)
	WarningBadgeText = style.LightDark(warningBadgeFgLight, warningBadgeFgDark)
)

// DeltaColors 返回指定明暗模式与涨跌方向下的徽章背景与文字颜色，文字与底色对比度不低于 4.5。
func DeltaColors(dark, positive bool) (bg, fg style.Color) {
	switch {
	case dark && positive:
		return deltaUpBgDark, deltaUpFgDark
	case dark && !positive:
		return deltaDownBgDark, deltaDownFgDark
	case !dark && positive:
		return deltaUpBgLight, deltaUpFgLight
	default:
		return deltaDownBgLight, deltaDownFgLight
	}
}

// LightTheme 返回应用使用的浅色主题。
func LightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#eef3fb")
	t.Surface = style.RGBA(255, 255, 255, 0.62)
	t.SurfaceHover = style.RGBA(255, 255, 255, 0.82)
	t.SurfacePressed = style.RGBA(255, 255, 255, 0.92)
	t.Border = style.RGBA(15, 23, 42, 0.12)
	t.Text = style.Hex("#0f172a")
	t.TextMuted = style.Hex("#5b667a")
	t.Scrollbar = style.RGBA(15, 23, 42, 0.24)
	t.Font = DefaultFontStack
	t.FontSize = FontBase
	t.Spacing = SpaceUnit
	t.Radius = RadiusSmall
	return t
}

// DarkTheme 返回应用使用的深色主题。
func DarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#0b1220")
	t.Surface = style.RGBA(22, 30, 46, 0.62)
	t.SurfaceHover = style.RGBA(34, 45, 66, 0.78)
	t.SurfacePressed = style.RGBA(45, 58, 82, 0.90)
	t.Border = style.RGBA(255, 255, 255, 0.12)
	t.Text = style.Hex("#f1f5f9")
	t.TextMuted = style.Hex("#9aa8bd")
	t.Scrollbar = style.RGBA(255, 255, 255, 0.28)
	t.Font = DefaultFontStack
	t.FontSize = FontBase
	t.Spacing = SpaceUnit
	t.Radius = RadiusSmall
	return t
}
