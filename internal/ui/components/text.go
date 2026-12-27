// Package components 封装 CrychicUI 组件，向页面提供项目内组件 API。
package components

import (
	"github.com/ELY-Open-Source/CrychicUI/typography"
	"github.com/egoist/mygo/ui"
)

// Title 显示页面主标题。
func Title(text string) ui.Element {
	return typography.Title(text)
}

// Lead 显示页面引导说明。
func Lead(text string) ui.Element {
	return typography.Lead(text)
}
