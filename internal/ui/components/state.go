package components

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// LoadingState 渲染加载中的占位状态。
func LoadingState(title, hint string) ui.Element {
	return stateBox(func() {
		Title(title)
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(theme.FontLabel), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// EmptyState 渲染无数据时的空状态。
func EmptyState(title, hint string) ui.Element {
	return stateBox(func() {
		Title(title)
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(theme.FontLabel), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// ErrorState 渲染错误提示与可选的重试按钮。
func ErrorState(title, errText, hint string, onRetry func()) ui.Element {
	return stateBox(func() {
		Title(title)
		if errText != "" {
			ui.Text(errText).Style(s.FontSize(theme.FontLabel), s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
		}
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		}
		if onRetry != nil {
			ui.Box().Style(s.Height(theme.Space2))
			SoftButton("重试", onRetry)
		}
	})
}

func stateBox(content func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(theme.Space2),
		s.Padding(theme.Space6),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(theme.StateContentMaxWidth),
			s.Align(s.Center),
			s.Gap(theme.Space2),
		).Children(content)
	})
}

// ConfirmDialog 封装确认弹窗，标题与说明支持动态函数，确认按钮使用警示色。
func ConfirmDialog(open *ui.Signal[bool], title, message func() string, confirmLabel string, onConfirm func()) {
	if confirmLabel == "" {
		confirmLabel = "确认"
	}
	ui.AlertDialog(open, title, message,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: confirmLabel, Destructive: true, OnClick: onConfirm},
	)
}

// Toast 在当前主线程窗口底部显示一条短时提示。
func Toast(message string) {
	if message == "" {
		return
	}
	ui.Current().Toast(message)
}

// ToastAction 显示带操作按钮的提示条。
func ToastAction(message, label string, action func()) {
	ui.Current().ToastAction(message, label, action)
}

// CopyText 把文本写入系统剪贴板并弹出提示，在主线程事件回调中调用。
func CopyText(text, label string) {
	if strings.TrimSpace(text) == "" {
		Toast("没有可复制的内容")
		return
	}
	ui.Current().WriteClipboard(text)
	if label == "" {
		Toast("已复制到剪贴板")
		return
	}
	Toast("已复制 " + label)
}

// FilterPill 渲染筛选分段按钮，选中态使用主题强调色。
func FilterPill(label string, active func() bool, onClick func()) ui.Element {
	return FilterPillDynamic(func() string { return label }, active, onClick)
}

// FilterPillDynamic 渲染标签可响应式更新的筛选分段按钮。
// StaticPill 渲染静态文字的小胶囊按钮，使用普通容器与静态文本节点。
func StaticPill(label string, accent bool, onClick func()) ui.Element {
	bg := s.Palette.Surface
	border := s.Palette.Border
	fg := s.Palette.Text
	if accent {
		bg = theme.AccentPillBg
		border = theme.AccentPillBorder
		fg = theme.AccentPillText
	}
	return ui.Box().Style(
		s.Padding(theme.Space2, theme.Space3),
		s.Radius(theme.RadiusPill),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(border),
		s.Background(bg),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		PressMotionStyle(),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.TextColor(fg), s.NoWrap(true))
	})
}

func FilterPillDynamic(label func() string, active func() bool, onClick func()) ui.Element {
	isActive := func() bool { return active != nil && active() }
	return ui.ButtonBase().Style(
		s.Height(theme.ControlHeight),
		s.Padding(theme.Space2, theme.Space3),
		s.Radius(theme.RadiusPill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(theme.BorderWidthThin),
		PressMotionStyle(),
		s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(
					s.Background(theme.AccentPillBg),
					s.BorderColor(theme.AccentPillBorder),
					s.Hover(s.Background(theme.AccentPillHoverBg)),
				)
			}
			return s.Of(
				s.Background(s.Palette.Surface),
				s.BorderColor(s.Palette.Border),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		}),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), TextColorMotionStyle(), s.TextColor(func() s.Color {
			if isActive() {
				return theme.AccentPillText
			}
			return s.Palette.Text
		}))
	})
}
