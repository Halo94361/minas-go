package views

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

const settingsSaveDelay = 300 * time.Millisecond

type settingsStatus struct {
	Text    string
	IsError bool
}

var themeModes = []struct {
	ID    string
	Label string
}{
	{ID: app.ThemeModeSystem, Label: "跟随系统"},
	{ID: app.ThemeModeLight, Label: "浅色"},
	{ID: app.ThemeModeDark, Label: "深色"},
}

var backgroundModes = []struct {
	ID    string
	Label string
}{
	{ID: app.BackgroundGlow, Label: "极光光晕"},
	{ID: app.BackgroundSystem, Label: "系统壁纸"},
	{ID: app.BackgroundImage, Label: "自定义图片"},
	{ID: app.BackgroundSolid, Label: "纯色背景"},
}

var fontPresets = []struct {
	Label string
	Stack string
}{
	{Label: "MiSans", Stack: theme.DefaultFontStack},
	{Label: "MiSans VF", Stack: "MiSans VF"},
	{Label: "思源黑体", Stack: "Noto Sans SC"},
	{Label: "微软雅黑 UI", Stack: "Segoe UI, Microsoft YaHei UI"},
	{Label: "等线", Stack: "DengXian"},
	{Label: "Maple Mono", Stack: "Maple Mono NF CN"},
	{Label: "系统原默认", Stack: "system-ui"},
}

var fontWeightPresets = []struct {
	Label  string
	Weight int
}{
	{Label: "细体", Weight: app.FontWeightLight},
	{Label: "常规", Weight: app.FontWeightRegular},
	{Label: "中等", Weight: app.FontWeightMedium},
	{Label: "半粗", Weight: app.FontWeightSemibold},
	{Label: "粗体", Weight: app.FontWeightBold},
}

