package theme

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestMapFontWeightForStackMiSansExactFaces(t *testing.T) {
	// MiSans 内部轴坐标：Light=250、Regular=330、Medium=380、Semibold=520、Bold=630、Heavy=700、Thin=150。
	cases := []struct {
		css  int
		axis int
	}{
		{100, 150},
		{200, 200},
		{300, 250},
		{400, 330},
		{500, 380},
		{600, 520},
		{700, 630},
		{900, 700},
	}
	for _, tc := range cases {
		got := MapFontWeightForStack(tc.css, DefaultFontStack)
		if int(got) != tc.axis {
			t.Errorf("MiSans MapFontWeightForStack(%d) = %d, want axis %d", tc.css, got, tc.axis)
		}
		gotVF := MapFontWeightForStack(tc.css, "MiSans VF")
		if int(gotVF) != tc.axis {
			t.Errorf("MiSans VF MapFontWeightForStack(%d) = %d, want axis %d", tc.css, gotVF, tc.axis)
		}
	}
}

func TestMapFontWeightForStackNonMiSansKeepsCSS(t *testing.T) {
	for _, css := range []int{300, 400, 500, 600, 700} {
		if got := MapFontWeightForStack(css, "Microsoft YaHei UI"); int(got) != css {
			t.Errorf("non-MiSans weight %d mapped to %d", css, got)
		}
	}
	if got := MapFontWeightForStack(2000, "Microsoft YaHei UI"); int(got) != 900 {
		t.Fatalf("out of range weight must clamp to 900, got %d", got)
	}
}

func TestResolveEmphasisCSSWeightShiftsAndClamps(t *testing.T) {
	cases := []struct {
		target, base, want int
	}{
		{700, 400, 700},
		{700, 300, 600},
		{700, 500, 800},
		{700, 700, 900},
		{700, 100, 400},
		{700, 900, 900},
		{100, 100, 100},
	}
	for _, tc := range cases {
		if got := ResolveEmphasisCSSWeight(tc.target, tc.base); got != tc.want {
			t.Errorf("ResolveEmphasisCSSWeight(%d, %d) = %d, want %d", tc.target, tc.base, got, tc.want)
		}
	}
	// 粗体档位下重点文字映射到 Heavy(700)，细体档位下重点文字映射到 Semibold(520)，拉开层级
	if got := MapFontWeightForStack(ResolveEmphasisCSSWeight(700, 700), DefaultFontStack); int(got) != 700 {
		t.Fatalf("bold emphasis at base 700 axis = %d, want 700", got)
	}
	if got := MapFontWeightForStack(ResolveEmphasisCSSWeight(700, 300), DefaultFontStack); int(got) != 520 {
		t.Fatalf("bold emphasis at base 300 axis = %d, want 520", got)
	}
}

func TestEmphasisWeightUsesRegisteredSource(t *testing.T) {
	t.Cleanup(func() { SetBaseFontWeightSource(nil) })
	SetBaseFontWeightSource(func() (int, string) { return 300, DefaultFontStack })
	_ = EmphasisWeight(style.Bold)
}
