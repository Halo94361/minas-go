package views

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func fileCategoryBadgeLabel(category string) string {
	label, _ := fileCategoryBadge(category)
	return label
}

func fileCategoryListText(category string) ui.Element {
	return ui.Text(fileCategoryBadgeLabel(category)).Style(
		style.FontSize(theme.FontCaption),
		style.SingleLine(true),
		style.TextColor(func() style.Color {
			if category == "folder" {
				return style.Palette.Accent
			}
			return style.Palette.TextMuted
		}),
	)
}

func fileRowSelectionMark(m *filesModel, key string) func() {
	return func() {
		ui.Show(m.selectMode.Get, func() {
			ui.Show(func() bool { return m.selected.PeekHas(key) }, func() {
				ui.Box().Style(
					style.Width(theme.AlbumSelectBadgeSize), style.Height(theme.AlbumSelectBadgeSize),
					style.Radius(theme.RadiusPill), style.Background(style.Palette.Accent),
				).Draw(func(p *ui.Painter, r ui.Rect) {
					var path ui.Path
					path.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.53)
					path.LineTo(r.X+r.W*0.43, r.Y+r.H*0.70)
					path.LineTo(r.X+r.W*0.76, r.Y+r.H*0.32)
					path.Cap(ui.RoundCap)
					p.StrokePath(&path, theme.SelectCheckStrokeWidth, theme.SelectCheckColor)
				})
			}, func() {
				ui.Box().Style(
					style.Width(theme.AlbumSelectBadgeSize), style.Height(theme.AlbumSelectBadgeSize),
					style.Radius(theme.RadiusPill), style.BorderWidth(theme.BorderWidthThin),
					style.BorderColor(style.Palette.TextMuted),
				)
			})
		})
	}
}

func (sh *Shell) fileRow(m *filesModel, entry app.FileEntry) {
	e := entry
	hover := ui.NewSignal(false)
	key := m.entryKey(e)
	isSelected := func() bool { return m.selected.PeekHas(key) }
	c := ui.Current()
	longPressed := false
	var cancelLongPress func()
	stopLongPress := func() {
		if cancelLongPress != nil {
			cancelLongPress()
			cancelLongPress = nil
		}
	}
	ui.OnCleanup(stopLongPress)
	ui.Row().Role(ui.RoleButton).Label(e.Name).Tooltip(e.Name).Style(
		style.Width(style.Fill),
		style.Height(theme.FileRowHeight),
		style.Padding(0, theme.Space3),
		style.Columns(fileListTracks()),
		style.Gap(theme.Space2),
		style.Align(style.Center),
		style.Radius(theme.RadiusSmall),
		style.Dynamic(func() style.Attr {
			if isSelected() {
				return style.Of(style.Background(theme.AccentPillBg))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover))
			}
			return style.Of(style.Background(style.Color{}))
		}),
	).OnHover(func(in bool) { hover.Set(in) }).OnPress(func(down bool) {
		if !down {
			stopLongPress()
			return
		}
		longPressed = false
		stopLongPress()
		cancelLongPress = c.After(theme.FileLongPressDuration, func() {
			cancelLongPress = nil
			longPressed = true
			if !m.selectMode.Peek() {
				m.setSelectMode(true)
			}
			m.selected.Set(key, true)
			m.setDetail(e)
		})
	}).OnClick(func() {
		if longPressed {
			longPressed = false
			return
		}
		sh.fileHandleEntryClick(m, e)
	}).PopoverMenu(func(menu *ui.Menu) {
		sh.fileContextMenu(m, menu, e)
	}).Children(func() {
		fileListCell(fileRowSelectionMark(m, key))
		fileListCell(func() { fileCategoryListText(e.Category) })
		fileListCell(func() {
			ui.Text(e.Name).Style(
				style.FontSize(theme.FontBody), style.SingleLine(true),
				style.MinWidth(0), style.TextColor(style.Palette.Text),
			).Tooltip(e.Name)
		})
		fileListCell(func() {
			ui.Text(fileSizeLabel(e)).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			)
		})
		fileListCell(func() {
			ui.Text(fileTimeLabel(e.ModifiedMillis, e.ModifiedAt)).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			)
		})
		fileListCell(func() {
			ui.Text(fileEntryMarks(e)).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			)
		})
	})
}

