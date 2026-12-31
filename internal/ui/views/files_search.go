package views

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

var (
	fileSourceLabels     = []string{"文件", "收藏", "最近"}
	fileSearchTypeLabels = []string{"全部", "照片", "视频", "文档", "音频", "其他"}
)

func fileSourceLabel(mode string) string {
	switch mode {
	case "favorite":
		return "收藏"
	case "recent":
		return "最近"
	default:
		return "文件"
	}
}

func fileSourceFromLabel(label string) string {
	switch label {
	case "收藏":
		return "favorite"
	case "最近":
		return "recent"
	default:
		return "files"
	}
}

func fileSearchTypeLabel(fileType string) string {
	switch fileType {
	case app.FileSearchTypePhoto:
		return "照片"
	case app.FileSearchTypeVideo:
		return "视频"
	case app.FileSearchTypeDocument:
		return "文档"
	case app.FileSearchTypeAudio:
		return "音频"
	case app.FileSearchTypeOther:
		return "其他"
	default:
		return "全部"
	}
}

func fileSearchTypeFromLabel(label string) string {
	switch label {
	case "照片":
		return app.FileSearchTypePhoto
	case "视频":
		return app.FileSearchTypeVideo
	case "文档":
		return app.FileSearchTypeDocument
	case "音频":
		return app.FileSearchTypeAudio
	case "其他":
		return app.FileSearchTypeOther
	default:
		return app.FileSearchTypeAll
	}
}

func (m *filesModel) setSourceMode(mode string) {
	switch mode {
	case "favorite", "recent", "trash":
	default:
		mode = "files"
	}
	m.sourceModeSig.Set(mode)
	isTrash := mode == "trash"
	m.trashModeSig.Set(isTrash)
	m.searchActiveSig.Set(false)
	m.searchApplied.Set("")
	m.setSelectMode(false)
	m.clearDetail()
	m.updateNavState()
	if isTrash {
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
	} else {
		m.beginLoad()
		m.requestReload()
	}
}

func (m *filesModel) startSearch() {
	m.searchApplied.Set(strings.TrimSpace(m.searchInput.Peek()))
	m.searchActiveSig.Set(true)
	m.sourceModeSig.Set("files")
	m.trashModeSig.Set(false)
	m.setSelectMode(false)
	m.clearDetail()
	m.updateNavState()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) exitSearch() {
	m.searchActiveSig.Set(false)
	m.searchApplied.Set("")
	m.searchInput.Set("")
	m.sourceModeSig.Set("files")
	m.trashModeSig.Set(false)
	m.updateNavState()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) reloadCurrentView() {
	if m.trashModeSig.Peek() {
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
		return
	}
	m.beginLoad()
	m.requestReload()
}

func (sh *Shell) fileSubmitSearch(m *filesModel, svc app.FileService) {
	if svc == nil {
		return
	}
	if strings.TrimSpace(m.searchInput.Peek()) == "" {
		components.Toast("请输入要搜索的文件名关键字")
		return
	}
	m.startSearch()
}

func (sh *Shell) filesSearchStrip(m *filesModel, svc app.FileService) {
	components.PageGrid(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 6, RowStart: 1, RowSpan: 1}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.MinWidth(0)).Children(func() {
				input := ui.TextInput(m.searchInput)
				input.Placeholder("输入文件名关键字搜索")
				input.Label("搜索文件输入框")
				input.OnSubmit(func() { sh.fileSubmitSearch(m, svc) })
				input.Style(
					style.Width(style.Fill), style.Basis(0), style.Grow(1), style.MinWidth(0),
					style.Height(theme.ControlHeight),
					style.Padding(theme.Space2, theme.Space3),
					style.Radius(theme.RadiusSmall),
					style.BorderWidth(theme.BorderWidthThin),
					style.BorderColor(theme.CardBorder),
					style.Background(theme.ThumbPlaceholder),
					style.FontSize(theme.FontLabel),
				)
				components.SoftButton("搜索", func() { sh.fileSubmitSearch(m, svc) })
				ui.Show(m.searchActiveSig.Get, func() {
					components.SecondaryButton("退出搜索", m.exitSearch)
				})
			})
		})
		components.GridCell(components.GridPlace{ColStart: 7, ColSpan: 6, RowStart: 1, RowSpan: 1}, func() {
			sourceSelected := ui.NewSignal(fileSourceLabel(m.sourceModeSig.Peek()))
			ui.Watch(m.sourceModeSig.Get, func(mode string, _ string) {
				sourceSelected.Set(fileSourceLabel(mode))
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				components.FilterPill("仅当前目录", m.searchScopeCurSig.Get, func() {
					m.searchScopeCurSig.Set(!m.searchScopeCurSig.Peek())
					if m.searchActiveSig.Peek() {
						m.reloadCurrentView()
					}
				})
				components.Segments("文件来源", fileSourceLabels, sourceSelected, func() {
					m.setSourceMode(fileSourceFromLabel(sourceSelected.Peek()))
				})
				ui.Show(func() bool { return m.sourceModeSig.Get() == "recent" }, func() {
					components.DangerButton("清空打开记录", func() { m.clearOpenHistoryOpen.Set(true) })
				})
			})
		})
	})
	ui.Show(m.searchActiveSig.Get, func() {
		components.PageGrid(func() {
			components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 5, RowStart: 1, RowSpan: 1}, func() {
				typeSelected := ui.NewSignal(fileSearchTypeLabel(m.searchTypeSig.Peek()))
				ui.Watch(m.searchTypeSig.Get, func(t string, _ string) {
					typeSelected.Set(fileSearchTypeLabel(t))
				})
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
					components.Segments("搜索类型", fileSearchTypeLabels, typeSelected, func() {
						next := fileSearchTypeFromLabel(typeSelected.Peek())
						if m.searchTypeSig.Peek() != next {
							m.searchTypeSig.Set(next)
							m.reloadCurrentView()
						}
					})
				})
			})
			components.GridCell(components.GridPlace{ColStart: 6, ColSpan: 7, RowStart: 1, RowSpan: 1}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
					ui.Dynamic(func() {
						keywords := m.searchHistorySig.Get()
						if len(keywords) == 0 {
							return
						}
						ui.Text("搜索历史").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
						if len(keywords) > 5 {
							keywords = keywords[:5]
						}
						for _, kw := range keywords {
							keyword := kw
							components.FilterPill(keyword, func() bool { return m.searchInput.Get() == keyword }, func() {
								m.searchInput.Set(keyword)
								m.startSearch()
							})
						}
						components.SecondaryButton("清空搜索历史", func() { sh.fileClearSearchHistory(m, svc) })
					})
				})
			})
		})
	})
}