func (sh *Shell) settings() {
	appearanceService := sh.appearanceService
	initial := sh.appearance.Peek()
	glowStrength := ui.NewSignal(float64(initial.GlowStrength))
	washOpacity := ui.NewSignal(float64(initial.WashOpacity))
	cardOpacity := ui.NewSignal(float64(initial.CardOpacity))
	blurRadius := ui.NewSignal(float64(initial.BlurRadius))
	wallpaperPath := ui.NewSignal(initial.Wallpaper)
	fontInput := ui.NewSignal(theme.ResolveFontStack(initial.FontFamily))
	extraFontFamilies := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	status := ui.NewSignal(settingsStatus{})

	c := ui.Current()
	var cancelTimer func()
	persist := func() error {
		if appearanceService == nil {
			return fmt.Errorf("外观服务未初始化")
		}
		saved, err := appearanceService.SaveAppearance(context.Background(), sh.appearance.Peek())
		if err != nil {
			return err
		}
		sh.appearance.Set(saved)
		return nil
	}
	saveNow := func(message string) {
		if cancelTimer != nil {
			cancelTimer()
			cancelTimer = nil
		}
		if err := persist(); err != nil {
			status.Set(settingsStatus{Text: "保存配置失败: " + err.Error(), IsError: true})
			return
		}
		if message == "" {
			message = "配置已保存"
		}
		status.Set(settingsStatus{Text: message})
	}
	scheduleSave := func() {
		if cancelTimer != nil {
			cancelTimer()
		}
		cancelTimer = c.After(settingsSaveDelay, func() {
			cancelTimer = nil
			saveNow("")
		})
	}
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
			cancelTimer = nil
			_ = persist()
		}
	})

	applyMode := func(mode string) {
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.Background = mode
			return current
		})
		saveNow("")
	}
	applyThemeMode := func(mode string) {
		if sh.appearance.Peek().ThemeMode == mode {
			return
		}
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.ThemeMode = mode
			return current
		})
		saveNow("主题模式已保存")
	}
	applyWallpaper := func() {
		path := strings.TrimSpace(wallpaperPath.Peek())
		wallpaperPath.Set(path)
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.Wallpaper = path
			if path != "" {
				current.Background = app.BackgroundImage
			}
			return current
		})
		if path == "" {
			saveNow("图片路径已清空，背景显示主题底色")
			return
		}
		if appearanceService != nil {
			if _, err := appearanceService.LoadWallpaper(context.Background(), path); err != nil {
				saveNow("")
				status.Set(settingsStatus{Text: "壁纸图片读取失败，背景暂以底色显示: " + err.Error(), IsError: true})
				return
			}
		}
		saveNow("壁纸已更新并保存")
	}
	browseWallpaper := func() {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					mygo.RunOnMain(func() {
						status.Set(settingsStatus{Text: fmt.Sprintf("打开文件对话框失败: %v", r), IsError: true})
					})
				}
			}()
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Title: "选择背景图片",
				Filters: []mygo.FileFilter{
					{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "gif"}},
				},
			})
			mygo.RunOnMain(func() {
				if err != nil {
					status.Set(settingsStatus{Text: "选择图片失败: " + err.Error(), IsError: true})
					return
				}
				if len(paths) == 0 {
					return
				}
				wallpaperPath.Set(paths[0])
				applyWallpaper()
			})
		}()
	}
	resetDefaults := func() {
		defaults := app.DefaultAppearance()
		sh.appearance.Set(defaults)
		glowStrength.Set(float64(defaults.GlowStrength))
		washOpacity.Set(float64(defaults.WashOpacity))
		cardOpacity.Set(float64(defaults.CardOpacity))
		blurRadius.Set(float64(defaults.BlurRadius))
		wallpaperPath.Set(defaults.Wallpaper)
		fontInput.Set(theme.DefaultFontStack)
		saveNow("已恢复默认外观并保存")
	}

	applyFontStack := func(stack string) {
		stack = strings.TrimSpace(stack)
		if stack == "" {
			return
		}
		if theme.ResolveFontStack(sh.appearance.Peek().FontFamily) == stack {
			return
		}
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.FontFamily = stack
			return current
		})
		saveNow("字体已应用并保存")
	}
	applyCustomFont := func() {
		applyFontStack(theme.BuildFontStack(fontInput.Peek()))
	}
	applyFontWeight := func(weight int) {
		weight = app.NormalizeFontWeight(weight)
		if app.NormalizeFontWeight(sh.appearance.Peek().FontWeight) == weight {
			return
		}
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.FontWeight = weight
			return current
		})
		saveNow("字重已应用并保存")
	}
	browseFontFile := func() {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					mygo.RunOnMain(func() {
						status.Set(settingsStatus{Text: fmt.Sprintf("打开文件对话框失败: %v", r), IsError: true})
					})
				}
			}()
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Title: "选择字体文件",
				Filters: []mygo.FileFilter{
					{Name: "字体文件", Extensions: []string{"ttf", "otf", "ttc", "otc"}},
				},
			})
			mygo.RunOnMain(func() {
				if err != nil {
					status.Set(settingsStatus{Text: "选择字体失败: " + err.Error(), IsError: true})
					return
				}
				if len(paths) == 0 {
					return
				}
				family, err := sh.registerFontFile(paths[0])
				if err != nil {
					status.Set(settingsStatus{Text: "字体文件加载失败: " + err.Error(), IsError: true})
					return
				}
				extraFontFamilies.Update(func(items []string) []string {
					for _, item := range items {
						if item == family {
							return items
						}
					}
					return append(append([]string(nil), items...), family)
				})
				sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
					current.FontFamily = theme.BuildFontStack(family)
					current.FontFile = paths[0]
					return current
				})
				fontInput.Set(sh.appearance.Peek().FontFamily)
				saveNow("字体文件已加载并应用: " + family)
			})
		}()
	}

	ui.Watch(fontInput.Get, func(value string, _ string) {
		applyFontStack(theme.BuildFontStack(value))
	})

	ui.Watch(glowStrength.Get, func(v float64, _ float64) {
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.GlowStrength = float32(v)
			return current
		})
		scheduleSave()
	})
	ui.Watch(washOpacity.Get, func(v float64, _ float64) {
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.WashOpacity = float32(v)
			return current
		})
		scheduleSave()
	})
	ui.Watch(cardOpacity.Get, func(v float64, _ float64) {
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.CardOpacity = float32(v)
			return current
		})
		scheduleSave()
	})
	ui.Watch(blurRadius.Get, func(v float64, _ float64) {
		sh.appearance.Update(func(current app.AppearanceSettings) app.AppearanceSettings {
			current.BlurRadius = float32(v)
			return current
		})
		scheduleSave()
	})

	cardOptions := sh.cardGlassOptions()
	components.PageScroll(func() {
		components.GridCell(components.GridPlace{ColSpan: 12}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapSection)).Children(func() {
				ui.Column().Style(s.Gap(theme.GapFormRow)).Children(func() {
					ui.Text("设置").Style(s.FontSize(theme.FontHeading), theme.EmphasisWeight(s.Bold))
					ui.Text("外观配置保存在程序同级目录的 config.json，修改后立即生效").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				})

				sh.systemPowerPanel(cardOptions...)

				components.Panel(func() {
					ui.Text("主题模式").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
					ui.Text(func() string { return themeModeDescription(sh.appearance.Get().ThemeMode) }).
						Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						for _, item := range themeModes {
							mode := item.ID
							modeButton(item.Label, func() bool { return sh.appearance.Get().ThemeMode == mode }, func() { applyThemeMode(mode) })
						}
					})
				}, cardOptions...)

				components.Panel(func() {
					ui.Text("背景壁纸").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
					ui.Text(func() string { return backgroundModeDescription(sh.appearance.Get().Background) }).
						Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))

					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						for _, item := range backgroundModes {
							mode := item.ID
							modeButton(item.Label, func() bool { return sh.appearance.Get().Background == mode }, func() { applyMode(mode) })
						}
					})

					ui.Show(func() bool {
						return sh.appearance.Get().Background == app.BackgroundImage
					}, func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
							ui.Text("图片路径").Style(s.FontSize(theme.FontLabel), s.NoShrink(true))
							input := ui.TextInput(wallpaperPath).Placeholder("输入 PNG、JPEG 或 GIF 图片的本地路径")
							input.OnSubmit(applyWallpaper)
							input.Label("壁纸图片路径")
							input.Style(
								s.Grow(1),
								s.MinWidth(0),
								s.FontSize(theme.FontLabel),
								s.Padding(theme.Space2, theme.Space3),
								s.Radius(theme.RadiusSmall),
								s.BorderWidth(theme.BorderWidthThin),
								s.BorderColor(theme.CardBorder),
								s.Background(s.Palette.Surface),
							)
							components.SoftButton("浏览", browseWallpaper)
							components.SoftButton("应用图片", applyWallpaper)
						})
					})
				}, cardOptions...)

				components.Panel(func() {
					ui.Text("界面字体").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
					ui.Text("点击推荐字体立即生效，也可在列表中输入关键字筛选字体，或手动输入字体栈后回车").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))

					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						for _, preset := range fontPresets {
							p := preset
							modeButton(p.Label, func() bool {
								return theme.ResolveFontStack(sh.appearance.Get().FontFamily) == theme.BuildFontStack(p.Stack)
							}, func() {
								fontInput.Set(p.Stack)
								applyFontStack(theme.BuildFontStack(p.Stack))
							})
						}
					})

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						ui.Text("字重").Style(s.FontSize(theme.FontLabel), s.NoShrink(true))
						for _, preset := range fontWeightPresets {
							p := preset
							modeButton(p.Label, func() bool {
								return app.NormalizeFontWeight(sh.appearance.Get().FontWeight) == p.Weight
							}, func() { applyFontWeight(p.Weight) })
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Space3)).Children(func() {
						ui.Text("字重预览：让每一段回忆清晰可见 MiSans 012345").Style(
							s.FontSize(theme.FontBody),
							s.FontWeight(func() s.Weight {
								cur := sh.appearance.Get()
								return theme.MapFontWeightForStack(app.NormalizeFontWeight(cur.FontWeight), theme.ResolveFontStack(cur.FontFamily))
							}),
							s.TextColor(s.Palette.Text),
						)
						ui.Text(func() string {
							return fmt.Sprintf("当前 %d · 正文与重点文字同步调整", app.NormalizeFontWeight(sh.appearance.Get().FontWeight))
						}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					})

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
						ui.Text("字体列表").Style(s.FontSize(theme.FontLabel), s.NoShrink(true))
						combo := ui.Combobox(fontInput, fontOptions(sh, extraFontFamilies))
						combo.OnSubmit(applyCustomFont)
						combo.Label("选择界面字体")
						combo.Style(
							s.Grow(1),
							s.MinWidth(0),
							s.FontSize(theme.FontLabel),
							s.Padding(theme.Space2, theme.Space3),
							s.Radius(theme.RadiusSmall),
							s.BorderWidth(theme.BorderWidthThin),
							s.BorderColor(theme.CardBorder),
							s.Background(s.Palette.Surface),
						)
						components.SoftButton("应用字体", applyCustomFont)
					})

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						components.SoftButton("选择字体文件", browseFontFile)
						ui.Text(func() string {
							if path := sh.appearance.Get().FontFile; path != "" {
								return "已从文件加载: " + path
							}
							return "支持从本地 TTF、OTF、TTC 字体文件加载"
						}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					})
					ui.Text("MiSans 字体版权归小米科技有限责任公司所有，按 MiSans 字体知识产权许可协议使用；程序启动时自动加载 fonts 目录中的字体文件。").
						Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				}, cardOptions...)

				components.Panel(func() {
					ui.Text("玻璃与遮罩").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
					ui.Text("卡片不透明度作用于侧栏、状态栏与信息卡片，模糊半径作用于背景底面与各面板").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
					sliderField("光晕强度", glowStrength, 0, 1, percentText)
					sliderField("背景遮罩浓度", washOpacity, 0, 1, percentText)
					sliderField("卡片不透明度", cardOpacity, 0, 1, percentText)
					sliderField("毛玻璃模糊半径", blurRadius, 0, float64(theme.MaxGlassBlurRadius), radiusText)

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Space2)).Children(func() {
						components.SoftButton("立即保存", func() { saveNow("") })
						components.SoftButton("恢复默认外观", resetDefaults)
						ui.Text(func() string { return status.Get().Text }).
							Style(s.FontSize(theme.FontCaption), s.Dynamic(func() s.Attr {
								if status.Get().IsError {
									return s.TextColor(s.Palette.Danger)
								}
								return s.TextColor(s.Palette.TextMuted)
							}))
					})
				}, cardOptions...)
			})
		})
	})
}

