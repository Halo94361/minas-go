package views

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

const (
	pollInterval      = 2 * time.Second
	maxNetworkSamples = 30
)

type networkSampleResult struct {
	Sample app.NetworkSample
	Err    string
}

func (sh *Shell) overview() {
	service := sh.service
	snap := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (app.DashboardSnapshot, error) {
		if service == nil {
			return app.DashboardSnapshot{}, fmt.Errorf("后端服务未初始化")
		}
		return service.Snapshot(ctx)
	})
	ui.Errored(func(err error, reset func()) {
		overviewError(err, reset)
	}, func() {
		ui.Loading(func() {
			overviewLoading()
		}, func() {
			ui.Show(func() bool {
				_ = snap.Get()
				return true
			}, func() {
				dashboardContent(service, snap, sh)
			})
		})
	})
}

func overviewError(err error, reset func()) {
	components.ErrorState("无法读取设备数据", err.Error(), "确认设备在线、证书有效，并检查便携配置 config.json。", reset)
}

func overviewLoading() {
	components.LoadingState("正在读取设备数据", "通过局域网接口加载存储池、磁盘与网络状态")
}

func dashboardContent(service app.DashboardService, snap *ui.Async[app.DashboardSnapshot], sh *Shell) {
	c := ui.Current()
	snapshot := snap.Peek()
	sample := snapshot.Network
	if sample.Time.IsZero() {
		sample.Time = snapshot.UpdatedAt
	}
	if sample.Time.IsZero() {
		sample.Time = time.Now()
	}
	earlier := sample
	earlier.Time = sample.Time.Add(-2 * time.Second)
	history := ui.NewSignalFunc([]app.NetworkSample{earlier, sample}, nil)
	pollErr := ui.NewSignal("")
	runtimeStatus := ui.NewSignal(snapshot.Status)
	tick := ui.NewSignal(0)

	live := ui.NewAsync(tick.Get, func(ctx context.Context, _ int) (networkSampleResult, error) {
		if service == nil {
			return networkSampleResult{Err: "后端服务未初始化"}, nil
		}
		next, err := service.SampleNetwork(ctx)
		if err != nil {
			return networkSampleResult{Err: err.Error()}, nil
		}
		return networkSampleResult{Sample: next}, nil
	})
	ui.Watch(live.Get, func(result networkSampleResult, _ networkSampleResult) {
		if result.Err != "" {
			pollErr.Set(result.Err)
			return
		}
		pollErr.Set("")
		if rt := result.Sample.Runtime; rt.CPUTemp != "" || rt.DiskHibernate != "" || rt.FanMode != "" {
			runtimeStatus.Set(rt)
		}
		history.Update(func(items []app.NetworkSample) []app.NetworkSample {
			return appendNetworkSample(items, result.Sample, maxNetworkSamples)
		})
	})
	ui.WatchFunc(func() app.DashboardSnapshot { return snap.Get() }, func(current app.DashboardSnapshot, _ app.DashboardSnapshot) {
		next := current.Network
		if next.Time.IsZero() {
			next.Time = current.UpdatedAt
		}
		if next.Time.IsZero() {
			return
		}
		history.Update(func(items []app.NetworkSample) []app.NetworkSample {
			return appendNetworkSample(items, next, maxNetworkSamples)
		})
	}, nil)

	var cancelTimer func()
	var schedule func()
	schedule = func() {
		cancelTimer = c.After(pollInterval, func() {
			tick.Update(func(value int) int { return value + 1 })
			schedule()
		})
	}
	schedule()
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
		}
	})

	cardOptions := sh.cardGlassOptions()
	summary := summaryCards(snap, history, cardOptions)
	main := mainCards(snap, history, cardOptions)
	diskBlock := func(grow bool) {
		card := components.DiskListCard(func() []app.DiskInfo {
			return snap.Get().Storage.Disks
		}, func() int {
			return snap.Get().Storage.HealthScore
		}, cardOptions...)
		if grow {
			card = card.Style(style.Height(style.Fill))
		}
	}
	accessBlock := func() { sh.overviewAccessSection(cardOptions) }
	gridItems := func(items []components.RatioItem, spans []int) {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Columns(style.Repeat(theme.PageGridColumns, style.Fr(1))),
			style.Gap(theme.PageGridGap),
			style.Align(style.Stretch),
		).Children(func() {
			for index, item := range items {
				span := theme.PageGridColumns
				if index < len(spans) {
					span = spans[index]
				}
				current := item
				components.GridCell(components.GridPlace{ColSpan: span}, func() {
					if current.Render != nil {
						current.Render()
					}
				})
			}
		})
	}
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.MinWidth(0),
		style.Overflow(style.Clip),
	).Children(func() {
		components.PageScroll(func() {
			components.GridCell(components.GridPlace{ColSpan: 12}, func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(theme.GapSection)).Children(func() {
					overviewHeader(snap, pollErr, cardOptions)
				})
			})
			components.GridCell(components.GridPlace{ColSpan: 12}, func() {
				components.InfoCard("系统与证书", func() []components.InfoItem {
					return systemInfoItems(snap.Get(), runtimeStatus.Get())
				}, cardOptions...)
			})
			components.GridCell(components.GridPlace{ColSpan: 12}, func() {
				components.Breakpoint(
					func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(theme.GapSection)).Children(func() {
							gridItems(summary, []int{12, 12, 12, 12})
							gridItems(main, []int{12, 12})
							diskBlock(false)
							accessBlock()
						})
					},
					func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(theme.GapSection)).Children(func() {
							gridItems(summary, []int{6, 6, 6, 6})
							gridItems(main, []int{8, 4})
							diskBlock(false)
							accessBlock()
						})
					},
					func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(theme.GapSection)).Children(func() {
							gridItems(summary, []int{3, 3, 3, 3})
							gridItems(main, []int{8, 4})
							gridItems([]components.RatioItem{
								{Key: "lan-access", Render: accessBlock},
								{Key: "disk-list", Render: func() { diskBlock(true) }},
							}, []int{6, 6})
						})
					},
				)
			})
		})
	})
}

