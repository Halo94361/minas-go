package views

import (
	"context"
	"fmt"

	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

type thumbReqKey struct {
	Path    string
	Modify  string
	Size    uint64
	Quality string
	Retry   int
}

func thumbCacheString(k thumbReqKey) string {
	return k.Path + "|" + k.Modify + "|" + strconv.FormatUint(k.Size, 10) + "|" + k.Quality
}

func (sh *Shell) getThumbBitmap(key string) *ui.Bitmap {
	if sh.thumbBms == nil {
		return nil
	}
	return sh.thumbBms[key]
}

func (sh *Shell) putThumbBitmap(key string, bm *ui.Bitmap) {
	if bm == nil {
		return
	}
	if sh.thumbBms == nil {
		sh.thumbBms = make(map[string]*ui.Bitmap)
	}
	if _, exists := sh.thumbBms[key]; !exists {
		sh.thumbBmOrder = append(sh.thumbBmOrder, key)
	}
	sh.thumbBms[key] = bm
	for len(sh.thumbBmOrder) > theme.AlbumBitmapCacheCap {
		oldest := sh.thumbBmOrder[0]
		sh.thumbBmOrder = sh.thumbBmOrder[1:]
		delete(sh.thumbBms, oldest)
	}
}

func (sh *Shell) ensureAlbumModel() *albumModel {
	if sh.albumModel == nil {
		sh.albumModel = newAlbumModel()
	}
	return sh.albumModel
}

// album 渲染相册时间线、筛选与视图切换工具条、多选批量操作与照片网格。
func (sh *Shell) album() {
	svc := sh.albumService
	if svc == nil {
		components.ErrorState("相册服务未初始化", "相册后端接口未接入", "请检查程序启动配置", nil)
		return
	}
	c := ui.Current()
	m := sh.ensureAlbumModel()
	type timelineKey struct {
		UUID       string
		FilterType string
		Tick       int
		Active     bool
	}
	type timelineAsyncResult struct {
		Days    []app.TimelineDay
		ErrText string
	}
	timelineAsync := ui.NewAsync(func() timelineKey {
		return timelineKey{
			UUID:       m.albumUUIDSig.Get(),
			FilterType: m.filterTypeSig.Get(),
			Tick:       m.reloadTick.Get(),
			Active:     m.inAlbumSig.Get(),
		}
	}, func(ctx context.Context, key timelineKey) (timelineAsyncResult, error) {
		if !key.Active {
			return timelineAsyncResult{}, nil
		}
		days, err := svc.TimelineDays(ctx, app.AlbumFilter{UUID: key.UUID, Type: key.FilterType})
		if err != nil {
			return timelineAsyncResult{ErrText: err.Error()}, nil
		}
		return timelineAsyncResult{Days: days}, nil
	})
	ui.WatchFunc(func() timelineAsyncResult { return timelineAsync.Get() }, func(res timelineAsyncResult, _ timelineAsyncResult) {
		if !m.inAlbumSig.Peek() {
			return
		}
		if res.ErrText != "" {
			if m.hasTimeline {
				components.Toast("相册刷新失败：" + res.ErrText)
				return
			}
			m.errTextSig.Set(res.ErrText)
			return
		}
		m.setDays(res.Days)
	}, nil)

	batchReqSig := ui.NewSignalFunc(dayBatchRequest{}, func(a, b dayBatchRequest) bool { return a.Seq == b.Seq })
	batchAsync := ui.NewAsyncFunc(func() dayBatchRequest { return batchReqSig.Get() }, func(ctx context.Context, req dayBatchRequest) (dayBatchResult, error) {
		return fetchDayBatch(ctx, svc, req), nil
	}, func(a, b dayBatchRequest) bool { return a.Seq == b.Seq })
	ui.WatchFunc(func() dayBatchResult { return batchAsync.Get() }, func(res dayBatchResult, _ dayBatchResult) {
		m.applyBatchResult(res, time.Now())
	}, func(a, b dayBatchResult) bool { return a.Seq == b.Seq })

	alive := true
	var cancelPump func()
	var pump func()
	pump = func() {
		if !alive {
			return
		}
		if m.inAlbumSig.Peek() {
			if m.list != nil {
				first, last := m.list.Visible()
				m.enqueueAroundRows(first, last, time.Now())
			}
			if items := m.takeBatch(m.batchLimit()); len(items) > 0 {
				batchReqSig.Set(dayBatchRequest{
					Seq:    m.nextBatchSeq,
					Gen:    m.gen,
					Filter: m.filter(),
					Items:  items,
				})
			}
		}
		cancelPump = c.After(albumPumpInterval, pump)
	}
	cancelPump = c.After(albumPumpInterval, pump)
	ui.OnCleanup(func() {
		alive = false
		if cancelPump != nil {
			cancelPump()
		}
	})

	setFilter := func(kind string) { m.applyFilter(kind) }
	refreshAll := func() {
		m.resetContent()
		svc.InvalidateAlbum()
		m.reloadTick.Update(func(n int) int { return n + 1 })
	}

	ctrl := newAlbumBatchController(svc, m, sh.transferService, func(p app.PhotoItem) { sh.openPhotoViewer(m, p) })
	ctrl.renderConfirmDialog()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if sh.viewerOpen.Peek() || ctrl.deleteOpen.Peek() {
			return
		}
		if m.selectModeSig.Peek() {
			m.setSelectMode(false)
		}
	})

	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.Show(m.inAlbumSig.Get, func() {
			sh.albumTimelinePane(m, ctrl, setFilter, refreshAll)
		}, func() {
			sh.albumPickerContent(svc, m)
		})
	})
}

