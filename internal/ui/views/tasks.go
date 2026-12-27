package views

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

type deviceTasksResult struct {
	Tasks   []app.DeviceTask
	ErrText string
}

func taskStateLabel(state string) string {
	switch state {
	case app.TransferStatePending:
		return "等待中"
	case app.TransferStateRunning:
		return "进行中"
	case app.TransferStateCompleted:
		return "已完成"
	case app.TransferStateFailed:
		return "失败"
	case app.TransferStateCanceled:
		return "已取消"
	case app.TransferStateSkipped:
		return "已跳过"
	default:
		return state
	}
}

func taskKindLabel(kind string) string {
	if kind == app.TransferKindUpload {
		return "上传"
	}
	return "下载"
}

func deviceActionLabel(action string) string {
	switch action {
	case "upload":
		return "上传"
	case "download":
		return "下载"
	case "copy":
		return "复制"
	case "move":
		return "移动"
	case "remove":
		return "永久删除"
	case "move2trashbin":
		return "移入回收站"
	case "restore_trash":
		return "恢复"
	case "restore_trash_to":
		return "恢复"
	case "remove_trash":
		return "清空回收站"
	case "compress":
		return "压缩"
	case "decompress":
		return "解压"
	default:
		return action
	}
}

func (sh *Shell) tasks() {
	transfer := sh.transferService
	if transfer == nil {
		components.ErrorState("任务服务未初始化", "传输与任务后端接口未接入", "请检查程序启动配置", nil)
		return
	}
	c := ui.Current()
	equalTasks := func(a, b []app.FileTransferTask) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].ID != b[i].ID || a[i].State != b[i].State || a[i].DoneBytes != b[i].DoneBytes ||
				a[i].TotalBytes != b[i].TotalBytes || a[i].ErrorText != b[i].ErrorText ||
				int(a[i].BytesPerSecond) != int(b[i].BytesPerSecond) {
				return false
			}
		}
		return true
	}
	localTasks := ui.NewSignalFunc[[]app.FileTransferTask](transfer.TransferTasks(), equalTasks)
	deviceTasks := ui.NewSignalFunc[[]app.DeviceTask](nil, func(a, b []app.DeviceTask) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].TaskID != b[i].TaskID || a[i].Status != b[i].Status || a[i].Progress != b[i].Progress || a[i].Active != b[i].Active {
				return false
			}
		}
		return true
	})
	deviceErr := ui.NewSignal("")
	deviceLoading := ui.NewSignal(true)
	deviceTick := ui.NewSignal(0)

	var cancelTimer func()
	var schedule func()
	schedule = func() {
		cancelTimer = c.After(500*time.Millisecond, func() {
			cancelTimer = nil
			localTasks.Set(transfer.TransferTasks())
			schedule()
		})
	}
	schedule()
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
			cancelTimer = nil
		}
	})

	deviceAsync := ui.NewAsync(deviceTick.Get, func(ctx context.Context, _ int) (deviceTasksResult, error) {
		tasks, err := transfer.DeviceTasks(ctx)
		if err != nil {
			return deviceTasksResult{ErrText: err.Error()}, nil
		}
		return deviceTasksResult{Tasks: tasks}, nil
	})
	ui.WatchFunc(func() deviceTasksResult { return deviceAsync.Get() }, func(res deviceTasksResult, _ deviceTasksResult) {
		deviceLoading.Set(false)
		if res.ErrText != "" {
			deviceErr.Set(res.ErrText)
			return
		}
		deviceErr.Set("")
		deviceTasks.Set(res.Tasks)
	}, nil)

	ctxUI := ui.Current()
	cancelTask := func(id string) {
		go func() {
			_ = transfer.CancelTransfer(id)
			tasks := transfer.TransferTasks()
			ctxUI.Post(func() { localTasks.Set(tasks) })
		}()
	}
	retryTask := func(id string) {
		go func() {
			_ = transfer.RetryTransfer(context.Background(), id)
			tasks := transfer.TransferTasks()
			ctxUI.Post(func() { localTasks.Set(tasks) })
		}()
	}

	cardOptions := sh.cardGlassOptions()
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Padding(theme.PaddingPage)).Children(func() {
			components.PageGrid(func() {
				components.GridCell(components.GridPlace{ColSpan: 12}, func() {
					components.Panel(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3), style.Wrap(true)).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
								ui.Text("任务").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold))
								ui.Text("本地传输队列与设备侧任务中心").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
							})
							components.SoftButton("刷新", func() {
								localTasks.Set(transfer.TransferTasks())
								deviceLoading.Set(true)
								deviceTick.Update(func(n int) int { return n + 1 })
							})
						})
					}, cardOptions...)
				})

				components.GridCell(components.GridPlace{ColSpan: 7}, func() {
					components.Panel(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
							ui.Text("本地传输").Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.Grow(1))
							ui.Text(func() string { return fmt.Sprintf("%d 个任务", len(localTasks.Get())) }).
								Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
						ui.Show(func() bool { return len(localTasks.Get()) == 0 }, func() {
							ui.Text("暂无本地传输任务。在文件页或相册页选择下载，或在文件页上传文件后会在这里显示进度。").
								Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						}, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
								ui.For(func() []app.FileTransferTask {
									return localTasks.Get()
								}, func(task app.FileTransferTask) string {
									return fmt.Sprintf("%s|%s|%d|%d|%d|%s", task.ID, task.State, task.DoneBytes, task.TotalBytes, int(task.BytesPerSecond), task.ErrorText)
								}, func(task app.FileTransferTask) {
									t := task
									localTaskRow(t, cancelTask, retryTask)
								})
							})
						})
					}, cardOptions...)
				})

				components.GridCell(components.GridPlace{ColSpan: 5}, func() {
					components.Panel(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
							ui.Text("设备任务").Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.Grow(1))
							ui.Text(func() string { return fmt.Sprintf("%d 个任务（只读）", len(deviceTasks.Get())) }).
								Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
						ui.Show(func() bool { return deviceErr.Get() != "" }, func() {
							ui.Text(func() string { return "读取设备任务失败: " + deviceErr.Get() }).
								Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
						})
						ui.Show(func() bool { return deviceErr.Get() == "" && deviceLoading.Get() }, func() {
							ui.Text("正在读取设备任务…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
						ui.Show(func() bool { return deviceErr.Get() == "" && !deviceLoading.Get() && len(deviceTasks.Get()) == 0 }, func() {
							ui.Text("设备侧暂无文件任务记录。").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
						ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
							ui.For(func() []app.DeviceTask {
								return deviceTasks.Get()
							}, func(task app.DeviceTask) string { return task.TaskID + "|" + task.Status + "|" + task.Action }, func(task app.DeviceTask) {
								deviceTaskRow(task)
							})
						})
					}, cardOptions...)
				})
			})
		})
	})
}