func (sh *Shell) fileClearSearchHistory(m *filesModel, svc app.FileService) {
	if svc == nil {
		return
	}
	sh.runFileAction("清空搜索历史", func(ctx context.Context) error {
		return svc.ClearSearchHistory(ctx)
	}, func() {
		m.searchHistorySig.Set([]string{})
		m.searchHistoryTick.Update(func(n int) int { return n + 1 })
	})
}

func (sh *Shell) fileSetFavorite(m *filesModel, targets []app.FileEntry, favorite bool) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	svc := sh.fileService
	if svc == nil || len(targets) == 0 {
		return
	}
	paths := make([]string, 0, len(targets))
	for _, entry := range targets {
		paths = append(paths, entry.Path)
	}
	label := "添加收藏"
	if !favorite {
		label = "取消收藏"
	}
	sh.runFileAction(label, func(ctx context.Context) error {
		return svc.SetFavorite(ctx, paths, favorite)
	}, func() {
		if !favorite && m.sourceModeSig.Peek() == "favorite" {
			removed := map[string]bool{}
			for _, p := range paths {
				removed[p] = true
			}
			kept := make([]app.FileEntry, 0, len(m.entries))
			for _, entry := range m.entries {
				if !removed[entry.Path] {
					kept = append(kept, entry)
				}
			}
			m.entries = kept
			m.entriesSig.Set(append([]app.FileEntry(nil), kept...))
		} else {
			for i := range m.entries {
				for _, p := range paths {
					if m.entries[i].Path == p {
						m.entries[i].Favorite = favorite
					}
				}
			}
			m.entriesSig.Set(append([]app.FileEntry(nil), m.entries...))
		}
		detail := m.detailSig.Peek()
		for _, p := range paths {
			if detail.Entry.Path == p {
				detail.Entry.Favorite = favorite
				m.detailEntry.Favorite = favorite
				m.detailSig.Set(detail)
				break
			}
		}
	})
}

func (sh *Shell) fileDeleteOpenHistory(m *filesModel, targets []app.FileEntry) {
	svc := sh.fileService
	if svc == nil || len(targets) == 0 {
		return
	}
	paths := make([]string, 0, len(targets))
	for _, entry := range targets {
		paths = append(paths, entry.Path)
	}
	sh.runFileAction("移除打开记录", func(ctx context.Context) error {
		return svc.DeleteOpenHistory(ctx, paths)
	}, func() {
		m.refresh()
	})
}

func (sh *Shell) fileClearOpenHistory(m *filesModel, svc app.FileService) {
	m.clearOpenHistoryOpen.Set(false)
	if svc == nil {
		return
	}
	entries := append([]app.FileEntry(nil), m.entries...)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	if len(paths) == 0 {
		components.Toast("当前没有可清空的最近打开记录")
		return
	}
	sh.runFileAction("清空最近打开记录", func(ctx context.Context) error {
		return svc.DeleteOpenHistory(ctx, paths)
	}, func() {
		m.entries = nil
		m.entriesSig.Set([]app.FileEntry{})
		m.refresh()
	})
}
