package config

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	BackgroundGlow   = "glow"
	BackgroundSystem = "system"
	BackgroundImage  = "image"
	BackgroundSolid  = "solid"

	ThemeModeSystem = "system"
	ThemeModeDark   = "dark"
	ThemeModeLight  = "light"

	MaxBlurRadius float32 = 60

	MinFontWeight     int = 100
	MaxFontWeight     int = 900
	DefaultFontWeight int = 400
)

const (
	defaultGlowStrength float32 = 1
	defaultWashOpacity  float32 = 0.5
	defaultCardOpacity  float32 = 0.62
	defaultBlurRadius   float32 = 16
)

// Appearance 保存窗口背景、毛玻璃与字体参数。
type Appearance struct {
	Background   string  `json:"background"`
	Wallpaper    string  `json:"wallpaper,omitempty"`
	GlowStrength float32 `json:"glow_strength"`
	WashOpacity  float32 `json:"wash_opacity"`
	CardOpacity  float32 `json:"card_opacity"`
	BlurRadius   float32 `json:"blur_radius"`
	FontFamily   string  `json:"font_family,omitempty"`
	FontFile     string  `json:"font_file,omitempty"`
	FontWeight   int     `json:"font_weight,omitempty"`
	ThemeMode    string  `json:"theme_mode,omitempty"`
}

// DefaultAppearance 返回默认外观参数。
func DefaultAppearance() Appearance {
	return Appearance{
		Background:   BackgroundGlow,
		GlowStrength: defaultGlowStrength,
		WashOpacity:  defaultWashOpacity,
		CardOpacity:  defaultCardOpacity,
		BlurRadius:   defaultBlurRadius,
		FontWeight:   DefaultFontWeight,
		ThemeMode:    ThemeModeSystem,
	}
}

// Normalized 返回背景模式规范化后的外观参数。
func (a Appearance) Normalized() Appearance {
	a.Background = strings.ToLower(strings.TrimSpace(a.Background))
	a.Wallpaper = strings.TrimSpace(a.Wallpaper)
	a.FontFamily = strings.TrimSpace(a.FontFamily)
	a.FontFile = strings.TrimSpace(a.FontFile)
	a.ThemeMode = strings.ToLower(strings.TrimSpace(a.ThemeMode))
	if a.Background == "" {
		a.Background = BackgroundGlow
	}
	if a.ThemeMode == "" {
		a.ThemeMode = ThemeModeSystem
	}
	if a.FontWeight == 0 {
		a.FontWeight = DefaultFontWeight
	}
	return a
}

// Validate 检查背景模式与各项强度数值的范围。
func (a Appearance) Validate() error {
	switch a.Background {
	case BackgroundGlow, BackgroundSystem, BackgroundImage, BackgroundSolid:
	default:
		return fmt.Errorf("未知的背景模式: %s", a.Background)
	}
	switch a.Normalized().ThemeMode {
	case ThemeModeSystem, ThemeModeDark, ThemeModeLight:
	default:
		return fmt.Errorf("未知的主题模式: %s", a.ThemeMode)
	}
	ratios := []struct {
		name  string
		value float32
	}{
		{"光晕强度", a.GlowStrength},
		{"背景遮罩浓度", a.WashOpacity},
		{"卡片不透明度", a.CardOpacity},
	}
	for _, item := range ratios {
		if math.IsNaN(float64(item.value)) || math.IsInf(float64(item.value), 0) || item.value < 0 || item.value > 1 {
			return fmt.Errorf("%s 需要在 0 到 1 之间: %v", item.name, item.value)
		}
	}
	if math.IsNaN(float64(a.BlurRadius)) || math.IsInf(float64(a.BlurRadius), 0) || a.BlurRadius < 0 || a.BlurRadius > MaxBlurRadius {
		return fmt.Errorf("毛玻璃模糊半径超出范围: %v", a.BlurRadius)
	}
	if len(a.FontFamily) > 512 || strings.ContainsAny(a.FontFamily, "\r\n") {
		return errors.New("字体族名称过长或包含换行符")
	}
	if fw := a.Normalized().FontWeight; fw < MinFontWeight || fw > MaxFontWeight {
		return fmt.Errorf("字体字重需要在 100 到 900 之间: %d", fw)
	}
	return nil
}
