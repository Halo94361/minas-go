package components

import (
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/navigation"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// NavItem 描述侧边导航项。
type NavItem struct {
	ID    string
	Label string
	Icon  string
}

// SideNav 渲染侧边导航。
func SideNav(label string, items []NavItem, active *ui.Signal[string]) ui.Element {
	converted := make([]navigation.NavItem, len(items))
	for index, item := range items {
		converted[index] = navigation.NavItem{ID: item.ID, Label: item.Label, Icon: item.Icon}
	}
	return navigation.SideNav(label, converted, active)
}

// SideNavBadged 渲染支持右侧动态角标的侧边导航；角标文案通过属性函数绑定，不重建按钮节点。
func SideNavBadged(label string, items []NavItem, active *ui.Signal[string], badge func(id string) string) ui.Element {
	root := ui.Column().Style(
		s.Width(s.Fill), s.Gap(theme.Space1), s.Padding(theme.Space1),
	).FocusGroup(ui.Vertical).Label(label)
	return root.Children(func() {
		for _, item := range items {
			it := item
			ui.DynamicOn(active.Get, func(current string) {
				isOn := current == it.ID
				textColor := s.Palette.Text
				bgColor := s.Transparent
				borderColor := s.Transparent
				if isOn {
					textColor = theme.AccentPillText
					bgColor = theme.AccentPillBg
					borderColor = theme.AccentPillBorder
				}
				b := ui.ButtonBase().Label(it.Label).Style(
					s.Width(s.Fill), s.MinHeight(theme.ControlHeight),
					s.Padding(theme.Space2, theme.Space3), s.Radius(theme.RadiusMedium),
					s.Align(s.Center), s.Justify(s.Start), s.Gap(theme.Space3),
					s.BorderWidth(theme.BorderWidthThin),
					s.BorderColor(borderColor), s.Background(bgColor),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).OnClick(func() { active.Set(it.ID) })
				b.Children(func() {
					Icon(it.Icon, theme.NavIconSize).Style(s.TextColor(textColor))
					ui.Text(it.Label).Style(
						s.FontSize(theme.FontBody), s.SingleLine(true), s.NoShrink(false), s.Grow(1), s.MinWidth(0),
						s.TextColor(textColor),
					)
					if badge != nil {
						ui.Show(func() bool { return badge(it.ID) != "" }, func() {
							ui.Box().Style(
								s.Padding(theme.Space1/2, theme.Space2), s.Radius(theme.RadiusPill),
								s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
								s.Background(theme.AccentPillBg), s.BorderWidth(theme.BorderWidthThin), s.BorderColor(theme.AccentPillBorder),
							).Children(func() {
								ui.Text(func() string { return badge(it.ID) }).Style(
									s.FontSize(theme.FontCaption), theme.EmphasisWeight(s.Bold), s.TextColor(theme.AccentPillText), s.SingleLine(true),
								)
							})
						})
					}
				})
			})
		}
	})
}

// SoftButton 渲染高对比强调色软按钮，跟随全局深浅色主题切换底色与文字色。
func SoftButton(label string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		s.Height(theme.ControlHeight),
		s.Padding(theme.Space2, theme.Space4),
		s.Gap(theme.Space2),
		s.Radius(theme.RadiusPill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(theme.AccentPillBorder),
		s.Background(theme.AccentPillBg),
		s.Hover(s.Background(theme.AccentPillHoverBg)),
		s.NoShrink(true),
		PressMotionStyle(),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.TextColor(theme.AccentPillText), TextColorMotionStyle(), s.NoWrap(true))
	})
}

// DangerButton 渲染红色实底白字的删除与危险操作按钮。
func DangerButton(label string, onClick func()) ui.Element {
	return ui.ButtonBase().Style(
		s.Height(theme.ControlHeight),
		s.Padding(theme.Space2, theme.Space4),
		s.Radius(theme.RadiusPill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Background(theme.DangerBtnBg),
		s.Hover(s.Background(theme.DangerBtnHoverBg)),
		s.Pressed(s.Background(theme.DangerBtnHoverBg)),
		s.TextColor(theme.DangerBtnText),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.TextColor(theme.DangerBtnText), s.NoWrap(true))
	})
}

// BadgeTone 是徽章语义色。
type BadgeTone int

const (
	// BadgeNeutral 是中性色徽章。
	BadgeNeutral BadgeTone = iota
	// BadgeAccent 是强调色徽章。
	BadgeAccent
	// BadgeSuccess 是成功色徽章。
	BadgeSuccess
	// BadgeWarning 是警告色徽章。
	BadgeWarning
	// BadgeDanger 是危险色徽章。
	BadgeDanger
)

// Badge 渲染语义徽章。
func Badge(text string, tone BadgeTone) ui.Element {
	variant := display.BadgeNeutral
	switch tone {
	case BadgeAccent:
		variant = display.BadgeAccent
	case BadgeSuccess:
		variant = display.BadgeSuccess
	case BadgeWarning:
		variant = display.BadgeWarning
	case BadgeDanger:
		variant = display.BadgeDanger
	}
	return display.Badge(text, display.BadgeOptions{Variant: variant})
}

// StatusBadge 渲染带状态点的状态徽章。
func StatusBadge(text string, live bool) ui.Element {
	return display.StatusBadge(text, live)
}
