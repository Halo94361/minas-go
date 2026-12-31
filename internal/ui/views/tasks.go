package views

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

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
	case app.TransferStatePaused:
		return "已暂停"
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

func taskStateTone(state string) components.BadgeTone {
	switch state {
	case app.TransferStateRunning:
		return components.BadgeAccent
	case app.TransferStatePaused:
		return components.BadgeWarning
	case app.TransferStateCompleted:
		return components.BadgeSuccess
	case app.TransferStateFailed:
		return components.BadgeDanger
	default:
		return components.BadgeNeutral
	}
}

func taskProgressColor(state string) style.Color {
	switch state {
	case app.TransferStatePaused:
		return style.Palette.Warning
	case app.TransferStateCompleted:
		return style.Palette.Success
	case app.TransferStateFailed:
		return style.Palette.Danger
	default:
		return style.Palette.Accent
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

func deviceActionIcon(action string) string {
	switch action {
	case "upload":
		return "upload"
	case "download":
		return "download"
	case "copy":
		return "copy"
	case "move":
		return "folder"
	case "remove", "remove_trash":
		return "trash-2"
	case "compress", "decompress":
		return "file-archive"
	case "restore_trash", "restore_trash_to":
		return "rotate-cw"
	default:
		return "folder"
	}
}

func deviceStatusNormalized(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func deviceTaskSucceeded(task app.DeviceTask) bool {
	switch deviceStatusNormalized(task.Status) {
	case "success", "succeeded", "completed", "done":
		return true
	default:
		return false
	}
}

func deviceTaskFailedStatus(status string) bool {
	switch deviceStatusNormalized(status) {
	case "fail", "failed", "error", "partial error":
		return true
	default:
		return false
	}
}

func isActiveDeviceTask(task app.DeviceTask) bool {
	switch deviceStatusNormalized(task.Status) {
	case "success", "succeeded", "completed", "done",
		"fail", "failed", "error", "partial error", "stop", "stopped", "cancel", "canceled", "cancelled":
		return false
	}
	if strings.TrimSpace(task.Status) != "" {
		return true
	}
	return task.Active && task.Progress < 100
}

func deviceTaskStateLabel(task app.DeviceTask) string {
	switch deviceStatusNormalized(task.Status) {
	case "success", "succeeded", "completed", "done":
		return "成功"
	case "fail", "failed", "error":
		return "失败"
	case "partial error":
		return "部分失败"
	case "running", "processing":
		return "进行中"
	case "stop", "stopped":
		return "已停止"
	case "pause", "paused":
		return "已暂停"
	case "pending", "waiting", "queued":
		return "等待中"
	case "cancel", "canceled", "cancelled":
		return "已取消"
	}
	raw := strings.TrimSpace(task.Status)
	if raw == "" {
		if isActiveDeviceTask(task) {
			return "进行中"
		}
		return "未知"
	}
	for _, r := range raw {
		if r >= utf8.RuneSelf {
			return raw
		}
	}
	if isActiveDeviceTask(task) {
		return "进行中"
	}
	return "未知"
}

func deviceTaskStateTone(task app.DeviceTask) components.BadgeTone {
	switch deviceStatusNormalized(task.Status) {
	case "success", "succeeded", "completed", "done":
		return components.BadgeSuccess
	case "fail", "failed", "error", "partial error":
		return components.BadgeDanger
	case "running", "processing", "pause", "paused", "pending", "waiting", "queued":
		return components.BadgeAccent
	case "stop", "stopped", "cancel", "canceled", "cancelled":
		return components.BadgeWarning
	default:
		return components.BadgeNeutral
	}
}

func deviceTaskErrorText(task app.DeviceTask) string {
	if deviceTaskSucceeded(task) {
		return ""
	}
	msg := strings.TrimSpace(task.ErrMsg)
	switch strings.ToLower(msg) {
	case "success", "ok", "成功":
		return ""
	}
	if task.ErrCode == 0 && !deviceTaskFailedStatus(task.Status) {
		return ""
	}
	if msg == "" {
		if task.ErrCode != 0 {
			return fmt.Sprintf("错误码 %d", task.ErrCode)
		}
		return "任务执行失败"
	}
	return msg
}

func localTaskSortRank(state string) int {
	switch state {
	case app.TransferStateRunning:
		return 0
	case app.TransferStatePending:
		return 1
	case app.TransferStatePaused:
		return 2
	case app.TransferStateFailed:
		return 3
	case app.TransferStateCompleted:
		return 4
	default:
		return 5
	}
}

func filterLocalTransferTasks(tasks []app.FileTransferTask, filter string) []app.FileTransferTask {
	out := make([]app.FileTransferTask, 0, len(tasks))
	for _, task := range tasks {
		if task.State == app.TransferStateCanceled {
			continue
		}
		switch filter {
		case "传输中":
			if task.State != app.TransferStateRunning && task.State != app.TransferStatePending {
				continue
			}
		case "已暂停":
			if task.State != app.TransferStatePaused {
				continue
			}
		case "已结束":
			if task.State != app.TransferStateCompleted && task.State != app.TransferStateFailed && task.State != app.TransferStateSkipped {
				continue
			}
		}
		out = append(out, task)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := localTaskSortRank(out[i].State), localTaskSortRank(out[j].State)
		if ri != rj {
			return ri < rj
		}
		if localTaskSortRank(out[i].State) <= 2 {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func removeLocalTransferTask(tasks []app.FileTransferTask, id string) []app.FileTransferTask {
	out := make([]app.FileTransferTask, 0, len(tasks))
	for _, task := range tasks {
		if task.ID != id {
			out = append(out, task)
		}
	}
	return out
}

func localTransferSummary(tasks []app.FileTransferTask) string {
	visible := filterLocalTransferTasks(tasks, "全部")
	running, paused, failed := 0, 0, 0
	for _, task := range visible {
		switch task.State {
		case app.TransferStateRunning, app.TransferStatePending:
			running++
		case app.TransferStatePaused:
			paused++
		case app.TransferStateFailed:
			failed++
		}
	}
	var parts []string
	if running > 0 {
		parts = append(parts, fmt.Sprintf("传输中 %d", running))
	}
	if paused > 0 {
		parts = append(parts, fmt.Sprintf("已暂停 %d", paused))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("失败 %d", failed))
	}
	if len(parts) > 0 {
		return strings.Join(parts, " · ")
	}
	if len(visible) == 0 {
		return "本机传输队列与设备侧任务中心"
	}
	return fmt.Sprintf("共 %d 条本机记录", len(visible))
}

func activeLocalTransferCount(tasks []app.FileTransferTask) int {
	count := 0
	for _, task := range tasks {
		if task.State == app.TransferStateRunning || task.State == app.TransferStatePending {
			count++
		}
	}
	return count
}

func dedupeDeviceTasks(tasks []app.DeviceTask) []app.DeviceTask {
	seen := make(map[string]bool, len(tasks))
	out := make([]app.DeviceTask, 0, len(tasks))
	for _, task := range tasks {
		key := deviceTaskIdentity(task)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, task)
	}
	return out
}

func deviceTaskIdentity(task app.DeviceTask) string {
	if strings.TrimSpace(task.TaskID) != "" {
		return "id:" + task.TaskID
	}
	return fmt.Sprintf("row:%s|%s|%d", task.Action, task.Source, task.CreateAt.UnixNano())
}

func filterDeviceTasks(tasks []app.DeviceTask, filter string) []app.DeviceTask {
	deduped := dedupeDeviceTasks(tasks)
	out := make([]app.DeviceTask, 0, len(deduped))
	for _, task := range deduped {
		active := isActiveDeviceTask(task)
		if filter == "进行中" && active {
			out = append(out, task)
		} else if filter != "进行中" && !active {
			out = append(out, task)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := out[i].CreateAt, out[j].CreateAt
		if out[i].DoneAt.After(ti) {
			ti = out[i].DoneAt
		}
		if out[j].DoneAt.After(tj) {
			tj = out[j].DoneAt
		}
		return ti.After(tj)
	})
	return out
}

func localTaskPercent(task app.FileTransferTask) int {
	if task.TotalBytes <= 0 {
		return 0
	}
	percent := int(math.Round(float64(task.DoneBytes) / float64(task.TotalBytes) * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func localTaskProgressValue(task app.FileTransferTask) float64 {
	if task.TotalBytes <= 0 {
		if task.State == app.TransferStateRunning || task.State == app.TransferStatePending {
			return -1
		}
		return 0
	}
	return float64(localTaskPercent(task)) / 100
}

func taskLocationText(task app.FileTransferTask) string {
	if task.Kind == app.TransferKindUpload {
		if strings.TrimSpace(task.DestDir) != "" {
			return "上传到 " + task.DestDir
		}
		return "来源 " + task.LocalPath
	}
	if strings.TrimSpace(task.LocalPath) != "" {
		return "保存到 " + filepath.Dir(task.LocalPath)
	}
	if strings.TrimSpace(task.DestDir) != "" {
		return "保存到 " + task.DestDir
	}
	return task.LocalPath
}

func taskProgressMeta(task app.FileTransferTask) string {
	if task.TotalBytes <= 0 {
		if task.State == app.TransferStateRunning || task.State == app.TransferStatePending {
			return "正在读取文件大小…"
		}
		return "大小未知"
	}
	text := fmt.Sprintf("%s / %s · %d%%",
		components.FormatBytes(uint64(max(task.DoneBytes, 0))),
		components.FormatBytes(uint64(task.TotalBytes)),
		localTaskPercent(task),
	)
	if task.State == app.TransferStateRunning && task.BytesPerSecond > 0 {
		text += " · " + components.FormatRate(task.BytesPerSecond)
		if task.BytesPerSecond > 0 {
			remaining := float64(task.TotalBytes-task.DoneBytes) / task.BytesPerSecond
			secs := int64(math.Ceil(remaining))
			if secs > 0 && secs < 60 {
				text += " · 剩余不足 1 分钟"
			} else if secs >= 60 && secs < 3600 {
				text += fmt.Sprintf(" · 剩余约 %d 分钟", secs/60)
			} else if secs >= 3600 {
				text += fmt.Sprintf(" · 剩余约 %d 小时 %d 分", secs/3600, (secs%3600)/60)
			}
		}
	}
	return text
}

func (sh *Shell) tasks() {
	transfer := sh.transferService
	if transfer == nil {
		components.ErrorState("任务服务未初始化", "传输与任务后端接口未接入", "请检查程序启动配置", nil)
		return
	}
	c := ui.Current()
	localTasks := ui.NewSignalFunc[[]app.FileTransferTask](filterLocalTransferTasks(transfer.TransferTasks(), "全部"), func(a, b []app.FileTransferTask) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].ID != b[i].ID || a[i].State != b[i].State || a[i].DoneBytes != b[i].DoneBytes ||
				a[i].TotalBytes != b[i].TotalBytes || a[i].ErrorText != b[i].ErrorText || a[i].Note != b[i].Note || a[i].Name != b[i].Name ||
				int(a[i].BytesPerSecond) != int(b[i].BytesPerSecond) {
				return false
			}
		}
		return true
	})
	deviceTasks := ui.NewSignalFunc[[]app.DeviceTask](nil, func(a, b []app.DeviceTask) bool {
		return slices.EqualFunc(a, b, func(x, y app.DeviceTask) bool {
			return x.TaskID == y.TaskID && x.Status == y.Status && x.Progress == y.Progress && x.HandledFiles == y.HandledFiles && x.Active == y.Active
		})
	})
	deviceErr := ui.NewSignal("")
	deviceLoading := ui.NewSignal(true)
	deviceTick := ui.NewSignal(0)
	clearSuccessOpen := ui.NewSignal(false)
	clearFailedOpen := ui.NewSignal(false)

	unsubscribe := transfer.SubscribeTransfers(func(tasks []app.FileTransferTask) {
		snapshot := append([]app.FileTransferTask(nil), tasks...)
		c.Post(func() { localTasks.Set(snapshot) })
	})
	ui.OnCleanup(unsubscribe)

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

	sectionSig := ui.NewSignal("本机传输")
	refreshDeviceTasks := func(showLoading bool) {
		if showLoading {
			deviceLoading.Set(true)
		}
		deviceTick.Update(func(n int) int { return n + 1 })
	}
	refreshAll := func() {
		localTasks.Set(transfer.TransferTasks())
		refreshDeviceTasks(true)
	}
	ctrlDeviceTask := func(id, command string) {
		if strings.TrimSpace(id) == "" {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := transfer.CtrlDeviceTasks(ctx, []string{id}, command)
			c.Post(func() {
				if err != nil {
					components.Toast("设备任务操作失败：" + err.Error())
				}
				refreshDeviceTasks(false)
			})
		}()
	}
	deleteDeviceHistory := func(id string) {
		if strings.TrimSpace(id) == "" {
			return
		}
		deviceTasks.Update(func(current []app.DeviceTask) []app.DeviceTask {
			out := make([]app.DeviceTask, 0, len(current))
			for _, item := range current {
				if item.TaskID != id {
					out = append(out, item)
				}
			}
			return out
		})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := transfer.DeleteDeviceTaskHistory(ctx, []string{id})
			c.Post(func() {
				if err != nil {
					components.Toast("移除设备历史失败：" + err.Error())
				}
				refreshDeviceTasks(false)
			})
		}()
	}
	clearDeviceHistory := func(status string) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			err := transfer.ClearDeviceTaskHistory(ctx, status)
			c.Post(func() {
				if err != nil {
					components.Toast("清除设备历史失败：" + err.Error())
					return
				}
				components.Toast("已清除设备任务历史")
				refreshDeviceTasks(false)
			})
		}()
	}
	aliveDevicePoll := true
	var cancelDevicePoll func()
	var scheduleDevicePoll func()
	scheduleDevicePoll = func() {
		if !aliveDevicePoll {
			return
		}
		cancelDevicePoll = c.After(5*time.Second, func() {
			if !aliveDevicePoll {
				return
			}
			if sectionSig.Peek() == "设备任务" && !deviceLoading.Peek() {
				refreshDeviceTasks(false)
			}
			scheduleDevicePoll()
		})
	}
	scheduleDevicePoll()
	ui.OnCleanup(func() {
		aliveDevicePoll = false
		if cancelDevicePoll != nil {
			cancelDevicePoll()
		}
	})
	pauseTask := func(id string) {
		go func() {
			err := transfer.PauseTransfer(id)
			tasks := transfer.TransferTasks()
			c.Post(func() {
				localTasks.Set(tasks)
				if err != nil {
					components.Toast("暂停失败：" + err.Error())
				}
			})
		}()
	}
	resumeTask := func(id string) {
		go func() {
			err := transfer.ResumeTransfer(context.Background(), id)
			tasks := transfer.TransferTasks()
			c.Post(func() {
				localTasks.Set(tasks)
				if err != nil {
					components.Toast("继续传输失败：" + err.Error())
				}
			})
		}()
	}
	cancelTask := func(id string) {
		localTasks.Update(func(current []app.FileTransferTask) []app.FileTransferTask {
			return removeLocalTransferTask(current, id)
		})
		go func() {
			err := transfer.CancelTransfer(id)
			tasks := transfer.TransferTasks()
			c.Post(func() {
				localTasks.Set(tasks)
				if err != nil {
					components.Toast("取消任务失败：" + err.Error())
				}
			})
		}()
	}
	retryTask := func(id string) {
		go func() {
			err := transfer.RetryTransfer(context.Background(), id)
			tasks := transfer.TransferTasks()
			c.Post(func() {
				localTasks.Set(tasks)
				if err != nil {
					components.Toast("重试失败：" + err.Error())
				}
			})
		}()
	}

	localFilterSig := ui.NewSignal("全部")
	deviceFilterSig := ui.NewSignal("进行中")
	cardOptions := sh.cardGlassOptions()

	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		components.PageFill(func() {
			components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 1, RowSpan: 1}, func() {
				components.Panel(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space4), style.Wrap(true)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
							ui.Text("任务").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
							ui.Text(func() string {
								if sectionSig.Get() == "设备任务" {
									return fmt.Sprintf("设备侧任务 · 进行中 %d · 历史 %d",
										len(filterDeviceTasks(deviceTasks.Get(), "进行中")),
										len(filterDeviceTasks(deviceTasks.Get(), "历史记录")))
								}
								return localTransferSummary(localTasks.Get())
							}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						})
						components.Segments("任务来源", []string{"本机传输", "设备任务"}, sectionSig, nil)
						components.SecondaryButton("刷新", refreshAll)
					})
				}, cardOptions...)
			})
			ui.Show(func() bool { return sectionSig.Get() == "本机传输" }, func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 2, RowSpan: 1}, func() {
					components.Panel(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
							components.Segments("本机传输筛选", []string{"全部", "传输中", "已暂停", "已结束"}, localFilterSig, nil)
							ui.Box().Style(style.Grow(1))
							ui.Text(func() string {
								return fmt.Sprintf("显示 %d 项", len(filterLocalTransferTasks(localTasks.Get(), localFilterSig.Get())))
							}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
							components.SecondaryButton("清空记录", func() {
								removed := transfer.ClearFinishedTransfers()
								localTasks.Set(transfer.TransferTasks())
								if removed > 0 {
									components.Toast(fmt.Sprintf("已清空 %d 条下载记录", removed))
								}
							}).Disabled(func() bool {
								return finishedLocalTransferCount(localTasks.Get()) == 0
							}).Tooltip("清除已完成、失败和已跳过的本机记录，保留进行中与已暂停任务，不删除已下载文件")
						})
						ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
						ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
							ui.Show(func() bool { return len(filterLocalTransferTasks(localTasks.Get(), localFilterSig.Get())) == 0 }, func() {
								ui.Show(func() bool { return len(filterLocalTransferTasks(localTasks.Get(), "全部")) == 0 }, func() {
									components.EmptyState("暂无本机传输任务", "在文件页或相册下载文件，或在文件页上传文件后，进度与暂停控制会显示在这里。取消的任务不会保留在列表中。")
								}, func() {
									taskEmptyWithAction("当前筛选下没有任务", "可以切换到全部任务查看其他状态的本机传输。", "查看全部任务", func() { localFilterSig.Set("全部") })
								})
							}, func() {
								ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
										ui.For(func() []string {
											filtered := filterLocalTransferTasks(localTasks.Get(), localFilterSig.Get())
											ids := make([]string, len(filtered))
											for i, task := range filtered {
												ids[i] = task.ID
											}
											return ids
										}, func(id string) string { return id }, func(id string) {
											taskID := id
											localTaskRow(taskID, func() app.FileTransferTask {
												for _, item := range localTasks.Get() {
													if item.ID == taskID {
														return item
													}
												}
												return app.FileTransferTask{ID: taskID}
											}, pauseTask, resumeTask, cancelTask, retryTask)
										})
									})
								})
							})
						})
					}, cardOptions...).Style(style.Height(style.Fill), style.MinHeight(0))
				})
			}, func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 2, RowSpan: 1}, func() {
					components.Panel(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3), style.Wrap(true)).Children(func() {
							components.Segments("设备任务筛选", []string{"进行中", "历史记录"}, deviceFilterSig, nil)
							ui.Show(func() bool { return deviceFilterSig.Get() == "历史记录" }, func() {
								components.SecondaryButton("清除成功记录", func() { clearSuccessOpen.Set(true) })
								components.DangerButton("清除失败记录", func() { clearFailedOpen.Set(true) })
							})
							ui.Box().Style(style.Grow(1))
							ui.Text(func() string {
								return fmt.Sprintf("%d 个任务 · 设备任务中心", len(filterDeviceTasks(deviceTasks.Get(), deviceFilterSig.Get())))
							}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						})
						ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
						ui.Show(func() bool { return deviceErr.Get() != "" }, func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Padding(theme.Space2, 0)).Children(func() {
								ui.Text(func() string { return "读取设备任务失败：" + deviceErr.Get() }).
									Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger), style.Grow(1), style.MinWidth(0))
							})
						})
						ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
							ui.Show(func() bool { return deviceLoading.Get() && len(deviceTasks.Get()) == 0 }, func() {
								components.LoadingState("正在读取设备任务", "通过局域网读取设备任务中心")
							}, func() {
								ui.Show(func() bool { return len(filterDeviceTasks(deviceTasks.Get(), deviceFilterSig.Get())) == 0 }, func() {
									ui.Show(func() bool { return deviceFilterSig.Get() == "进行中" }, func() {
										taskEmptyWithAction("当前没有进行中的设备任务", "设备侧正在执行的复制、移动、删除或解压任务会显示在这里。", "查看历史记录", func() { deviceFilterSig.Set("历史记录") })
									}, func() {
										components.EmptyState("暂无设备任务历史", "设备完成文件任务后会在这里保留记录。")
									})
								}, func() {
									ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
										ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
											ui.For(func() []app.DeviceTask {
												return filterDeviceTasks(deviceTasks.Get(), deviceFilterSig.Get())
											}, deviceTaskIdentity, func(task app.DeviceTask) {
												deviceTaskRow(task, ctrlDeviceTask, deleteDeviceHistory)
											})
										})
									})
								})
							})
						})
					}, cardOptions...).Style(style.Height(style.Fill), style.MinHeight(0))
				})
			})
		})
	})
	ui.AlertDialog(clearSuccessOpen, "清除成功设备历史", "将删除设备任务中心全部状态为成功的历史记录，不会删除文件本身，是否继续？",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认清除成功", OnClick: func() {
			clearSuccessOpen.Set(false)
			clearDeviceHistory("success")
		}})
	ui.AlertDialog(clearFailedOpen, "清除失败设备历史", "将删除设备任务中心全部失败与部分失败的历史记录，不会删除文件本身，是否继续？",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认清除失败", Destructive: true, OnClick: func() {
			clearFailedOpen.Set(false)
			clearDeviceHistory("failed")
		}})
}

