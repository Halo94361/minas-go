// Package brand 提供通过 go:embed 内嵌的应用图标资源。
package brand

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed icon.svg
var iconSVGData []byte

//go:embed icon.png
var iconPNGData []byte

var loadSVG = sync.OnceValues(func() (*ui.SVG, error) {
	return ui.ParseSVG(iconSVGData)
})

// IconSVG 返回应用图标的矢量图形。
func IconSVG() *ui.SVG {
	svg, err := loadSVG()
	if err != nil {
		panic(err)
	}
	return svg
}

// IconPNG 返回应用图标的 PNG 字节，用于设置窗口标题栏与任务栏图标。
func IconPNG() []byte {
	return iconPNGData
}
