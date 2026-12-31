package views

import (
	"fmt"

	"github.com/egoist/mygo"

	"minas-go/internal/app"
)

// transferTransitionNotifier 记录每个任务上次见到的状态，只在状态迁移到 completed 或 failed 时报告一次；
// 初次构造时的历史终态不产生通知，重试再次运行后再次完成/失败会重新报告。
type transferTransitionNotifier struct {
	last map[string]string
}

func newTransferTransitionNotifier(initial []app.FileTransferTask) *transferTransitionNotifier {
	n := &transferTransitionNotifier{last: make(map[string]string, len(initial))}
	n.remember(initial)
	return n
}

func (n *transferTransitionNotifier) remember(tasks []app.FileTransferTask) {
	next := make(map[string]string, len(tasks))
	for _, task := range tasks {
		if task.ID != "" {
			next[task.ID] = task.State
		}
	}
	n.last = next
}

func (n *transferTransitionNotifier) observe(tasks []app.FileTransferTask) (completed, failed int) {
	prev := n.last
	seen := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		if task.ID == "" {
			continue
		}
		seen[task.ID] = true
		oldState, existed := prev[task.ID]
		switch task.State {
		case app.TransferStateCompleted:
			if existed && oldState != app.TransferStateCompleted {
				completed++
			}
		case app.TransferStateFailed:
			if existed && oldState != app.TransferStateFailed {
				failed++
			}
		}
	}
	n.remember(tasks)
	return completed, failed
}

func transferNotificationText(completed, failed int) (title, body string, ok bool) {
	switch {
	case completed > 0 && failed > 0:
		return "传输结果提醒", fmt.Sprintf("本机传输完成 %d 个、失败 %d 个，可在任务页查看详情", completed, failed), true
	case failed > 0:
		return "传输失败提醒", fmt.Sprintf("有 %d 个本机传输任务失败，可在任务页重试", failed), true
	case completed > 0:
		return "传输完成提醒", fmt.Sprintf("有 %d 个本机传输任务已完成", completed), true
	default:
		return "", "", false
	}
}

func defaultDesktopNotify(title, body string) {
	defer func() {
		_ = recover()
	}()
	if !mygo.NotificationsSupported() {
		return
	}
	_ = mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
}

func (sh *Shell) sendDesktopNotification(title, body string) {
	if sh.desktopNotifier != nil {
		sh.desktopNotifier(title, body)
		return
	}
	defaultDesktopNotify(title, body)
}

// RequestQuitConfirmation 由窗口/应用退出钩子调用，在主线程弹出暂停并退出确认框。
func (sh *Shell) RequestQuitConfirmation(count int) {
	apply := func() {
		sh.quitPendingCount.Set(count)
		sh.quitConfirmOpen.Set(true)
	}
	if sh.postToUI != nil {
		sh.postToUI(apply)
		return
	}
	apply()
}

// AllowQuit 报告当前退出是否已获用户确认或无需确认。
func (sh *Shell) AllowQuit() bool {
	return sh.quitAllowed.Load()
}

func (sh *Shell) confirmPauseAndQuit() {
	sh.quitAllowed.Store(true)
	sh.quitConfirmOpen.Set(false)
	if sh.transferService != nil {
		for _, task := range sh.transferService.TransferTasks() {
			if task.State == app.TransferStateRunning || task.State == app.TransferStatePending {
				_ = sh.transferService.PauseTransfer(task.ID)
			}
		}
	}
	if sh.quitApp != nil {
		sh.quitApp()
		return
	}
	mygo.App.Quit()
}