func localTaskRow(task app.FileTransferTask, onCancel func(string), onRetry func(string)) {
	progress := func() float64 {
		if task.TotalBytes <= 0 {
			if task.State == app.TransferStateRunning {
				return -1
			}
			return 0
		}
		value := float64(task.DoneBytes) / float64(task.TotalBytes)
		if value < 0 {
			return 0
		}
		if value > 1 {
			return 1
		}
		return value
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(theme.Space3),
		style.Gap(theme.Space2),
		style.Radius(theme.RadiusMedium),
		style.Background(theme.ThumbPlaceholder),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
			components.StaticPill(taskKindLabel(task.Kind), true, nil)
			ui.Text(task.Name).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Tooltip(task.Name)
			components.StaticPill(taskStateLabel(task.State), false, nil)
		})
		ui.ProgressBar(progress).Style(style.Width(style.Fill))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
			ui.Text(func() string {
				if task.TotalBytes > 0 {
					return fmt.Sprintf("%s / %s", components.FormatBytes(uint64(task.DoneBytes)), components.FormatBytes(uint64(task.TotalBytes)))
				}
				return "等待读取大小"
			}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Show(func() bool { return task.State == app.TransferStateRunning && task.BytesPerSecond > 0 }, func() {
				ui.Text(func() string { return components.FormatRate(task.BytesPerSecond) }).
					Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
			ui.Box().Style(style.Grow(1))
			ui.Show(func() bool { return task.State == app.TransferStatePending || task.State == app.TransferStateRunning }, func() {
				components.SoftButton("取消", func() { onCancel(task.ID) })
			})
			ui.Show(func() bool { return task.State == app.TransferStateFailed || task.State == app.TransferStateCanceled }, func() {
				components.SoftButton("重试", func() { onRetry(task.ID) })
			})
		})
		ui.Show(func() bool { return task.ErrorText != "" }, func() {
			ui.Text(task.ErrorText).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
		})
	})
}

func deviceTaskRow(task app.DeviceTask) {
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(theme.Space3),
		style.Gap(theme.Space1),
		style.Radius(theme.RadiusMedium),
		style.Background(theme.ThumbPlaceholder),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			components.StaticPill(deviceActionLabel(task.Action), false, nil)
			ui.Text(task.Status).Style(style.FontSize(theme.FontBody), style.Grow(1))
			ui.Text(fmt.Sprintf("%d%%", task.Progress)).Style(style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted))
		})
		if task.Source != "" {
			firstLine := task.Source
			if idx := indexByte(firstLine, '\n'); idx >= 0 {
				firstLine = firstLine[:idx]
			}
			ui.Text(firstLine).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Tooltip(task.Source)
		}
		if task.TotalFiles > 0 {
			ui.Text(fmt.Sprintf("文件 %d / %d", task.HandledFiles, task.TotalFiles)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		if task.ErrMsg != "" {
			ui.Text(task.ErrMsg).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
		}
	})
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}
