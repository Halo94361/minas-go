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

func (sh *Shell) viewerContent(pal func() theme.ViewerPalette) {
	svc := sh.albumService
	if svc == nil {
		return
	}
	sh.ensureViewer()

	zoom := ui.NewSignal(float32(1))
	panX := ui.NewSignal(float32(0))
	panY := ui.NewSignal(float32(0))
	showDetail := ui.NewSignal(false)
	confirmDelete := ui.NewSignal(false)
	deleting := ui.NewSignal(false)
	downloading := ui.NewSignal(false)

	currentPhoto := func() (app.PhotoItem, bool) {
		i := sh.viewerIndex.Get()
		_ = sh.viewerListVer.Get()
		if i < 0 || i >= len(sh.viewerPhotos) {
			return app.PhotoItem{}, false
		}
		return sh.viewerPhotos[i], true
	}
	var goPrev, goNext func()
	resetView := func() {
		zoom.Set(1)
		panX.Set(0)
		panY.Set(0)
	}
	// stageDims 在 stage 创建后替换为读取实际可用尺寸。
	stageDims := func() (float32, float32) {
		return theme.WindowWidth * 0.7, theme.WindowHeight * 0.7
	}
	imageDims := func() (float32, float32) { return 0, 0 }
	applyPanClamped := func(px, py, z float32) {
		aw, ah := stageDims()
		bw, bh := imageDims()
		fitW, fitH := viewerFitSize(bw, bh, aw, ah, 1)
		if fitW <= 0 || fitH <= 0 {
			panX.Set(0)
			panY.Set(0)
			return
		}
		nx, ny := clampViewerPan(z, px, py, fitW, fitH, aw, ah)
		panX.Set(nx)
		panY.Set(ny)
	}
	zoomBy := func(factor float32) {
		z0 := zoom.Peek()
		z1 := clampZoom(z0 * factor)
		zoom.Set(z1)
		applyPanClamped(panX.Peek(), panY.Peek(), z1)
	}
	zoomByWheel := func(factor, cursorX, cursorY float32) {
		z0 := zoom.Peek()
		z1 := clampZoom(z0 * factor)
		if z1 == z0 {
			return
		}
		nx, ny := panAroundZoomPoint(panX.Peek(), panY.Peek(), cursorX, cursorY, z0, z1)
		zoom.Set(z1)
		applyPanClamped(nx, ny, z1)
	}

	srcOf := func() viewerPhotoKey {
		p, ok := currentPhoto()
		if !ok {
			return viewerPhotoKey{}
		}
		return viewerPhotoKey{Path: p.Path, Modify: p.ModifyRaw, Size: p.SizeBytes, IsVideo: p.IsVideo}
	}
	fetchThumb := func(ctx context.Context, key viewerPhotoKey) (viewerImageResult, error) {
		if key.Path == "" {
			return viewerImageResult{}, nil
		}
		p := app.PhotoItem{Path: key.Path, ModifyRaw: key.Modify, SizeBytes: key.Size, IsVideo: key.IsVideo}
		data, err := svc.Thumbnail(ctx, p, app.ThumbQualityBig)
		if err != nil {
			return viewerImageResult{ErrText: err.Error()}, nil
		}
		bm, decErr := ui.DecodeBitmap(data)
		if decErr != nil {
			return viewerImageResult{ErrText: decErr.Error()}, nil
		}
		return viewerImageResult{Bitmap: bm}, nil
	}
	fetchOrig := func(ctx context.Context, key viewerPhotoKey) (viewerImageResult, error) {
		if key.Path == "" {
			return viewerImageResult{}, nil
		}
		p := app.PhotoItem{Path: key.Path, ModifyRaw: key.Modify, SizeBytes: key.Size, IsVideo: key.IsVideo}
		data, err := svc.OriginalPreview(ctx, p)
		if err != nil {
			return viewerImageResult{ErrText: err.Error()}, nil
		}
		bm, decErr := ui.DecodeBitmapScaled(data, theme.ViewerDecodeMaxSide)
		if decErr != nil {
			return viewerImageResult{ErrText: decErr.Error()}, nil
		}
		return viewerImageResult{Bitmap: bm}, nil
	}
	fetchDetail := func(ctx context.Context, key viewerPhotoKey) (viewerDetailResult, error) {
		if key.Path == "" {
			return viewerDetailResult{}, nil
		}
		d, err := svc.PhotoDetail(ctx, app.PhotoItem{Path: key.Path})
		if err != nil {
			return viewerDetailResult{ErrText: err.Error()}, nil
		}
		return viewerDetailResult{Detail: d}, nil
	}

	thumbAsync := ui.NewAsync(srcOf, fetchThumb)
	origAsync := ui.NewAsync(srcOf, fetchOrig)
	detailAsync := ui.NewAsync(srcOf, fetchDetail)

	curSrc := ui.NewSignal[ui.ImageSource](nil)
	curW := ui.NewSignal(0)
	curH := ui.NewSignal(0)
	imageDims = func() (float32, float32) { return float32(curW.Peek()), float32(curH.Peek()) }
	origLoaded := ui.NewSignal(false)
	origErrText := ui.NewSignal("")
	applyBitmap := func(bm *ui.Bitmap) {
		if bm == nil {
			return
		}
		w, h := bm.Size()
		curW.Set(w)
		curH.Set(h)
		curSrc.Set(bm)
	}

	lastShownPath := ""
	ui.Watch(func() string {
		_ = sh.viewerListVer.Get()
		i := sh.viewerIndex.Get()
		if i < 0 || i >= len(sh.viewerPhotos) {
			return ""
		}
		return sh.viewerPhotos[i].Path
	}, func(path, _ string) {
		if path == "" || path == lastShownPath {
			return
		}
		lastShownPath = path
		resetView()
		origLoaded.Set(false)
		origErrText.Set("")
	})
	ui.WatchFunc(func() viewerImageResult { return thumbAsync.Get() }, func(res viewerImageResult, _ viewerImageResult) {
		if res.Bitmap != nil && !origLoaded.Peek() {
			applyBitmap(res.Bitmap)
		}
	}, func(a, b viewerImageResult) bool { return a.Bitmap == b.Bitmap && a.ErrText == b.ErrText })
	ui.WatchFunc(func() viewerImageResult { return origAsync.Get() }, func(res viewerImageResult, _ viewerImageResult) {
		origErrText.Set(res.ErrText)
		if res.Bitmap != nil {
			origLoaded.Set(true)
			origErrText.Set("")
			applyBitmap(res.Bitmap)
		}
	}, func(a, b viewerImageResult) bool { return a.Bitmap == b.Bitmap && a.ErrText == b.ErrText })

	expandLoading := ui.NewSignal(false)
	var lastExpand viewerExpandRequest
	expandReqSig := ui.NewSignalFunc(viewerExpandRequest{}, func(a, b viewerExpandRequest) bool { return a.Seq == b.Seq })
	expandAsync := ui.NewAsyncFunc(func() viewerExpandRequest { return expandReqSig.Get() }, func(ctx context.Context, req viewerExpandRequest) (dayBatchResult, error) {
		res := fetchDayBatch(ctx, svc, dayBatchRequest{
			Seq:    req.Seq,
			Gen:    0,
			Filter: req.Filter,
			Items:  req.Items,
		})
		return res, nil
	}, func(a, b viewerExpandRequest) bool { return a.Seq == b.Seq })
	ui.WatchFunc(func() dayBatchResult { return expandAsync.Get() }, func(res dayBatchResult, _ dayBatchResult) {
		if res.Seq == 0 || res.Seq != lastExpand.Seq || len(lastExpand.Items) == 0 {
			return
		}
		expandLoading.Set(false)
		m := sh.viewerModel
		if m == nil {
			return
		}
		m.absorbSectionPhotos(res.Photos)
		curPath := ""
		if p, ok := currentPhoto(); ok {
			curPath = p.Path
		}
		present := make(map[string]bool, len(sh.viewerGroupKeys))
		for _, k := range sh.viewerGroupKeys {
			present[k] = true
		}
		newKeys := make([]string, 0, len(lastExpand.Items))
		for _, item := range lastExpand.Items {
			if !present[item.Key] {
				if _, ok := res.Photos[item.Key]; ok {
					newKeys = append(newKeys, item.Key)
					present[item.Key] = true
				}
			}
		}
		if lastExpand.Dir > 0 {
			sh.viewerGroupKeys = append(sh.viewerGroupKeys, newKeys...)
		} else {
			sh.viewerGroupKeys = append(newKeys, sh.viewerGroupKeys...)
		}
		sh.rebuildViewerFromGroups()
		newIdx := sh.viewerIndex.Peek()
		found := false
		for i, p := range sh.viewerPhotos {
			if p.Path == curPath {
				newIdx = i
				found = true
				break
			}
		}
		if !found {
			newIdx = 0
		}
		if lastExpand.AutoStep && len(sh.viewerPhotos) > 0 {
			newIdx = min(newIdx+1, len(sh.viewerPhotos)-1)
		}
		newIdx = max(0, min(newIdx, max(len(sh.viewerPhotos)-1, 0)))
		sh.viewerIndex.Set(newIdx)
	}, func(a, b dayBatchResult) bool { return a.Seq == b.Seq })

	viewerBounds := func() (int, int) {
		m := sh.viewerModel
		if m == nil || len(sh.viewerGroupKeys) == 0 {
			return -1, -1
		}
		return m.sectionIndexOfKey(sh.viewerGroupKeys[0]), m.sectionIndexOfKey(sh.viewerGroupKeys[len(sh.viewerGroupKeys)-1])
	}
	hasPrevMore := func() bool {
		_ = sh.viewerListVer.Get()
		firstIdx, _ := viewerBounds()
		return firstIdx > 0
	}
	hasNextMore := func() bool {
		_ = sh.viewerListVer.Get()
		m := sh.viewerModel
		_, lastIdx := viewerBounds()
		return m != nil && lastIdx >= 0 && lastIdx+1 < len(m.sections)
	}
	requestExpand := func(dir int, autoStep bool) {
		m := sh.viewerModel
		if m == nil || expandLoading.Peek() || len(sh.viewerGroupKeys) == 0 {
			return
		}
		firstIdx, lastIdx := viewerBounds()
		if firstIdx < 0 || lastIdx < 0 {
			return
		}
		present := make(map[string]bool, len(sh.viewerGroupKeys))
		for _, k := range sh.viewerGroupKeys {
			present[k] = true
		}
		maxGroups := m.batchLimit()
		items := make([]spanTask, 0, maxGroups)
		if dir > 0 {
			for i := lastIdx + 1; i < len(m.sections) && len(items) < maxGroups; i++ {
				sec := m.sections[i]
				if !present[sec.Key] {
					items = append(items, spanTask{Key: sec.Key, EndDayT: sec.SpanEndT, Count: sec.Count})
				}
			}
		} else {
			from := max(0, firstIdx-maxGroups)
			for i := from; i < firstIdx; i++ {
				sec := m.sections[i]
				if !present[sec.Key] {
					items = append(items, spanTask{Key: sec.Key, EndDayT: sec.SpanEndT, Count: sec.Count})
				}
			}
		}
		if len(items) == 0 {
			return
		}
		sh.viewerExpandSeq++
		req := viewerExpandRequest{
			Seq:      sh.viewerExpandSeq,
			Dir:      dir,
			AutoStep: autoStep,
			Filter:   m.filter(),
			Items:    items,
		}
		lastExpand = req
		expandLoading.Set(true)
		expandReqSig.Set(req)
	}
	goPrev = func() {
		_ = sh.viewerListVer.Peek()
		i := sh.viewerIndex.Peek()
		if i > 0 {
			sh.viewerIndex.Set(i - 1)
			return
		}
		requestExpand(-1, false)
	}
	goNext = func() {
		_ = sh.viewerListVer.Peek()
		i := sh.viewerIndex.Peek()
		if i+1 < len(sh.viewerPhotos) {
			sh.viewerIndex.Set(i + 1)
			return
		}
		requestExpand(1, true)
	}

	videoCtrl := newVideoPaneController(svc, currentPhoto)
	liveCtrl := newLivePhotoController(svc, currentPhoto, sh.viewerOpen)
	extVideoReq := ui.NewSignal(viewerActionRequest{})
	extVideoAsync := ui.NewAsync(func() viewerActionRequest { return extVideoReq.Get() }, func(ctx context.Context, req viewerActionRequest) (viewerTextResult, error) {
		if req.Seq == 0 {
			return viewerTextResult{}, nil
		}
		if err := svc.OpenExternalVideo(ctx, req.Photo); err != nil {
			return viewerTextResult{ErrText: err.Error()}, nil
		}
		return viewerTextResult{Text: req.Photo.Name}, nil
	})
	ui.WatchFunc(func() viewerTextResult { return extVideoAsync.Get() }, func(res viewerTextResult, _ viewerTextResult) {
		if res.ErrText != "" {
			components.Toast("外部播放失败：" + res.ErrText)
			return
		}
		if res.Text != "" {
			components.Toast("已交给外部播放器播放视频流")
		}
	}, nil)
	openExternalVideo := func(photo app.PhotoItem) {
		extVideoReq.Set(viewerActionRequest{Seq: extVideoReq.Peek().Seq + 1, Photo: photo})
	}

	dlReq := ui.NewSignal(viewerActionRequest{})
	dlAsync := ui.NewAsync(func() viewerActionRequest { return dlReq.Get() }, func(ctx context.Context, req viewerActionRequest) (viewerTextResult, error) {
		if req.Seq == 0 {
			return viewerTextResult{}, nil
		}
		if sh.transferService != nil {
			submit, err := sh.transferService.SubmitDownload(ctx, []app.FileDownloadSpec{{
				Path: req.Photo.Path, Name: req.Photo.Name, SizeBytes: req.Photo.SizeBytes,
			}}, "")
			if err != nil {
				return viewerTextResult{ErrText: err.Error()}, nil
			}
			return viewerTextResult{Text: downloadSubmitSummary(submit), Queued: true}, nil
		}
		saved, err := svc.DownloadPhoto(ctx, req.Photo, "")
		if err != nil {
			return viewerTextResult{ErrText: err.Error()}, nil
		}
		return viewerTextResult{Text: saved}, nil
	})
	ui.WatchFunc(func() viewerTextResult { return dlAsync.Get() }, func(res viewerTextResult, _ viewerTextResult) {
		if res.ErrText != "" {
			downloading.Set(false)
			components.Toast("下载失败：" + res.ErrText)
			return
		}
		if res.Text == "" {
			downloading.Set(false)
			return
		}
		downloading.Set(false)
		if res.Queued {
			components.Toast(res.Text + "（已加入任务中心）")
			return
		}
		components.Toast("已下载到 " + res.Text)
	}, func(a, b viewerTextResult) bool { return a == b })

	delReq := ui.NewSignal(viewerActionRequest{})
	delAsync := ui.NewAsync(func() viewerActionRequest { return delReq.Get() }, func(ctx context.Context, req viewerActionRequest) (viewerTextResult, error) {
		if req.Seq == 0 {
			return viewerTextResult{}, nil
		}
		if err := svc.DeletePhotos(ctx, []app.PhotoItem{req.Photo}, app.AlbumFilter{UUID: req.FilterUUID, Type: req.FilterType}); err != nil {
			return viewerTextResult{ErrText: err.Error()}, nil
		}
		return viewerTextResult{Text: req.Photo.Path}, nil
	})
	ui.WatchFunc(func() viewerTextResult { return delAsync.Get() }, func(res viewerTextResult, _ viewerTextResult) {
		if res.ErrText != "" {
			deleting.Set(false)
			components.Toast("删除失败：" + res.ErrText)
			return
		}
		donePath := res.Text
		if donePath == "" {
			return
		}
		deleting.Set(false)
		confirmDelete.Set(false)
		nextPhotos := make([]app.PhotoItem, 0, len(sh.viewerPhotos))
		for _, p := range sh.viewerPhotos {
			if p.Path != donePath {
				nextPhotos = append(nextPhotos, p)
			}
		}
		sh.viewerPhotos = nextPhotos
		sh.viewerOpen.Set(false)
		if m := sh.albumModel; m != nil {
			m.removePhotos([]string{donePath})
			m.reloadTick.Update(func(n int) int { return n + 1 })
		}
		components.Toast("已移入回收站，可在设备回收站恢复")
	}, func(a, b viewerTextResult) bool { return a == b })

	components.ConfirmDialog(confirmDelete, func() string { return "将照片移入回收站？" }, func() string {
		p, ok := currentPhoto()
		if !ok {
			return "确定将当前照片移入回收站吗？"
		}
		return fmt.Sprintf("确定将「%s」移入回收站吗？回收站保留 30 天。", p.Name)
	}, "移入回收站", func() {
		p, ok := currentPhoto()
		if !ok || deleting.Peek() {
			return
		}
		deleting.Set(true)
		filterType := ""
		filterUUID := "1"
		if m := sh.albumModel; m != nil {
			filterType = m.filterType
			filterUUID = m.filter().UUID
		}
		delReq.Set(viewerActionRequest{Seq: delReq.Peek().Seq + 1, Photo: p, FilterType: filterType, FilterUUID: filterUUID})
	})

	dragging := false
	var lastPX, lastPY float32

	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(func() style.Color { return pal().Backdrop }),
		style.Overflow(style.Clip),
	).OverlayShortcut(0, ui.KeyLeft, goPrev).
		OverlayShortcut(0, ui.KeyRight, goNext).
		OverlayShortcut(0, ui.KeySpace, func() {
			if p, ok := currentPhoto(); ok {
				if p.IsVideo {
					videoCtrl.togglePlay()
					return
				}
				if p.IsLive {
					liveCtrl.togglePlay()
				}
			}
		}).
		OverlayShortcut(0, ui.KeyEscape, func() { sh.viewerOpen.Set(false) }).
		Children(func() {
			// 顶部工具条
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(theme.ViewerTopBarHeight),
				style.Padding(0, theme.Space4),
				style.Align(style.Center),
				style.Gap(theme.Space2),
				style.Background(func() style.Color { return pal().ChipBg }),
			).Children(func() {
				viewerButton("关闭", func() { sh.viewerOpen.Set(false) }, false, nil, pal)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
					ui.Text(func() string {
						p, ok := currentPhoto()
						if !ok {
							return ""
						}
						return p.Name
					}).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }), style.MaxLines(1), style.NoWrap(true))
					ui.Text(func() string {
						_ = sh.viewerListVer.Get()
						total := max(len(sh.viewerPhotos), 1)
						i := max(sh.viewerIndex.Get(), 0) + 1
						return fmt.Sprintf("第 %d / %d 项", min(i, total), total)
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }))
				})
				viewerButton("缩小", func() { zoomBy(1 / theme.ViewerZoomStep) }, false, nil, pal).Hidden(func() bool {
					p, ok := currentPhoto()
					return ok && (p.IsVideo || liveCtrl.activeSig.Get())
				})
				viewerButton("放大", func() { zoomBy(theme.ViewerZoomStep) }, false, nil, pal).Hidden(func() bool {
					p, ok := currentPhoto()
					return ok && (p.IsVideo || liveCtrl.activeSig.Get())
				})
				viewerButton("适应窗口", resetView, false, nil, pal).Hidden(func() bool {
					p, ok := currentPhoto()
					return ok && (p.IsVideo || liveCtrl.activeSig.Get())
				})
				sh.viewerThemeButton(pal)
			})

			// 中间看图区与可选详情侧栏
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Box().Style(style.Width(theme.ViewerNavButtonSize+theme.Space4), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					viewerButton("‹", goPrev, false, func() bool { return sh.viewerIndex.Get() <= 0 && !hasPrevMore() }, pal)
				})

				stage := ui.Box().Style(
					style.Grow(1),
					style.Width(style.Fill),
					style.Height(style.Fill),
					style.MinWidth(0),
					style.Overflow(style.Clip),
					style.Align(style.Center),
					style.Justify(style.Center),
				).Ref(&sh.viewerStageEl)
				stSize := stage.Size()
				stageDims = func() (float32, float32) {
					st := stSize.Get()
					return max(st.Width-2*theme.Space4, 1), max(st.Height-2*theme.Space4, 1)
				}
				stage.OnScroll(func(ev ui.ScrollEvent) bool {
					st := stSize.Get()
					cx := ev.X - st.Width/2
					cy := ev.Y - st.Height/2
					if ev.DY < 0 {
						zoomByWheel(theme.ViewerZoomStep, cx, cy)
					} else if ev.DY > 0 {
						zoomByWheel(1/theme.ViewerZoomStep, cx, cy)
					}
					return true
				}).OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							if ev.Clicks >= 2 {
								dragging = false
								resetView()
								return
							}
							dragging = true
							lastPX, lastPY = ev.Window.X, ev.Window.Y
						}
					case ui.PointerMove:
						if dragging {
							dx := ev.Window.X - lastPX
							dy := ev.Window.Y - lastPY
							applyPanClamped(panX.Peek()+dx, panY.Peek()+dy, zoom.Peek())
							lastPX, lastPY = ev.Window.X, ev.Window.Y
						}
					case ui.PointerRelease, ui.PointerCancel:
						dragging = false
					}
				})
				stage.Children(func() {
					ui.Show(func() bool {
						p, ok := currentPhoto()
						return ok && p.IsVideo
					}, func() {
						sh.renderVideoStage(videoCtrl, currentPhoto, openExternalVideo, pal)
					}, func() {
						ui.Show(liveCtrl.activeSig.Get, func() {
							sh.renderLiveStage(liveCtrl, pal)
						}, func() {
							// 布局尺寸固定为适应窗口尺寸（与 zoom 解耦），只通过 Scale 与 Translate 做视觉变换，避免居中布局随尺寸抖动。
							ui.Image(curSrc).Fit(ui.Contain).Ref(&sh.viewerCanvasEl).Style(style.Dynamic(func() style.Attr {
								aw, ah := stageDims()
								w, h := viewerFitSize(float32(curW.Get()), float32(curH.Get()), aw, ah, 1)
								if w <= 0 || h <= 0 {
									w, h = 1, 1
								}
								return style.Of(
									style.Width(w),
									style.Height(h),
									style.Scale(zoom.Get()),
									style.Translate(panX.Get(), panY.Get()),
								)
							}))
						})
					})
				})

				ui.Box().Style(style.Width(theme.ViewerNavButtonSize+theme.Space4), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					viewerButton("›", goNext, false, func() bool { return sh.viewerIndex.Get()+1 >= len(sh.viewerPhotos) && !hasNextMore() }, pal)
				})

				ui.Show(showDetail, func() {
					viewerDetailPanel(detailAsync, currentPhoto, pal)
				})
			})

			// 底部状态与操作条
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(theme.ViewerBottomBarHeight),
				style.Padding(0, theme.Space4),
				style.Align(style.Center),
				style.Gap(theme.Space3),
				style.Background(func() style.Color { return pal().ChipBg }),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
					ui.Text(func() string {
						p, ok := currentPhoto()
						if !ok {
							return ""
						}
						parts := make([]string, 0, 3)
						if curW.Get() > 0 && curH.Get() > 0 {
							parts = append(parts, fmt.Sprintf("%d×%d", curW.Get(), curH.Get()))
						}
						parts = append(parts, components.FormatBytes(p.SizeBytes))
						shot := time.UnixMilli(p.ShotUnixMilli).In(time.Local)
						if p.ShotUnixMilli > 0 {
							parts = append(parts, shot.Format("2006-01-02 15:04:05"))
						}
						return strings.Join(parts, " · ")
					}).Style(style.FontSize(theme.FontLabel), style.TextColor(func() style.Color { return pal().ChipText }), style.MaxLines(1))
					ui.Text(func() string {
						if p, ok := currentPhoto(); ok && p.IsVideo {
							return "空格播放或暂停 · 点击或拖动进度条跳转 · 左右方向键切换 · Esc 关闭"
						}
						if p, ok := currentPhoto(); ok && p.IsLive {
							switch {
							case liveCtrl.errSig.Get() != "":
								return "实况播放失败 · 可点击「播放实况」重试或下载原图"
							case liveCtrl.loadingSig.Get():
								return "正在准备实况视频 · 准备完成后自动播放"
							case liveCtrl.activeSig.Get():
								return "实况播放中 · 空格暂停或继续 · 左右方向键切换 · Esc 关闭"
							default:
								return "实况照片 · 可点击「播放实况」重播 · 滚轮缩放 · 左右方向键切换"
							}
						}
						if origErrText.Get() != "" {
							return "原图加载失败，当前显示预览图 · 可点击下载保存原图"
						}
						if !origLoaded.Get() {
							return "正在加载原图 · 滚轮缩放 · 拖拽平移 · 双击适应窗口 · 左右方向键切换"
						}
						return "滚轮缩放 · 拖拽平移 · 双击适应窗口 · 左右方向键切换 · Esc 关闭"
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }))
				})
				liveToggleButton(liveCtrl, pal).Hidden(func() bool {
					p, ok := currentPhoto()
					return !(ok && p.IsLive && !p.IsVideo)
				})
				viewerButton("下载", func() {
					p, ok := currentPhoto()
					if !ok || downloading.Peek() {
						return
					}
					downloading.Set(true)
					components.Toast("开始下载原图")
					dlReq.Set(viewerActionRequest{Seq: dlReq.Peek().Seq + 1, Photo: p})
				}, false, func() bool { return downloading.Get() }, pal)
				viewerButton("外部播放", func() {
					if p, ok := currentPhoto(); ok {
						openExternalVideo(p)
					}
				}, false, nil, pal).Hidden(func() bool {
					p, ok := currentPhoto()
					return !(ok && p.IsVideo)
				})
				viewerButton("详情", func() { showDetail.Update(func(v bool) bool { return !v }) }, false, nil, pal)
				viewerButton("删除", func() { confirmDelete.Set(true) }, true, func() bool { return deleting.Get() }, pal)
			})
		})
}
