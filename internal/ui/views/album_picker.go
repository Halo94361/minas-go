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

type albumPickerGroup struct {
	Key        string
	Title      string
	Items      []app.AlbumSummary
	Index      int
	IsEmptySet bool
}

// buildAlbumPickerGroups 按相册分类组织相册选择页分组，所有空相册统一归入末尾的空相册分组。
func buildAlbumPickerGroups(albums []app.AlbumSummary) []albumPickerGroup {
	type groupSpec struct {
		category string
		key      string
		title    string
	}
	specs := []groupSpec{
		{app.AlbumCategorySystem, "group:system", "系统相册"},
		{app.AlbumCategoryUser, "group:user", "我的相册"},
		{app.AlbumCategoryBackup, "group:backup", "备份相册"},
		{app.AlbumCategoryTravel, "group:travel", "旅行相册"},
		{app.AlbumCategoryScene, "group:scene", "智能分类"},
		{app.AlbumCategoryOther, "group:other", "其他相册"},
		{app.AlbumCategoryPeople, "group:people", "人物相册"},
	}
	byCat := make(map[string][]app.AlbumSummary)
	emptyItems := make([]app.AlbumSummary, 0)
	for _, item := range albums {
		if item.UUID == "" {
			continue
		}
		if item.Empty && item.UUID != "1" {
			emptyItems = append(emptyItems, item)
			continue
		}
		cat := item.Category
		known := false
		for _, spec := range specs {
			if spec.category == cat {
				known = true
				break
			}
		}
		if !known {
			cat = app.AlbumCategoryOther
		}
		byCat[cat] = append(byCat[cat], item)
	}
	groups := make([]albumPickerGroup, 0, len(specs)+1)
	for _, spec := range specs {
		items := byCat[spec.category]
		if len(items) == 0 {
			continue
		}
		groups = append(groups, albumPickerGroup{
			Key:   spec.key,
			Title: spec.title,
			Items: items,
			Index: len(groups),
		})
	}
	if len(emptyItems) > 0 {
		slices.SortFunc(emptyItems, func(a, b app.AlbumSummary) int {
			return strings.Compare(a.Name, b.Name)
		})
		groups = append(groups, albumPickerGroup{
			Key:        "group:empty",
			Title:      "空相册",
			Items:      emptyItems,
			Index:      len(groups),
			IsEmptySet: true,
		})
	}
	return groups
}

type albumListResult struct {
	Items   []app.AlbumSummary
	ErrText string
}

