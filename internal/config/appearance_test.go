package config

import "testing"

func TestThemeModeNormalizeAndValidate(t *testing.T) {
	if got := DefaultAppearance().ThemeMode; got != ThemeModeSystem {
		t.Fatalf("默认主题模式 = %q, want %q", got, ThemeModeSystem)
	}
	for _, tc := range []struct{ raw, want string }{
		{"", ThemeModeSystem},
		{"  ", ThemeModeSystem},
		{"  SYSTEM ", ThemeModeSystem},
		{"DARK", ThemeModeDark},
		{" light ", ThemeModeLight},
		{"blue", "blue"},
	} {
		if got := (Appearance{ThemeMode: tc.raw}).Normalized().ThemeMode; got != tc.want {
			t.Fatalf("Normalized(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	base := DefaultAppearance()
	bad := base
	bad.ThemeMode = "sepia"
	if err := bad.Validate(); err == nil {
		t.Fatalf("非法 ThemeMode 应返回错误")
	}
	for _, mode := range []string{ThemeModeSystem, ThemeModeDark, ThemeModeLight, ""} {
		ok := base
		ok.ThemeMode = mode
		if err := ok.Validate(); err != nil {
			t.Fatalf("ThemeMode=%q 校验失败: %v", mode, err)
		}
	}
}

func TestFontWeightNormalizeAndValidate(t *testing.T) {
	if got := DefaultAppearance().FontWeight; got != DefaultFontWeight {
		t.Fatalf("默认字重 = %d, want %d", got, DefaultFontWeight)
	}
	if got := (Appearance{}).Normalized().FontWeight; got != DefaultFontWeight {
		t.Fatalf("零值字重规范化 = %d, want %d", got, DefaultFontWeight)
	}
	base := DefaultAppearance()
	for _, w := range []int{MinFontWeight, 300, 400, 500, 600, MaxFontWeight} {
		ok := base
		ok.FontWeight = w
		if err := ok.Validate(); err != nil {
			t.Fatalf("FontWeight=%d 校验失败: %v", w, err)
		}
	}
	for _, w := range []int{-100, 50, 901, 2000} {
		bad := base
		bad.FontWeight = w
		if err := bad.Validate(); err == nil {
			t.Fatalf("FontWeight=%d 应返回校验错误", w)
		}
	}
}
