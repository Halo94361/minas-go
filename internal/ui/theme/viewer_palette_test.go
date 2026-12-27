package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

func viewerContrast(a, b style.Color) float64 {
	lum := func(c style.Color) float64 {
		ch := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.04045 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestResolveViewerPaletteModes(t *testing.T) {
	light := ResolveViewerPalette(false)
	dark := ResolveViewerPalette(true)
	if light.Backdrop != ViewerLightBackdrop || dark.Backdrop != ViewerBackdrop {
		t.Fatalf("查看器深浅色背景解析异常: light=%+v dark=%+v", light.Backdrop, dark.Backdrop)
	}
}

func TestViewerPaletteContrast(t *testing.T) {
	white := style.RGB(255, 255, 255)
	for _, dark := range []bool{false, true} {
		pal := ResolveViewerPalette(dark)
		backdrop := pal.Backdrop.Over(white)
		chipBg := pal.ChipBg.Over(backdrop)
		muted := pal.Muted.Over(chipBg)
		textRatio := viewerContrast(pal.ChipText, chipBg)
		mutedRatio := viewerContrast(muted, chipBg)
		t.Logf("dark=%v 主文字对比度 %.2f, 次要文字对比度 %.2f", dark, textRatio, mutedRatio)
		if textRatio < 4.5 {
			t.Fatalf("dark=%v 主文字对比度 %.2f 低于 4.5", dark, textRatio)
		}
		if mutedRatio < 4.5 {
			t.Fatalf("dark=%v 次要文字对比度 %.2f 低于 4.5", dark, mutedRatio)
		}
	}
}