func (sh *Shell) albumTimelinePane(m *albumModel, ctrl *albumBatchController, setFilter func(string), refreshAll func()) {
	components.PageFill(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 1, RowSpan: 1}, func() {
			sh.albumToolbarPanel(m, ctrl, setFilter, refreshAll)
		})
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 2, RowSpan: 1}, func() {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.MinHeight(0),
				components.PageSwitchStyle(),
			).Children(func() {
				ui.Show(func() bool { return m.errTextSig.Get() != "" }, func() {
					components.ErrorState("无法读取相册数据", m.errTextSig.Peek(), "确认设备在线、证书有效，并检查相册目录权限。", func() {
						m.resetContent()
						m.reloadTick.Update(func(n int) int { return n + 1 })
					})
				}, func() {
					ui.Show(func() bool { return !m.readySig.Get() }, func() {
						components.LoadingState("正在读取相册时间线", "通过局域网加载按天分组的媒体记录")
					}, func() {
						ui.Show(func() bool { return len(m.rowsSig.Get()) == 0 }, func() {
							components.EmptyState("当前筛选下暂无照片", "可以切换全部、照片或视频筛选，或点击刷新重新加载。")
						}, func() {
							albumVirtualList(sh, m, ctrl)
						})
					})
				})
			})
		})
	})
}

