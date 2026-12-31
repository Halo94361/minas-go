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

type filesRootsResult struct {
	Roots   []app.FileRoot
	ErrText string
}

type filesMainKey struct {
	Path         string
	OrderBy      string
	Desc         bool
	ShowDot      bool
	Reload       int
	Trash        bool
	TrashTick    int
	TrashMode    bool
	HasRoots     bool
	Source       string
	SearchActive bool
	Keyword      string
	SearchType   string
	ScopeCurrent bool
}

type filesMainResult struct {
	Wait         bool
	Trash        bool
	Path         string
	Entries      []app.FileEntry
	TrashEntries []app.TrashItem
	NextToken    string
	HasMore      bool
	TotalSize    uint64
	ErrText      string
	Source       string
	SearchActive bool
	Keyword      string
	SearchType   string
}

type filesMoreResult struct {
	Seq          int64
	Trash        bool
	Path         string
	Entries      []app.FileEntry
	TrashEntries []app.TrashItem
	NextToken    string
	HasMore      bool
	ErrText      string
	Source       string
	SearchActive bool
}

type searchHistoryResult struct {
	Keywords []string
	ErrText  string
}

type filesDetailResult struct {
	Target  string
	Detail  app.FileDetail
	ErrText string
}

type filesPreviewResult struct {
	Target    string
	Kind      string
	Text      string
	Truncated bool
	MimeType  string
	Bitmap    *ui.Bitmap
	ErrText   string
}

func (sh *Shell) ensureFilesModel() *filesModel {
	if sh.filesModel == nil {
		sh.filesModel = newFilesModel()
	}
	return sh.filesModel
}