func fontOptions(sh *Shell, extra *ui.Signal[[]string]) func() []string {
	systemNames := make([]string, 0, 128)
	for _, family := range ui.FontFamilies() {
		systemNames = append(systemNames, family.Name)
	}
	return func() []string {
		out := make([]string, 0, len(sh.localFonts)+len(systemNames)+len(extra.Peek())+2)
		seen := make(map[string]bool)
		add := func(name string) {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] {
				return
			}
			seen[name] = true
			out = append(out, name)
		}
		add("MiSans")
		add("MiSans VF")
		for _, item := range sh.localFonts {
			add(item.Family)
		}
		for _, name := range extra.Get() {
			add(name)
		}
		for _, name := range systemNames {
			add(name)
		}
		return out
	}
}

func modeButton(label string, active func() bool, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		s.Padding(theme.Space2, theme.Space4),
		s.Radius(theme.RadiusPill),
		s.BorderWidth(theme.BorderWidthThin),
		components.PressMotionStyle(),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(
					s.BorderColor(theme.AccentPillBorder),
					s.Background(theme.AccentPillBg),
					s.Hover(s.Background(theme.AccentPillHoverBg)),
				)
			}
			return s.Of(
				s.BorderColor(theme.CardBorder),
				s.Background(s.Palette.Surface),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		}),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), components.TextColorMotionStyle(), s.Dynamic(func() s.Attr {
			if active() {
				return s.TextColor(theme.AccentPillText)
			}
			return s.TextColor(s.Palette.Text)
		}))
	})
}

