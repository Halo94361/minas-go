package components

import (
	"time"

	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// PageSwitchStyle 返回页面分支切换样式，挂载时轻微上浮淡入、移除时淡出。
// 需要包裹在持续存在的父容器内使用，使 ui.Show 分支切换时 Enter 与 Exit 正常播放。
func PageSwitchStyle() s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: theme.MotionSwitchEnterDuration, Ease: ui.EaseOut},
			ExitDuration: theme.MotionSwitchExitDuration,
			Colors:       false,
			Opacity:      true,
			Pose:         true,
		}),
		s.Enter(s.Opacity(0), s.Y(theme.MotionSwitchOffsetY)),
		s.Exit(s.Opacity(0)),
	)
}

// PressMotionStyle 为可点击元素添加按压回弹与颜色过渡，位移只发生在视觉变换层，不挤动布局。
func PressMotionStyle() s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{
			Animation: ui.Snappy,
			Colors:    true,
			Opacity:   true,
			Pose:      true,
		}),
		s.Pressed(s.Scale(theme.MotionPressScale)),
	)
}

// TextColorMotionStyle 返回文字颜色平滑过渡属性，供选中态文字变色时引用。
func TextColorMotionStyle() s.Attr {
	return ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: theme.MotionSwitchExitDuration, Ease: ui.EaseOut},
		Colors:    true,
	})
}

// Arrive 让元素在首次构建时从下方轻微上浮淡入，适合数据异步到达后挂载的分组容器。
func Arrive(e ui.Element, delay time.Duration) ui.Element {
	return kit.Arrive(e, kit.From{Y: theme.MotionGroupOffsetY, Fade: 1}, delay)
}

// StaggerDelay 计算分组入场错落延迟，超过前几个分组后保持同一短延迟避免等待感。
func StaggerDelay(index int) time.Duration {
	capped := min(max(index, 0), theme.MotionStaggerMaxItems)
	return time.Duration(capped) * theme.MotionStaggerStep
}

// PopoverMotionStyle 返回浮层弹窗的开合样式（缩放与淡入淡出）。
func PopoverMotionStyle() s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: theme.MotionPopoverEnterDuration, Ease: ui.EaseOut},
			ExitDuration: theme.MotionPopoverExitDuration,
			Opacity:      true,
			Pose:         true,
		}),
		s.Enter(s.Opacity(0), s.Y(-6), s.Scale(0.98)),
		s.Exit(s.Opacity(0), s.Y(-4), s.Scale(0.98)),
	)
}

// ViewerDialogMotionStyle 返回查看器开合时的淡入淡出样式，DialogBase 背景层随之自动淡化。
func ViewerDialogMotionStyle() s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: theme.MotionViewerEnterDuration, Ease: ui.EaseOut},
			ExitDuration: theme.MotionViewerExitDuration,
			Opacity:      true,
		}),
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
	)
}
