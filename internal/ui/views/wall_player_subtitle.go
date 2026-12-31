package views

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

var wallSubFontSizes = []float32{24, 30, 38}

type wallSubTrackKey struct {
	VideoPath string
	Reload    int
}

type wallSubTrackResult struct {
	VideoPath string
	Tracks    []app.SubtitleTrack
	ErrText   string
}

type wallSubTextKey struct {
	SubPath string
	Reload  int
}

type wallSubTextResult struct {
	SubPath string
	Cues    []app.SubtitleCue
	ErrText string
}

type wallOnlineSearchKey struct {
	VideoPath string
	Keyword   string
	Seq       int
}

type wallOnlineSearchResult struct {
	Seq     int
	Keyword string
	Results []app.OnlineSubtitleResult
	ErrText string
}

type wallOnlineAddKey struct {
	VideoPath    string
	Keyword      string
	ExpectedName string
	Index        int
	Seq          int
}

type wallOnlineAddResult struct {
	Seq          int
	Tracks       []app.SubtitleTrack
	SelectedPath string
	ErrText      string
}

func (sh *Shell) setupWallPlayerWatchers(wp *wallPlayerModel) {
	trackAsync := ui.NewAsync(func() wallSubTrackKey {
		it := wp.itemSig.Get()
		_ = wp.subReloadVer.Get()
		if !wp.openSig.Get() || it.Path == "" || sh.webHostService == nil {
			return wallSubTrackKey{}
		}
		return wallSubTrackKey{VideoPath: it.Path, Reload: wp.subReloadVer.Peek()}
	}, func(ctx context.Context, key wallSubTrackKey) (wallSubTrackResult, error) {
		if key.VideoPath == "" || sh.webHostService == nil {
			return wallSubTrackResult{}, nil
		}
		tracks, err := sh.webHostService.VideoSubtitleTracks(ctx, key.VideoPath)
		res := wallSubTrackResult{VideoPath: key.VideoPath, Tracks: tracks}
		if err != nil {
			res.ErrText = err.Error()
		}
		return res, nil
	})
	ui.WatchFunc(func() wallSubTrackResult { return trackAsync.Get() }, func(res wallSubTrackResult, _ wallSubTrackResult) {
		if res.VideoPath == "" || res.VideoPath != wp.itemSig.Peek().Path {
			return
		}
		wp.subTracks = res.Tracks
		wp.subTracksVer.Update(func(n int) int { return n + 1 })
		if res.ErrText != "" {
			wp.subStatusSig.Set(res.ErrText)
		} else if len(res.Tracks) == 0 {
			wp.subStatusSig.Set("未找到同目录或已登记的外挂字幕，可尝试下方在线搜索")
		} else {
			wp.subStatusSig.Set(fmt.Sprintf("共 %d 个字幕可选，已优先匹配同名/同集字幕", len(res.Tracks)))
		}
		if wp.manualSubPath == "" && wp.subSelectedPath.Peek() == "" {
			for _, t := range res.Tracks {
				if t.AutoMatch {
					wp.subSelectedPath.Set(t.Path)
					break
				}
			}
		}
	}, nil)

	textAsync := ui.NewAsync(func() wallSubTextKey {
		p := wp.subSelectedPath.Get()
		_ = wp.subReloadVer.Get()
		if !wp.openSig.Get() || p == "" || sh.webHostService == nil {
			return wallSubTextKey{}
		}
		return wallSubTextKey{SubPath: p, Reload: wp.subReloadVer.Peek()}
	}, func(ctx context.Context, key wallSubTextKey) (wallSubTextResult, error) {
		if key.SubPath == "" || sh.webHostService == nil {
			return wallSubTextResult{}, nil
		}
		text, err := sh.webHostService.ReadSubtitleText(ctx, key.SubPath)
		if err != nil {
			return wallSubTextResult{SubPath: key.SubPath, ErrText: err.Error()}, nil
		}
		cues := app.ParseSubtitleCues(text)
		return wallSubTextResult{SubPath: key.SubPath, Cues: cues}, nil
	})
	ui.WatchFunc(func() wallSubTextResult { return textAsync.Get() }, func(res wallSubTextResult, _ wallSubTextResult) {
		if res.SubPath == "" || res.SubPath != wp.subSelectedPath.Peek() {
			return
		}
		wp.subCues = res.Cues
		wp.subCuesVer.Update(func(n int) int { return n + 1 })
		if res.ErrText != "" {
			wp.subStatusSig.Set(res.ErrText)
		} else if len(res.Cues) == 0 {
			wp.subStatusSig.Set("字幕文件未解析出有效时间段（支持 SRT / ASS / VTT）")
		} else {
			wp.subStatusSig.Set(fmt.Sprintf("已加载 %d 条字幕", len(res.Cues)))
		}
	}, nil)

	ui.Watch(wp.subSelectedPath.Get, func(path string, _ string) {
		if path == "" {
			wp.subCues = nil
			wp.subCuesVer.Update(func(n int) int { return n + 1 })
			wp.subStatusSig.Set("字幕已关闭")
			return
		}
		wp.subStatusSig.Set("正在加载字幕文件…")
	})

	ui.WatchFunc(func() string {
		if !wp.openSig.Get() || wp.subSelectedPath.Get() == "" {
			return ""
		}
		_ = wp.subCuesVer.Get()
		p := wp.playerSig.Get()
		if p == nil {
			return ""
		}
		pos := p.Position()
		offset := time.Duration(wp.subOffsetSig.Get() * float64(time.Second))
		return app.SubtitleTextAt(wp.subCues, pos, offset)
	}, func(v string, _ string) { wp.subTextSig.Set(v) }, func(a, b string) bool { return a == b })

	// 自动连播：跟随播放器季度秒位置时钟检查自然播完状态。
	ui.Watch(func() bool {
		if !wp.openSig.Get() || !wp.autoNextSig.Get() {
			return false
		}
		p := wp.playerSig.Get()
		if p == nil {
			return false
		}
		_ = p.Position()
		return p.Ended()
	}, func(ended bool, _ bool) {
		if !ended || !wp.openSig.Peek() || !wp.autoNextSig.Peek() {
			return
		}
		idx := wallCurrentPlaylistIndex(wp)
		if idx >= 0 && idx+1 < len(wp.playlist) {
			sh.playWallIndex(wp, idx+1)
		}
	})

	searchAsync := ui.NewAsync(func() wallOnlineSearchKey { return wp.onlineSearchReq.Get() }, func(ctx context.Context, key wallOnlineSearchKey) (wallOnlineSearchResult, error) {
		if key.Seq == 0 || sh.webHostService == nil {
			return wallOnlineSearchResult{}, nil
		}
		results, err := sh.webHostService.SearchOnlineSubtitles(ctx, key.VideoPath, key.Keyword)
		res := wallOnlineSearchResult{Seq: key.Seq, Keyword: key.Keyword, Results: results}
		if err != nil {
			res.ErrText = err.Error()
		}
		return res, nil
	})
	ui.WatchFunc(func() wallOnlineSearchResult { return searchAsync.Get() }, func(res wallOnlineSearchResult, _ wallOnlineSearchResult) {
		if res.Seq == 0 || res.Seq != wp.onlineSearchedSeq {
			return
		}
		wp.onlineBusySig.Set(false)
		wp.onlineResults = res.Results
		wp.onlineVer.Update(func(n int) int { return n + 1 })
		if res.ErrText != "" {
			wp.onlineResultKey = ""
			wp.onlineStatusSig.Set(res.ErrText)
			return
		}
		wp.onlineResultKey = res.Keyword
		if len(res.Results) == 0 {
			wp.onlineStatusSig.Set("没有搜到匹配字幕，可换中英文片名或精简关键词重试")
		} else {
			wp.onlineStatusSig.Set(fmt.Sprintf("找到 %d 条候选，点击一条即可添加并加载", len(res.Results)))
		}
	}, nil)

	addAsync := ui.NewAsync(func() wallOnlineAddKey { return wp.onlineAddReq.Get() }, func(ctx context.Context, key wallOnlineAddKey) (wallOnlineAddResult, error) {
		if key.Seq == 0 || sh.webHostService == nil {
			return wallOnlineAddResult{}, nil
		}
		out, err := sh.webHostService.AddOnlineSubtitle(ctx, app.AddOnlineSubtitleRequest{
			VideoPath: key.VideoPath, Keyword: key.Keyword, Index: key.Index, ExpectedName: key.ExpectedName,
		})
		res := wallOnlineAddResult{Seq: key.Seq, Tracks: out.Tracks, SelectedPath: out.SelectedPath}
		if err != nil {
			res.ErrText = err.Error()
		}
		return res, nil
	})
	ui.WatchFunc(func() wallOnlineAddResult { return addAsync.Get() }, func(res wallOnlineAddResult, _ wallOnlineAddResult) {
		if res.Seq == 0 || res.Seq != wp.onlineAddSeq {
			return
		}
		wp.addingOnlineIdx.Set(-1)
		if res.ErrText != "" {
			wp.onlineStatusSig.Set(res.ErrText)
			return
		}
		wp.subTracks = res.Tracks
		wp.subTracksVer.Update(func(n int) int { return n + 1 })
		wp.onlineStatusSig.Set("字幕已添加并加载")
		if res.SelectedPath != "" {
			wp.manualSubPath = res.SelectedPath
			wp.subSelectedPath.Set(res.SelectedPath)
		}
		wp.subPanelOpenSig.Set(false)
	}, nil)
}

