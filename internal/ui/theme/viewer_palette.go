package theme

import "github.com/egoist/mygo/style"

// ViewerPalette 定义照片与视频查看器的背景、工具条、文字与边框配色。
type ViewerPalette struct {
	Backdrop style.Color
	ChipBg   style.Color
	ChipText style.Color
	Muted    style.Color
	Border   style.Color
}

// 浅色查看器配色 tokens：浅灰白背景配深灰文字，照片区域保持通透。
var (
	ViewerLightBackdrop = style.RGBA(236, 240, 246, 0.94)
	ViewerLightChipBg   = style.RGBA(255, 255, 255, 0.88)
	ViewerLightChipText = style.RGB(15, 23, 42)
	ViewerLightMuted    = style.RGB(78, 90, 110)
	ViewerLightBorder   = style.RGBA(15, 23, 42, 0.14)
)

// ResolveViewerPalette 按当前窗口主题的明暗状态返回查看器配色板。
func ResolveViewerPalette(dark bool) ViewerPalette {
	if dark {
		return ViewerPalette{
			Backdrop: ViewerBackdrop,
			ChipBg:   ViewerChipBg,
			ChipText: ViewerChipText,
			Muted:    ViewerChipMuted,
			Border:   ViewerBorder,
		}
	}
	return ViewerPalette{
		Backdrop: ViewerLightBackdrop,
		ChipBg:   ViewerLightChipBg,
		ChipText: ViewerLightChipText,
		Muted:    ViewerLightMuted,
		Border:   ViewerLightBorder,
	}
}