type accessLoadResult struct {
	Info    app.AccessInfo
	ErrText string
}

type openSMBResult struct {
	Message string
	ErrText string
}

func (sh *Shell) overviewAccessSection(options []components.CardOption) {
	svc := sh.accessService
	if svc == nil {
		return
	}
	tick := ui.NewSignal(0)
	infoSig := ui.NewSignalFunc(app.AccessInfo{}, func(a, b app.AccessInfo) bool { return false })
	errSig := ui.NewSignal("")
	accessAsync := ui.NewAsync(tick.Get, func(ctx context.Context, _ int) (accessLoadResult, error) {
		info, err := svc.AccessInfo(ctx)
		if err != nil {
			return accessLoadResult{ErrText: err.Error()}, nil
		}
		return accessLoadResult{Info: info}, nil
	})
	ui.WatchFunc(func() accessLoadResult { return accessAsync.Get() }, func(res accessLoadResult, _ accessLoadResult) {
		if res.ErrText != "" {
			errSig.Set(res.ErrText)
			return
		}
		errSig.Set("")
		infoSig.Set(res.Info)
	}, nil)

	openTick := ui.NewSignal(0)
	openAsync := ui.NewAsync(openTick.Get, func(ctx context.Context, n int) (openSMBResult, error) {
		if n == 0 {
			return openSMBResult{}, nil
		}
		if err := svc.OpenSMB(ctx); err != nil {
			return openSMBResult{ErrText: err.Error()}, nil
		}
		return openSMBResult{Message: "已通过资源管理器打开 SMB 共享"}, nil
	})
	ui.WatchFunc(func() openSMBResult { return openAsync.Get() }, func(res openSMBResult, _ openSMBResult) {
		if res.ErrText != "" {
			components.Toast("打开 SMB 失败：" + res.ErrText)
			return
		}
		if res.Message != "" {
			components.Toast(res.Message)
		}
	}, nil)

	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(theme.Space1)).Children(func() {
		components.AccessCard(infoSig.Get, func() {
			openTick.Update(func(v int) int { return v + 1 })
		}, options...).Style(style.Grow(1))
		ui.Show(func() bool { return errSig.Get() != "" }, func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
				ui.Text(func() string { return "访问信息读取失败：" + errSig.Get() }).
					Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				components.SoftButton("重试访问信息", func() { tick.Update(func(v int) int { return v + 1 }) })
			})
		})
	})
}