func (sh *Shell) submitWallOnlineSearch(wp *wallPlayerModel) {
	if sh.webHostService == nil {
		return
	}
	kw := strings.TrimSpace(wp.onlineKeyword.Peek())
	if kw == "" {
		wp.onlineStatusSig.Set("请输入影片名或剧集编号再搜索")
		return
	}
	wp.onlineSearchSeq++
	wp.onlineSearchedSeq = wp.onlineSearchSeq
	wp.onlineSearchedKey = kw
	wp.onlineBusySig.Set(true)
	wp.onlineStatusSig.Set("正在搜索在线字幕…")
	wp.onlineSearchReq.Set(wallOnlineSearchKey{
		VideoPath: wp.itemSig.Peek().Path, Keyword: kw, Seq: wp.onlineSearchSeq,
	})
}

func (sh *Shell) wallAddOnlineSubtitle(wp *wallPlayerModel, r app.OnlineSubtitleResult) {
	if sh.webHostService == nil || wp.addingOnlineIdx.Peek() != -1 || wp.onlineResultKey == "" {
		return
	}
	wp.onlineAddSeq++
	wp.addingOnlineIdx.Set(r.Index)
	wp.onlineStatusSig.Set("正在添加字幕到设备并下载…")
	wp.onlineAddReq.Set(wallOnlineAddKey{
		VideoPath: wp.itemSig.Peek().Path, Keyword: wp.onlineResultKey,
		Index: r.Index, ExpectedName: r.Name, Seq: wp.onlineAddSeq,
	})
}

