package views

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func deviceTaskRow(task app.DeviceTask) {
	t := task
	hover := ui.NewSignal(false)
	active := isActiveDeviceTask(t)
	errText := deviceTaskErrorText(t)
	firstSource := t.Source
	if idx := strings.IndexByte(firstSource, '\n'); idx >= 0 {
		firstSource = firstSource[:idx]
	}
	pathLine := firstSource
	if strings.TrimSpace(t.Dest) != "" {
		if pathLine != "" {
			pathLine += " → "
		}
		pathLine += t.Dest
	}
	if pathLine == "" {
		pathLine = t.Module
	}
	fullPathTip := t.Source
	if strings.TrimSpace(t.Dest) != "" {
		fullPathTip += "\n目标: " + t.Dest
	}
	progressValue := float64(t.Progress) / 100
	if progressValue < 0 {
		progressValue = 0
	}
	if progressValue > 1 {
		progressValue = 1
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(theme.Space3, theme.Space2),
			style.Columns(style.Tracks(style.Fixed(theme.TaskLeadWidth), style.Fr(4), style.Fr(2), style.Fixed(theme.DeviceStatusColW))),
			style.Gap(theme.Space2),
			style.Align(style.Center),
			style.Radius(theme.RadiusSmall),
			style.Dynamic(func() style.Attr {
				if hover.Get() {
					return style.Of(style.Background(style.Palette.SurfaceHover))
				}
				return style.Of(style.Background(style.Transparent))
			}),
		).OnHover(func(in bool) { hover.Set(in) }).Children(func() {
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Box().Style(
					style.Width(theme.TaskLeadWidth-theme.Space2),
					style.Height(theme.TaskLeadWidth-theme.Space2),
					style.Radius(theme.RadiusMedium),
					style.Background(theme.ThumbPlaceholder),
					style.Align(style.Center),
					style.Justify(style.Center),
				).Children(func() {
					components.Icon(deviceActionIcon(t.Action), theme.TaskIconSize)
				})
			})
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
				ui.Text(deviceActionLabel(t.Action)).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
				ui.Text(pathLine).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0)).Tooltip(fullPathTip)
				if errText != "" {
					ui.Text(errText).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger), style.SingleLine(true)).Tooltip(errText)
				}
			})
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
				if active {
					ui.ProgressBar(progressValue).Style(style.Width(style.Fill), style.Height(theme.ProgressHeight), style.TextColor(style.Palette.Accent))
					ui.Text(fmt.Sprintf("%d%%", t.Progress)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				} else {
					filesText := "已完成"
					if t.TotalFiles > 0 {
						filesText = fmt.Sprintf("文件 %d / %d", t.HandledFiles, t.TotalFiles)
					}
					ui.Text(filesText).Style(style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					ui.Text(deviceTaskTimeText(t)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center)).Children(func() {
				components.SoftBadge(deviceTaskStateLabel(t), deviceTaskStateTone(t))
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
	})
}

func deviceTaskTimeText(task app.DeviceTask) string {
	at := task.DoneAt
	if at.IsZero() {
		at = task.CreateAt
	}
	if at.IsZero() {
		return ""
	}
	return at.Local().Format("2006-01-02 15:04")
}
