package components

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// frostedGlass 叠加背景模糊与半透明色调，外沿由元素自身的圆角与边框绘制。
type frostedGlass struct {
	radius  float32
	opacity float32
}

func (m frostedGlass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if p.Preferences().ReduceTransparency {
		p.FillRadii(box, radii, p.Theme().Background)
		return
	}
	glass.Blur{Radius: m.radius}.PaintMaterial(p, box, radii)
	base := theme.CardTintLight
	if p.Theme().Dark {
		base = theme.CardTintDark
	}
	p.FillRadii(box, radii, base.Alpha(clamp01(m.opacity)))
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
