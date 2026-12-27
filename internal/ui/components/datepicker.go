package components

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// DateJumpOptions 配置日历日期跳转弹层。
type DateJumpOptions struct {
	Label   string
	Marks   func() []time.Time
	Initial func() time.Time
	OnPick  func(time.Time)
}

type calendarViewMode int

const (
	calendarModeDay calendarViewMode = iota
	calendarModeMonth
	calendarModeYear
)

var calendarWeekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}

// DateJumpPicker 渲染日期选择按钮与弹层日历，支持日视图点选、月视图和年份网格快速定位。
func DateJumpPicker(o DateJumpOptions) ui.Element {
	label := o.Label
	if label == "" {
		label = "选择日期"
	}
	open := ui.NewSignal(false)
	anchor := ui.ButtonBase().Label(label).Style(
		s.Padding(theme.Space2, theme.Space3),
		s.Gap(theme.Space2),
		s.Radius(theme.RadiusPill),
		s.NoShrink(true),
		s.Align(s.Center),
		s.BorderWidth(theme.BorderWidthThin),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		PressMotionStyle(),
	).OnClick(func() {
		open.Set(!open.Peek())
	}).Tooltip("打开日历选择日期，圆点表示当天有内容").Children(func() {
		dateJumpIcon()
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Text), s.NoWrap(true))
	})

	ui.Popover(anchor, open, func(panel ui.Element) {
		initial := time.Now().In(time.Local)
		if o.Initial != nil {
			if v := o.Initial(); !v.IsZero() {
				initial = v.In(time.Local)
			}
		}
		selected := ui.NewSignal(initial)
		viewMonth := ui.NewSignal(time.Date(initial.Year(), initial.Month(), 1, 0, 0, 0, 0, time.Local))
		modeSig := ui.NewSignal(calendarModeDay)

		marksMemo := ui.NewMemoFunc(func() map[string]bool {
			set := make(map[string]bool)
			if o.Marks != nil {
				for _, m := range o.Marks() {
					ml := m.In(time.Local)
					set[dayKey(ml)] = true
				}
			}
			return set
		}, nil)

		pickDay := func(day time.Time) {
			selected.Set(day)
			open.Set(false)
			if o.OnPick != nil {
				o.OnPick(day)
			}
		}

		panel = panel.Style(
			s.Padding(theme.DateJumpPopoverPadding),
			s.Gap(theme.Space2),
			s.Background(s.Transparent),
			s.Radius(theme.RadiusCard),
			s.BorderWidth(theme.BorderWidthThin),
			s.BorderColor(theme.CardBorder),
			PopoverMotionStyle(),
		).MaterialFunc(func() ui.Material {
			return frostedGlass{radius: theme.PopoverGlassBlur, opacity: theme.PopoverGlassOpacity}
		})
		panel.Children(func() {
			ui.Column().Style(s.Width(theme.CalendarGridWidth), s.Gap(theme.Space2)).Children(func() {
				calendarHeader(viewMonth, modeSig)
				ui.Show(func() bool { return modeSig.Get() == calendarModeDay }, func() {
					calendarDayGrid(viewMonth, selected, marksMemo.Get, pickDay)
				}, func() {
					ui.Show(func() bool { return modeSig.Get() == calendarModeMonth }, func() {
						calendarMonthGrid(viewMonth, modeSig)
					}, func() {
						calendarYearGrid(viewMonth, modeSig)
					})
				})
				calendarFooter(viewMonth, modeSig, pickDay)
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: theme.Space1})
	return anchor
}

func calendarHeader(viewMonth *ui.Signal[time.Time], modeSig *ui.Signal[calendarViewMode]) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Space1)).Children(func() {
		calendarNavButton(func() string {
			switch modeSig.Get() {
			case calendarModeMonth:
				return "上一年"
			case calendarModeYear:
				return "上一组年份"
			default:
				return "上月"
			}
		}, func() {
			switch modeSig.Peek() {
			case calendarModeMonth:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(-1, 0, 0) })
			case calendarModeYear:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(-12, 0, 0) })
			default:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(0, -1, 0) })
			}
		}, "‹")

		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Space1)).Children(func() {
			ui.Show(func() bool { return modeSig.Get() == calendarModeDay }, func() {
				calendarHeaderPill(func() string { return fmt.Sprintf("%d年", viewMonth.Get().Year()) }, "选择年份", func() { modeSig.Set(calendarModeYear) })
				calendarHeaderPill(func() string { return fmt.Sprintf("%d月", int(viewMonth.Get().Month())) }, "选择月份", func() { modeSig.Set(calendarModeMonth) })
			}, func() {
				ui.Show(func() bool { return modeSig.Get() == calendarModeMonth }, func() {
					calendarHeaderPill(func() string { return fmt.Sprintf("%d年", viewMonth.Get().Year()) }, "选择年份", func() { modeSig.Set(calendarModeYear) })
				}, func() {
					ui.Text(func() string {
						y := viewMonth.Get().Year()
						start := y - (y % 12)
						return fmt.Sprintf("%d – %d", start, start+11)
					}).Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Text))
				})
			})
		})

		calendarNavButton(func() string {
			switch modeSig.Get() {
			case calendarModeMonth:
				return "下一年"
			case calendarModeYear:
				return "下一组年份"
			default:
				return "下月"
			}
		}, func() {
			switch modeSig.Peek() {
			case calendarModeMonth:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(1, 0, 0) })
			case calendarModeYear:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(12, 0, 0) })
			default:
				viewMonth.Update(func(v time.Time) time.Time { return v.AddDate(0, 1, 0) })
			}
		}, "›")
	})
}