func taskEmptyWithAction(title, hint, actionLabel string, onAction func()) ui.Element {
	return ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space3), style.Padding(theme.Space6)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(theme.StateContentMaxWidth), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			components.Title(title)
			ui.Text(hint).Style(style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
			components.SoftButton(actionLabel, onAction)
		})
	})
}

func localTaskTracks() style.TrackList {
	return style.Tracks(
		style.Fixed(theme.TaskLeadWidth),
		style.Fr(1),
		style.Fr(1),
		style.Fixed(theme.TaskStatusColW),
		style.Fixed(theme.TaskActionsColW),
	)
}

func localTaskRow(id string, task func() app.FileTransferTask, onPause, onResume, onCancel, onRetry func(string)) {
	hover := ui.NewSignal(false)
	directionIcon := ui.Untrack(func() string {
		if task().Kind == app.TransferKindUpload {
			return "arrow-up"
		}
		return "arrow-down"
	})
	ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(theme.Space3, theme.Space2),
			style.Columns(localTaskTracks()),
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
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Box().Style(
					style.Width(theme.TaskLeadWidth-theme.Space2),
					style.Height(theme.TaskLeadWidth-theme.Space2),
					style.Radius(theme.RadiusMedium),
					style.Background(theme.ThumbPlaceholder),
					style.Align(style.Center),
					style.Justify(style.Center),
				).Children(func() {
					components.Icon(directionIcon, theme.TaskIconSize).Style(style.TextColor(style.Palette.Accent))
				})
			})
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
				ui.Text(func() string { return task().Name }).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.SingleLine(true), style.MinWidth(0)).
					Tooltip(func() string { return task().Name })
				ui.Text(func() string { return taskSubtitleText(task()) }).Style(
					style.FontSize(theme.FontCaption), style.SingleLine(true), style.MinWidth(0),
					style.TextColor(func() style.Color {
						t := task()
						if t.State == app.TransferStateFailed && t.ErrorText != "" {
							return style.Palette.Danger
						}
						return style.Palette.TextMuted
					}),
				).Tooltip(func() string { return taskSubtitleText(task()) })
				ui.Show(func() bool { return task().Note != "" }, func() {
					ui.Text(func() string { return task().Note }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
						Tooltip(func() string { return task().Note })
				})
			})
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space2)).Children(func() {
				ui.ProgressBar(func() float64 { return localTaskProgressValue(task()) }).Style(
					style.Width(style.Fill),
					style.Height(theme.ProgressHeight),
					style.TextColor(func() style.Color { return taskProgressColor(task().State) }),
				)
				ui.Text(func() string { return taskProgressMeta(task()) }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
					Tooltip(func() string { return taskProgressMeta(task()) })
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Start)).Children(func() {
				components.SoftBadgeDynamic(
					func() string { return taskStateLabel(task().State) },
					func() components.BadgeTone { return taskStateTone(task().State) },
				)
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Start), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				ui.DynamicOn(func() string { return task().State }, func(state string) {
					switch state {
					case app.TransferStatePending, app.TransferStateRunning:
						components.SoftButton("暂停", func() { onPause(id) })
						components.SecondaryButton("取消", func() { onCancel(id) })
					case app.TransferStatePaused:
						components.SoftButton("继续", func() { onResume(id) })
						components.SecondaryButton("取消", func() { onCancel(id) })
					case app.TransferStateFailed:
						components.SoftButton("重试", func() { onRetry(id) })
					}
				})
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
	})
}

func finishedLocalTransferCount(tasks []app.FileTransferTask) int {
	count := 0
	for _, task := range tasks {
		switch task.State {
		case app.TransferStateCompleted, app.TransferStateFailed, app.TransferStateSkipped:
			count++
		}
	}
	return count
}

func taskSubtitleText(task app.FileTransferTask) string {
	if task.State == app.TransferStateFailed && strings.TrimSpace(task.ErrorText) != "" {
		return task.ErrorText
	}
	if task.State == app.TransferStatePaused {
		if task.Kind == app.TransferKindUpload {
			return "已暂停 · 继续后按远端临时文件断点续传"
		}
		return "已暂停 · 继续后从断点续传"
	}
	if task.State == app.TransferStateSkipped && task.ErrorText != "" {
		return task.ErrorText
	}
	return taskLocationText(task)
}
