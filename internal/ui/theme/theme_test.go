package theme

import "testing"

func TestTokenScales(t *testing.T) {
	if !(FontCaption < FontLabel && FontLabel < FontBody && FontBody < FontSubtitle && FontSubtitle < FontTitle && FontTitle < FontHeading && FontHeading < FontMetric) {
		t.Fatalf("字号 token 顺序异常: %+v", []float32{FontCaption, FontLabel, FontBody, FontSubtitle, FontTitle, FontHeading, FontMetric})
	}
	if Space1 != 4 || Space2 != 8 || Space3 != 12 || Space4 != 16 || Space6 != 24 {
		t.Fatalf("间距 token 异常: %v %v %v %v %v", Space1, Space2, Space3, Space4, Space6)
	}
}

func TestThemesUseTokens(t *testing.T) {
	light := LightTheme()
	if light.Dark || light.FontSize != FontBase || light.Spacing != SpaceUnit || light.Radius != RadiusSmall {
		t.Fatalf("浅色主题 token 异常: %+v", light)
	}
	dark := DarkTheme()
	if !dark.Dark || dark.FontSize != FontBase || dark.Spacing != SpaceUnit || dark.Radius != RadiusSmall {
		t.Fatalf("深色主题 token 异常: %+v", dark)
	}
}