func (sh *Shell) albumToolbarPanel(m *albumModel, ctrl *albumBatchController, setFilter func(string), refreshAll func()) {
	components.Panel(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
			// 第一行：标题与统计 + 多选/批量操作区
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3), style.Wrap(true)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
						ui.Show(m.selectModeSig.Get, func() {
							components.SoftButton("退出多选", func() { m.setSelectMode(false) }).Tooltip("退出多选，返回照片浏览")
						}, func() {
							components.SoftButton("返回", func() { m.showAlbumPicker() }).Tooltip("返回选择其他相册")
						})
						ui.Text(func() string { return m.albumNameSig.Get() }).Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold))
						components.StatusBadge("局域网直连", true)
					})
					ui.Text(func() string { return m.summarySig.Get() }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
				ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Align(style.End), style.Justify(style.End)).Children(func() {
					ui.Show(m.selectModeSig.Get, func() {
						ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
							ui.Text(func() string { return fmt.Sprintf("已选 %d 项", m.selected.Len()) }).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.NoShrink(true))
							components.SoftButton("全选已加载", func() {
								for _, p := range m.flatLoadedPhotos() {
									m.selected.Add(p.Path)
								}
							}).Style(style.NoShrink(true))
							components.SoftButton("清除选择", func() { m.selected.Clear() }).Style(style.NoShrink(true))
							components.SoftButton("下载选中", func() { ctrl.requestDownload(m.selectedItemsSnapshot()) }).Disabled(func() bool { return m.selected.Len() == 0 || ctrl.downloading.Get() }).Style(style.NoShrink(true))
							components.DangerButton("删除选中", func() { ctrl.requestDelete(m.selectedItemsSnapshot()) }).Disabled(func() bool { return m.selected.Len() == 0 || ctrl.deleting.Get() }).Style(style.NoShrink(true))
						})
					}, func() {
						ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(theme.Space2)).Children(func() {
							components.SoftButton("多选", func() { m.setSelectMode(true) }).Tooltip("按住缩略图片刻也可进入多选").Style(style.NoShrink(true))
							components.SoftButton("刷新", refreshAll).Style(style.NoShrink(true))
						})
					})
				})
			})

			// 第二行：媒体筛选 + 视图切换 + 日期跳转
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
				components.FilterPill("全部", func() bool { return m.filterTypeSig.Get() == "" }, func() { setFilter("") })
				components.FilterPill("照片", func() bool { return m.filterTypeSig.Get() == app.MediaFilterPhoto }, func() { setFilter(app.MediaFilterPhoto) })
				components.FilterPill("视频", func() bool { return m.filterTypeSig.Get() == app.MediaFilterVideo }, func() { setFilter(app.MediaFilterVideo) })
				ui.Box().Style(style.Width(theme.Space3))
				components.FilterPill("方格", func() bool { return m.viewModeSig.Get() == ViewModeGrid }, func() {
					m.setViewMode(ViewModeGrid)
					if m.list != nil {
						m.list.ScrollTo(0, style.Start)
					}
				})
				components.FilterPill("瀑布流", func() bool { return m.viewModeSig.Get() == ViewModeWaterfall }, func() {
					m.setViewMode(ViewModeWaterfall)
					if m.list != nil {
						m.list.ScrollTo(0, style.Start)
					}
				}).Tooltip("按原始宽高比等比排列，不裁剪画面")
				ui.Show(func() bool { return m.viewModeSig.Get() == ViewModeWaterfall }, func() {
					ui.Text("分组").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					components.FilterPill("日", func() bool { return m.groupBySig.Get() == GranularityDay }, func() { m.setGroupBy(GranularityDay) })
					components.FilterPill("周", func() bool { return m.groupBySig.Get() == GranularityWeek }, func() { m.setGroupBy(GranularityWeek) })
					components.FilterPill("月", func() bool { return m.groupBySig.Get() == GranularityMonth }, func() { m.setGroupBy(GranularityMonth) })
					components.FilterPill("年", func() bool { return m.groupBySig.Get() == GranularityYear }, func() { m.setGroupBy(GranularityYear) })
				})
				ui.Box().Style(style.Grow(1))
				components.DateJumpPicker(components.DateJumpOptions{
					Label: "选择日期",
					Marks: func() []time.Time {
						_ = m.rowsSig.Get()
						marks := make([]time.Time, 0, len(m.days))
						for _, d := range m.days {
							if d.Count <= 0 {
								continue
							}
							if parsed, err := time.ParseInLocation("2006-01-02", d.Date, time.Local); err == nil {
								marks = append(marks, parsed)
							}
						}
						return marks
					},
					Initial: func() time.Time {
						_ = m.readySig.Get()
						if len(m.days) > 0 {
							if parsed, err := time.ParseInLocation("2006-01-02", m.days[0].Date, time.Local); err == nil {
								return parsed
							}
						}
						return time.Now()
					},
					OnPick: func(picked time.Time) {
						if !m.jumpToDate(picked) {
							components.Toast("所选日期暂无对应的分组")
						}
					},
				})
				components.SoftButton("回到顶部", func() {
					if m.list != nil {
						m.list.ScrollTo(0, style.Start)
					}
				}).Style(style.NoShrink(true))
			})
		})
	}, sh.cardGlassOptions()...)
}