func (sh *Shell) files() {
	svc := sh.fileService
	if svc == nil {
		components.ErrorState("文件服务未初始化", "文件管理后端接口未接入", "请检查程序启动配置", nil)
		return
	}
	m := sh.ensureFilesModel()
	c := ui.Current()

	rootsAsync := ui.NewAsync(m.rootsReq.Get, func(ctx context.Context, _ int) (filesRootsResult, error) {
		roots, err := svc.Roots(ctx)
		if err != nil {
			return filesRootsResult{ErrText: err.Error()}, nil
		}
		return filesRootsResult{Roots: roots}, nil
	})
	ui.WatchFunc(func() filesRootsResult { return rootsAsync.Get() }, func(res filesRootsResult, _ filesRootsResult) {
		if res.ErrText != "" {
			m.rootsState = fileRootsState{ErrText: res.ErrText}
			m.rootsSig.Set(m.rootsState)
			return
		}
		m.roots = res.Roots
		m.rootsState = fileRootsState{Ready: true, Roots: res.Roots}
		m.rootsSig.Set(m.rootsState)
		if len(res.Roots) == 0 {
			return
		}
		if m.path == "" {
			m.path = res.Roots[0].Path
			m.pathSig.Set(m.path)
			m.beginLoad()
			m.updateNavState()
			m.requestReload()
			return
		}
		if _, ok := m.rootForPath(m.path); !ok {
			m.path = res.Roots[0].Path
			m.pathSig.Set(m.path)
			m.beginLoad()
			m.updateNavState()
			m.requestReload()
		}
	}, nil)

	mainAsync := ui.NewAsync(func() filesMainKey {
		return filesMainKey{
			Path:         m.pathSig.Get(),
			OrderBy:      m.orderBySig.Get(),
			Desc:         m.descSig.Get(),
			ShowDot:      m.showDotSig.Get(),
			Reload:       m.reloadTick.Get(),
			Trash:        m.trashModeSig.Get(),
			TrashTick:    m.trashTick.Get(),
			TrashMode:    m.trashModeSig.Get(),
			HasRoots:     m.rootsSig.Get().Ready,
			Source:       m.sourceModeSig.Get(),
			SearchActive: m.searchActiveSig.Get(),
			Keyword:      m.searchApplied.Get(),
			SearchType:   m.searchTypeSig.Get(),
			ScopeCurrent: m.searchScopeCurSig.Get(),
		}
	}, func(ctx context.Context, key filesMainKey) (filesMainResult, error) {
		base := filesMainResult{Path: key.Path, Source: key.Source, SearchActive: key.SearchActive, Keyword: key.Keyword, SearchType: key.SearchType}
		if key.Trash {
			if key.TrashTick == 0 {
				return filesMainResult{Wait: true, Trash: true}, nil
			}
			page, err := svc.TrashFiles(ctx, app.FileTrashQuery{PageSize: theme.FileTrashPageSize})
			if err != nil {
				return filesMainResult{Trash: true, ErrText: err.Error()}, nil
			}
			return filesMainResult{
				Trash: true, TrashEntries: page.Entries, NextToken: page.NextToken,
				HasMore: page.HasMore, TotalSize: page.TotalSize,
			}, nil
		}
		if key.Source == "recent" {
			entries, err := svc.OpenHistory(ctx)
			if err != nil {
				base.ErrText = err.Error()
				return base, nil
			}
			base.Entries = entries
			base.TotalSize = uint64(len(entries))
			return base, nil
		}
		if key.Source == "favorite" {
			page, err := svc.Favorites(ctx, app.FileQuery{
				OrderBy: key.OrderBy, Desc: key.Desc, PageSize: theme.FileListPageSize,
			})
			if err != nil {
				base.ErrText = err.Error()
				return base, nil
			}
			base.Entries, base.NextToken, base.HasMore, base.TotalSize = page.Entries, page.NextToken, page.HasMore, page.TotalSize
			return base, nil
		}
		if key.SearchActive {
			if key.ScopeCurrent && (key.Path == "" || !key.HasRoots) {
				return filesMainResult{Wait: true}, nil
			}
			page, err := svc.Search(ctx, app.FileSearchQuery{
				Type: key.SearchType, Keyword: key.Keyword, Parent: key.Path,
				ScopeCurrent: key.ScopeCurrent, OrderBy: key.OrderBy, Desc: key.Desc, PageSize: theme.FileListPageSize,
			})
			if err != nil {
				base.ErrText = err.Error()
				return base, nil
			}
			base.Entries, base.NextToken, base.HasMore, base.TotalSize = page.Entries, page.NextToken, page.HasMore, page.TotalSize
			return base, nil
		}
		if key.Path == "" || !key.HasRoots {
			return filesMainResult{Wait: true}, nil
		}
		page, err := svc.List(ctx, app.FileQuery{
			Parent:       key.Path,
			OrderBy:      key.OrderBy,
			Desc:         key.Desc,
			ShowDotfiles: key.ShowDot,
			PageSize:     theme.FileListPageSize,
		})
		if err != nil {
			base.ErrText = err.Error()
			return base, nil
		}
		base.Entries, base.NextToken, base.HasMore, base.TotalSize = page.Entries, page.NextToken, page.HasMore, page.TotalSize
		return base, nil
	})
	ui.WatchFunc(func() filesMainResult { return mainAsync.Get() }, func(res filesMainResult, _ filesMainResult) {
		if res.Wait {
			return
		}
		if res.Trash {
			if !m.trashModeSig.Peek() {
				return
			}
			m.trash = append([]app.TrashItem(nil), res.TrashEntries...)
			m.trashSig.Set(m.trash)
			m.trashMet = fileListMeta{
				Ready: true, HasMore: res.HasMore, Token: res.NextToken,
				Total: res.TotalSize, ErrText: res.ErrText, Trash: true, LoadedAt: time.Now(),
			}
			m.trashMetaSig.Set(m.trashMet)
			return
		}
		if m.trashModeSig.Peek() || res.Path != m.path ||
			res.Source != m.sourceModeSig.Peek() || res.SearchActive != m.searchActiveSig.Peek() ||
			res.Keyword != m.searchApplied.Peek() || res.SearchType != m.searchTypeSig.Peek() {
			return
		}
		m.entries = append([]app.FileEntry(nil), res.Entries...)
		m.entriesSig.Set(m.entries)
		m.meta = fileListMeta{
			Ready: true, HasMore: res.HasMore, Token: res.NextToken,
			Total: res.TotalSize, ErrText: res.ErrText, LoadedAt: time.Now(),
		}
		m.metaSig.Set(m.meta)
		sh.syncFileSelectionWithEntries(m)
		if res.SearchActive && res.ErrText == "" {
			m.searchHistoryTick.Update(func(n int) int { return n + 1 })
		}
	}, nil)

	historyAsync := ui.NewAsync(m.searchHistoryTick.Get, func(ctx context.Context, tick int) (searchHistoryResult, error) {
		if tick == 0 {
			return searchHistoryResult{}, nil
		}
		keywords, err := svc.SearchHistory(ctx)
		if err != nil {
			return searchHistoryResult{ErrText: err.Error()}, nil
		}
		return searchHistoryResult{Keywords: keywords}, nil
	})
	ui.WatchFunc(func() searchHistoryResult { return historyAsync.Get() }, func(res searchHistoryResult, _ searchHistoryResult) {
		if res.ErrText != "" {
			return
		}
		m.searchHistorySig.Set(append([]string{}, res.Keywords...))
	}, nil)

	moreAsync := ui.NewAsync(func() fileMoreRequest { return m.moreReq.Get() }, func(ctx context.Context, req fileMoreRequest) (filesMoreResult, error) {
		if req.Seq == 0 {
			return filesMoreResult{}, nil
		}
		if req.Trash {
			page, err := svc.TrashFiles(ctx, app.FileTrashQuery{Token: req.TrashToken, PageSize: theme.FileTrashPageSize})
			if err != nil {
				return filesMoreResult{Seq: req.Seq, Trash: true, ErrText: err.Error()}, nil
			}
			return filesMoreResult{
				Seq: req.Seq, Trash: true, TrashEntries: page.Entries,
				NextToken: page.NextToken, HasMore: page.HasMore,
			}, nil
		}
		out := filesMoreResult{Seq: req.Seq, Path: req.Path, Source: req.Source, SearchActive: req.SearchActive}
		query := app.FileQuery{
			Parent: req.Path, Token: req.Token, OrderBy: req.OrderBy, Desc: req.Desc,
			ShowDotfiles: req.ShowDot, PageSize: theme.FileListPageSize,
		}
		var page app.FilePage
		var err error
		switch {
		case req.Source == "favorite":
			page, err = svc.Favorites(ctx, query)
		case req.SearchActive:
			page, err = svc.Search(ctx, app.FileSearchQuery{
				Type: req.SearchType, Keyword: req.Keyword, Parent: req.Path,
				ScopeCurrent: req.ScopeCurrent, Token: req.Token, OrderBy: req.OrderBy, Desc: req.Desc, PageSize: theme.FileListPageSize,
			})
		default:
			page, err = svc.List(ctx, query)
		}
		if err != nil {
			out.ErrText = err.Error()
			return out, nil
		}
		out.Entries, out.NextToken, out.HasMore = page.Entries, page.NextToken, page.HasMore
		return out, nil
	})
	ui.WatchFunc(func() filesMoreResult { return moreAsync.Get() }, func(res filesMoreResult, _ filesMoreResult) {
		if res.Seq == 0 {
			return
		}
		if res.Trash {
			if !m.trashModeSig.Peek() {
				return
			}
			if res.ErrText != "" {
				m.trashMet.Loading = false
				m.trashMet.ErrText = res.ErrText
				m.trashMetaSig.Set(m.trashMet)
				components.Toast("加载更多回收站条目失败：" + res.ErrText)
				return
			}
			m.trash = append(m.trash, res.TrashEntries...)
			m.trashSig.Set(append([]app.TrashItem(nil), m.trash...))
			m.trashMet.Loading = false
			m.trashMet.HasMore = res.HasMore
			m.trashMet.Token = res.NextToken
			m.trashMetaSig.Set(m.trashMet)
			return
		}
		if m.trashModeSig.Peek() || res.Path != m.path ||
			res.Source != m.sourceModeSig.Peek() || res.SearchActive != m.searchActiveSig.Peek() {
			return
		}
		if res.ErrText != "" {
			m.meta.Loading = false
			m.meta.ErrText = res.ErrText
			m.metaSig.Set(m.meta)
			components.Toast("加载更多文件失败：" + res.ErrText)
			return
		}
		m.entries = append(m.entries, res.Entries...)
		m.entriesSig.Set(append([]app.FileEntry(nil), m.entries...))
		m.meta.Loading = false
		m.meta.HasMore = res.HasMore
		m.meta.Token = res.NextToken
		m.metaSig.Set(m.meta)
	}, func(a, b filesMoreResult) bool { return a.Seq == b.Seq })

	detailAsync := ui.NewAsync(m.detailTargetSig.Get, func(ctx context.Context, target string) (filesDetailResult, error) {
		if target == "" {
			return filesDetailResult{}, nil
		}
		detail, err := svc.Detail(ctx, target)
		if err != nil {
			return filesDetailResult{Target: target, ErrText: err.Error()}, nil
		}
		return filesDetailResult{Target: target, Detail: detail}, nil
	})
	ui.WatchFunc(func() filesDetailResult { return detailAsync.Get() }, func(res filesDetailResult, _ filesDetailResult) {
		if res.Target == "" || res.Target != m.detailTargetSig.Peek() {
			return
		}
		if res.ErrText != "" {
			m.detailSig.Update(func(current fileDetailState) fileDetailState {
				current.Target = res.Target
				current.Loading = false
				current.ErrText = res.ErrText
				return current
			})
			return
		}
		m.detailSig.Update(func(current fileDetailState) fileDetailState {
			entry := current.Entry
			if entry.Path == "" {
				entry = m.detailEntry
			}
			return fileDetailState{Target: res.Target, Loading: false, Entry: entry, Detail: res.Detail}
		})
	}, func(a, b filesDetailResult) bool {
		return a.Target == b.Target && a.ErrText == b.ErrText && a.Detail.Path == b.Detail.Path && a.Detail.ModifiedMillis == b.Detail.ModifiedMillis && a.Detail.SizeBytes == b.Detail.SizeBytes
	})

	previewAsync := ui.NewAsync(m.previewTarget.Get, func(ctx context.Context, target string) (filesPreviewResult, error) {
		if target == "" {
			return filesPreviewResult{}, nil
		}
		preview, err := svc.Preview(ctx, target)
		if err != nil {
			return filesPreviewResult{Target: target, ErrText: err.Error()}, nil
		}
		result := filesPreviewResult{
			Target: target, Kind: preview.Kind, Text: preview.Text,
			Truncated: preview.Truncated, MimeType: preview.MimeType,
		}
		if preview.Kind == "image" && len(preview.Data) > 0 {
			bm, decErr := ui.DecodeBitmapScaled(preview.Data, theme.AlbumDecodeMaxSide*4)
			if decErr != nil {
				result.ErrText = "图片解码失败: " + decErr.Error()
				result.Kind = "unsupported"
			} else {
				result.Bitmap = bm
			}
		}
		return result, nil
	})
	ui.WatchFunc(func() filesPreviewResult { return previewAsync.Get() }, func(res filesPreviewResult, _ filesPreviewResult) {
		if res.Target == "" || res.Target != m.previewTarget.Peek() {
			return
		}
		if res.ErrText != "" {
			m.previewTextSig.Set("")
			m.previewSig.Update(func(current filePreviewState) filePreviewState {
				return filePreviewState{Target: res.Target, ErrText: res.ErrText}
			})
			return
		}
		m.previewTextSig.Set(res.Text)
		m.previewSig.Update(func(current filePreviewState) filePreviewState {
			return filePreviewState{
				Target: res.Target, Kind: res.Kind, Text: res.Text, Truncated: res.Truncated,
				MimeType: res.MimeType, Bitmap: res.Bitmap,
			}
		})
	}, func(a, b filesPreviewResult) bool {
		return a.Target == b.Target && a.Kind == b.Kind && a.Text == b.Text && a.Bitmap == b.Bitmap && a.ErrText == b.ErrText
	})

	ui.Shortcut(0, ui.KeyEscape, func() {
		if m.selectMode.Peek() {
			m.setSelectMode(false)
		}
	})
	for _, key := range []ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight} {
		k := key
		ui.Shortcut(0, k, func() { m.moveSelectionByKey(k) })
	}

	_ = c
	focusedInitialList := false
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.MinWidth(0),
		style.Overflow(style.Clip),
	).OnFileDrop(func(paths []string) { sh.fileDropUpload(m, paths) }).OnFileDragOver(func(over bool) {
		m.dropHoverSig.Set(over)
	}).Children(func() {
		ui.Show(func() bool { return !m.rootsSig.Get().Ready }, func() {
			ui.Show(func() bool { return m.rootsSig.Get().ErrText != "" }, func() {
				errText := m.rootsSig.Peek().ErrText
				components.ErrorState("无法读取存储目录", errText, "确认设备在线、证书有效，并检查存储池配置。", func() {
					m.requestRoots()
				})
			}, func() {
				components.LoadingState("正在读取存储目录", "通过局域网接口获取存储根目录")
			})
		}, func() {
			components.PageFill(func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 1, RowSpan: 1}, func() {
					sh.filesToolbar(m, svc)
				})
				components.GridCellDynamic(func() components.GridPlace {
					span := theme.PageGridColumns
					if m.detailPanelVisible() {
						span = theme.FileMainSpan
					}
					return components.GridPlace{ColStart: 1, ColSpan: span, RowStart: 2, RowSpan: 1}
				}, func() {
					components.Panel(func() {
						ui.Show(m.dropHoverSig.Get, func() {
							ui.Box().Style(
								style.Width(style.Fill), style.NoShrink(true),
								style.Padding(theme.Space2, theme.Space3),
								style.Radius(theme.RadiusSmall), style.Background(theme.AccentPillBg),
							).Children(func() {
								ui.Text("松开鼠标上传文件到当前目录").Style(style.FontSize(theme.FontLabel), style.TextColor(theme.AccentPillText))
							})
						})
						ui.Show(func() bool { return m.trashModeSig.Get() || !m.viewGridSig.Get() }, func() {
							filesListHeaderRow(m)
						})
						listBox := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Focusable().Label("文件列表").OnKey(func(ev ui.KeyEvent) bool {
							if ev.Mods != 0 || m.trashModeSig.Peek() {
								return false
							}
							switch ev.Key {
							case ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight:
								m.moveSelectionByKey(ev.Key)
								return true
							}
							return false
						})
						ui.Effect(func() {
							if !focusedInitialList {
								focusedInitialList = true
								listBox.Focus()
							}
						})
						listBox.Children(func() {
							ui.Show(m.trashModeSig.Get, func() {
								sh.filesTrashContent(m)
							}, func() {
								sh.filesBrowseContent(m)
							})
						})
					}, sh.cardGlassOptions()...).Style(style.Height(style.Fill), style.MinHeight(0))
				})
				ui.Show(m.detailPanelVisible, func() {
					components.GridCell(components.GridPlace{ColStart: theme.FileMainSpan + 1, ColSpan: theme.FileDetailSpan, RowStart: 2, RowSpan: 1}, func() {
						sh.filesDetailPanel(m)
					})
				})
			})
		})
	})
	sh.filesDialogs(m, svc)
}

