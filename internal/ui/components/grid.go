package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// GridPlace 描述元素在 12 列页面网格中的位置；列或行起点为 0 表示自动放置。
type GridPlace struct {
	ColStart int
	ColSpan  int
	RowStart int
	RowSpan  int
}

// PageGrid 创建统一的 12 列页面网格，所有区域按整列对齐。
func PageGrid(content func()) ui.Element {
	return ui.Box().Style(
		s.Width(s.Fill),
		s.Columns(s.Repeat(theme.PageGridColumns, s.Fr(1))),
		s.Gap(theme.PageGridGap),
		s.Align(s.Stretch),
	).Children(content)
}

// PageGridFill 创建占满可用高度、首行自适应、其余行填满剩余高度的页面网格。
func PageGridFill(content func()) ui.Element {
	return ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.Columns(s.Repeat(theme.PageGridColumns, s.Fr(1))),
		s.Rows(s.Tracks(s.FitContent(), s.Fr(1))),
		s.Gap(theme.PageGridGap),
		s.Align(s.Stretch),
	).Children(content)
}

// GridCell 把内容放入页面网格的指定区域。
func GridCell(place GridPlace, content func()) ui.Element {
	return GridCellDynamic(func() GridPlace { return place }, content)
}

// GridCellDynamic 按响应式位置把内容放入网格，用于随页面模式切换跨列数量的区域。
func GridCellDynamic(place func() GridPlace, content func()) ui.Element {
	attrs := []s.Attr{
		s.MinWidth(0),
		s.MinHeight(0),
		s.ColumnStart(func() int { return place().ColStart }),
		s.ColumnSpan(func() int { return place().ColSpan }),
		s.RowStart(func() int { return place().RowStart }),
		s.RowSpan(func() int {
			span := place().RowSpan
			if span <= 0 {
				return 1
			}
			return span
		}),
	}
	return ui.Box().Style(attrs...).Children(content)
}

// PageScroll 创建统一的滚动页面容器：外层留白一致，内部使用 12 列页面网格。
func PageScroll(content func()) ui.Element {
	return ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(theme.PaddingPage)).Children(func() {
			PageGrid(content)
		})
	})
}

// PageFill 创建统一的填充页面容器：外层留白一致，内部使用占满高度的 12 列页面网格。
func PageFill(content func()) ui.Element {
	return ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.Padding(theme.PaddingPage),
	).Children(func() {
		PageGridFill(content)
	})
}

// ToolGroup 渲染带标题的分区容器，把功能按钮按组归拢在同一网格区域内。
func ToolGroup(label string, content func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.Space2),
		s.Gap(theme.Space1),
		s.Radius(theme.RadiusMedium),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(theme.CardBorder),
		s.Background(s.Palette.Surface),
		s.MinWidth(0),
	).Children(func() {
		if label != "" {
			ui.Text(label).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Space1), s.Wrap(true)).Children(content)
	})
}