func albumVirtualList(sh *Shell, m *albumModel, ctrl *albumBatchController) {
	list := ui.List(m.rowsSig, func(row albumRow) string { return row.Key }, func(row albumRow, r ui.ListRow) {
		if row.Kind == albumRowHeader {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(theme.AlbumHeaderHeight),
				style.Align(style.Center),
				style.Gap(theme.Space2),
				style.Padding(theme.Space1, theme.Space2),
			).Children(func() {
				ui.Box().Style(
					style.Width(theme.Space1),
					style.Height(theme.Space4),
					style.Radius(theme.RadiusPill),
					style.Background(style.Palette.Accent),
					style.NoShrink(true),
				)
				ui.Text(row.Title).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.TextColor(style.Palette.Text), style.NoShrink(true))
				ui.Box().Style(
					style.Padding(theme.Space1, theme.Space2),
					style.Radius(theme.RadiusPill),
					style.Background(style.Palette.Surface),
					style.NoShrink(true),
				).Children(func() {
					ui.Text(row.Subtitle).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Text))
				})
				ui.Box().Style(style.Grow(1))
				ui.Show(m.selectModeSig.Get, func() {
					ui.Show(func() bool { return m.groupAllSelected(row.Date) }, func() {
						components.StaticPill("取消全选", false, func() { ctrl.toggleGroup(row.Date) })
					}, func() {
						switch m.activeGranularity() {
						case GranularityWeek:
							components.StaticPill("选择本周", false, func() { ctrl.toggleGroup(row.Date) })
						case GranularityMonth:
							components.StaticPill("选择本月", false, func() { ctrl.toggleGroup(row.Date) })
						case GranularityYear:
							components.StaticPill("选择本年", false, func() { ctrl.toggleGroup(row.Date) })
						default:
							components.StaticPill("选择本日", false, func() { ctrl.toggleGroup(row.Date) })
						}
					})
				})
			})
			return
		}
		photos, slotCount := m.chunkPhotos(row)
		if row.Waterfall {
			spec := m.waterfallSpec(row.Date, row.ChunkIdx)
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(row.RowHeight),
				style.Gap(theme.AlbumGridGap),
				style.Padding(0, theme.AlbumGridGap),
			).Children(func() {
				for i := 0; i < slotCount; i++ {
					if i < len(photos) && i < len(spec.Widths) {
						photo := photos[i]
						w := spec.Widths[i]
						h := row.RowHeight
						thumbnailCell(sh, m, ctrl, photo, row.Date, cellRenderSpec{
							Width:  func() float32 { return w },
							Height: func() float32 { return h },
							Fit:    ui.Contain,
						}, func() { sh.openPhotoViewer(m, photo) })
					} else {
						w := theme.AlbumTargetCellSide
						if i < len(spec.Widths) {
							w = spec.Widths[i]
						}
						h := row.RowHeight
						waterfallPlaceholder(w, h)
					}
				}
			})
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Dynamic(func() style.Attr { return style.Height(m.cellSideSig.Get()) }),
			style.Gap(theme.AlbumGridGap),
			style.Padding(0, theme.AlbumGridGap),
		).Children(func() {
			for i := 0; i < slotCount; i++ {
				if i < len(photos) {
					photo := photos[i]
					thumbnailCell(sh, m, ctrl, photo, row.Date, cellRenderSpec{
						Width:  func() float32 { return m.cellSideSig.Get() },
						Height: func() float32 { return m.cellSideSig.Get() },
						Fit:    ui.Cover,
					}, func() { sh.openPhotoViewer(m, photo) })
				} else {
					ui.Box().Style(style.Dynamic(func() style.Attr {
						side := m.cellSideSig.Get()
						return style.Of(
							style.Width(side),
							style.Height(side),
							style.Radius(theme.RadiusMedium),
							style.Background(theme.ThumbPlaceholder),
						)
					}))
				}
			}
		})
	})
	m.list = list
	list.EstimatedRowHeight(theme.AlbumRowEstimate).
		Overscan(theme.AlbumOverscanRows).
		OnWidth(func(w float32) { m.setCellWidth(w) }).
		RowStyle(style.Background(style.Transparent)).
		Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Gap(theme.AlbumGridGap),
			style.Background(style.Transparent),
		)
}