func (sh *Shell) albumPickerContent(svc app.AlbumService, m *albumModel) {
	reloadTick := ui.NewSignal(0)
	itemsSig := ui.NewSignalFunc[[]app.AlbumSummary](nil, func(a, b []app.AlbumSummary) bool { return slices.Equal(a, b) })
	errSig := ui.NewSignal("")
	loadedSig := ui.NewSignal(false)

	async := ui.NewAsyncFunc(func() int { return reloadTick.Get() }, func(ctx context.Context, _ int) (albumListResult, error) {
		items, err := svc.Albums(ctx)
		if err != nil {
			return albumListResult{ErrText: err.Error()}, nil
		}
		return albumListResult{Items: items}, nil
	}, func(a, b int) bool { return a == b })
	ui.WatchFunc(func() albumListResult { return async.Get() }, func(res albumListResult, _ albumListResult) {
		if res.ErrText != "" {
			errSig.Set(res.ErrText)
			return
		}
		errSig.Set("")
		itemsSig.Set(append([]app.AlbumSummary(nil), res.Items...))
		loadedSig.Set(true)
	}, func(a, b albumListResult) bool {
		return a.ErrText == b.ErrText && slices.Equal(a.Items, b.Items)
	})

	components.PageFill(func() {
		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 1, RowSpan: 1}, func() {
			components.Panel(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
							ui.Text("相册").Style(style.FontSize(theme.FontHeading), theme.EmphasisWeight(style.Bold))
							components.StatusBadge("局域网直连", true)
						})
						ui.Text(func() string {
							if !loadedSig.Get() {
								return "正在读取设备上的相册分类"
							}
							groups := buildAlbumPickerGroups(itemsSig.Get())
							total := 0
							emptyCount := 0
							for _, g := range groups {
								if g.IsEmptySet {
									emptyCount = len(g.Items)
								} else {
									total += len(g.Items)
								}
							}
							return fmt.Sprintf("先选择要浏览的相册 · %d 个可用相册，%d 个空相册已单独归类", total, emptyCount)
						}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					})
					components.SoftButton("刷新", func() {
						svc.InvalidateAlbum()
						errSig.Set("")
						reloadTick.Update(func(n int) int { return n + 1 })
					}).Style(style.NoShrink(true))
				})
			}, sh.cardGlassOptions()...)
		})

		components.GridCell(components.GridPlace{ColStart: 1, ColSpan: 12, RowStart: 2, RowSpan: 1}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), components.PageSwitchStyle()).Children(func() {
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					components.ErrorState("无法读取相册列表", errSig.Peek(), "确认设备在线、证书有效后重试。", func() {
						errSig.Set("")
						reloadTick.Update(func(n int) int { return n + 1 })
					})
				}, func() {
					ui.Show(func() bool { return !loadedSig.Get() }, func() {
						components.LoadingState("正在读取相册列表", "通过局域网获取系统、备份与智能分类相册")
					}, func() {
						ui.Show(func() bool { return len(itemsSig.Get()) == 0 }, func() {
							components.EmptyState("设备上暂无相册", "可以点击右上角刷新重新获取相册列表。")
						}, func() {
							sh.albumPickerScroll(m, itemsSig)
						})
					})
				})
			})
		})
	})
}

func (sh *Shell) albumPickerScroll(m *albumModel, itemsSig *ui.Signal[[]app.AlbumSummary]) {
	groupsMemo := ui.NewMemoFunc(func() []albumPickerGroup {
		return buildAlbumPickerGroups(itemsSig.Get())
	}, nil)
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Grow(1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space3)).Children(func() {
			ui.For(groupsMemo.Get, func(g albumPickerGroup) string { return g.Key }, func(g albumPickerGroup) {
				sh.albumGroupPanel(m, g)
			})
		})
	})
}

func (sh *Shell) albumGroupPanel(m *albumModel, g albumPickerGroup) {
	components.Arrive(components.Panel(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
				ui.Text(g.Title).Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold), style.NoShrink(true))
				ui.Text(fmt.Sprintf("%d 个", len(g.Items))).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				ui.Box().Style(style.Grow(1))
				ui.Show(func() bool { return g.IsEmptySet }, func() {
					components.FilterPillDynamic(func() string {
						if m.emptyGroupOpenSig.Get() {
							return "收起空相册"
						}
						return "展开空相册"
					}, m.emptyGroupOpenSig.Get, func() {
						m.emptyGroupOpenSig.Update(func(v bool) bool { return !v })
					})
				}, func() {
					ui.Show(func() bool { return len(g.Items) > theme.AlbumGroupPreviewCount }, func() {
						components.FilterPillDynamic(func() string {
							if m.expandedGroups.Has(g.Key) {
								return "收起"
							}
							return fmt.Sprintf("展开全部 %d 个", len(g.Items))
						}, func() bool { return m.expandedGroups.Has(g.Key) }, func() {
							m.expandedGroups.Toggle(g.Key)
						})
					})
				})
			})
			ui.Show(func() bool { return g.IsEmptySet && !m.emptyGroupOpenSig.Get() }, func() {
				ui.Text("空相册已集中收纳在这一组中，展开后可查看或进入。").Style(
					style.FontSize(theme.FontCaption),
					style.TextColor(style.Palette.TextMuted),
				)
			}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space3)).Children(func() {
					ui.For(func() []app.AlbumSummary {
						if g.IsEmptySet || len(g.Items) <= theme.AlbumGroupPreviewCount || m.expandedGroups.Has(g.Key) {
							return g.Items
						}
						return g.Items[:theme.AlbumGroupPreviewCount]
					}, func(item app.AlbumSummary) string { return item.UUID }, func(item app.AlbumSummary) {
						sh.albumCard(m, g, item)
					})
				})
			})
		})
	}, sh.cardGlassOptions()...), components.StaggerDelay(g.Index))
}