func (sh *Shell) filesBrowseContent(m *filesModel) {
	ui.Show(func() bool { return m.metaSig.Get().ErrText != "" }, func() {
		errText := m.metaSig.Peek().ErrText
		components.ErrorState("无法读取目录", errText, "确认设备在线，并检查目录是否存在。", func() { m.refresh() })
	}, func() {
		ui.Show(func() bool { return !m.metaSig.Get().Ready }, func() {
			components.LoadingState("正在读取目录", "通过局域网读取文件列表")
		}, func() {
			ui.Show(func() bool { meta := m.metaSig.Get(); return len(m.entriesSig.Get()) == 0 && !meta.Loading }, func() {
				components.EmptyState("当前目录为空", "可以新建文件夹或上传文件。")
			}, func() {
				ui.Show(m.viewGridSig.Get, func() {
					sh.filesGridView(m)
				}, func() {
					sh.filesListView(m)
				})
			})
		})
	})
}

func (sh *Shell) filesContentLoader(m *filesModel, trash bool) {
	ui.Column().Style(style.Align(style.Center), style.Gap(theme.Space2), style.Padding(theme.Space3)).Children(func() {
		if trash {
			ui.Show(func() bool { return m.trashMet.Loading }, func() {
				ui.Text("正在加载更多…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
			components.SoftButton("加载更多", func() { m.startLoadMoreTrash() }).Disabled(func() bool { return m.trashMet.Loading || !m.trashMet.HasMore })
		} else {
			ui.Show(func() bool { return m.meta.Loading }, func() {
				ui.Text("正在加载更多…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
			components.SoftButton("加载更多", func() { m.startLoadMore() }).Disabled(func() bool { return m.meta.Loading || !m.meta.HasMore })
		}
	})
}

func (sh *Shell) filesListView(m *filesModel) {
	ui.ScrollView().Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Padding(theme.Space1, 0), style.Gap(theme.Space1),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
			ui.For(func() []app.FileEntry {
				return m.entriesSig.Get()
			}, func(entry app.FileEntry) string { return entry.Path }, func(entry app.FileEntry) {
				sh.fileRow(m, entry)
			})
			ui.Show(func() bool { return m.metaSig.Get().HasMore }, func() { sh.filesContentLoader(m, false) })
		})
	})
}

func (sh *Shell) filesGridView(m *filesModel) {
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(theme.Space1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
			gridRow := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space2))
			gridSize := gridRow.Size()
			ui.WatchFunc(func() float32 { return gridSize.Get().Width }, func(w float32, _ float32) {
				if w > 0 {
					m.gridWidthSig.Set(w)
				}
			}, nil)
			gridRow.Children(func() {
				ui.For(func() []app.FileEntry {
					return m.entriesSig.Get()
				}, func(entry app.FileEntry) string { return entry.Path }, func(entry app.FileEntry) {
					sh.fileCard(m, entry)
				})
			})
			ui.Show(func() bool { return m.metaSig.Get().HasMore }, func() { sh.filesContentLoader(m, false) })
		})
	})
}

