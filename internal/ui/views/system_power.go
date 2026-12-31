package views

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func (sh *Shell) deviceWriteEnabled() bool {
	if sh.systemService == nil {
		return true
	}
	return sh.systemStatus.Get().CanWrite
}

func (sh *Shell) checkFileWriteAllowed() bool {
	if sh.systemService == nil || sh.systemStatus.Peek().CanWrite {
		return true
	}
	st := sh.systemStatus.Peek()
	components.Toast("设备当前处于「" + st.Label + "」，暂不能修改文件或执行写入任务")
	return false
}

func (sh *Shell) refreshSystemStatusAsync() {
	svc := sh.systemService
	if svc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		snap, err := svc.RefreshSystemStatus(ctx)
		if err != nil {
			return
		}
		if sh.postToUI != nil {
			sh.postToUI(func() { sh.systemStatus.Set(snap) })
		}
	}()
}

func (sh *Shell) deviceGlobalBanner() {
	ui.Show(func() bool {
		if sh.systemService == nil {
			return false
		}
		st := sh.systemStatus.Get()
		return !st.CanWrite || app.UPSUnhealthy(st)
	}, func() {
		ui.Row().Style(
			style.Width(style.Fill), style.NoShrink(true),
			style.Padding(theme.Space2, theme.Space3),
			style.Radius(theme.RadiusMedium),
			style.Background(theme.WarningBadgeBg),
			style.Align(style.Center), style.Gap(theme.Space3),
		).Children(func() {
			ui.Text(func() string {
				st := sh.systemStatus.Get()
				text := "UPS 电池健康度异常，建议及时检查或更换电池以防数据丢失"
				if !st.CanWrite {
					text = "设备当前状态：「" + st.Label + "」，文件写入、上传下载等修改操作已暂时禁用；恢复开机正常后会自动放行。"
					if st.Code == app.DeviceCodeOff || st.Code == app.DeviceCodeShuttingDown {
						text = "设备当前状态：「" + st.Label + "」，客户端将持续探测设备开机状态，恢复后自动解除禁用。"
					}
				}
				return text
			}).Style(
				style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold),
				style.TextColor(theme.WarningBadgeText), style.Grow(1), style.MinWidth(0),
			)
		})
	})
}

func fanStatusSummary(mode, rpm string) string {
	label := fanModeLabel(mode)
	if label == "" {
		label = strings.TrimSpace(mode)
	}
	parts := make([]string, 0, 2)
	if label != "" {
		parts = append(parts, label)
	}
	if strings.TrimSpace(rpm) != "" {
		parts = append(parts, strings.TrimSpace(rpm)+" RPM")
	}
	if len(parts) == 0 {
		return "--"
	}
	return strings.Join(parts, " · ")
}

func (sh *Shell) systemPowerPanel(cardOptions ...components.CardOption) {
	if sh.systemService == nil {
		return
	}
	powerOffOpen := ui.NewSignal(false)
	powerRebootOpen := ui.NewSignal(false)

	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		components.Panel(func() {
			ui.Text("设备状态与电源").Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold))
			ui.Text("状态来自设备接口返回码拦截与定时轮询；升级、扩容、删除数据或关机期间会自动禁用文件修改操作。关机与重启需二次确认。").
				Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))

			field := func(label string, value func() string) {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(theme.Space3)).Children(func() {
					ui.Text(label).Style(style.Width(theme.FileDetailLabelWidth), style.NoShrink(true), style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					ui.Text(value).Style(style.Grow(1), style.MinWidth(0), style.FontSize(theme.FontLabel), style.TextColor(style.Palette.Text))
				})
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
					ui.Text("当前状态").Style(style.Width(theme.FileDetailLabelWidth), style.NoShrink(true), style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					components.SoftBadgeDynamic(
						func() string { return sh.systemStatus.Get().Label },
						func() components.BadgeTone {
							if sh.systemStatus.Get().CanWrite {
								return components.BadgeSuccess
							}
							return components.BadgeWarning
						},
					)
				})
				field("电源状态", func() string {
					p := strings.TrimSpace(sh.systemStatus.Get().Power)
					if p == "" {
						return "尚未获取"
					}
					if p == "on" {
						return "开机 (on)"
					}
					return p
				})
				field("风扇", func() string { return fanStatusSummary(sh.systemStatus.Get().FanMode, sh.systemStatus.Get().FanRPM) })
				field("UPS 电源", func() string {
					st := sh.systemStatus.Get()
					return upsSummary(st.UPSHealth, st.UPSStatus)
				})
				ui.Show(func() bool { return app.UPSUnhealthy(sh.systemStatus.Get()) }, func() {
					ui.Text("UPS 电池健康度异常（ups.status=enable 且 ups.health 非 health），建议检查或更换。").
						Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
				})
				field("最近刷新", func() string {
					at := sh.systemStatus.Get().UpdatedAt
					if at.IsZero() {
						return "等待首次刷新"
					}
					return at.Local().Format("2006-01-02 15:04:05")
				})
			})

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true), style.Gap(theme.Space2)).Children(func() {
				components.SecondaryButton("刷新设备状态", func() { sh.refreshSystemStatusAsync() })
				components.SecondaryButton("重启设备", func() { powerRebootOpen.Set(true) }).Disabled(func() bool {
					return !sh.systemStatus.Get().CanPower || sh.powerActionBusy.Get()
				}).Tooltip("仅在设备正常开机且非忙状态时可用，执行前需二次确认")
				components.DangerButton("关闭设备", func() { powerOffOpen.Set(true) }).Disabled(func() bool {
					return !sh.systemStatus.Get().CanPower || sh.powerActionBusy.Get()
				}).Tooltip("关机后需通过设备物理按键或官方方式开机，执行前需二次确认")
				ui.Show(sh.powerActionBusy.Get, func() {
					ui.Text("正在发送电源指令…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
			})
		}, cardOptions...)
	})

	ui.AlertDialog(powerRebootOpen, "重启设备？", "重启期间设备会短暂离线，正在进行的文件访问与传输可能中断。确定重启设备吗？",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认重启", OnClick: func() {
			powerRebootOpen.Set(false)
			sh.runPowerControl(app.PowerActionReboot)
		}})
	ui.AlertDialog(powerOffOpen, "关闭设备？", "关机后设备将停止网络服务，本客户端所有功能不可用，需要人工重新开机。确定关闭设备吗？",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认关机", Destructive: true, OnClick: func() {
			powerOffOpen.Set(false)
			sh.runPowerControl(app.PowerActionOff)
		}})
}

func (sh *Shell) runPowerControl(action app.PowerAction) {
	svc := sh.systemService
	if svc == nil || sh.powerActionBusy.Peek() {
		return
	}
	sh.powerActionBusy.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := svc.PowerControl(ctx, action)
		snap, _ := svc.SystemStatus(ctx)
		apply := func() {
			sh.powerActionBusy.Set(false)
			sh.systemStatus.Set(snap)
			if err != nil {
				components.Toast("电源指令发送失败：" + err.Error())
				return
			}
			if action == app.PowerActionOff {
				components.Toast("已发送关机指令，设备进入关机中状态")
			} else {
				components.Toast("已发送重启指令，设备重启期间请稍候")
			}
		}
		if sh.postToUI != nil {
			sh.postToUI(apply)
		} else {
			apply()
		}
	}()
}
