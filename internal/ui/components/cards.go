package components

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

// Series 是一个图表系列。
type Series struct {
	Name   string
	Values []float64
}

type cardGlassConfig struct {
	opacity func() float32
	blur    func() float32
}

// CardOption 配置卡片毛玻璃材质参数。
type CardOption func(*cardGlassConfig)

// WithCardGlass 指定卡片色调不透明度与模糊半径的数据源。
func WithCardGlass(opacity, blur func() float32) CardOption {
	return func(cfg *cardGlassConfig) {
		if opacity != nil {
			cfg.opacity = opacity
		}
		if blur != nil {
			cfg.blur = blur
		}
	}
}

func resolveCardGlass(options []CardOption) cardGlassConfig {
	cfg := cardGlassConfig{
		opacity: func() float32 { return theme.GlassTintAlpha },
		blur:    func() float32 { return theme.GlassBlurRadius },
	}
	for _, option := range options {
		if option != nil {
			option(&cfg)
		}
	}
	return cfg
}

// Panel 渲染带统一边框与毛玻璃材质的内容面板。
func Panel(content func(), options ...CardOption) ui.Element {
	return cardShell(options, content)
}

func cardShell(options []CardOption, content func()) ui.Element {
	cfg := resolveCardGlass(options)
	card := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(theme.PaddingCard),
		s.Gap(theme.GapInline),
		s.Align(s.Stretch),
		s.Radius(theme.RadiusCard),
		s.BorderWidth(theme.BorderWidthThin),
		s.BorderColor(theme.CardBorder),
	).MaterialFunc(func() ui.Material {
		return frostedGlass{radius: cfg.blur(), opacity: cfg.opacity()}
	})
	return card.Children(content)
}

// SummaryCard 显示概览指标。
func SummaryCard(label string, value func() string, note func() string, options ...CardOption) ui.Element {
	return cardShell(options, func() {
		ui.Text(label).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(theme.FontTitle), theme.EmphasisWeight(s.Bold))
		ui.Text(note).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
	})
}

// ThroughputCard 显示上传下载速率面积图。
func ThroughputCard(title string, value func() string, delta func() float64, labels func() []string, series func() []Series, options ...CardOption) ui.Element {
	return cardShell(options, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
			ui.Text(title).Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold), s.Grow(1))
			deltaPill(delta)
		})
		ui.Text(value).Style(s.FontSize(theme.FontMetric), theme.EmphasisWeight(s.Bold))
		ThroughputChart(labels, series).Style(s.Width(s.Fill))
	})
}

func deltaPill(delta func() float64) ui.Element {
	positive := func() bool { return delta() >= 0 }
	return ui.Box().Style(
		s.Padding(theme.Space1, theme.Space2),
		s.Radius(theme.RadiusPill),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			if positive() {
				return s.Background(theme.DeltaUpBg)
			}
			return s.Background(theme.DeltaDownBg)
		}),
	).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%+.1f%%", delta()) }).
			Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.Dynamic(func() s.Attr {
				if positive() {
					return s.TextColor(theme.DeltaUpText)
				}
				return s.TextColor(theme.DeltaDownText)
			}))
	})
}

// StorageCard 显示存储池容量与明细。
func StorageCard(storage func() app.StorageSummary, options ...CardOption) ui.Element {
	return cardShell(options, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
			ui.Text("存储池").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold), s.Grow(1))
			ui.Text(func() string { return poolStatusLabel(storage().Pools) }).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})
		storageDonut(storage)
		ui.Text(func() string {
			summary := storage()
			return fmt.Sprintf("%s / %s · 已用 %s", FormatBytes(summary.UsedBytes), FormatBytes(summary.TotalBytes), FormatPercent(summary.UsedPercent))
		}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		ui.For(func() []app.StoragePool { return storage().Pools }, func(pool app.StoragePool) int { return pool.ID }, func(pool app.StoragePool) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
				ui.Text(pool.Name).Style(s.FontSize(theme.FontLabel), s.Grow(1))
				ui.Text(fmt.Sprintf("%s / %s", FormatBytes(pool.UsedBytes), FormatBytes(pool.TotalBytes))).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Text(func() string {
			var personal, other uint64
			for _, pool := range storage().Pools {
				personal += pool.PersonalBytes
				other += pool.OtherBytes
			}
			if personal == 0 && other == 0 {
				return ""
			}
			return fmt.Sprintf("个人数据 %s · 其他占用 %s", FormatBytes(personal), FormatBytes(other))
		}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool {
			var total uint64
			for _, pool := range storage().Pools {
				total += pool.PersonalBytes + pool.OtherBytes
			}
			return total == 0
		})
	})
}