func (sh *Shell) filesTrashContent(m *filesModel) {
	ui.Show(func() bool { return m.trashMetaSig.Get().ErrText != "" }, func() {
		errText := m.trashMetaSig.Peek().ErrText
		components.ErrorState("无法读取回收站", errText, "确认设备在线后重试。", func() { m.refresh() })
	}, func() {
		ui.Show(func() bool { return !m.trashMetaSig.Get().Ready }, func() {
			components.LoadingState("正在读取回收站", "通过局域网读取回收站文件列表")
		}, func() {
			ui.Show(func() bool { meta := m.trashMetaSig.Get(); return len(m.trashSig.Get()) == 0 && !meta.Loading }, func() {
				components.EmptyState("回收站为空", "移入回收站的文件会在这里显示。")
			}, func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(theme.Space1)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
						ui.For(func() []app.TrashItem {
							return m.trashSig.Get()
						}, func(item app.TrashItem) string { return m.trashKey(item) }, func(item app.TrashItem) {
							sh.trashRow(m, item)
						})
						ui.Show(func() bool { return m.trashMetaSig.Get().HasMore }, func() { sh.filesContentLoader(m, true) })
					})
				})
			})
		})
	})
}

func fileCategoryBadge(category string) (string, components.BadgeTone) {
	switch category {
	case "folder":
		return "文件夹", components.BadgeNeutral
	case "image":
		return "图片", components.BadgeSuccess
	case "video":
		return "视频", components.BadgeWarning
	case "audio":
		return "音频", components.BadgeWarning
	case "text":
		return "文本", components.BadgeNeutral
	case "document":
		return "文档", components.BadgeSuccess
	case "archive":
		return "压缩包", components.BadgeWarning
	default:
		return "文件", components.BadgeNeutral
	}
}

