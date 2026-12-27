package components

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

func TestCardBorderBottomLineContinuous(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		t.Run(radiusScaleName(scale), func(t *testing.T) {
			tt := ui.NewTester(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Background(s.RGB(96, 148, 210)),
				)
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(20),
					s.Top(20),
					s.Width(300),
					s.Height(140),
					s.Radius(theme.RadiusCard),
					s.BorderWidth(theme.BorderWidthThin),
					s.BorderColor(theme.CardBorder),
				).MaterialFunc(func() ui.Material {
					return frostedGlass{radius: theme.GlassBlurRadius, opacity: theme.GlassTintAlpha}
				})
			}, 400, 220)
			defer tt.Close()
			tt.SetScale(scale)
			tt.Frame()

			img := tt.Image()
			leftPx := snapPx(20 * scale)
			bottomPx := snapPx((20 + 140) * scale)
			rightPx := snapPx((20 + 300) * scale)
			if bottomPx-1 >= img.Bounds().Dy() || rightPx >= img.Bounds().Dx() {
				t.Fatalf("图片尺寸 %v 不足以覆盖卡片外框", img.Bounds())
			}

			lastBorderRow := bottomPx - 1
			startX := leftPx + snapPx(40*scale)
			endX := leftPx + snapPx(260*scale)
			firstColor := img.RGBAAt(startX, lastBorderRow)
			innerRow := lastBorderRow - max(snapPx(4*scale), 1)

			var sumLuma float64
			var count float64
			maxDeviation := 0.0
			for x := startX; x < endX; x++ {
				c := img.RGBAAt(x, lastBorderRow)
				dr := math.Abs(float64(int(c.R) - int(firstColor.R)))
				dg := math.Abs(float64(int(c.G) - int(firstColor.G)))
				db := math.Abs(float64(int(c.B) - int(firstColor.B)))
				dev := math.Max(dr, math.Max(dg, db))
				if dev > maxDeviation {
					maxDeviation = dev
				}
				sumLuma += luma(c.R, c.G, c.B)
				count++
			}
			avgBorder := sumLuma / count

			var innerSum float64
			for x := startX; x < endX; x++ {
				c := img.RGBAAt(x, innerRow)
				innerSum += luma(c.R, c.G, c.B)
			}
			avgInner := innerSum / count

			t.Logf("scale=%.2f bottomY=%d borderLuma=%.2f innerLuma=%.2f maxRowDeviation=%.2f", scale, lastBorderRow, avgBorder, avgInner, maxDeviation)
			if maxDeviation > 3 {
				t.Fatalf("底部边框水平线存在断点或色差: 最大像素偏差 %.2f", maxDeviation)
			}
			if avgInner-avgBorder < 10 {
				t.Fatalf("底部边框亮度与卡片内部过于接近，边框线不清晰: border=%.2f inner=%.2f", avgBorder, avgInner)
			}
		})
	}
}

func TestFormatHours(t *testing.T) {
	cases := map[uint64]string{
		0:       "0",
		999:     "999",
		4082:    "4,082",
		1234567: "1,234,567",
	}
	for in, want := range cases {
		if got := FormatHours(in); got != want {
			t.Errorf("FormatHours(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestThroughputRepaintsUnderMaterialLayer(t *testing.T) {
	seriesSig := ui.NewSignalFunc([]Series{
		{Name: "下载", Values: []float64{1, 1, 1, 1}},
		{Name: "上传", Values: []float64{0, 0, 0, 0}},
	}, nil)
	tt := ui.NewTester(func() {
		ui.Box().Style(
			s.Width(360),
			s.Padding(16),
			s.Radius(16),
		).MaterialFunc(func() ui.Material {
			return frostedGlass{radius: theme.GlassBlurRadius, opacity: theme.GlassTintAlpha}
		}).Children(func() {
			ThroughputChart(func() []string { return []string{"t1", "t2", "t3", "t4"} }, func() []Series { return seriesSig.Get() })
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()

	before := tt.Stats()
	seriesSig.Set([]Series{
		{Name: "下载", Values: []float64{3, 1, 6, 2}},
		{Name: "上传", Values: []float64{0, 4, 1, 5}},
	})
	tt.Frame()
	after := tt.Stats()
	if after.Painted <= before.Painted {
		t.Fatalf("材质图层下更新数据后绘图节点未重新绘制: before=%d after=%d", before.Painted, after.Painted)
	}
}

func TestSummaryCardHoverKeepsPosition(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(theme.Space6)).Children(func() {
			SummaryCard("下载速率", func() string { return "9.2 KB/s" }, func() string { return "采样 11:40:27" })
		})
	}, 400, 200)
	defer tt.Close()
	tt.Frame()

	before, ok := tt.Find("9.2 KB/s")
	if !ok {
		t.Fatal("未找到卡片数值文本")
	}
	tt.MoveTo(ui.Point{X: before.X + before.W/2, Y: before.Y + before.H/2})
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	after, ok := tt.Find("9.2 KB/s")
	if !ok {
		t.Fatal("悬停后未找到卡片数值文本")
	}
	if before.X != after.X || before.Y != after.Y {
		t.Fatalf("悬停前后卡片位置发生变化: before=%+v after=%+v", before, after)
	}
}

func luma(r, g, b uint8) float64 {
	return 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
}

func snapPx(v float32) int {
	return int(math.Floor(float64(v) + 0.5 + 1e-3))
}

func radiusScaleName(scale float32) string {
	switch scale {
	case 1:
		return "scale_100"
	case 1.25:
		return "scale_125"
	case 1.5:
		return "scale_150"
	default:
		return "scale_other"
	}
}

func TestInfoCardEqualShareLeftAligned(t *testing.T) {
	labels := []string{"CPU 温度", "CPU 使用率", "风扇", "休眠开关", "UPS", "设备证书"}
	tt := ui.NewTester(func() {
		InfoCard("系统与证书", func() []InfoItem {
			out := make([]InfoItem, len(labels))
			for i, l := range labels {
				out[i] = InfoItem{Label: l, Value: "健康"}
			}
			return out
		})
	}, 1200, 300)
	defer tt.Close()
	tt.Frame()

	xs := make([]float32, len(labels))
	for i, l := range labels {
		r, ok := tt.Find(l)
		if !ok {
			t.Fatalf("label %q missing", l)
		}
		xs[i] = r.X
	}
	step := xs[1] - xs[0]
	if step < 150 {
		t.Fatalf("unexpected item step %.2f, xs=%v", step, xs)
	}
	for i := 2; i < len(xs); i++ {
		got := xs[i] - xs[i-1]
		if math.Abs(float64(got-step)) > 1 {
			t.Fatalf("item %d step %.2f differs from first step %.2f: xs=%v", i, got, step, xs)
		}
	}
	last, _ := tt.Find("设备证书")
	if last.X > 1100 {
		t.Fatalf("last item should align to its equal-share cell left edge rather than right edge: X=%.1f", last.X)
	}
}