func waterfallPlaceholder(w, h float32) ui.Element {
	return ui.Box().Style(
		style.Width(w),
		style.Height(h),
		style.Radius(theme.RadiusMedium),
		style.Background(theme.ThumbPlaceholder),
	)
}

type cellRenderSpec struct {
	Width  func() float32
	Height func() float32
	Fit    ui.Fit
}

func thumbnailCell(sh *Shell, m *albumModel, ctrl *albumBatchController, photo app.PhotoItem, date string, spec cellRenderSpec, onOpen func()) {
	quality := qualityForCellSide(ui.Untrack(spec.Width))
	cacheKey := thumbCacheString(thumbReqKey{Path: photo.Path, Modify: photo.ModifyRaw, Size: photo.SizeBytes, Quality: quality})
	bmSrc := ui.NewSignal[ui.ImageSource](nil)
	if cached := sh.getThumbBitmap(cacheKey); cached != nil {
		bmSrc = ui.NewSignal[ui.ImageSource](cached)
	}
	retry := ui.NewSignal(0)
	type thumbResult struct {
		Bitmap  *ui.Bitmap
		ErrText string
	}
	thumbAsync := ui.NewAsync(func() thumbReqKey {
		return thumbReqKey{Path: photo.Path, Modify: photo.ModifyRaw, Size: photo.SizeBytes, Quality: quality, Retry: retry.Get()}
	}, func(ctx context.Context, key thumbReqKey) (thumbResult, error) {
		data, err := sh.albumService.Thumbnail(ctx, photo, key.Quality)
		if err != nil {
			return thumbResult{ErrText: err.Error()}, nil
		}
		bm, decErr := ui.DecodeBitmapScaled(data, theme.AlbumDecodeMaxSide)
		if decErr != nil {
			return thumbResult{ErrText: decErr.Error()}, nil
		}
		return thumbResult{Bitmap: bm}, nil
	})
	cellErr := ui.NewSignal("")
	ui.WatchFunc(func() thumbResult { return thumbAsync.Get() }, func(res thumbResult, _ thumbResult) {
		if res.ErrText != "" {
			cellErr.Set(res.ErrText)
			return
		}
		if res.Bitmap != nil {
			cellErr.Set("")
			sh.putThumbBitmap(cacheKey, res.Bitmap)
			bmSrc.Set(res.Bitmap)
			w, h := res.Bitmap.Size()
			if h > 0 {
				m.updatePhotoRatio(photo, date, float32(w)/float32(h))
			}
		}
	}, func(a, b thumbResult) bool { return a.Bitmap == b.Bitmap && a.ErrText == b.ErrText })

	hover := ui.NewSignal(false)
	isSelected := func() bool { return m.selectModeSig.Get() && m.selected.Has(photo.Path) }
	hasImage := func() bool { return bmSrc.Get() != nil }
	hasErr := func() bool { return bmSrc.Get() == nil && cellErr.Get() != "" }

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

	ui.Box().Style(
		style.Dynamic(func() style.Attr {
			borderColor := theme.ThumbPlaceholder
			borderW := theme.BorderWidthThin
			if isSelected() {
				borderColor = style.Palette.Accent
				borderW = theme.AlbumSelectBorderWidth
			} else if hover.Get() {
				borderColor = style.Palette.Accent
			}
			return style.Of(
				style.Width(spec.Width()),
				style.Height(spec.Height()),
				style.Radius(theme.RadiusMedium),
				style.Overflow(style.Clip),
				style.Background(theme.ThumbPlaceholder),
				style.BorderWidth(borderW),
				style.BorderColor(borderColor),
			)
		}),
	).OnHover(func(in bool) { hover.Set(in) }).OnPress(func(down bool) {
		if !down {
			stopLongPress()
			return
		}
		longPressed = false
		stopLongPress()
		cancelLongPress = c.After(theme.AlbumLongPressDuration, func() {
			cancelLongPress = nil
			longPressed = true
			if !m.selectModeSig.Peek() {
				m.setSelectMode(true)
			}
			m.selected.Add(photo.Path)
		})
	}).OnClick(func() {
		if longPressed {
			longPressed = false
			return
		}
		if m.selectModeSig.Get() {
			m.selected.Toggle(photo.Path)
			return
		}
		if bmSrc.Peek() == nil && cellErr.Peek() != "" {
			retry.Update(func(n int) int { return n + 1 })
			return
		}
		onOpen()
	}).PopoverMenu(func(menu *ui.Menu) {
		ctrl.contextMenu(menu, photo)
	}).Children(func() {
		ui.Image(bmSrc).Fit(spec.Fit).Style(style.Width(style.Fill), style.Height(style.Fill))
		ui.Show(func() bool { return !hasImage() && !hasErr() }, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("加载中").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
		})
		ui.Show(func() bool { return hasErr() }, func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("点击重试").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
			})
		})
		// 多选勾选圆标：自绘对勾路径，避免字体符号或动态文字节点切换异常
		ui.Show(m.selectModeSig.Get, func() {
			ui.Show(isSelected, func() {
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Right(theme.Space2),
					style.Top(theme.Space2),
					style.Width(theme.AlbumSelectBadgeSize),
					style.Height(theme.AlbumSelectBadgeSize),
					style.Radius(theme.RadiusPill),
					style.Background(style.Palette.Accent),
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
					style.Position(style.Absolute),
					style.Right(theme.Space2),
					style.Top(theme.Space2),
					style.Width(theme.AlbumSelectBadgeSize),
					style.Height(theme.AlbumSelectBadgeSize),
					style.Radius(theme.RadiusPill),
					style.Background(theme.ViewerChipBg),
					style.BorderWidth(theme.BorderWidthThin),
					style.BorderColor(theme.ViewerChipText),
				)
			})
		})
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(theme.Space2),
			style.Bottom(theme.Space2),
			style.Padding(theme.ThumbBadgePaddingV, theme.ThumbBadgePaddingH),
			style.Radius(theme.RadiusPill),
			style.Background(theme.ViewerChipBg),
		).Hidden(func() bool { return !photo.IsVideo }).Children(func() {
			ui.Text("▶ 视频").Style(style.FontSize(theme.FontCaption), style.TextColor(theme.ViewerChipText))
		})
		// 多选模式下视频角标仍在左下、勾标在右上，两者互不遮挡。
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Right(theme.Space2),
			style.Top(theme.Space2),
			style.Padding(theme.ThumbBadgePaddingV, theme.ThumbBadgePaddingH),
			style.Radius(theme.RadiusPill),
			style.Background(theme.ViewerChipBg),
		).Hidden(func() bool { return !photo.IsLive || m.selectModeSig.Get() }).Children(func() {
			ui.Text("LIVE").Style(style.FontSize(theme.FontCaption), style.TextColor(theme.ViewerChipText))
		})
	}).Tooltip(photo.Name).Label(photo.Name)
}

func fetchDayBatch(ctx context.Context, svc app.AlbumService, req dayBatchRequest) dayBatchResult {
	out := dayBatchResult{
		Seq:    req.Seq,
		Gen:    req.Gen,
		Photos: make(map[string][]app.PhotoItem, len(req.Items)),
	}
	if len(req.Items) == 0 {
		return out
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, theme.AlbumFetchParallel)
	for _, item := range req.Items {
		item := item
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					out.Failed = append(out.Failed, item.Key)
					mu.Unlock()
				}
			}()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				mu.Lock()
				out.Failed = append(out.Failed, item.Key)
				mu.Unlock()
				return
			}
			photos, err := svc.PhotosForSpan(ctx, app.PhotoSpan{Key: item.Key, EndDayT: item.EndDayT, Count: item.Count}, req.Filter)
			<-sem
			mu.Lock()
			if err != nil {
				out.Failed = append(out.Failed, item.Key)
			} else {
				if photos == nil {
					photos = []app.PhotoItem{}
				}
				out.Photos[item.Key] = photos
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}