func calendarHeaderPill(textFn func() string, label string, onClick func()) {
	ui.Box().Role(ui.RoleButton).Label(label).OnClick(onClick).Style(
		s.Padding(theme.Space1, theme.Space2),
		s.Radius(theme.RadiusPill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		PressMotionStyle(),
	).Children(func() {
		ui.Text(textFn).Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Text), s.NoWrap(true))
	})
}

func calendarNavButton(labelFn func() string, onClick func(), glyph string) {
	ui.Box().Role(ui.RoleButton).Label(labelFn).OnClick(onClick).Style(
		s.Width(theme.CalendarNavButtonSize),
		s.Height(theme.CalendarNavButtonSize),
		s.Radius(theme.RadiusSmall),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		PressMotionStyle(),
	).Children(func() {
		ui.Text(glyph).Style(s.FontSize(theme.FontTitle), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Text))
	})
}

func calendarDayGrid(viewMonth *ui.Signal[time.Time], selected *ui.Signal[time.Time], marksFn func() map[string]bool, onPick func(time.Time)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.CalendarCellGap)).Children(func() {
		ui.Row().Style(s.Gap(theme.CalendarCellGap)).Children(func() {
			for _, name := range calendarWeekdayNames {
				ui.Box().Style(s.Width(theme.CalendarCellWidth), s.Height(theme.Space4), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(name).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				})
			}
		})
		ui.DynamicOn(viewMonth.Get, func(first time.Time) {
			mondayOffset := (int(first.Weekday()) + 6) % 7
			gridStart := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, -mondayOffset)
			marks := marksFn()
			now := time.Now().In(time.Local)
			sel := selected.Peek()
			selKey := dayKey(sel)
			todayKey := dayKey(now)
			for row := 0; row < 6; row++ {
				weekRow := row
				ui.Row().Style(s.Gap(theme.CalendarCellGap)).Children(func() {
					for col := 0; col < 7; col++ {
						day := gridStart.AddDate(0, 0, weekRow*7+col)
						calendarDayCell(day, first.Year(), first.Month(), dayKey(day) == todayKey, dayKey(day) == selKey, marks[dayKey(day)], onPick)
					}
				})
			}
		})
	})
}

func dayKey(t time.Time) string {
	return fmt.Sprintf("%04d-%02d-%02d", t.Year(), int(t.Month()), t.Day())
}

func calendarDayCell(day time.Time, viewY int, viewM time.Month, isToday, isSelected, marked bool, onPick func(time.Time)) {
	inMonth := day.Year() == viewY && day.Month() == viewM

	bg := s.Transparent
	if isSelected {
		bg = theme.AccentPillBg
	}
	hoverBg := s.Palette.SurfaceHover
	if isSelected {
		hoverBg = theme.AccentPillHoverBg
	}
	border := s.Transparent
	if isToday {
		if isSelected {
			border = theme.AccentPillBorder
		} else {
			border = s.Palette.Accent
		}
	}
	ink := s.Palette.Text
	if isSelected {
		ink = theme.AccentPillText
	} else if !inMonth {
		ink = s.Palette.TextMuted
	}
	weightAttr := s.Of()
	if isSelected {
		weightAttr = theme.EmphasisWeight(s.Bold)
	}
	dotColor := s.Transparent
	if marked {
		if isSelected {
			dotColor = theme.AccentPillText
		} else {
			dotColor = s.Palette.Accent
		}
	}

	ui.Box().Role(ui.RoleButton).Label(fmt.Sprintf("%d年%d月%d日", day.Year(), int(day.Month()), day.Day())).
		OnClick(func() { onPick(day) }).
		Style(
			s.Width(theme.CalendarCellWidth),
			s.Height(theme.CalendarCellHeight),
			s.Radius(theme.CalendarTileRadius),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(theme.BorderWidthThin),
			s.Background(bg),
			s.BorderColor(border),
			s.Hover(s.Background(hoverBg)),
			PressMotionStyle(),
		).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(2)).Children(func() {
			ui.Text(fmt.Sprintf("%d", day.Day())).Style(s.FontSize(theme.FontLabel), weightAttr, s.TextColor(ink), s.NoWrap(true))
			ui.Box().Style(s.Width(theme.CalendarDotSize), s.Height(theme.CalendarDotSize), s.Radius(theme.RadiusPill), s.Background(dotColor))
		})
	})
}