func summaryCards(snap *ui.Async[app.DashboardSnapshot], history *ui.Signal[[]app.NetworkSample], options []components.CardOption) []components.RatioItem {
	return []components.RatioItem{
		{Key: "download", Weight: 1, Render: func() {
			components.SummaryCard("下载速率", func() string {
				last, ok := lastNetworkSample(history.Get())
				if !ok {
					return "0 B/s"
				}
				return components.FormatRate(last.DownloadBytesPerSec)
			}, func() string {
				last, ok := lastNetworkSample(history.Get())
				if !ok {
					return "等待采样"
				}
				return "采样 " + last.Time.Format("15:04:05")
			}, options...)
		}},
		{Key: "upload", Weight: 1, Render: func() {
			components.SummaryCard("上传速率", func() string {
				last, ok := lastNetworkSample(history.Get())
				if !ok {
					return "0 B/s"
				}
				return components.FormatRate(last.UploadBytesPerSec)
			}, func() string {
				last, ok := lastNetworkSample(history.Get())
				if !ok {
					return "等待采样"
				}
				return "采样 " + last.Time.Format("15:04:05")
			}, options...)
		}},
		{Key: "storage", Weight: 1, Render: func() {
			components.SummaryCard("存储使用率", func() string {
				return components.FormatPercent(snap.Get().Storage.UsedPercent)
			}, func() string {
				storage := snap.Get().Storage
				return components.FormatBytes(storage.UsedBytes) + " / " + components.FormatBytes(storage.TotalBytes)
			}, options...)
		}},
		{Key: "disk-health", Weight: 1, Render: func() {
			components.SummaryCard("硬盘健康", func() string {
				return diskCountLabel(snap.Get().Storage.Disks)
			}, func() string {
				disks := snap.Get().Storage.Disks
				maxTemp := maxDiskTemperature(disks)
				if maxTemp <= 0 {
					return "等待温度数据"
				}
				return fmt.Sprintf("最高温度 %d℃", maxTemp)
			}, options...)
		}},
	}
}

func mainCards(snap *ui.Async[app.DashboardSnapshot], history *ui.Signal[[]app.NetworkSample], options []components.CardOption) []components.RatioItem {
	return []components.RatioItem{
		{Key: "throughput", Weight: 1.6, Render: func() {
			components.ThroughputCard("上传与下载速率", func() string {
				last, ok := lastNetworkSample(history.Get())
				if !ok {
					return "等待采样"
				}
				return "↓ " + components.FormatRate(last.DownloadBytesPerSec) + "   ↑ " + components.FormatRate(last.UploadBytesPerSec)
			}, func() float64 {
				return throughputDelta(history.Get())
			}, func() []string {
				items := history.Get()
				labels := make([]string, len(items))
				for index, item := range items {
					labels[index] = item.Time.Format("15:04:05")
				}
				return labels
			}, func() []components.Series {
				items := history.Get()
				download := make([]float64, len(items))
				upload := make([]float64, len(items))
				for index, item := range items {
					download[index] = item.DownloadBytesPerSec / 1024
					upload[index] = item.UploadBytesPerSec / 1024
				}
				return []components.Series{
					{Name: "下载", Values: download},
					{Name: "上传", Values: upload},
				}
			}, options...)
		}},
		{Key: "storage-pool", Weight: 1, Render: func() {
			components.StorageCard(func() app.StorageSummary {
				return snap.Get().Storage
			}, options...)
		}},
	}
}

func renderCards(items []components.RatioItem) {
	for _, item := range items {
		if item.Render != nil {
			item.Render()
		}
	}
}

func overviewHeader(snap *ui.Async[app.DashboardSnapshot], pollErr *ui.Signal[string], options []components.CardOption) {
	components.Panel(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(theme.Space1)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
					ui.Text("设备概览").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold))
					components.StatusBadge("局域网在线", true)
				})
				ui.Text(func() string {
					return deviceSummaryLine(snap.Get())
				}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				ui.Text(func() string {
					return "数据刷新 " + snap.Get().UpdatedAt.Format("15:04:05")
				}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				ui.Text(func() string {
					return pollErr.Get()
				}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger)).Hidden(func() bool {
					return pollErr.Get() == ""
				})
			})
			components.SoftButton("刷新", func() {
				ui.Refresh(snap)
			})
		})
	}, options...)
}

