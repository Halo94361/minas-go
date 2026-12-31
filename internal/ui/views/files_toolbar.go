package views

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func orderByFilterLabel(orderBy string) string {
	switch orderBy {
	case "modified_time":
		return "时间"
	case "size":
		return "大小"
	default:
		return "名称"
	}
}

func orderByFromFilterLabel(label string) string {
	switch label {
	case "时间":
		return "modified_time"
	case "大小":
		return "size"
	default:
		return "name"
	}
}

func (sh *Shell) filesBreadcrumbs(m *filesModel) {
	// 层级过深时折叠中间目录为 …；每段文字在自身宽度内省略号截断，避免窄面板下溢出重叠。
	ui.Row().Style(
		style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0),
		style.Align(style.Center), style.Gap(theme.Space1), style.Overflow(style.Clip),
	).Children(func() {
		ui.Dynamic(func() {
			sh.filesBreadcrumbItems(m)
		})
	})
}

func (sh *Shell) filesBreadcrumbItems(m *filesModel) {
	_ = m.pathSig.Get()
	_ = m.rootsSig.Get()
	items := m.breadcrumbs()
	maxCrumbs := theme.FileBreadcrumbMax
	if maxCrumbs >= 3 && len(items) > maxCrumbs {
		keepTail := maxCrumbs - 2
		compressed := make([]fileBreadcrumb, 0, maxCrumbs)
		compressed = append(compressed, items[0], fileBreadcrumb{Label: "…"})
		compressed = append(compressed, items[len(items)-keepTail:]...)
		items = compressed
	}
	last := len(items) - 1
	for i, item := range items {
		if i > 0 {
			ui.Text("›").Style(
				style.Width(theme.FileIconSize/2+theme.Space1), style.NoShrink(true),
				style.SingleLine(true), style.TextAlign(style.Center),
				style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted),
			)
		}
		if item.Path == "" {
			ui.Box().Style(
				style.NoShrink(true), style.Padding(theme.Space1, theme.Space2),
				style.Radius(theme.RadiusSmall), style.Background(theme.ThumbPlaceholder),
			).Children(func() {
				ui.Text(item.Label).Style(
					style.NoShrink(true), style.SingleLine(true),
					style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted),
				)
			})
			continue
		}
		if i == last {
			ui.Row().Style(
				style.MinWidth(0), style.Shrink(1), style.Overflow(style.Clip),
				style.Padding(theme.Space1), style.Radius(theme.RadiusSmall),
			).Children(func() {
				ui.Text(item.Label).Style(
					style.SingleLine(true), style.FontSize(theme.FontLabel),
					style.TextColor(style.Palette.Text),
				)
			}).Tooltip(item.Label)
			continue
		}
		it := item
		ui.ButtonBase().Label(it.Label).Tooltip(it.Label).Style(
			style.Shrink(1), style.NoShrink(false), style.MinWidth(0),
			style.Padding(theme.Space1), style.Radius(theme.RadiusSmall),
			style.Align(style.Center), style.Justify(style.Start), style.Overflow(style.Clip),
			style.Background(style.Transparent),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		).OnClick(func() { m.openPath(it.Path) }).Children(func() {
			ui.Text(it.Label).Style(
				style.SingleLine(true), style.FontSize(theme.FontLabel),
				style.TextColor(style.Palette.TextMuted),
			)
		})
	}
}

