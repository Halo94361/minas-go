package components

import (
	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// SecondaryButton 渲染中性表面的次级操作按钮，用于非主路径与低风险操作。
func SecondaryButton(label string, onClick func()) ui.Element {
	return SecondaryButtonDynamic(func() string { return label }, onClick)
}

// SecondaryButtonDynamic 渲染文案可动态更新的中性次级操作按钮。
func SecondaryButtonDynamic(label func() string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		s.Height(theme.ControlHeight),
		s.Padding(theme.Space2, theme.Space3),
		s.Radius(theme.RadiusPill),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		PressMotionStyle(),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), s.TextColor(s.Palette.Text), s.NoWrap(true))
	})
}

// Segments 渲染分段选择器，选项文案固定且选中值属于 labels。
// 组件选型核对 MyGo v1.0.0-beta.15：选 ui.RadioGroup/ui.RadioBase 而非 CrychicUI choice.Segments——
// 后者用绝对定位 cover 滑块加投影绘制高亮，固定轨道高度下易出现高亮与文字视觉偏移且滑动动画会遮挡相邻选项；
// 这里保留 RadioGroup 的键盘漫游与读屏语义，将选中背景直接绘制在选项元素自身上。
func Segments(label string, labels []string, selected *ui.Signal[string], onChange func()) ui.Element {
	const innerHeight = theme.ControlHeight - 2*theme.Space1 - 2*theme.BorderWidthThin
	return ui.RadioGroup(func() {
		for _, labelText := range labels {
			item := labelText
			isOn := func() bool { return selected.Get() == item }
			seg := ui.RadioBase(selected, item).Label(item).Style(
				s.Height(innerHeight),
				s.Padding(theme.Space1, theme.Space2),
				s.Radius(theme.RadiusSmall),
				s.BorderWidth(theme.BorderWidthThin),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if isOn() {
						return s.Of(
							s.Background(theme.AccentPillBg),
							s.BorderColor(theme.AccentPillBorder),
							s.Hover(s.Background(theme.AccentPillHoverBg)),
						)
					}
					return s.Of(
						s.Background(s.Transparent),
						s.BorderColor(s.Transparent),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					)
				}),
			)
			if onChange != nil {
				seg = seg.OnChange(onChange)
			}
			seg.Children(func() {
				ui.Text(item).Style(
					s.FontSize(theme.FontLabel), s.NoWrap(true), s.SingleLine(true),
					s.TextColor(func() s.Color {
						if isOn() {
							return theme.AccentPillText
						}
						return s.Palette.Text
					}),
					s.Dynamic(func() s.Attr {
						if isOn() {
							return theme.EmphasisWeight(s.Bold)
						}
						return s.Of()
					}),
				)
			})
		}
	}).Label(label).Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.Space1),
		s.Padding(theme.Space1),
		s.Height(theme.ControlHeight),
		s.AlignSelf(s.Center),
		s.NoShrink(true),
		s.Radius(theme.RadiusMedium),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
}

// Breadcrumbs 封装带层级分隔符的路径导航，点击非末级项回调索引。
func Breadcrumbs(items func() []string, onChoose func(int)) ui.Element {
	return ui.Breadcrumbs(items, onChoose).Label("当前路径").Style(s.MinWidth(0))
}

// Icon 按指定尺寸渲染 CrychicUI 图标，默认继承次级文字颜色。
func Icon(name string, size float32) ui.Element {
	return ui.Icon(icon.Must(name)).Style(s.Size(size), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
}

// SoftBadge 渲染带状态圆点的高对比软色徽章，文字与底色对比度不低于 4.5。
func SoftBadge(text string, tone BadgeTone) ui.Element {
	return SoftBadgeDynamic(func() string { return text }, func() BadgeTone { return tone })
}

// SoftBadgeDynamic 通过属性绑定更新文案与语义色，不销毁重建徽章节点。
func SoftBadgeDynamic(text func() string, tone func() BadgeTone) ui.Element {
	return ui.Row().Style(
		s.AlignSelf(s.Start),
		s.NoShrink(true),
		s.Padding(theme.Space1, theme.Space2),
		s.Gap(theme.Space1),
		s.Align(s.Center),
		s.Radius(theme.RadiusPill),
		s.BorderWidth(theme.BorderWidthThin),
		s.Dynamic(func() s.Attr {
			bg, _, border := softBadgeColors(tone())
			return s.Of(s.Background(bg), s.BorderColor(border))
		}),
	).Children(func() {
		ui.Box().Style(
			s.Width(theme.BadgeDotSize), s.Height(theme.BadgeDotSize), s.Radius(theme.RadiusPill), s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				_, fg, _ := softBadgeColors(tone())
				return s.Background(fg)
			}),
		)
		ui.Text(text).Style(s.FontSize(theme.FontCaption), theme.EmphasisWeight(s.Bold), s.NoWrap(true), s.TextColor(func() s.Color {
			_, fg, _ := softBadgeColors(tone())
			return fg
		}))
	})
}

func softBadgeColors(tone BadgeTone) (bg, fg, border s.Color) {
	bg, fg, border = s.Palette.Surface, s.Palette.TextMuted, s.Palette.Border
	switch tone {
	case BadgeAccent:
		bg, fg, border = theme.AccentPillBg, theme.AccentPillText, theme.AccentPillBorder
	case BadgeSuccess:
		bg, fg, border = theme.DeltaUpBg, theme.DeltaUpText, theme.DeltaUpText.Alpha(0.25)
	case BadgeWarning:
		bg, fg, border = theme.WarningBadgeBg, theme.WarningBadgeText, theme.WarningBadgeText.Alpha(0.25)
	case BadgeDanger:
		bg, fg, border = theme.DeltaDownBg, theme.DeltaDownText, theme.DeltaDownText.Alpha(0.25)
	}
	return bg, fg, border
}