func sliderField(label string, value *ui.Signal[float64], lo, hi float64, format func(float64) string) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapFormRow)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(theme.FontLabel), s.Grow(1))
			ui.Text(func() string { return format(value.Get()) }).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})
		ui.Slider(value, lo, hi).Style(s.Width(s.Fill))
	})
}

func percentText(v float64) string {
	return fmt.Sprintf("%d%%", int(v*100+0.5))
}

func radiusText(v float64) string {
	return fmt.Sprintf("%.0f DIP", v)
}

func themeModeDescription(mode string) string {
	switch mode {
	case app.ThemeModeLight:
		return "浅色：侧栏、卡片、弹窗与照片查看器统一使用浅色配色。"
	case app.ThemeModeDark:
		return "深色：侧栏、卡片、弹窗与照片查看器统一使用深色配色。"
	default:
		return "跟随系统：整个客户端随系统浅色/深色设置自动切换。"
	}
}

func backgroundModeDescription(mode string) string {
	switch mode {
	case app.BackgroundGlow:
		return "极光光晕：在主题底色上叠加蓝、青、紫渐变光晕，光晕强度控制光晕浓淡。"
	case app.BackgroundSystem:
		return "系统壁纸：透出系统桌面壁纸与 Acrylic 模糊，背景遮罩浓度控制覆盖的主题底色深浅。"
	case app.BackgroundImage:
		return "自定义图片：使用本地图片铺满窗口，毛玻璃卡片直接模糊这张图片。"
	case app.BackgroundSolid:
		return "纯色背景：使用当前主题的纯色作为窗口背景，卡片保留磨砂质感。"
	default:
		return ""
	}
}