func clampScore(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func healthScoreColor(score func() int) s.Color {
	switch current := clampScore(score()); {
	case current >= 80:
		return s.Palette.Success
	case current >= 50:
		return s.Palette.Warning
	default:
		return s.Palette.Danger
	}
}

func healthBadge(score func() int) ui.Element {
	label := func() string {
		switch current := clampScore(score()); {
		case current >= 80:
			return "健康"
		case current >= 50:
			return "需要关注"
		default:
			return "异常"
		}
	}
	return ui.Box().Style(
		s.AlignSelf(s.Start),
		s.Padding(theme.Space1, theme.Space2),
		s.Radius(theme.RadiusPill),
		s.Dynamic(func() s.Attr { return s.Background(healthScoreColor(score).Alpha(theme.BadgeTintAlpha)) }),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontCaption), theme.EmphasisWeight(s.Bold), s.Dynamic(func() s.Attr {
			return s.TextColor(healthScoreColor(score))
		}))
	})
}

// DiskListCard 显示硬盘列表与健康状态，健康度评分与状态徽章收在标题栏右侧。
func DiskListCard(disks func() []app.DiskInfo, score func() int, options ...CardOption) ui.Element {
	return cardShell(options, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
			ui.Text("硬盘状态").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold), s.Grow(1))
			if score != nil {
				healthBadge(score)
				ui.Text(func() string { return fmt.Sprintf("健康度 %d", clampScore(score())) }).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(func() string { return fmt.Sprintf("共 %d 块", len(disks())) }).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})
		ui.For(
			func() []app.DiskInfo { return disks() },
			func(disk app.DiskInfo) string { return fmt.Sprintf("%d-%s", disk.Slot, disk.Dev) },
			func(disk app.DiskInfo) { diskRow(disk) },
		)
	})
}

// InfoItem 是信息卡片中的一个键值项。
type InfoItem struct {
	Label string
	Value string
	Tip   string
}

// InfoCard 显示横向排列的信息项。
func InfoCard(title string, items func() []InfoItem, options ...CardOption) ui.Element {
	return cardShell(options, func() {
		ui.Text(title).Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Start),
			s.Justify(s.Start),
			s.Gap(theme.Space4),
		).Children(func() {
			ui.For(items, func(item InfoItem) string { return item.Label }, func(item InfoItem) {
				col := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Start), s.Gap(theme.Space1)).Children(func() {
					ui.Text(item.Label).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					ui.Text(item.Value).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold))
				})
				if item.Tip != "" {
					col.Tooltip(item.Tip)
				}
			})
		})
	})
}

func diskRow(disk app.DiskInfo) {
	label, tone := diskHealthBadge(disk.Health)
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space1)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
			ui.Text(fmt.Sprintf("盘位 %d · %s · %s", disk.Slot, strings.ToUpper(disk.Dev), disk.Type)).
				Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.Grow(1))
			Badge(label, tone)
			ui.Text(fmt.Sprintf("%d℃", disk.TemperatureC)).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})
		modelLine := disk.Model
		if disk.RunTimeHours > 0 {
			modelLine = fmt.Sprintf("%s · 通电 %s 小时", disk.Model, FormatHours(disk.RunTimeHours))
		}
		ui.Text(modelLine).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		usageBar(disk.UsedPercent / 100)
		ui.Text(fmt.Sprintf("%s / %s · %s", FormatBytes(disk.UsedBytes), FormatBytes(disk.TotalBytes), FormatPercent(disk.UsedPercent))).
			Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
	})
}

// usageBar 显示 0 到 1 的使用率进度条。
func usageBar(ratio float64) ui.Element {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return ui.Box().Style(
		s.Width(s.Fill),
		s.Height(theme.ProgressHeight),
		s.Radius(theme.RadiusPill),
		s.Background(s.Palette.Border),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Box().Style(
			s.Height(theme.ProgressHeight),
			s.Radius(theme.RadiusPill),
			s.Background(s.Palette.Accent),
			s.Width(s.Percent(float32(ratio*100))),
		)
	})
}

func diskHealthBadge(health string) (string, BadgeTone) {
	normalized := strings.ToLower(strings.TrimSpace(health))
	switch {
	case normalized == "normal" || normalized == "good" || normalized == "healthy":
		return "正常", BadgeSuccess
	case strings.Contains(normalized, "warn") || strings.Contains(normalized, "atten"):
		return "注意", BadgeWarning
	case normalized == "":
		return "未知", BadgeNeutral
	default:
		return "异常", BadgeDanger
	}
}

func poolStatusLabel(pools []app.StoragePool) string {
	if len(pools) == 0 {
		return "无存储池"
	}
	for _, pool := range pools {
		status := strings.ToLower(strings.TrimSpace(pool.Status))
		if status != "" && status != "normal" {
			return "状态 " + pool.Status
		}
	}
	return "状态正常"
}
