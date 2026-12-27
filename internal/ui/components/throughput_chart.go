package components

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mc "github.com/egoist/mygo/ui/chart"

	"minas-go/internal/ui/theme"
)

var chartSeriesColors = []s.Color{theme.ChartDownload, theme.ChartUpload}

type xTickLabel struct {
	At    float32
	Label string
}

// ThroughputChart 绘制上传下载趋势面积图，横轴标签按图宽均匀排布且首尾对齐边缘。
func ThroughputChart(labels func() []string, series func() []Series) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapInline)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(theme.Space2)).Children(func() {
			ui.Box().Style(
				s.Width(theme.AxisYLabelWidth),
				s.Height(theme.ChartHeight),
				s.NoShrink(true),
			).Children(func() {
				ui.For(func() []mc.Tick { return throughputYScale(series()).Ticks(theme.ChartYTickCount) }, func(t mc.Tick) string { return t.Label }, func(t mc.Tick) {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Top((1-t.At)*theme.ChartHeight-theme.AxisLabelHeight/2),
						s.Left(0),
						s.Width(s.Fill),
						s.Height(theme.AxisLabelHeight),
						s.Align(s.End),
						s.Justify(s.Center),
					).Children(func() {
						ui.Text(t.Label).Style(s.NoWrap(true), s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					})
				})
			})

			drawArea := func(p *ui.Painter, r ui.Rect) {
				paintThroughputArea(p, r, throughputYScale(series()).Ticks(theme.ChartYTickCount), labels(), series())
			}
			area := ui.Box().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Width(s.Fill),
				s.Height(theme.ChartHeight),
			).Draw(drawArea)
			// 外层卡片带毛玻璃材质图层，重新调用 Draw 以 dirtyPaint 刷新图层缓存，
			// 避免 Repaint（dirtyRedraw）在材质图层下复用旧画面。
			ui.Effect(func() {
				_ = labels()
				_ = series()
				area.Draw(drawArea)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space2)).Children(func() {
			ui.Box().Style(s.Width(theme.AxisYLabelWidth+theme.Space2), s.NoShrink(true))
			ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Width(s.Fill), s.Height(theme.AxisLabelHeight)).Children(func() {
				ui.For(func() []xTickLabel { return throughputXTicks(labels(), theme.ChartMaxXTicks) }, func(t xTickLabel) string { return t.Label }, func(t xTickLabel) {
					marginLeft := -theme.AxisXLabelWidth / 2
					align := s.Center
					switch {
					case t.At <= 0:
						marginLeft = 0
						align = s.Start
					case t.At >= 1:
						marginLeft = -theme.AxisXLabelWidth
						align = s.End
					}
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Left(s.Percent(100*t.At)),
						s.MarginLeft(marginLeft),
						s.Width(theme.AxisXLabelWidth),
						s.Height(theme.AxisLabelHeight),
						s.Align(align),
						s.Justify(s.Center),
					).Children(func() {
						ui.Text(t.Label).Style(s.NoWrap(true), s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(theme.Space4)).Children(func() {
			ui.For(series, func(item Series) string { return item.Name }, func(item Series) {
				index := seriesColorIndex(series(), item.Name)
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.GapFormRow)).Children(func() {
					ui.Box().Style(
						s.Width(theme.LegendDotSize),
						s.Height(theme.LegendDotSize),
						s.Radius(theme.RadiusPill),
						s.Background(chartSeriesColors[index%len(chartSeriesColors)]),
					)
					ui.Text(item.Name).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
	})
}

func seriesColorIndex(items []Series, name string) int {
	for i, item := range items {
		if item.Name == name {
			return i
		}
	}
	return 0
}

func throughputYScale(series []Series) mc.Linear {
	maxV := 0.0
	for _, item := range series {
		for _, v := range item.Values {
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	y := mc.NewLinear(0, maxV).Nice(4)
	y.Format = func(v float64) string {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return y
}

func throughputXTicks(labels []string, maxTicks int) []xTickLabel {
	n := len(labels)
	if n == 0 || maxTicks <= 0 {
		return nil
	}
	if n <= maxTicks {
		out := make([]xTickLabel, n)
		for i := 0; i < n; i++ {
			out[i] = xTickLabel{At: tickPosition(i, n), Label: labels[i]}
		}
		return out
	}
	out := make([]xTickLabel, maxTicks)
	for k := 0; k < maxTicks; k++ {
		frac := float32(k) / float32(maxTicks-1)
		idx := int(math.Round(float64(frac) * float64(n-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= n {
			idx = n - 1
		}
		out[k] = xTickLabel{At: frac, Label: labels[idx]}
	}
	return out
}

func tickPosition(index, count int) float32 {
	if count <= 1 {
		return 0
	}
	return float32(index) / float32(count-1)
}

func paintThroughputArea(p *ui.Painter, r ui.Rect, yTicks []mc.Tick, labels []string, series []Series) {
	n := len(labels)
	if n == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	gridColor := p.Theme().Resolve(s.Palette.Border)
	for _, t := range yTicks {
		py := mc.Y(r, t.At)
		p.Line(r.X, py, r.X+r.W, py, theme.BorderWidthThin, gridColor)
	}
	yScale := throughputYScale(series)
	type layer struct {
		xs  []float32
		ys  []float32
		ink s.Color
	}
	layers := make([]layer, 0, len(series))
	for i, item := range series {
		m := min(n, len(item.Values))
		if m == 0 {
			continue
		}
		xs := make([]float32, m)
		ys := make([]float32, m)
		for k := 0; k < m; k++ {
			xs[k] = tickPosition(k, n)
			ys[k] = yScale.At(item.Values[k])
		}
		ink := p.Theme().Resolve(chartSeriesColors[i%len(chartSeriesColors)])
		layers = append(layers, layer{xs: xs, ys: ys, ink: ink})
	}
	for _, l := range layers {
		p.FillPath(mc.Area(r, l.xs, nil, l.ys, mc.CurveMonotone), l.ink.Alpha(theme.ChartAreaAlpha))
	}
	for _, l := range layers {
		p.StrokePath(mc.Line(r, l.xs, l.ys, mc.CurveMonotone), theme.ChartLineWidth, l.ink)
	}
}
