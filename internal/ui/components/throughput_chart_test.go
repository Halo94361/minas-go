package components

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"

	"minas-go/internal/ui/theme"
)

func TestThroughputXTicksLabels(t *testing.T) {
	if got := throughputXTicks(nil, theme.ChartMaxXTicks); len(got) != 0 {
		t.Fatalf("空标签应返回空刻度: %+v", got)
	}
	for _, count := range []int{1, 2, 3, 5, 6, 7, 8, 15, 30, 120} {
		labels := make([]string, count)
		for i := range labels {
			labels[i] = fmt.Sprintf("12:22:%02d", i)
		}
		ticks := throughputXTicks(labels, theme.ChartMaxXTicks)
		if len(ticks) > theme.ChartMaxXTicks || len(ticks) != min(count, theme.ChartMaxXTicks) {
			t.Fatalf("count=%d 刻度数量异常: %d", count, len(ticks))
		}
		seen := map[string]bool{}
		for i, tick := range ticks {
			if tick.Label == "" || seen[tick.Label] {
				t.Fatalf("count=%d 横轴刻度标签为空或重复: %+v", count, tick)
			}
			seen[tick.Label] = true
			if i > 0 {
				gap := tick.At - ticks[i-1].At
				minGap := float32(1) / float32(theme.ChartMaxXTicks-1)
				if count < theme.ChartMaxXTicks {
					minGap = float32(1) / float32(count-1)
				}
				if gap < minGap-1e-4 {
					t.Fatalf("count=%d 相邻刻度间距过小: %v，ticks=%+v", count, gap, ticks)
				}
			}
		}
	}
}

func TestDeltaBadgeContrast(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dark     bool
		positive bool
	}{
		{"浅色上涨", false, true},
		{"浅色下跌", false, false},
		{"深色上涨", true, true},
		{"深色下跌", true, false},
	} {
		bg, fg := theme.DeltaColors(tc.dark, tc.positive)
		// 模拟徽章以 alpha 叠加到极端亮/暗卡片背景上后的有效对比度
		cardBase := uint8(250)
		if tc.dark {
			cardBase = 22
		}
		effectiveBg := blendOver(bg, cardBase)
		ratio := contrastRatio(effectiveBg, fg)
		t.Logf("%s 有效对比度 = %.2f:1", tc.name, ratio)
		if ratio < 4.5 {
			t.Errorf("%s 徽章对比度 %.2f 低于 4.5", tc.name, ratio)
		}
	}
}

func blendOver(bg style.Color, under uint8) style.Color {
	a := float64(bg.A) / 255
	u := float64(under)
	return style.RGBA(
		uint8(float64(bg.R)*a+u*(1-a)+0.5),
		uint8(float64(bg.G)*a+u*(1-a)+0.5),
		uint8(float64(bg.B)*a+u*(1-a)+0.5),
		255,
	)
}

func contrastRatio(a, b style.Color) float64 {
	la := relLuminance(a)
	lb := relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relLuminance(c style.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}
