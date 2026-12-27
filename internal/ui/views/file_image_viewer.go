package views

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

const maxFileImageListPages = 200

type fileImageViewerLaunch struct {
	Items []app.FileEntry
	Index int
	Query app.FileQuery
}

type fileImageListResult struct {
	Items   []app.FileEntry
	ErrText string
}

type fileImageSourceKey struct {
	Path string
	Size uint64
	Mod  int64
}

type fileImageLoadResult struct {
	Path    string
	Source  ui.ImageSource
	Width   int
	Height  int
	ErrText string
}

func isImageFileEntry(entry app.FileEntry) bool {
	return !entry.IsDir && entry.Category == "image"
}

func decodeFileViewerImageSource(data []byte) (ui.ImageSource, int, int, error) {
	if bm, err := ui.DecodeBitmapScaled(data, theme.ViewerDecodeMaxSide); err == nil {
		w, h := bm.Size()
		return bm, w, h, nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil, 0, 0, err
	}
	w, h := ui.ImageSize(src)
	return src, int(w), int(h), nil
}

func fetchDirectoryImageEntries(ctx context.Context, svc app.FileService, query app.FileQuery) ([]app.FileEntry, error) {
	if query.PageSize <= 0 {
		query.PageSize = theme.FileListPageSize
	}
	query.Token = ""
	var images []app.FileEntry
	seenPaths := make(map[string]bool)
	seenTokens := map[string]bool{"": true}
	for page := 0; page < maxFileImageListPages; page++ {
		if err := ctx.Err(); err != nil {
			return images, err
		}
		res, err := svc.List(ctx, query)
		if err != nil {
			return images, err
		}
		for _, entry := range res.Entries {
			if !isImageFileEntry(entry) || seenPaths[entry.Path] {
				continue
			}
			seenPaths[entry.Path] = true
			images = append(images, entry)
		}
		next := strings.TrimSpace(res.NextToken)
		if next == "" || seenTokens[next] || len(res.Entries) == 0 {
			break
		}
		seenTokens[next] = true
		query.Token = next
	}
	return images, nil
}

func (sh *Shell) ensureFileImageViewer() {
	if sh.fileViewerOpen == nil {
		sh.fileViewerOpen = ui.NewSignal(false)
	}
}

func (sh *Shell) openFileImageViewer(m *filesModel, entry app.FileEntry) {
	if m == nil || sh.fileService == nil || !isImageFileEntry(entry) || m.trashModeSig.Peek() {
		return
	}
	items := make([]app.FileEntry, 0, len(m.entries))
	for _, it := range m.entries {
		if isImageFileEntry(it) {
			items = append(items, it)
		}
	}
	index := -1
	for i, it := range items {
		if it.Path == entry.Path {
			index = i
			break
		}
	}
	if index < 0 {
		items = append([]app.FileEntry{entry}, items...)
		index = 0
	}
	sh.ensureFileImageViewer()
	sh.fileViewerLaunch = fileImageViewerLaunch{
		Items: items,
		Index: index,
		Query: app.FileQuery{
			Parent:       m.path,
			OrderBy:      m.orderBySig.Peek(),
			Desc:         m.descSig.Peek(),
			ShowDotfiles: m.showDotSig.Peek(),
			PageSize:     theme.FileListPageSize,
		},
	}
	sh.fileViewerOpen.Set(true)
}

// fileImageViewerLayer 在窗口层级挂载文件页图片查看器模态层。
func (sh *Shell) fileImageViewerLayer() {
	sh.ensureFileImageViewer()
	ui.DialogBase(sh.fileViewerOpen, func(backdrop, panel ui.Element) {
		pal := sh.viewerPalette()
		backdrop.Style(style.Background(func() style.Color { return pal().Backdrop }))
		panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent), components.ViewerDialogMotionStyle())
		sh.fileImageViewerContent(sh.fileViewerLaunch, pal)
	})
}

