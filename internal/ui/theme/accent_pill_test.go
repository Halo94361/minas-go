package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestAccentPillTokensContrastAndDirection(t *testing.T) {
	lightRatio := viewerContrast(accentPillTextLight, accentPillBgLight)
	darkRatio := viewerContrast(accentPillTextDark, accentPillBgDark)
	if lightRatio < 4.5 {
		t.Fatalf("light accent pill contrast = %.2f, want >= 4.5", lightRatio)
	}
	if darkRatio < 4.5 {
		t.Fatalf("dark accent pill contrast = %.2f, want >= 4.5", darkRatio)
	}
	lightBgLum := accentPillLum(accentPillBgLight)
	darkBgLum := accentPillLum(accentPillBgDark)
	lightTextLum := accentPillLum(accentPillTextLight)
	darkTextLum := accentPillLum(accentPillTextDark)
	if lightBgLum <= darkBgLum {
		t.Fatalf("light bg luminance %.3f should exceed dark bg %.3f", lightBgLum, darkBgLum)
	}
	if lightTextLum >= darkTextLum {
		t.Fatalf("light text luminance %.3f should be lower than dark text %.3f", lightTextLum, darkTextLum)
	}
}

func accentPillLum(c style.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}
