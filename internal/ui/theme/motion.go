package theme

import "time"

// 动效参数统一集中管理，页面切换、弹层、查看器、分组入场与按压反馈共用同一套节奏。
const (
	MotionSwitchEnterDuration = 190 * time.Millisecond
	MotionSwitchExitDuration  = 130 * time.Millisecond
	MotionSwitchOffsetY       = float32(10)

	MotionPopoverEnterDuration = 170 * time.Millisecond
	MotionPopoverExitDuration  = 110 * time.Millisecond

	MotionViewerEnterDuration = 170 * time.Millisecond
	MotionViewerExitDuration  = 120 * time.Millisecond

	MotionGroupOffsetY    = float32(14)
	MotionStaggerStep     = 35 * time.Millisecond
	MotionStaggerMaxItems = 5

	MotionPressScale = float32(0.97)

	// AlbumLongPressDuration 是相册缩略图鼠标按住进入多选的触发时长。
	AlbumLongPressDuration = 500 * time.Millisecond
)