func (sh *Shell) fileImageViewerContent(launch fileImageViewerLaunch, pal func() theme.ViewerPalette) {
	svc := sh.fileService
	if svc == nil {
		return
	}
	itemsSig := ui.NewSignalFunc[[]app.FileEntry](append([]app.FileEntry(nil), launch.Items...), slices.Equal)
	indexSig := ui.NewSignal(max(launch.Index, 0))
	listLoadingSig := ui.NewSignal(true)
	listErrSig := ui.NewSignal("")

	current := func() (app.FileEntry, bool) {
		items := itemsSig.Get()
		i := indexSig.Get()
		if i < 0 || i >= len(items) {
			return app.FileEntry{}, false
		}
		return items[i], true
	}
	currentPath := func() string {
		items := itemsSig.Get()
		i := indexSig.Get()
		if i < 0 || i >= len(items) {
			return ""
		}
		return items[i].Path
	}

	goPrev := func() {
		i := indexSig.Peek()
		if i > 0 {
			indexSig.Set(i - 1)
		}
	}
	goNext := func() {
		i := indexSig.Peek()
		if i+1 < len(itemsSig.Peek()) {
			indexSig.Set(i + 1)
		}
	}
	goFirst := func() {
		if len(itemsSig.Peek()) > 0 {
			indexSig.Set(0)
		}
	}
	goLast := func() {
		if n := len(itemsSig.Peek()); n > 0 {
			indexSig.Set(n - 1)
		}
	}

	listAsync := ui.NewAsync(func() app.FileQuery { return launch.Query }, func(ctx context.Context, q app.FileQuery) (fileImageListResult, error) {
		images, err := fetchDirectoryImageEntries(ctx, svc, q)
		res := fileImageListResult{Items: images}
		if err != nil {
			res.ErrText = err.Error()
		}
		return res, nil
	})
	ui.WatchFunc(func() fileImageListResult { return listAsync.Get() }, func(res fileImageListResult, _ fileImageListResult) {
		listLoadingSig.Set(false)
		listErrSig.Set(res.ErrText)
		if len(res.Items) == 0 {
			return
		}
		curPath := currentPath()
		itemsSig.Set(res.Items)
		found := false
		for i, it := range res.Items {
			if it.Path == curPath {
				indexSig.Set(i)
				found = true
				break
			}
		}
		if !found && indexSig.Peek() >= len(res.Items) {
			indexSig.Set(len(res.Items) - 1)
		}
	}, func(a, b fileImageListResult) bool {
		return slices.Equal(a.Items, b.Items) && a.ErrText == b.ErrText
	})

	keyOf := func() fileImageSourceKey {
		entry, ok := current()
		if !ok {
			return fileImageSourceKey{}
		}
		return fileImageSourceKey{Path: entry.Path, Size: entry.SizeBytes, Mod: entry.ModifiedMillis}
	}
	fetchPreview := func(ctx context.Context, key fileImageSourceKey) (fileImageLoadResult, error) {
		if key.Path == "" {
			return fileImageLoadResult{}, nil
		}
		preview, err := svc.Preview(ctx, key.Path)
		if err != nil {
			return fileImageLoadResult{Path: key.Path, ErrText: err.Error()}, nil
		}
		if preview.Kind != "image" || len(preview.Data) == 0 {
			return fileImageLoadResult{Path: key.Path, ErrText: "无可用预览图"}, nil
		}
		bm, decErr := ui.DecodeBitmap(preview.Data)
		if decErr != nil {
			return fileImageLoadResult{Path: key.Path, ErrText: decErr.Error()}, nil
		}
		w, h := bm.Size()
		return fileImageLoadResult{Path: key.Path, Source: bm, Width: w, Height: h}, nil
	}
	fetchOriginal := func(ctx context.Context, key fileImageSourceKey) (fileImageLoadResult, error) {
		if key.Path == "" {
			return fileImageLoadResult{}, nil
		}
		data, err := svc.OriginalImage(ctx, key.Path, key.Size)
		if err != nil {
			return fileImageLoadResult{Path: key.Path, ErrText: err.Error()}, nil
		}
		src, w, h, decErr := decodeFileViewerImageSource(data)
		if decErr != nil {
			return fileImageLoadResult{Path: key.Path, ErrText: decErr.Error()}, nil
		}
		return fileImageLoadResult{Path: key.Path, Source: src, Width: w, Height: h}, nil
	}
	thumbAsync := ui.NewAsync(keyOf, fetchPreview)
	origAsync := ui.NewAsync(keyOf, fetchOriginal)

	zoom := ui.NewSignal(float32(1))
	panX := ui.NewSignal(float32(0))
	panY := ui.NewSignal(float32(0))
	curSrc := ui.NewSignal[ui.ImageSource](nil)
	curW := ui.NewSignal(0)
	curH := ui.NewSignal(0)
	shownPath := ui.NewSignal("")
	origLoaded := ui.NewSignal(false)
	origLoading := ui.NewSignal(true)
	origErrText := ui.NewSignal("")
	thumbErrText := ui.NewSignal("")

	stageDims := func() (float32, float32) {
		return theme.WindowWidth * 0.7, theme.WindowHeight * 0.7
	}
	imageDims := func() (float32, float32) { return float32(curW.Peek()), float32(curH.Peek()) }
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
	resetView := func() {
		zoom.Set(1)
		panX.Set(0)
		panY.Set(0)
	}
	zoomBy := func(factor float32) {
		z0 := zoom.Peek()
		z1 := clampZoom(z0 * factor)
		zoom.Set(z1)
		applyPanClamped(panX.Peek(), panY.Peek(), z1)
	}
	zoomByWheel := func(factor, cx, cy float32) {
		z0 := zoom.Peek()
		z1 := clampZoom(z0 * factor)
		if z1 == z0 {
			return
		}
		nx, ny := panAroundZoomPoint(panX.Peek(), panY.Peek(), cx, cy, z0, z1)
		zoom.Set(z1)
		applyPanClamped(nx, ny, z1)
	}
	applyResult := func(res fileImageLoadResult) {
		if res.Source == nil {
			return
		}
		curW.Set(res.Width)
		curH.Set(res.Height)
		shownPath.Set(res.Path)
		curSrc.Set(res.Source)
	}

	ui.Watch(currentPath, func(path, _ string) {
		resetView()
		origLoaded.Set(false)
		origLoading.Set(path != "")
		origErrText.Set("")
		thumbErrText.Set("")
	})
	ui.WatchFunc(func() fileImageLoadResult { return thumbAsync.Get() }, func(res fileImageLoadResult, _ fileImageLoadResult) {
		if res.Path == "" || res.Path != currentPath() || origLoaded.Peek() {
			return
		}
		thumbErrText.Set(res.ErrText)
		if res.Source != nil {
			applyResult(res)
		}
	}, func(a, b fileImageLoadResult) bool {
		return a.Path == b.Path && a.Source == b.Source && a.ErrText == b.ErrText
	})
	ui.WatchFunc(func() fileImageLoadResult { return origAsync.Get() }, func(res fileImageLoadResult, _ fileImageLoadResult) {
		if res.Path == "" || res.Path != currentPath() {
			return
		}
		origLoading.Set(false)
		origErrText.Set(res.ErrText)
		if res.Source != nil {
			origLoaded.Set(true)
			origErrText.Set("")
			applyResult(res)
		}
	}, func(a, b fileImageLoadResult) bool {
		return a.Path == b.Path && a.Source == b.Source && a.ErrText == b.ErrText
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
		OverlayShortcut(0, ui.KeyHome, goFirst).
		OverlayShortcut(0, ui.KeyEnd, goLast).
		OverlayShortcut(0, ui.KeyEscape, func() { sh.fileViewerOpen.Set(false) }).
		Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(theme.ViewerTopBarHeight),
				style.NoShrink(true),
				style.Padding(0, theme.Space4),
				style.Align(style.Center),
				style.Gap(theme.Space2),
				style.Background(func() style.Color { return pal().ChipBg }),
			).Children(func() {
				viewerButton("关闭", func() { sh.fileViewerOpen.Set(false) }, false, nil, pal)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1), style.Overflow(style.Clip)).Children(func() {
					ui.Text(func() string {
						entry, ok := current()
						if !ok {
							return ""
						}
						return entry.Name
					}).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }), style.SingleLine(true), style.MaxLines(1), style.Overflow(style.Clip))
					ui.Text(func() string {
						total := len(itemsSig.Get())
						if total == 0 {
							return "第 0 / 0 张"
						}
						i := min(max(indexSig.Get(), 0)+1, total)
						label := fmt.Sprintf("第 %d / %d 张", i, total)
						if listLoadingSig.Get() {
							return label + " · 正在同步目录图片…"
						}
						if listErrSig.Get() != "" {
							return label + " · 部分分页读取失败，仅显示已获取图片"
						}
						return label
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }), style.SingleLine(true))
				})
				ui.Text(func() string { return fmt.Sprintf("%d%%", int(zoom.Get()*100+0.5)) }).Style(
					style.Width(theme.FileViewerZoomLabelW), style.NoShrink(true),
					style.FontSize(theme.FontLabel), style.TextAlign(style.Center),
					style.TextColor(func() style.Color { return pal().ChipText }),
				)
				viewerButton("缩小", func() { zoomBy(1 / theme.ViewerZoomStep) }, false, nil, pal)
				viewerButton("放大", func() { zoomBy(theme.ViewerZoomStep) }, false, nil, pal)
				viewerButton("适应窗口", resetView, false, nil, pal)
			})

			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Box().Style(style.Width(theme.ViewerNavButtonSize+theme.Space4), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					viewerButton("‹", goPrev, false, func() bool { return indexSig.Get() <= 0 }, pal)
				})

				stage := ui.Box().Style(
					style.Grow(1), style.Width(style.Fill), style.Height(style.Fill),
					style.MinWidth(0), style.Overflow(style.Clip),
					style.Align(style.Center), style.Justify(style.Center),
				)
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
				}).Children(func() {
					ui.Show(func() bool { return curSrc.Get() != nil }, func() {
						ui.Image(curSrc).Fit(ui.Contain).Style(style.Dynamic(func() style.Attr {
							aw, ah := stageDims()
							w, h := viewerFitSize(float32(curW.Get()), float32(curH.Get()), aw, ah, 1)
							if w <= 0 || h <= 0 {
								w, h = 1, 1
							}
							return style.Of(
								style.Width(w), style.Height(h),
								style.Scale(zoom.Get()), style.Translate(panX.Get(), panY.Get()),
							)
						}))
					}, func() {
						ui.Text(func() string {
							if origErrText.Get() != "" && thumbErrText.Get() != "" {
								return "图片加载失败：" + origErrText.Get()
							}
							return "正在加载图片预览…"
						}).Style(style.FontSize(theme.FontBody), style.TextColor(func() style.Color { return pal().Muted }), style.TextAlign(style.Center))
					})
				})

				ui.Box().Style(style.Width(theme.ViewerNavButtonSize+theme.Space4), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					viewerButton("›", goNext, false, func() bool { return indexSig.Get()+1 >= len(itemsSig.Get()) }, pal)
				})
			})

			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(theme.ViewerBottomBarHeight),
				style.NoShrink(true),
				style.Padding(0, theme.Space4),
				style.Align(style.Center),
				style.Gap(theme.Space3),
				style.Background(func() style.Color { return pal().ChipBg }),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1), style.Overflow(style.Clip)).Children(func() {
					ui.Text(func() string {
						entry, ok := current()
						if !ok {
							return ""
						}
						parts := make([]string, 0, 3)
						if curSrc.Get() != nil && shownPath.Get() == entry.Path && curW.Get() > 0 && curH.Get() > 0 {
							parts = append(parts, fmt.Sprintf("%d×%d", curW.Get(), curH.Get()))
						}
						parts = append(parts, components.FormatBytes(entry.SizeBytes))
						if label := fileTimeLabel(entry.ModifiedMillis, entry.ModifiedAt); label != "--" {
							parts = append(parts, label)
						}
						return strings.Join(parts, " · ")
					}).Style(style.FontSize(theme.FontLabel), style.TextColor(func() style.Color { return pal().ChipText }), style.SingleLine(true), style.Overflow(style.Clip))
					ui.Text(func() string {
						if origErrText.Get() != "" {
							return "原图加载失败，当前显示预览图 · 滚轮缩放 · 拖拽平移 · 左右方向键或 ‹ › 翻页 · Esc 关闭"
						}
						if !origLoaded.Get() || origLoading.Get() {
							return "正在加载原图 · 滚轮缩放 · 拖拽平移 · 双击适应窗口 · 左右方向键或 ‹ › 翻页 · Esc 关闭"
						}
						return "滚轮缩放 · 拖拽平移 · 双击适应窗口 · 左右方向键或 ‹ › 翻页 · Esc 关闭"
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }), style.SingleLine(true), style.Overflow(style.Clip))
				})
				viewerButton("下载", func() {
					entry, ok := current()
					if !ok || sh.filesModel == nil {
						return
					}
					sh.fileRequestDownload(sh.filesModel, []app.FileEntry{entry})
				}, false, func() bool { return sh.filesModel != nil && sh.filesModel.downloadPicking.Get() }, pal)
			})
		})
}
