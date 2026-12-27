package views

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func selectionCheckMark(selected func() bool) ui.Element {
	return ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Show(selected, func() {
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

func fileRowLeadCell(m *filesModel, key, category string) ui.Element {
	return fileListCell(func() {
		ui.Show(m.selectMode.Get, func() {
			selectionCheckMark(func() bool { return m.selected.Has(key) })
		}, func() {
			components.Icon(fileCategoryIconName(category), theme.FileIconSize).Style(
				style.TextColor(func() style.Color {
					if category == "folder" {
						return style.Palette.Accent
					}
					return style.Palette.TextMuted
				}),
			)
		})
	})
}

func (sh *Shell) fileRow(m *filesModel, entry app.FileEntry) {
	e := entry
	hover := ui.NewSignal(false)
	key := m.entryKey(e)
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
	highlighted := func() bool {
		if m.selectMode.Get() {
			return m.selected.Has(key)
		}
		return m.detailSig.Get().Entry.Path == e.Path
	}
	var rowEl ui.Element
	rowEl = ui.Row().Role(ui.RoleButton).Label(e.Name).Tooltip(e.Name).Style(
		style.Width(style.Fill),
		style.Height(theme.FileRowHeight),
		style.Padding(0, theme.Space3),
		style.Columns(fileListTracks(false)),
		style.Gap(theme.Space2),
		style.Align(style.Center),
		style.Radius(theme.RadiusSmall),
		style.Dynamic(func() style.Attr {
			if highlighted() {
				return style.Of(style.Background(theme.AccentPillBg))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover))
			}
			return style.Of(style.Background(style.Transparent))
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
		sh.fileHandleEntryClick(m, e)
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && isImageFileEntry(e) && !m.selectMode.Peek() {
			sh.openFileImageViewer(m, e)
		}
	}).PopoverMenu(func(menu *ui.Menu) {
		sh.fileContextMenu(m, menu, e)
	}).Children(func() {
		fileRowLeadCell(m, key, e.Category)
		fileListCell(func() {
			ui.Text(e.Name).Style(
				style.FontSize(theme.FontBody), style.SingleLine(true),
				style.MinWidth(0), style.TextColor(style.Palette.Text),
				style.Dynamic(func() style.Attr {
					if e.IsDir || highlighted() {
						return theme.EmphasisWeight(style.Bold)
					}
					return style.Of()
				}),
			).Tooltip(e.Name)
		})
		fileListCell(func() {
			ui.Text(fileSizeLabel(e)).Style(style.FontSize(theme.FontLabel), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		fileListCell(func() {
			ui.Text(fileTimeLabel(e.ModifiedMillis, e.ModifiedAt)).Style(style.FontSize(theme.FontLabel), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		fileListCell(func() {
			ui.Text(fileEntryMarks(e)).Style(style.FontSize(theme.FontCaption), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
	})
	ui.Watch(func() string { return m.revealPathSig.Get() }, func(p, _ string) {
		if p != "" && p == e.Path {
			rowEl.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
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
		style.Columns(fileListTracks(true)),
		style.Gap(theme.Space2),
		style.Align(style.Center),
		style.Radius(theme.RadiusSmall),
		style.Dynamic(func() style.Attr {
			if m.selected.Has(key) {
				return style.Of(style.Background(theme.AccentPillBg))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover))
			}
			return style.Of(style.Background(style.Transparent))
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
		fileRowLeadCell(m, key, it.Category)
		fileListCell(func() {
			ui.Text(it.Name).Style(style.FontSize(theme.FontBody), style.SingleLine(true), style.MinWidth(0), style.TextColor(style.Palette.Text)).Tooltip(it.Name)
		})
		fileListCell(func() {
			ui.Text(components.FormatBytes(it.SizeBytes)).Style(style.FontSize(theme.FontLabel), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		fileListCell(func() {
			label := "--"
			if it.DeletedMillis > 0 {
				label = fileTimeLabel(it.DeletedMillis, it.DeletedAt)
			}
			ui.Text(label).Style(style.FontSize(theme.FontLabel), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		fileListCell(func() {
			ui.Text(it.Parent).Style(style.FontSize(theme.FontCaption), style.SingleLine(true), style.TextColor(style.Palette.TextMuted)).Tooltip(it.Parent)
		})
	})
}

func (sh *Shell) fileCard(m *filesModel, entry app.FileEntry) {
	e := entry
	hover := ui.NewSignal(false)
	key := m.entryKey(e)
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
	highlighted := func() bool {
		if m.selectMode.Get() {
			return m.selected.Has(key)
		}
		return m.detailSig.Get().Entry.Path == e.Path
	}
	var cardEl ui.Element
	cardEl = ui.Column().Role(ui.RoleButton).Label(e.Name).Tooltip(e.Name).Style(
		style.Width(theme.FileGridCardMinWidth),
		style.Basis(theme.FileGridCardMinWidth),
		style.MinWidth(theme.FileGridCardMinWidth),
		style.MaxWidth(theme.FileGridCardMaxWidth),
		style.Grow(1),
		style.Height(theme.FileGridCardHeight),
		style.Padding(theme.Space3),
		style.Gap(theme.Space1),
		style.Radius(theme.RadiusMedium),
		style.BorderWidth(theme.BorderWidthThin),
		style.Dynamic(func() style.Attr {
			if highlighted() {
				return style.Of(style.Background(theme.AccentPillBg), style.BorderColor(style.Palette.Accent))
			}
			if hover.Get() {
				return style.Of(style.Background(style.Palette.SurfaceHover), style.BorderColor(theme.CardBorder))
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
		})
	}).OnClick(func() {
		if longPressed {
			longPressed = false
			return
		}
		sh.fileHandleEntryClick(m, e)
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && isImageFileEntry(e) && !m.selectMode.Peek() {
			sh.openFileImageViewer(m, e)
		}
	}).PopoverMenu(func(menu *ui.Menu) {
		sh.fileContextMenu(m, menu, e)
	}).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(theme.AlbumSelectBadgeSize), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			ui.Show(m.selectMode.Get, func() {
				selectionCheckMark(func() bool { return m.selected.Has(key) }).Style(style.Width(theme.AlbumSelectBadgeSize), style.Height(theme.AlbumSelectBadgeSize))
			}, func() {})
			ui.Text(fileCategoryBadgeLabel(e.Category)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.TextAlign(style.End))
		})
		ui.Box().Style(
			style.Width(style.Fill), style.Height(theme.FileGridCoverHeight),
			style.Radius(theme.RadiusSmall), style.Background(theme.ThumbPlaceholder),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			components.Icon(fileCategoryIconName(e.Category), theme.FileIconSize+theme.Space2).Style(
				style.TextColor(func() style.Color {
					if e.Category == "folder" {
						return style.Palette.Accent
					}
					return style.Palette.TextMuted
				}),
			)
		})
		ui.Text(e.Name).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.SingleLine(true), style.TextColor(style.Palette.Text)).Tooltip(e.Name)
		ui.Box().Style(style.Grow(1))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			ui.Text(fileSizeLabel(e)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Grow(1))
			ui.Text(fileDateLabel(e.ModifiedMillis, e.ModifiedAt)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
	ui.Watch(func() string { return m.revealPathSig.Get() }, func(p, _ string) {
		if p != "" && p == e.Path {
			cardEl.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}