func filesToolbarTitle(m *filesModel) ui.Element {
	return ui.Column().Style(
		style.Height(style.Fill),
		style.Justify(style.Center),
		style.Align(style.Start),
		style.Gap(theme.Space1),
		style.NoShrink(true),
	).Children(func() {
		ui.Text(func() string {
			if m.trashModeSig.Get() {
				return "回收站"
			}
			switch m.sourceModeSig.Get() {
			case "favorite":
				return "收藏"
			case "recent":
				return "最近打开"
			}
			if m.searchActiveSig.Get() {
				return "搜索"
			}
			return "文件"
		}).Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
		ui.Text(func() string {
			if m.trashModeSig.Get() {
				return fmt.Sprintf("共 %d 项", len(m.trashSig.Get()))
			}
			return m.entriesSummary()
		}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	})
}

func filesToolbarDivider() ui.Element {
	return ui.Box().Style(
		style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.NoShrink(true),
		style.Background(style.Palette.Border),
	)
}

func filesBatchBar(content func()) ui.Element {
	return ui.Box().Style(
		style.Width(style.Fill),
		style.Padding(theme.Space2, theme.Space3),
		style.Radius(theme.RadiusMedium),
		style.BorderWidth(theme.BorderWidthThin),
		style.BorderColor(theme.AccentPillBorder),
		style.Background(theme.AccentPillBg),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(content)
	})
}

func (sh *Shell) filesToolbar(m *filesModel, svc app.FileService) {
	components.Panel(func() {
		ui.Show(m.trashModeSig.Get, func() {
			sh.filesTrashToolbar(m)
		}, func() {
			sh.filesBrowseToolbar(m, svc)
		})
	}, sh.cardGlassOptions()...).Style(style.Width(style.Fill))
}

func (sh *Shell) filesBrowseToolbar(m *filesModel, svc app.FileService) {
	sortLabels := []string{"名称", "时间", "大小"}
	sortSelected := ui.NewSignal(orderByFilterLabel(m.orderBySig.Peek()))
	ui.Watch(m.orderBySig.Get, func(order string, _ string) {
		sortSelected.Set(orderByFilterLabel(order))
	})
	viewLabels := []string{"列表", "网格"}
	initialView := "列表"
	if m.viewGridSig.Peek() {
		initialView = "网格"
	}
	viewSelected := ui.NewSignal(initialView)
	ui.Watch(m.viewGridSig.Get, func(grid bool, _ bool) {
		if grid {
			viewSelected.Set("网格")
		} else {
			viewSelected.Set("列表")
		}
	})

	components.PageGrid(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 9, RowStart: 1, RowSpan: 1}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space4), style.Wrap(true)).Children(func() {
				filesToolbarTitle(m)
				ui.Row().Style(style.Grow(1), style.Basis(theme.FileToolbarNavBasis), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(false)).Children(func() {
					components.SecondaryButton("后退", m.goBack).Disabled(func() bool { return !m.canBackSig.Get() })
					components.SecondaryButton("前进", m.goForward).Disabled(func() bool { return !m.canFwdSig.Get() })
					components.SecondaryButton("上一级", m.goUp).Disabled(func() bool { return !m.canUpSig.Get() })
					sh.filesBreadcrumbs(m)
				})
			})
		})
		components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				components.SoftButton("上传", func() { sh.filePickUpload(m, svc) }).Disabled(func() bool { return !sh.deviceWriteEnabled() }).Tooltip("选择本地文件上传")
				components.SecondaryButton("上传文件夹", func() { sh.filePickUploadFolder(m) }).Disabled(func() bool { return !sh.deviceWriteEnabled() }).Tooltip("递归上传整个文件夹到当前目录，也可直接拖拽文件或文件夹到列表")
				components.SecondaryButton("新建文件夹", func() { sh.filePromptNewFolder(m) }).Disabled(func() bool { return !sh.deviceWriteEnabled() })
			})
		})
	})
	filesToolbarDivider()
	ui.Show(m.selectMode.Get, func() {
		filesBatchBar(func() {
			sh.fileBatchActions(m, false)
		})
	}, func() {
		components.PageGrid(func() {
			components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 7, RowStart: 1, RowSpan: 1}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
					components.SecondaryButton("刷新", m.refresh)
					components.SecondaryButton("回收站", m.toggleTrashMode)
					ui.Text("排序").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					components.Segments("排序字段", sortLabels, sortSelected, func() {
						m.setOrderBy(orderByFromFilterLabel(sortSelected.Peek()))
					})
					components.SecondaryButtonDynamic(func() string {
						if m.descSig.Get() {
							return "降序"
						}
						return "升序"
					}, func() { m.setOrderBy(m.orderBySig.Peek()) })
				})
			})
			components.GridCell(components.GridPlace{ColStart: 8, ColSpan: 5, RowStart: 1, RowSpan: 1}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
					components.FilterPill("隐藏文件", m.showDotSig.Get, m.toggleShowDot)
					components.Segments("视图方式", viewLabels, viewSelected, func() {
						m.setViewGrid(viewSelected.Peek() == "网格")
					})
					components.SecondaryButton("多选", func() { m.setSelectMode(true) }).Tooltip("长按条目也可进入多选")
				})
			})
		})
	})
	filesToolbarDivider()
	sh.filesSearchStrip(m, svc)
}