func fileCategoryBadgeLabel(category string) string {
	label, _ := fileCategoryBadge(category)
	return label
}

func fileCategoryIconName(category string) string {
	switch category {
	case "folder":
		return "folder"
	case "image":
		return "image"
	case "video":
		return "film"
	case "audio":
		return "music"
	case "text", "document":
		return "file-text"
	case "archive":
		return "file-archive"
	default:
		return "file"
	}
}

func fileListTracks(trash bool) style.TrackList {
	if trash {
		return style.Tracks(
			style.Fixed(theme.FileColLead),
			style.Fr(1),
			style.Fixed(theme.FileColSize),
			style.Fixed(theme.FileColTime),
			style.Fr(1),
		)
	}
	return style.Tracks(
		style.Fixed(theme.FileColLead),
		style.Fr(1),
		style.Fixed(theme.FileColSize),
		style.Fixed(theme.FileColTime),
		style.Fixed(theme.FileColFlags),
	)
}

func fileListCell(content func()) ui.Element {
	return ui.Row().Style(
		style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill),
		style.Align(style.Center), style.Justify(style.Start), style.Overflow(style.Clip),
	).Children(content)
}

func filesListHeaderRow(m *filesModel) {
	headerLabel := func(label, orderBy string) ui.Element {
		return fileListCell(func() {
			if orderBy == "" {
				ui.Text(label).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				return
			}
			active := func() bool { return m.orderBySig.Get() == orderBy && !m.trashModeSig.Get() }
			ui.ButtonBase().Label(label).Style(
				style.Width(style.Fill), style.MinWidth(0), style.NoShrink(false),
				style.Padding(theme.Space1, 0),
				style.Gap(theme.Space1),
				style.Align(style.Center),
				style.Justify(style.Start),
				style.Overflow(style.Clip),
				style.Radius(theme.RadiusSmall),
				style.Background(style.Transparent),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).OnClick(func() { m.setOrderBy(orderBy) }).Children(func() {
				ui.Text(label).Style(
					style.FontSize(theme.FontCaption),
					style.SingleLine(true),
					style.TextColor(func() style.Color {
						if active() {
							return style.Palette.Accent
						}
						return style.Palette.TextMuted
					}),
				)
				ui.Show(active, func() {
					ui.Text(func() string {
						if m.descSig.Get() {
							return "↓"
						}
						return "↑"
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Accent))
				})
			})
		})
	}
	headerRow := func(trash bool) {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(theme.FileHeaderHeight),
			style.Padding(0, theme.Space3),
			style.Columns(fileListTracks(trash)),
			style.Gap(theme.Space2),
			style.Align(style.Center),
		).Children(func() {
			fileListCell(func() {})
			headerLabel("名称", "name")
			headerLabel("大小", "size")
			if trash {
				headerLabel("删除时间", "")
				headerLabel("原目录", "")
			} else {
				headerLabel("修改时间", "modified_time")
				headerLabel("标记", "")
			}
		})
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
		ui.Show(m.trashModeSig.Get, func() { headerRow(true) }, func() { headerRow(false) })
		ui.Box().Style(
			style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.NoShrink(true),
			style.Background(style.Palette.Border),
		)
	})
}

