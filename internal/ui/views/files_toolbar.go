package views

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func filesTitleBlock(m *filesModel) ui.Element {
	return ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Justify(style.Center),
		style.Gap(theme.Space1),
		style.Padding(theme.Space2, 0),
	)
}

func filesTitleContent(m *filesModel) {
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
}

func (sh *Shell) filesToolbar(m *filesModel, svc app.FileService) {
	selectButton := func() {
		ui.Show(m.selectMode.Get, func() {
			components.SoftButton("退出多选", func() { m.setSelectMode(false) })
		}, func() {
			components.SoftButton("多选", func() { m.setSelectMode(true) }).Tooltip("长按条目也可进入多选")
		})
	}
	batchOps := func() {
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
	}
	components.Panel(func() {
		ui.Show(m.trashModeSig.Get, func() {
			components.PageGrid(func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					filesTitleBlock(m).Children(func() { filesTitleContent(m) })
				})
				components.GridCell(components.GridPlace{ColStart: 4, ColSpan: 6, RowStart: 1, RowSpan: 1}, func() {
					components.ToolGroup("回收站操作", func() {
						components.SoftButton("返回文件", m.toggleTrashMode)
						components.DangerButton("清空回收站", func() { sh.fileRequestEmptyTrash(m) })
						components.SoftButton("刷新", m.refresh)
					})
				})
				components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					components.ToolGroup("选择", selectButton)
				})
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 2, RowSpan: 1}, func() {
					components.ToolGroup("说明", func() {
						ui.Text("回收站内条目按删除时间倒序排列；恢复前不会修改原文件内容。").
							Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					})
				})
				ui.Show(m.selectMode.Get, func() {
					components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 3, RowSpan: 1}, func() {
						components.ToolGroup("批量操作", batchOps)
					})
				})
			})
		}, func() {
			components.PageGrid(func() {
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					filesTitleBlock(m).Children(func() { filesTitleContent(m) })
				})
				components.GridCell(components.GridPlace{ColStart: 4, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					components.ToolGroup("文件操作", func() {
						components.SoftButton("上传", func() { sh.filePickUpload(m, svc) })
						components.SoftButton("新建文件夹", func() { sh.filePromptNewFolder(m) })
					})
				})
				components.GridCell(components.GridPlace{ColStart: 7, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					components.ToolGroup("位置管理", func() {
						components.SoftButton("回收站", m.toggleTrashMode)
						components.SoftButton("刷新", m.refresh)
					})
				})
				components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 1, RowSpan: 1}, func() {
					components.ToolGroup("选择", selectButton)
				})
				components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 3, RowStart: 2, RowSpan: 1}, func() {
					components.ToolGroup("导航", func() {
						components.StaticPill("后退", false, m.goBack).Disabled(func() bool { return !m.canBackSig.Get() })
						components.StaticPill("前进", false, m.goForward).Disabled(func() bool { return !m.canFwdSig.Get() })
						components.StaticPill("上一级", false, m.goUp).Disabled(func() bool { return !m.canUpSig.Get() })
					})
				})
				components.GridCell(components.GridPlace{ColStart: 4, ColSpan: 3, RowStart: 2, RowSpan: 1}, func() {
					components.ToolGroup("位置", func() { sh.filesBreadcrumbs(m) })
				})
				components.GridCell(components.GridPlace{ColStart: 7, ColSpan: 3, RowStart: 2, RowSpan: 1}, func() {
					components.ToolGroup("排序", func() {
						components.FilterPill("名称", func() bool { return m.orderBySig.Get() == "name" }, func() { m.setOrderBy("name") })
						components.FilterPill("时间", func() bool { return m.orderBySig.Get() == "modified_time" }, func() { m.setOrderBy("modified_time") })
						components.FilterPill("大小", func() bool { return m.orderBySig.Get() == "size" }, func() { m.setOrderBy("size") })
						components.FilterPillDynamic(func() string {
							if m.descSig.Get() {
								return "降序"
							}
							return "升序"
						}, m.descSig.Get, func() { m.setOrderBy(m.orderBySig.Get()) })
					})
				})
				components.GridCell(components.GridPlace{ColStart: 10, ColSpan: 3, RowStart: 2, RowSpan: 1}, func() {
					components.ToolGroup("显示与视图", func() {
						components.FilterPill("隐藏文件", m.showDotSig.Get, m.toggleShowDot)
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
				ui.Show(m.selectMode.Get, func() {
					components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 3, RowSpan: 1}, func() {
						components.ToolGroup("批量操作", batchOps)
					})
				})
			})
		})
	}, sh.cardGlassOptions()...)
}
