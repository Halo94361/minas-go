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
	Path      string
	OrderBy   string
	Desc      bool
	ShowDot   bool
	Reload    int
	Trash     bool
	TrashTick int
	TrashMode bool
	HasRoots  bool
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
			Path:      m.pathSig.Get(),
			OrderBy:   m.orderBySig.Get(),
			Desc:      m.descSig.Get(),
			ShowDot:   m.showDotSig.Get(),
			Reload:    m.reloadTick.Get(),
			Trash:     m.trashModeSig.Get(),
			TrashTick: m.trashTick.Get(),
			TrashMode: m.trashModeSig.Get(),
			HasRoots:  m.rootsSig.Get().Ready,
		}
	}, func(ctx context.Context, key filesMainKey) (filesMainResult, error) {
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
			return filesMainResult{Path: key.Path, ErrText: err.Error()}, nil
		}
		return filesMainResult{
			Path: key.Path, Entries: page.Entries, NextToken: page.NextToken,
			HasMore: page.HasMore, TotalSize: page.TotalSize,
		}, nil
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
		if m.trashModeSig.Peek() || res.Path != m.path {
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
		page, err := svc.List(ctx, app.FileQuery{
			Parent: req.Path, Token: req.Token, OrderBy: req.OrderBy, Desc: req.Desc,
			ShowDotfiles: req.ShowDot, PageSize: theme.FileListPageSize,
		})
		if err != nil {
			return filesMoreResult{Seq: req.Seq, Path: req.Path, ErrText: err.Error()}, nil
		}
		return filesMoreResult{
			Seq: req.Seq, Path: req.Path, Entries: page.Entries,
			NextToken: page.NextToken, HasMore: page.HasMore,
		}, nil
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
		if m.trashModeSig.Peek() || res.Path != m.path {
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
		m.previewSig.Update(func(current filePreviewState) filePreviewState {
			if res.ErrText != "" {
				return filePreviewState{Target: res.Target, ErrText: res.ErrText}
			}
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

	_ = c
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.MinWidth(0),
		style.Overflow(style.Clip),
	).Children(func() {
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
			components.PageGridFill(func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 1, RowSpan: 1}, func() {
					sh.filesToolbar(m, svc)
				})
				components.GridCellDynamic(func() components.GridPlace {
					if m.trashModeSig.Get() {
						return components.GridPlace{ColStart: 1, ColSpan: theme.PageGridColumns, RowStart: 2, RowSpan: 1}
					}
					return components.GridPlace{ColStart: 1, ColSpan: theme.FileMainSpan, RowStart: 2, RowSpan: 1}
				}, func() {
					components.Panel(func() {
						ui.Show(func() bool { return m.trashModeSig.Get() || !m.viewGridSig.Get() }, func() {
							filesListHeaderRow(m)
						})
						ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
							ui.Show(m.trashModeSig.Get, func() {
								sh.filesTrashContent(m)
							}, func() {
								sh.filesBrowseContent(m)
							})
						})
					}, sh.cardGlassOptions()...).Style(style.Height(style.Fill), style.MinHeight(0))
				})
				ui.Show(func() bool { return !m.trashModeSig.Get() }, func() {
					components.GridCell(components.GridPlace{ColStart: theme.FileMainSpan + 1, ColSpan: theme.FileDetailSpan, RowStart: 2, RowSpan: 1}, func() {
						sh.filesDetailPanel(m)
					})
				})
			})
		})
	})
	sh.filesDialogs(m, svc)
}

