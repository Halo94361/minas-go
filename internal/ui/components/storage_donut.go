package components

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

// storageDonut 自绘存储池双段圆环与中心文字，中心数值与说明文字均跟随全局字重设置。
func storageDonut(summary func() app.StorageSummary) ui.Element {
	ring := ui.Box().Role(ui.RoleMeter).Label("存储池容量").Range(0, 100, func() float64 {
		return summary().UsedPercent
	}).Style(
		s.Width(theme.DonutSize),
		s.Height(theme.DonutSize),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	).Draw(drawStorageRing(summary))
	ui.Effect(func() {
		_ = summary()
		ring.Draw(drawStorageRing(summary))
	})

	return ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ring.Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.GapFormRow)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("%.2f TB", float64(summary().TotalBytes)/1e12)
					}).Style(s.FontSize(theme.FontTitle), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Text))
					ui.Text("总容量").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Space4)).Children(func() {
			donutLegendItem(theme.ChartDownload, "已用")
			donutLegendItem(s.Palette.Success, "可用")
		})
	})
}

func donutLegendItem(color s.Color, label string) ui.Element {
	return ui.Row().Style(s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
		ui.Box().Style(s.Width(theme.LegendDotSize), s.Height(theme.LegendDotSize), s.Radius(theme.RadiusPill), s.Background(color))
		ui.Text(label).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
	})
}

func drawStorageRing(summary func() app.StorageSummary) func(p *ui.Painter, r ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		stroke := theme.StorageDonutStroke
		radius := math.Max(float64(min(r.W, r.H)/2-stroke/2), float64(stroke))
		cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
		snap := summary()
		usedRatio := float32(0)
		if snap.TotalBytes > 0 {
			usedRatio = float32(snap.UsedBytes) / float32(snap.TotalBytes)
		} else if snap.UsedPercent > 0 {
			usedRatio = float32(snap.UsedPercent / 100)
		}
		if usedRatio < 0 {
			usedRatio = 0
		}
		if usedRatio > 1 {
			usedRatio = 1
		}

		track := ringArcPath(cx, cy, radius, 0, math.Pi*2)
		p.StrokePath(&track, stroke, theme.HealthTrack)

		const topAngle = -math.Pi / 2
		const gapAngle = 0.018
		fullSweep := float64(usedRatio) * 2 * math.Pi
		if usedRatio > 0 && usedRatio < 1 && fullSweep > gapAngle {
			usedArc := ringArcPath(cx, cy, radius, topAngle, topAngle+fullSweep)
			p.StrokePath(&usedArc, stroke, theme.ChartDownload)
			freeArc := ringArcPath(cx, cy, radius, topAngle+fullSweep+gapAngle/2, topAngle+2*math.Pi-gapAngle/2)
			p.StrokePath(&freeArc, stroke, s.Palette.Success)
			return
		}
		if usedRatio >= 1 {
			usedArc := ringArcPath(cx, cy, radius, topAngle, topAngle+2*math.Pi)
			p.StrokePath(&usedArc, stroke, theme.ChartDownload)
			return
		}
		freeArc := ringArcPath(cx, cy, radius, topAngle, topAngle+2*math.Pi)
		p.StrokePath(&freeArc, stroke, s.Palette.Success)
	}
}

func ringArcPath(cx, cy, radius, from, to float64) ui.Path {
	var path ui.Path
	steps := int((to-from)/0.04) + 1
	if steps < 8 {
		steps = 8
	}
	for i := 0; i <= steps; i++ {
		a := from + (to-from)*float64(i)/float64(steps)
		x := float32(float64(cx) + float64(radius)*math.Cos(a))
		y := float32(float64(cy) + float64(radius)*math.Sin(a))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}