func calendarMonthGrid(viewMonth *ui.Signal[time.Time], modeSig *ui.Signal[calendarViewMode]) {
	ui.Column().Style(s.Width(theme.CalendarGridWidth), s.Gap(theme.Space2)).Children(func() {
		ui.DynamicOn(viewMonth.Get, func(vm time.Time) {
			for r := 0; r < 3; r++ {
				rowStart := r * 4
				ui.Row().Style(s.Gap(theme.Space2)).Children(func() {
					for c := 0; c < 4; c++ {
						monthIdx := rowStart + c
						targetMonth := time.Month(monthIdx + 1)
						label := fmt.Sprintf("%d月", monthIdx+1)
						calendarTile(label, vm.Month() == targetMonth, func() {
							viewMonth.Update(func(cur time.Time) time.Time {
								return time.Date(cur.Year(), targetMonth, 1, 0, 0, 0, 0, time.Local)
							})
							modeSig.Set(calendarModeDay)
						})
					}
				})
			}
		})
	})
}

func calendarYearGrid(viewMonth *ui.Signal[time.Time], modeSig *ui.Signal[calendarViewMode]) {
	ui.Column().Style(s.Width(theme.CalendarGridWidth), s.Gap(theme.Space2)).Children(func() {
		ui.DynamicOn(viewMonth.Get, func(vm time.Time) {
			start := vm.Year() - (vm.Year() % 12)
			for r := 0; r < 3; r++ {
				rowStart := r * 4
				ui.Row().Style(s.Gap(theme.Space2)).Children(func() {
					for c := 0; c < 4; c++ {
						targetYear := start + rowStart + c
						label := fmt.Sprintf("%d", targetYear)
						calendarTile(label, vm.Year() == targetYear, func() {
							viewMonth.Update(func(cur time.Time) time.Time {
								return time.Date(targetYear, cur.Month(), 1, 0, 0, 0, 0, time.Local)
							})
							modeSig.Set(calendarModeMonth)
						})
					}
				})
			}
		})
	})
}

func calendarTile(label string, active bool, onClick func()) {
	bg := s.Palette.Surface
	border := s.Palette.Border
	ink := s.Palette.Text
	hoverBg := s.Palette.SurfaceHover
	if active {
		bg = theme.AccentPillBg
		border = theme.AccentPillBorder
		ink = theme.AccentPillText
		hoverBg = theme.AccentPillHoverBg
	}
	ui.Box().Role(ui.RoleButton).Label(label).OnClick(onClick).Style(
		s.Width(theme.CalendarTileWidth),
		s.Height(theme.CalendarTileHeight),
		s.Radius(theme.CalendarTileRadius),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(theme.BorderWidthThin),
		s.Background(bg),
		s.BorderColor(border),
		s.Hover(s.Background(hoverBg)),
		PressMotionStyle(),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.TextColor(ink), s.NoWrap(true))
	})
}

func calendarFooter(viewMonth *ui.Signal[time.Time], modeSig *ui.Signal[calendarViewMode], onPick func(time.Time)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2)).Children(func() {
		ui.Box().Style(s.Grow(1)).Children(func() {
			ui.Text("圆点表示当天有内容").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})
		StaticPill("今天", false, func() {
			now := time.Now().In(time.Local)
			viewMonth.Set(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local))
			modeSig.Set(calendarModeDay)
			onPick(now)
		})
	})
}

func dateJumpIcon() {
	ui.Box().Style(s.Width(theme.DateJumpIconSize), s.Height(theme.DateJumpIconSize), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		c := s.Palette.Text
		p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 2.5, W: r.W - 2, H: r.H - 3.5}, c, 1.2, 2.5)
		p.Fill(ui.Rect{X: r.X + 1.5, Y: r.Y + 5, W: r.W - 3, H: 1.2}, c, 0)
		p.Fill(ui.Rect{X: r.X + 3.5, Y: r.Y + 1, W: 1.4, H: 3}, c, 0)
		p.Fill(ui.Rect{X: r.X + r.W - 4.9, Y: r.Y + 1, W: 1.4, H: 3}, c, 0)
	})
}