func (sh *Shell) filesToolbar(m *filesModel, svc app.FileService) {
	selectButton := func() {
		ui.Show(m.selectMode.Get, func() {
			components.SoftButton("退出多选", func() { m.setSelectMode(false) })
		}, func() {
			components.SoftButton("多选", func() { m.setSelectMode(true) }).Tooltip("长按条目也可进入多选")
		})
	}
	components.Panel(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(180), style.Gap(theme.Space1)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
						ui.Text(func() string {
							if m.trashModeSig.Get() {
								return "回收站"
							}
							return "文件"
						}).Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold))
						components.StatusBadge("局域网直连", true)
					})
					ui.Text(func() string {
						if m.trashModeSig.Get() {
							return fmt.Sprintf("回收站共 %d 项", len(m.trashSig.Get()))
						}
						return m.entriesSummary()
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
				ui.Show(m.trashModeSig.Get, func() {
					components.ToolGroup("回收站操作", func() {
						components.SoftButton("返回文件", m.toggleTrashMode)
						components.DangerButton("清空回收站", func() { sh.fileRequestEmptyTrash(m) })
						components.SoftButton("刷新", m.refresh)
					})
					components.ToolGroup("选择", selectButton)
				}, func() {
					components.ToolGroup("文件操作", func() {
						components.SoftButton("上传", func() { sh.filePickUpload(m, svc) })
						components.SoftButton("新建文件夹", func() { sh.filePromptNewFolder(m) })
					})
					components.ToolGroup("位置管理", func() {
						components.SoftButton("回收站", m.toggleTrashMode)
						components.SoftButton("刷新", m.refresh)
					})
					components.ToolGroup("选择", selectButton)
				})
			})
			ui.Show(m.selectMode.Get, func() {
				components.ToolGroup("批量操作", func() {
					ui.Text(func() string { return fmt.Sprintf("已选 %d 项", m.selected.Len()) }).
						Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.NoShrink(true))
					components.SoftButton("全选当前页", func() { sh.fileSelectAllCurrent(m) })
					components.SoftButton("清除选择", func() { m.selected.Clear() })
					ui.Show(m.trashModeSig.Get, func() {
						components.SoftButton("恢复", func() { sh.fileRequestRestore(m, false) })
						components.SoftButton("恢复到…", func() { sh.fileRequestRestore(m, true) })
						components.DangerButton("彻底删除", func() { sh.fileRequestTrashDelete(m) })
					}, func() {
						components.SoftButton("下载选中", func() { sh.fileRequestDownload(m, m.selectedEntries()) })
						components.SoftButton("复制到…", func() { sh.filePickDestination(m, "copy", m.selectedEntries()) })
						components.SoftButton("移动到…", func() { sh.filePickDestination(m, "move", m.selectedEntries()) })
						components.DangerButton("移入回收站", func() { sh.fileRequestTrash(m, m.selectedEntries()) })
					})
				})
			})
			ui.Show(m.trashModeSig.Get, func() {
				components.ToolGroup("说明", func() {
					ui.Text("回收站内条目按删除时间倒序排列；恢复前不会修改原文件内容。").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
			}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
					components.ToolGroup("导航", func() {
						components.StaticPill("后退", false, m.goBack).Disabled(func() bool { return !m.canBackSig.Get() })
						components.StaticPill("前进", false, m.goForward).Disabled(func() bool { return !m.canFwdSig.Get() })
						components.StaticPill("上一级", false, m.goUp).Disabled(func() bool { return !m.canUpSig.Get() })
					})
					ui.Box().Style(style.Grow(1), style.MinWidth(220)).Children(func() {
						components.ToolGroup("位置", func() { sh.filesBreadcrumbs(m) }).Style(style.Width(style.Fill))
					})
					components.ToolGroup("排序", func() {
						components.FilterPill("名称", func() bool { return m.orderBySig.Get() == "name" }, func() { m.setOrderBy("name") })
						components.FilterPill("时间", func() bool { return m.orderBySig.Get() == "modified_time" }, func() { m.setOrderBy("modified_time") })
						components.FilterPill("大小", func() bool { return m.orderBySig.Get() == "size" }, func() { m.setOrderBy("size") })
						components.FilterPill("降序", m.descSig.Get, func() { m.setOrderBy(m.orderBySig.Get()) })
					})
					components.ToolGroup("显示", func() {
						components.FilterPill("隐藏文件", m.showDotSig.Get, m.toggleShowDot)
					})
					components.ToolGroup("视图", func() {
						components.FilterPill("列表", func() bool { return !m.viewGridSig.Get() }, func() {
							if m.viewGridSig.Peek() {
								m.toggleViewGrid()
							}
						})
						components.FilterPill("网格", func() bool { return m.viewGridSig.Get() }, func() {
							if !m.viewGridSig.Peek() {
								m.toggleViewGrid()
							}
						})
					})
				})
			})
		})
	}, sh.cardGlassOptions()...)
}

func (sh *Shell) filesBreadcrumbs(m *filesModel) {
	ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space1), style.Wrap(true)).Children(func() {
		ui.For(func() []fileBreadcrumb {
			_ = m.pathSig.Get()
			_ = m.rootsSig.Get()
			return m.breadcrumbs()
		}, func(item fileBreadcrumb) string { return item.Path }, func(item fileBreadcrumb) {
			b := item
			components.StaticPill(b.Label, false, func() { m.openPath(b.Path) })
		})
	})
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
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space2)).Children(func() {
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
		return "目录", components.BadgeNeutral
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
		return "压缩", components.BadgeWarning
	default:
		return "文件", components.BadgeNeutral
	}
}

func fileCategoryPill(category string) ui.Element {
	label, tone := fileCategoryBadge(category)
	_ = tone
	return components.StaticPill(label, category == "folder", nil)
}

func fileListTracks() style.TrackList {
	return style.Tracks(
		style.Fixed(theme.FileColCheck),
		style.Fixed(theme.FileColType),
		style.Fr(1),
		style.Fixed(theme.FileColSize),
		style.Fixed(theme.FileColTime),
		style.Fixed(theme.FileColFlags),
	)
}

func fileListCell(content func()) ui.Element {
	return ui.Row().Style(
		style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill),
		style.Align(style.Center), style.Justify(style.Start),
	).Children(content)
}

func filesListHeaderRow(m *filesModel) {
	cell := func(label func() string) ui.Element {
		return fileListCell(func() {
			ui.Text(label).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		})
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(theme.FileHeaderHeight),
		style.Padding(0, theme.Space3),
		style.Columns(fileListTracks()),
		style.Gap(theme.Space2),
		style.Align(style.Center),
	).Children(func() {
		cell(func() string { return "" })
		cell(func() string { return "类型" })
		cell(func() string { return "名称" })
		cell(func() string { return "大小" })
		cell(func() string {
			if m.trashModeSig.Get() {
				return "删除时间"
			}
			return "修改时间"
		})
		cell(func() string {
			if m.trashModeSig.Get() {
				return "原目录"
			}
			return "标记"
		})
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

func (sh *Shell) fileHandleEntryClick(m *filesModel, entry app.FileEntry) {
	if m.selectMode.Peek() {
		m.selected.Toggle(m.entryKey(entry))
		m.setDetail(entry)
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