func (sh *Shell) albumCard(m *albumModel, g albumPickerGroup, item app.AlbumSummary) {
	hover := ui.NewSignal(false)
	ui.Column().Role(ui.RoleButton).Label(item.Name).Tooltip(item.Name).
		Style(
			style.Width(theme.AlbumCardWidth),
			style.NoShrink(true),
			style.Radius(theme.RadiusMedium),
			style.Overflow(style.Clip),
			style.BorderWidth(theme.BorderWidthThin),
			style.Background(style.Palette.Surface),
			components.PressMotionStyle(),
			style.Dynamic(func() style.Attr {
				border := theme.CardBorder
				if hover.Get() {
					border = style.Palette.Accent
				}
				return style.BorderColor(border)
			}),
		).
		OnHover(func(in bool) { hover.Set(in) }).
		OnClick(func() { m.enterAlbum(item.UUID, item.Name) }).
		Children(func() {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(theme.AlbumCardCoverHeight),
				style.Background(theme.ThumbPlaceholder),
				style.Overflow(style.Clip),
			).Children(func() {
				if strings.TrimSpace(item.CoverPath) == "" {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text("暂无封面").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
					})
					return
				}
				sh.albumCoverImage(item)
			})
			ui.Column().Style(style.Width(style.Fill), style.Padding(theme.Space2), style.Gap(theme.Space1)).Children(func() {
				ui.Text(item.Name).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.SingleLine(true))
				ui.Text(albumCountLine(item)).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
		})
}

func (sh *Shell) albumCoverImage(item app.AlbumSummary) {
	quality := app.ThumbQualityMedium
	cover := app.PhotoItem{Path: item.CoverPath, ModifyRaw: item.CoverModify, SizeBytes: item.CoverSize, Name: item.Name}
	cacheKey := thumbCacheString(thumbReqKey{Path: cover.Path, Modify: cover.ModifyRaw, Size: cover.SizeBytes, Quality: quality})
	bmSrc := ui.NewSignal[ui.ImageSource](nil)
	if cached := sh.getThumbBitmap(cacheKey); cached != nil {
		bmSrc = ui.NewSignal[ui.ImageSource](cached)
	}
	type coverResult struct {
		Bitmap *ui.Bitmap
	}
	thumbAsync := ui.NewAsync(func() string { return cacheKey }, func(ctx context.Context, key string) (coverResult, error) {
		data, err := sh.albumService.Thumbnail(ctx, cover, quality)
		if err != nil {
			return coverResult{}, nil
		}
		bm, decErr := ui.DecodeBitmapScaled(data, theme.AlbumCardDecodeMaxSide)
		if decErr != nil {
			return coverResult{}, nil
		}
		return coverResult{Bitmap: bm}, nil
	})
	ui.WatchFunc(func() coverResult { return thumbAsync.Get() }, func(res coverResult, _ coverResult) {
		if res.Bitmap != nil {
			sh.putThumbBitmap(cacheKey, res.Bitmap)
			bmSrc.Set(res.Bitmap)
		}
	}, func(a, b coverResult) bool { return a.Bitmap == b.Bitmap })

	ui.Image(bmSrc).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
	ui.Show(func() bool { return bmSrc.Get() == nil }, func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text("封面加载中").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func albumCountLine(item app.AlbumSummary) string {
	count := "0 项"
	switch {
	case item.PhotoCount > 0 && item.VideoCount > 0:
		count = fmt.Sprintf("%d 张 · %d 视频", item.PhotoCount, item.VideoCount)
	case item.PhotoCount > 0:
		count = fmt.Sprintf("%d 张", item.PhotoCount)
	case item.VideoCount > 0:
		count = fmt.Sprintf("%d 个视频", item.VideoCount)
	default:
		count = "空相册"
	}
	if item.Meta != "" {
		return item.Meta + " · " + count
	}
	return count
}
