// Package ui 承载 MyGo 窗口、页面与 CrychicUI 组件封装。
package ui

import (
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/brand"
	"minas-go/internal/ui/theme"
	"minas-go/internal/ui/views"
)

// Run 创建主窗口并启动 MyGo 事件循环。
func Run(services app.UIService) error {
	shell := views.NewShell(services, services)
	if services != nil {
		mygo.App.SetWindowStateStore(windowStateStore{service: services})
	}
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:     theme.AppName,
			StateKey:  "main",
			Width:     theme.WindowWidth,
			Height:    theme.WindowHeight,
			MinWidth:  theme.WindowMinWidth,
			MinHeight: theme.WindowMinHeight,
			Vibrancy:  mygo.VibrancyAcrylic,
			Content:   mygoui.View(shell.Home),
		})
		_ = window.SetIcon(brand.IconPNG())
		shell.SetWindow(window)
		if services != nil {
			if transfer, ok := services.(app.TransferService); ok && transfer != nil {
				off := mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
					if e.SessionEnding || shell.AllowQuit() {
						return
					}
					count := app.ActiveTransferCount(transfer.TransferTasks())
					if count <= 0 {
						return
					}
					e.PreventDefault()
					shell.RequestQuitConfirmation(count)
				})
				window.OnClosed(func() { off() })
			}
		}
	})
	return mygo.App.Run()
}
