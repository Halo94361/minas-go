package theme

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
)

const (
	minWeightValue = 100
	maxWeightValue = 900
	baseWeightRef  = 400
)

var baseWeightMu sync.RWMutex
var baseWeightSource func() (int, string)

// SetBaseFontWeightSource 注册全局基础字重与字体栈的响应式读取函数，供重点字重同步偏移计算。
func SetBaseFontWeightSource(fn func() (int, string)) {
	baseWeightMu.Lock()
	baseWeightSource = fn
	baseWeightMu.Unlock()
}

// cssToMiSansAxis 描述标准 CSS 字重到 MiSans 内部 wght 轴坐标的锚点对应关系。
// MiSans 静态与可变字体的内部轴范围实测为 150 到 700（Regular=330、Bold=630、Heavy=700）。
var cssToMiSansAxis = []struct{ css, axis float64 }{
	{100, 150},
	{200, 200},
	{300, 250},
	{400, 330},
	{500, 380},
	{600, 520},
	{700, 630},
	{800, 665},
	{900, 700},
}

func clampWeightValue(v int) int {
	if v < minWeightValue {
		return minWeightValue
	}
	if v > maxWeightValue {
		return maxWeightValue
	}
	return v
}

func interpolateMiSansAxis(css float64) float64 {
	if css <= cssToMiSansAxis[0].css {
		return cssToMiSansAxis[0].axis
	}
	for i := 1; i < len(cssToMiSansAxis); i++ {
		prev, cur := cssToMiSansAxis[i-1], cssToMiSansAxis[i]
		if css <= cur.css {
			t := (css - prev.css) / (cur.css - prev.css)
			return prev.axis + t*(cur.axis-prev.axis)
		}
	}
	return cssToMiSansAxis[len(cssToMiSansAxis)-1].axis
}

// MapFontWeightForStack 把 CSS 标准字重换算为当前字体栈可直接匹配的字体坐标。
// MiSans 家族映射到其内部 150~700 轴刻度以精确命中对应字重面，其他字体保持标准 100~900。
func MapFontWeightForStack(css int, stack string) style.Weight {
	css = clampWeightValue(css)
	if strings.Contains(strings.ToLower(stack), "misans") {
		axis := int(interpolateMiSansAxis(float64(css)) + 0.5)
		return style.Weight(axis)
	}
	return style.Weight(css)
}

// ResolveEmphasisCSSWeight 计算重点文字在 CSS 刻度上的目标字重：随基础字重偏移并在 100 到 900 收敛。
func ResolveEmphasisCSSWeight(target, base int) int {
	return clampWeightValue(target + (base - baseWeightRef))
}

// EmphasisWeight 返回重点文字的响应式字重样式，跟随 appearance.font_weight 实时调整。
func EmphasisWeight(w style.Weight) style.Attr {
	baseWeightMu.RLock()
	src := baseWeightSource
	baseWeightMu.RUnlock()
	if src == nil {
		return style.FontWeight(w)
	}
	return style.FontWeight(func() style.Weight {
		base, stack := src()
		return MapFontWeightForStack(ResolveEmphasisCSSWeight(int(w), base), stack)
	})
}