func fileEntryMarks(e app.FileEntry) string {
	marks := make([]string, 0, 3)
	if e.Favorite {
		marks = append(marks, "收藏")
	}
	if e.Shared {
		marks = append(marks, "共享")
	}
	if e.DualBackup {
		marks = append(marks, "备份")
	}
	return strings.Join(marks, " · ")
}

func fileSizeLabel(entry app.FileEntry) string {
	if entry.IsDir {
		if entry.Children > 0 {
			return fmt.Sprintf("%d 项", entry.Children)
		}
		return "文件夹"
	}
	return components.FormatBytes(entry.SizeBytes)
}

func fileTimeLabel(ms int64, t time.Time) string {
	if ms <= 0 {
		return "--"
	}
	if t.IsZero() {
		t = time.UnixMilli(ms).Local()
	}
	return t.Format("2006-01-02 15:04")
}

func fileDateLabel(ms int64, t time.Time) string {
	if ms <= 0 {
		return "--"
	}
	if t.IsZero() {
		t = time.UnixMilli(ms).Local()
	}
	return t.Format("2006-01-02")
}

func (sh *Shell) fileHandleEntryClick(m *filesModel, entry app.FileEntry) {
	m.cursorPathSig.Set(entry.Path)
	if m.selectMode.Peek() {
		m.selected.Toggle(m.entryKey(entry))
		return
	}
	if entry.IsDir {
		m.openPath(entry.Path)
		return
	}
	m.setDetail(entry)
}

func (sh *Shell) syncFileSelectionWithEntries(m *filesModel) {
	if m.selected.Len() == 0 {
		return
	}
	keys := m.selected.PeekKeys()
	valid := make(map[string]bool, len(m.entries))
	for _, entry := range m.entries {
		valid[entry.Path] = true
	}
	for _, key := range keys {
		if !valid[key] {
			m.selected.Delete(key)
		}
	}
}
