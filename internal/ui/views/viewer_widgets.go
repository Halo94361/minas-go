package views

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func (sh *Shell) viewerThemeButton(pal func() theme.ViewerPalette) ui.Element {
	label := func() string {
		switch sh.appearance.Get().ThemeMode {
		case app.ThemeModeDark:
			return "主题: 深色"
		case app.ThemeModeLight:
			return "主题: 浅色"
		default:
			return "主题: 跟随系统"
		}
	}
	return ui.ButtonBase().Style(
		style.Padding(theme.Space2, theme.Space3),
		style.Radius(theme.RadiusPill),
		style.BorderWidth(theme.BorderWidthThin),
		style.BorderColor(func() style.Color { return pal().Border }),
		style.Background(func() style.Color { return pal().ChipBg }),
		style.NoShrink(true),
	).OnClick(func() {
		next := app.ThemeModeSystem
		switch sh.appearance.Peek().ThemeMode {
		case app.ThemeModeSystem:
			next = app.ThemeModeDark
		case app.ThemeModeDark:
			next = app.ThemeModeLight
		}
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.ThemeMode = next
			return current
		})
		if sh.appearanceService != nil {
			saved, err := sh.appearanceService.SaveAppearance(context.Background(), sh.appearance.Peek())
			if err != nil {
				components.Toast("保存主题模式失败：" + err.Error())
				return
			}
			sh.appearance.Set(saved)
		}
	}).Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }))
	}).Tooltip("切换全局主题：跟随系统、深色、浅色，与设置页同步")
}

func viewerButton(label string, onClick func(), danger bool, disabled func() bool, pal func() theme.ViewerPalette) ui.Element {
	if danger {
		btn := components.DangerButton(label, onClick)
		if disabled != nil {
			btn = btn.Disabled(disabled)
		}
		return btn
	}
	btn := ui.ButtonBase().Label(label).Style(
		style.Padding(theme.Space2, theme.Space3),
		style.Radius(theme.RadiusPill),
		style.BorderWidth(theme.BorderWidthThin),
		style.BorderColor(func() style.Color { return pal().Border }),
		style.Background(func() style.Color { return pal().ChipBg }),
	).OnClick(func() {
		if disabled != nil && disabled() {
			return
		}
		onClick()
	}).Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }))
	})
	if disabled != nil {
		btn = btn.Disabled(disabled)
	}
	return btn
}

func viewerDetailPanel(detailAsync *ui.Async[viewerDetailResult], currentPhoto func() (app.PhotoItem, bool), pal func() theme.ViewerPalette) ui.Element {
	return ui.Column().Style(
		style.Width(theme.ViewerDetailPanelW),
		style.Height(style.Fill),
		style.Padding(theme.Space3),
		style.Gap(theme.Space2),
		style.Overflow(style.Scroll),
		style.Background(func() style.Color { return pal().ChipBg }),
		style.BorderWidth(theme.BorderWidthThin),
		style.BorderColor(func() style.Color { return pal().Border }),
	).Children(func() {
		ui.Text("照片详情").Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }))
		viewerDetailField("尺寸", func() string {
			d := detailAsync.Get().Detail
			if d.Width > 0 && d.Height > 0 {
				return fmt.Sprintf("%d × %d", d.Width, d.Height)
			}
			return "—"
		}, pal)
		viewerDetailField("文件大小", func() string {
			d := detailAsync.Get().Detail
			return components.FormatBytes(d.SizeBytes)
		}, pal)
		viewerDetailField("拍摄时间", func() string {
			d := detailAsync.Get().Detail
			ms := d.ShotUnixMilli
			if ms <= 0 {
				if p, ok := currentPhoto(); ok {
					ms = p.ShotUnixMilli
				}
			}
			if ms <= 0 {
				return "—"
			}
			return time.UnixMilli(ms).In(time.Local).Format("2006-01-02 15:04:05")
		}, pal)
		viewerDetailField("拍摄设备", func() string {
			d := detailAsync.Get().Detail
			s := formatCameraModel(d.Make, d.Model)
			if s == "" {
				return "—"
			}
			return s
		}, pal)
		viewerDetailField("光圈", func() string {
			d := detailAsync.Get().Detail
			v := d.FNumber
			if v == "" {
				v = d.Aperture
			}
			if v == "" {
				return "—"
			}
			if strings.HasPrefix(v, "f/") {
				return v
			}
			return "f/" + v
		}, pal)
		viewerDetailField("ISO", func() string {
			d := detailAsync.Get().Detail
			if d.ISO == "" {
				return "—"
			}
			return "ISO " + d.ISO
		}, pal)
		viewerDetailField("快门", func() string {
			d := detailAsync.Get().Detail
			if d.Exposure == "" {
				return "—"
			}
			return formatExposure(d.Exposure)
		}, pal)
		viewerDetailField("焦距", func() string {
			d := detailAsync.Get().Detail
			if d.Focal == "" {
				return "—"
			}
			return d.Focal + " mm"
		}, pal)
		viewerDetailField("地点", func() string {
			d := detailAsync.Get().Detail
			if d.Location == "" {
				return "—"
			}
			return d.Location
		}, pal)
		viewerDetailField("路径", func() string {
			d := detailAsync.Get().Detail
			if d.Path == "" {
				return "—"
			}
			return d.Path
		}, pal)
	})
}

func viewerDetailField(label string, value func() string, pal func() theme.ViewerPalette) ui.Element {
	return ui.Column().Style(style.Gap(theme.Space1)).Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }))
		ui.Text(value).Style(style.FontSize(theme.FontLabel), style.TextColor(func() style.Color { return pal().ChipText }))
	})
}
