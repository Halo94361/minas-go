package views

import (
	"context"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

func wallTrackIndexOf(playlist []app.WebPlayItem, item wallPlayItem) int {
	for i, it := range playlist {
		if it.Path == item.Path {
			return i
		}
	}
	return item.Index
}

func wallCurrentPlaylistIndex(wp *wallPlayerModel) int {
	return wallTrackIndexOf(wp.playlist, wp.itemSig.Peek())
}

func (sh *Shell) playWallIndex(wp *wallPlayerModel, idx int) {
	if idx < 0 || idx >= len(wp.playlist) || sh.webHostService == nil {
		return
	}
	target := wp.playlist[idx]
	if target.Path == "" || target.Path == wp.itemSig.Peek().Path {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	streamURL, err := sh.webHostService.PrepareWebVideoStream(ctx, target.Path, target.Name)
	cancel()
	if err != nil || streamURL == "" {
		msg := "无法创建视频流，请稍后重试"
		if err != nil {
			msg = err.Error()
		}
		wp.errSig.Set(msg)
		return
	}
	wp.manualSubPath = ""
	wp.subSelectedPath.Set("")
	wp.listPanelOpenSig.Set(false)
	wp.itemSig.Set(wallPlayItem{
		Name: target.Name, Path: target.Path, StreamURL: streamURL,
		Index: idx, Total: len(wp.playlist),
	})
}

func (sh *Shell) switchWallTrack(wp *wallPlayerModel, delta int) {
	idx := wallCurrentPlaylistIndex(wp)
	sh.playWallIndex(wp, idx+delta)
}

func (sh *Shell) setWallFullScreen(wp *wallPlayerModel, on bool) {
	wp.setFullScreenFn(on)
	wp.fullSig.Set(on)
}

func (sh *Shell) toggleWallFullScreen(wp *wallPlayerModel) {
	next := !wp.isFullScreenFn()
	sh.setWallFullScreen(wp, next)
}

func (sh *Shell) wallListPanelLayer(wp *wallPlayerModel) {
	ui.Show(func() bool { return wp.listPanelOpenSig.Get() }, func() {
		ui.Column().Style(
			style.Position(style.Absolute), style.Left(theme.Space4), style.Bottom(theme.VideoControlBarH+theme.Space3),
			style.Width(420), style.Radius(theme.RadiusCard), style.Padding(theme.Space3), style.Gap(theme.Space2),
			style.Background(style.RGB(24, 30, 44)), style.BorderWidth(theme.BorderWidthThin), style.BorderColor(style.RGB(62, 74, 98)),
		).OnPointer(func(ui.PointerEvent) {}).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
				ui.Text(func() string {
					_ = wp.playlistVer.Get()
					return "选集（共 " + formatInt(len(wp.playlist)) + " 集）"
				}).Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold), style.TextColor(style.RGB(240, 244, 252)), style.Grow(1))
				wallPlayerButton(func() string {
					if wp.autoNextSig.Get() {
						return "连播：开"
					}
					return "连播：关"
				}, func() {
					wp.autoNextSig.Set(!wp.autoNextSig.Peek())
				})
			})
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(320)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
					ui.DynamicOn(func() int { return wp.playlistVer.Get() }, func(_ int) {
						for i, item := range wp.playlist {
							trackIdx := i
							entry := item
							wallPlayerButton(func() string { return entry.Name }, func() {
								sh.playWallIndex(wp, trackIdx)
							}).Style(
								style.Width(style.Fill), style.Overflow(style.Clip),
								style.Background(func() style.Color {
									if trackIdx == wallCurrentPlaylistIndex(wp) && wp.itemSig.Get().Path == entry.Path {
										return style.RGB(38, 68, 108)
									}
									return style.RGBA(0, 0, 0, 0)
								}),
							)
						}
					})
				})
			})
		})
	})
}

func (sh *Shell) applyWallOpenVideoEvent(ev app.WebHostEvent) {
	if ev.StreamURL == "" {
		return
	}
	wp := sh.ensureWallPlayer()
	playlist := make([]app.WebPlayItem, 0, len(ev.Playlist))
	for _, item := range ev.Playlist {
		if item.Path != "" {
			playlist = append(playlist, item)
		}
	}
	if len(playlist) == 0 {
		playlist = append(playlist, app.WebPlayItem{Path: ev.MediaPath, Name: ev.Name})
	}
	wp.playlist = playlist
	wp.playlistVer.Update(func(n int) int { return n + 1 })
	wp.manualSubPath = ""
	wp.subTracks = nil
	wp.subTracksVer.Update(func(n int) int { return n + 1 })
	wp.subSelectedPath.Set("")
	wp.subCues = nil
	wp.subCuesVer.Update(func(n int) int { return n + 1 })
	wp.subTextSig.Set("")
	wp.subOffsetSig.Set(0)
	wp.subPanelOpenSig.Set(false)
	wp.listPanelOpenSig.Set(false)
	wp.onlineResults = nil
	wp.onlineResultKey = ""
	wp.onlineVer.Update(func(n int) int { return n + 1 })
	if ev.Name == "" {
		for _, it := range playlist {
			if it.Path == ev.MediaPath {
				ev.Name = it.Name
				break
			}
		}
	}
	wp.itemSig.Set(wallPlayItem{
		Name: ev.Name, Path: ev.MediaPath, StreamURL: ev.StreamURL, Index: ev.Index, Total: len(playlist),
	})
	wp.openSig.Set(true)
}