func deviceSummaryLine(snapshot app.DashboardSnapshot) string {
	parts := make([]string, 0, 4)
	for _, value := range []string{snapshot.DeviceName, snapshot.DeviceModel, snapshot.Host, snapshot.Version} {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	if len(parts) == 0 {
		return "未知设备"
	}
	return strings.Join(parts, " · ")
}

func systemInfoItems(snapshot app.DashboardSnapshot, status app.DeviceRuntimeStatus) []components.InfoItem {
	cpuTemp := strings.TrimSpace(status.CPUTemp)
	if cpuTemp == "" {
		cpuTemp = "—"
	}
	fan := "—"
	if strings.TrimSpace(status.FanMode) != "" || strings.TrimSpace(status.FanRPM) != "" {
		parts := make([]string, 0, 2)
		if mode := fanModeLabel(status.FanMode); mode != "" {
			parts = append(parts, mode)
		}
		if strings.TrimSpace(status.FanRPM) != "" {
			parts = append(parts, status.FanRPM+" RPM")
		}
		fan = strings.Join(parts, " · ")
	}
	certificate := "—"
	if !snapshot.Certificate.NotAfter.IsZero() {
		certificate = fmt.Sprintf("剩余 %d 天", snapshot.Certificate.DaysRemaining)
		if snapshot.Certificate.NeedsRenewal {
			certificate += " · 请通过官方客户端续签"
		}
	}
	return []components.InfoItem{
		{Label: "CPU 温度", Value: cpuTemp},
		{Label: "CPU 使用率", Value: components.FormatPercent(status.CPUUsePercent)},
		{Label: "风扇", Value: fan},
		{
			Label: "休眠开关",
			Value: hibernateSwitchLabel(status.DiskHibernate),
			Tip:   "设备硬盘休眠功能开关状态（开启表示允许硬盘休眠）。设备局域网接口未提供盘片实时启停状态，此处不代表硬盘当前已停转。",
		},
		{Label: "UPS", Value: upsSummary(status.UPSHealth, status.UPSStatus), Tip: "数据取自设备 get_device_status 的 ups.health（电源健康度）与 ups.status（连接/保护开关）。当前固件未向局域网开放电量百分比、电压或续航时长接口（get_ups_status 返回 403）。健康度非 health 时建议检查或更换 UPS 电池。"},
		{Label: "设备证书", Value: certificate},
	}
}

func hibernateSwitchLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "enable", "enabled", "on", "true", "1":
		return "开启"
	case "disable", "disabled", "off", "false", "0":
		return "关闭"
	default:
		return "未知"
	}
}

func fanModeLabel(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "":
		return ""
	case "standard":
		return "标准"
	case "quiet":
		return "静音"
	case "performance":
		return "性能"
	default:
		return mode
	}
}

func upsSummary(health, status string) string {
	health = strings.ToLower(strings.TrimSpace(health))
	status = strings.ToLower(strings.TrimSpace(status))
	if health == "" && status == "" {
		return "未检测到"
	}
	parts := make([]string, 0, 2)
	switch health {
	case "", "unknown":
	case "health", "healthy", "normal":
		parts = append(parts, "健康")
	default:
		parts = append(parts, "健康异常")
	}
	switch status {
	case "":
	case "enable", "enabled", "connected", "on":
		parts = append(parts, "已连接")
	case "disable", "disabled", "off":
		parts = append(parts, "未启用")
	default:
		parts = append(parts, status)
	}
	if len(parts) == 0 {
		return "未检测到"
	}
	return strings.Join(parts, " · ")
}

func diskCountLabel(disks []app.DiskInfo) string {
	if len(disks) == 0 {
		return "—"
	}
	healthy := 0
	for _, disk := range disks {
		if diskHealthNormal(disk.Health) {
			healthy++
		}
	}
	return fmt.Sprintf("%d/%d 正常", healthy, len(disks))
}

func diskHealthNormal(health string) bool {
	switch strings.ToLower(strings.TrimSpace(health)) {
	case "normal", "good", "healthy":
		return true
	default:
		return false
	}
}

func maxDiskTemperature(disks []app.DiskInfo) int {
	maxTemp := 0
	for _, disk := range disks {
		if disk.TemperatureC > maxTemp {
			maxTemp = disk.TemperatureC
		}
	}
	return maxTemp
}

func lastNetworkSample(items []app.NetworkSample) (app.NetworkSample, bool) {
	if len(items) == 0 {
		return app.NetworkSample{}, false
	}
	return items[len(items)-1], true
}

func appendNetworkSample(items []app.NetworkSample, sample app.NetworkSample, limit int) []app.NetworkSample {
	if len(items) > 0 {
		last := items[len(items)-1]
		if sample.Time.Before(last.Time) {
			sample.Time = last.Time.Add(time.Second)
		}
		if sample.Time.Unix() == last.Time.Unix() {
			if sample.DownloadBytesPerSec == last.DownloadBytesPerSec && sample.UploadBytesPerSec == last.UploadBytesPerSec {
				return items
			}
			items[len(items)-1] = sample
			return items
		}
	}
	items = append(items, sample)
	if limit > 0 && len(items) > limit {
		items = append([]app.NetworkSample(nil), items[len(items)-limit:]...)
	}
	return items
}

func throughputDelta(items []app.NetworkSample) float64 {
	if len(items) < 2 {
		return 0
	}
	previous := items[len(items)-2].DownloadBytesPerSec + items[len(items)-2].UploadBytesPerSec
	current := items[len(items)-1].DownloadBytesPerSec + items[len(items)-1].UploadBytesPerSec
	if previous <= 0 {
		return 0
	}
	delta := (current - previous) / previous * 100
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return 0
	}
	return delta
}