func wallSubOffsetLabel(v float64) string {
	return fmt.Sprintf("当前 %+.1fs", v)
}

func wallNextSubFontSize(cur float32) float32 {
	for i, s := range wallSubFontSizes {
		if cur == s {
			return wallSubFontSizes[(i+1)%len(wallSubFontSizes)]
		}
	}
	return wallSubFontSizes[0]
}

func (sh *Shell) wallSubPanelLayer(wp *wallPlayerModel) {
	ui.Show(func() bool { return wp.subPanelOpenSig.Get() }, func() {
		ui.Column().Style(
			style.Position(style.Absolute), style.Right(theme.Space4), style.Bottom(theme.VideoControlBarH+theme.Space3),
			style.Width(480), style.Radius(theme.RadiusCard), style.Padding(theme.Space3), style.Gap(theme.Space2),
			style.Background(style.RGB(24, 30, 44)), style.BorderWidth(theme.BorderWidthThin), style.BorderColor(style.RGB(62, 74, 98)),
		).OnPointer(func(ui.PointerEvent) {}).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
				ui.Text("字幕与在线搜索").Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold), style.TextColor(style.RGB(240, 244, 252)), style.Grow(1))
				wallPlayerButton(func() string { return "刷新列表" }, func() {
					wp.subReloadVer.Update(func(n int) int { return n + 1 })
				})
			})

			wallPlayerButton(func() string { return "无字幕" }, func() {
				wp.manualSubPath = ""
				wp.subSelectedPath.Set("")
				wp.subPanelOpenSig.Set(false)
			}).Style(style.Background(func() style.Color {
				if wp.subSelectedPath.Get() == "" {
					return style.RGB(38, 68, 108)
				}
				return style.RGBA(0, 0, 0, 0)
			}))

			ui.ScrollView().Style(style.Width(style.Fill), style.Height(140)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
					ui.DynamicOn(func() int { return wp.subTracksVer.Get() }, func(_ int) {
						for _, t := range wp.subTracks {
							track := t
							wallPlayerButton(func() string { return track.Name }, func() {
								wp.manualSubPath = track.Path
								wp.subSelectedPath.Set(track.Path)
								wp.subPanelOpenSig.Set(false)
							}).Style(
								style.Width(style.Fill), style.Overflow(style.Clip),
								style.Background(func() style.Color {
									if wp.subSelectedPath.Get() == track.Path {
										return style.RGB(38, 68, 108)
									}
									return style.RGBA(0, 0, 0, 0)
								}),
							)
						}
					})
				})
			})

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
				ui.Text("延迟").Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(200, 210, 225)), style.NoShrink(true))
				wallPlayerButton(func() string { return "-0.5s" }, func() {
					wp.subOffsetSig.Set(math.Round((wp.subOffsetSig.Peek()-0.5)*2) / 2)
				})
				ui.Text(func() string { return wallSubOffsetLabel(wp.subOffsetSig.Get()) }).Style(
					style.FontSize(theme.FontCaption), style.TextColor(style.RGB(235, 240, 250)), style.MinWidth(44), style.TextAlign(style.Center),
				)
				wallPlayerButton(func() string { return "+0.5s" }, func() {
					wp.subOffsetSig.Set(math.Round((wp.subOffsetSig.Peek()+0.5)*2) / 2)
				})
				ui.Text("字号").Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(200, 210, 225)), style.NoShrink(true), style.MarginLeft(theme.Space2))
				wallPlayerButton(func() string { return fmt.Sprintf("字号 %d", int(wp.subFontSizeSig.Get())) }, func() {
					wp.subFontSizeSig.Set(wallNextSubFontSize(wp.subFontSizeSig.Peek()))
				})
			})

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGB(56, 66, 90)))
			ui.Text("在线字幕（点结果后下载到视频所在目录）").Style(style.FontSize(theme.FontCaption), theme.EmphasisWeight(style.Bold), style.TextColor(style.RGB(200, 210, 225)))
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
				input := ui.TextInput(wp.onlineKeyword)
				input.Label("在线字幕关键词")
				input.Placeholder("输入影片名，如 Cyberpunk Edgerunners S01E01")
				input.OnSubmit(func() { sh.submitWallOnlineSearch(wp) })
				input.Style(
					style.Basis(0), style.Grow(1), style.MinWidth(0), style.Height(theme.ControlHeight),
					style.Padding(theme.Space1, theme.Space2), style.Radius(theme.RadiusSmall),
					style.BorderWidth(theme.BorderWidthThin), style.BorderColor(style.RGB(70, 82, 110)),
					style.Background(style.RGB(16, 20, 32)), style.TextColor(style.RGB(240, 244, 252)), style.FontSize(theme.FontLabel),
				)
				components.SoftButton("搜索字幕", func() { sh.submitWallOnlineSearch(wp) }).Disabled(func() bool {
					return wp.onlineBusySig.Get()
				})
			})
			ui.Text(func() string {
				if s := wp.onlineStatusSig.Get(); s != "" {
					return s
				}
				return "内封图形字幕或切音轨可点右上角「外部播放」"
			}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(175, 186, 206)), style.MaxWidth(style.Fill))

			ui.ScrollView().Style(style.Width(style.Fill), style.Height(120)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
					ui.DynamicOn(func() int { return wp.onlineVer.Get() }, func(_ int) {
						for _, r := range wp.onlineResults {
							item := r
							wallPlayerButton(func() string { return item.Name }, func() {
								sh.wallAddOnlineSubtitle(wp, item)
							}).Style(
								style.Width(style.Fill), style.Overflow(style.Clip),
							).Disabled(func() bool {
								return wp.addingOnlineIdx.Get() != -1
							})
						}
					})
				})
			})
		})
	})
}