func (sh *Shell) trashRow(m *filesModel, item app.TrashItem) {
	it := item
	key := m.trashKey(it)
	hover := ui.NewSignal(false)
	c := ui.Current()
	longPressed := false
	var cancelLongPress func()
	stopLongPress := func() {
		if cancelLongPress != nil {
			cancelLongPress()
			cancelLongPress = nil
		}
	}
	ui.OnCleanup(stopLongPress)
	ui.Row().Role(ui.RoleButton).Label(it.Name).Tooltip(it.FullPath).Style(
		style.Width(style.Fill),
		style.Height(theme.FileRowHeight),
		style.Padding(0, theme.Space3),
		style.Columns(fileListTracks()),
		style.Gap(theme.Space2),
		style.Align(style.Center),
		style.Radius(theme.RadiusSmall),
		style.Dynamic(func() style.Attr {
			if m.selected.PeekHas(key) {
				return style.Of(style.Background(theme.AccentPillBg))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover))
			}
			return style.Of(style.Background(style.Color{}))
		}),
	).OnHover(func(in bool) { hover.Set(in) }).OnPress(func(down bool) {
		if !down {
			stopLongPress()
			return
		}
		longPressed = false
		stopLongPress()
		cancelLongPress = c.After(theme.FileLongPressDuration, func() {
			cancelLongPress = nil
			longPressed = true
			if !m.selectMode.Peek() {
				m.setSelectMode(true)
			}
			m.selected.Set(key, true)
		})
	}).OnClick(func() {
		if longPressed {
			longPressed = false
			return
		}
		if m.selectMode.Peek() {
			m.selected.Toggle(key)
			return
		}
		m.setSelectMode(true)
		m.selected.Set(key, true)
	}).PopoverMenu(func(menu *ui.Menu) {
		sh.trashContextMenu(m, menu, it)
	}).Children(func() {
		fileListCell(fileRowSelectionMark(m, key))
		fileListCell(func() { fileCategoryListText(it.Category) })
		fileListCell(func() {
			ui.Text(it.Name).Style(
				style.FontSize(theme.FontBody), style.SingleLine(true),
				style.MinWidth(0), style.TextColor(style.Palette.Text),
			).Tooltip(it.FullPath)
		})
		fileListCell(func() {
			ui.Text(components.FormatBytes(it.SizeBytes)).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			)
		})
		fileListCell(func() {
			label := "--"
			if it.DeletedMillis > 0 {
				label = fileTimeLabel(it.DeletedMillis, it.DeletedAt)
			}
			ui.Text(label).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			)
		})
		fileListCell(func() {
			ui.Text(it.Parent).Style(
				style.FontSize(theme.FontCaption), style.SingleLine(true),
				style.TextColor(style.Palette.TextMuted),
			).Tooltip(it.Parent)
		})
	})
}

func (sh *Shell) fileCard(m *filesModel, entry app.FileEntry) {
	e := entry
	hover := ui.NewSignal(false)
	key := m.entryKey(e)
	isSelected := func() bool { return m.selected.PeekHas(key) }
	c := ui.Current()
	longPressed := false
	var cancelLongPress func()
	stopLongPress := func() {
		if cancelLongPress != nil {
			cancelLongPress()
			cancelLongPress = nil
		}
	}
	ui.OnCleanup(stopLongPress)
	ui.Column().Role(ui.RoleButton).Label(e.Name).Tooltip(e.Name).Style(
		style.Width(theme.FileGridCardWidth),
		style.Height(theme.FileGridCardHeight),
		style.Padding(theme.Space2),
		style.Gap(theme.Space2),
		style.Radius(theme.RadiusMedium),
		style.BorderWidth(theme.BorderWidthThin),
		style.Dynamic(func() style.Attr {
			if isSelected() {
				return style.Of(style.Background(theme.AccentPillBg), style.BorderColor(style.Palette.Accent))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover), style.BorderColor(style.Palette.Border))
			}
			return style.Of(style.Background(style.Palette.Surface), style.BorderColor(theme.CardBorder))
		}),
	).OnHover(func(in bool) { hover.Set(in) }).OnPress(func(down bool) {
		if !down {
			stopLongPress()
			return
		}
		longPressed = false
		stopLongPress()
		cancelLongPress = c.After(theme.FileLongPressDuration, func() {
			cancelLongPress = nil
			longPressed = true
			if !m.selectMode.Peek() {
				m.setSelectMode(true)
			}
			m.selected.Set(key, true)
			m.setDetail(e)
		})
	}).OnClick(func() {
		if longPressed {
			longPressed = false
			return
		}
		sh.fileHandleEntryClick(m, e)
	}).PopoverMenu(func(menu *ui.Menu) {
		sh.fileContextMenu(m, menu, e)
	}).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space1)).Children(func() {
			ui.Show(m.selectMode.Get, func() {
				ui.Show(isSelected, func() {
					ui.Box().Style(
						style.Width(theme.AlbumSelectBadgeSize), style.Height(theme.AlbumSelectBadgeSize),
						style.Radius(theme.RadiusPill), style.Background(style.Palette.Accent),
					).Draw(func(p *ui.Painter, r ui.Rect) {
						var path ui.Path
						path.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.53)
						path.LineTo(r.X+r.W*0.43, r.Y+r.H*0.70)
						path.LineTo(r.X+r.W*0.76, r.Y+r.H*0.32)
						path.Cap(ui.RoundCap)
						p.StrokePath(&path, theme.SelectCheckStrokeWidth, theme.SelectCheckColor)
					})
				}, func() {
					ui.Box().Style(
						style.Width(theme.AlbumSelectBadgeSize), style.Height(theme.AlbumSelectBadgeSize),
						style.Radius(theme.RadiusPill), style.BorderWidth(theme.BorderWidthThin), style.BorderColor(style.Palette.TextMuted),
					)
				})
			})
			ui.Text(fileCategoryBadgeLabel(e.Category)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Grow(1))
			ui.Show(func() bool { return e.Favorite }, func() {
				ui.Text("收藏").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
		})
		ui.Text(e.Name).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.SingleLine(true), style.TextColor(style.Palette.Text)).Tooltip(e.Name)
		ui.Box().Style(style.Grow(1))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			ui.Text(fileSizeLabel(e)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Grow(1))
			ui.Text(fileTimeLabel(e.ModifiedMillis, e.ModifiedAt)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
}