func (sh *Shell) filesTrashToolbar(m *filesModel) {
	components.PageGrid(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 9, RowStart: 1, RowSpan: 1}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space4), style.Wrap(true)).Children(func() {
				filesToolbarTitle(m)
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Text("按删除时间倒序排列，恢复后文件回到原目录").
						Style(style.FontSize(theme.FontLabel), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
		components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				components.SecondaryButton("返回文件", m.toggleTrashMode)
				components.SecondaryButton("刷新", m.refresh)
				components.DangerButton("清空回收站", func() { sh.fileRequestEmptyTrash(m) }).Disabled(func() bool { return !sh.deviceWriteEnabled() })
			})
		})
	})
	filesToolbarDivider()
	ui.Show(m.selectMode.Get, func() {
		filesBatchBar(func() {
			sh.fileBatchActions(m, true)
		})
	}, func() {
		components.PageGrid(func() {
			components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 9, RowStart: 1, RowSpan: 1}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Text("恢复前不会修改原文件内容；彻底删除与清空回收站不可撤销。").
						Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
			})
			components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End)).Children(func() {
					components.SecondaryButton("多选", func() { m.setSelectMode(true) })
				})
			})
		})
	})
}

func (sh *Shell) fileBatchActions(m *filesModel, trash bool) {
	noSelection := func() bool { return m.selected.Len() == 0 }
	noWrite := func() bool { return noSelection() || !sh.deviceWriteEnabled() }
	ui.Text(func() string { return fmt.Sprintf("已选 %d 项", m.selected.Len()) }).
		Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.TextColor(theme.AccentPillText), style.NoShrink(true))
	components.SecondaryButton("全选当前页", func() { sh.fileSelectAllCurrent(m) })
	components.SecondaryButton("清除选择", func() { m.selected.Clear() }).Disabled(noSelection)
	if trash {
		components.SoftButton("恢复", func() { sh.fileRequestRestore(m, false) }).Disabled(noWrite)
		components.SecondaryButton("恢复到…", func() { sh.fileRequestRestore(m, true) }).Disabled(noWrite)
		components.DangerButton("彻底删除", func() { sh.fileRequestTrashDelete(m) }).Disabled(noWrite)
	} else {
		components.SoftButton("下载选中", func() { sh.fileRequestDownload(m, m.selectedEntries()) }).Disabled(noSelection)
		components.SecondaryButton("收藏选中", func() { sh.fileSetFavorite(m, m.selectedEntries(), true) }).Disabled(noWrite)
		components.SecondaryButton("取消收藏选中", func() { sh.fileSetFavorite(m, m.selectedEntries(), false) }).Disabled(noWrite)
		components.SecondaryButton("复制到…", func() { sh.filePickDestination(m, "copy", m.selectedEntries()) }).Disabled(noWrite)
		components.SecondaryButton("移动到…", func() { sh.filePickDestination(m, "move", m.selectedEntries()) }).Disabled(noWrite)
		components.DangerButton("移入回收站", func() { sh.fileRequestTrash(m, m.selectedEntries()) }).Disabled(noWrite)
	}
	components.SecondaryButton("退出多选", func() { m.setSelectMode(false) })
}
