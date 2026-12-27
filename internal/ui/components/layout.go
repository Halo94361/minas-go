package components

import (
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/egoist/mygo/ui"
)

// RatioItem 描述权重行中的一个卡片。
type RatioItem struct {
	Key    string
	Weight float32
	Render func()
}

// RatioRow 按权重分配宽度并填满整行。
func RatioRow(items []RatioItem) ui.Element {
	weights := make([]float32, len(items))
	for index, item := range items {
		if item.Weight <= 0 {
			weights[index] = 1
			continue
		}
		weights[index] = item.Weight
	}
	return layout.Ratio(weights, items, func(item RatioItem) string { return item.Key }, func(item RatioItem) {
		if item.Render != nil {
			item.Render()
		}
	})
}

// Breakpoint 根据窗口宽度选择紧凑、常规或宽屏布局。
func Breakpoint(compact, regular, wide func()) ui.Element {
	return layout.Breakpoint(compact, regular, wide)
}
