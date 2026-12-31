package views

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

const (
	wallImmersiveTick       = 250 * time.Millisecond
	wallImmersiveIdleMaxSec = 12 // 12 * 250ms = 3 秒无鼠标移动自动隐藏控制栏与指针
)

type wallPlayItem struct {
	Name      string
	Path      string
	StreamURL string
	Index     int
	Total     int
}

type wallPlayerModel struct {
	openSig   *ui.Signal[bool]
	itemSig   *ui.Signal[wallPlayItem]
	playerSig *ui.Signal[*ui.VideoPlayer]
	errSig    *ui.Signal[string]
	volSig    *ui.Signal[float64]
	rateSig   *ui.Signal[float64]
	mutedSig  *ui.Signal[bool]

	closePlayerFn func()

	playlist    []app.WebPlayItem
	playlistVer *ui.Signal[int]
	autoNextSig *ui.Signal[bool]

	subTracks       []app.SubtitleTrack
	subTracksVer    *ui.Signal[int]
	subSelectedPath *ui.Signal[string]
	subCues         []app.SubtitleCue
	subCuesVer      *ui.Signal[int]
	subOffsetSig    *ui.Signal[float64]
	subFontSizeSig  *ui.Signal[float32]
	subTextSig      *ui.Signal[string]
	subStatusSig    *ui.Signal[string]
	subPanelOpenSig *ui.Signal[bool]
	subReloadVer    *ui.Signal[int]
	manualSubPath   string

	onlineKeyword     *ui.Signal[string]
	onlineSearchedKey string
	onlineSearchedSeq int
	onlineResultKey   string
	onlineResults     []app.OnlineSubtitleResult
	onlineVer         *ui.Signal[int]
	onlineBusySig     *ui.Signal[bool]
	onlineStatusSig   *ui.Signal[string]
	onlineSearchSeq   int
	onlineSearchReq   *ui.Signal[wallOnlineSearchKey]
	onlineAddSeq      int
	onlineAddReq      *ui.Signal[wallOnlineAddKey]
	addingOnlineIdx   *ui.Signal[int]

	listPanelOpenSig *ui.Signal[bool]
	fullSig          *ui.Signal[bool]
	chromeVisibleSig *ui.Signal[bool]
	cursorHiddenSig  *ui.Signal[bool]
	idleTicks        int
	setFullScreenFn  func(bool)
	isFullScreenFn   func() bool
}

func newWallPlayerModel() *wallPlayerModel {
	return &wallPlayerModel{
		openSig:         ui.NewSignal(false),
		itemSig:         ui.NewSignal(wallPlayItem{}),
		playerSig:       ui.NewSignal[*ui.VideoPlayer](nil),
		errSig:          ui.NewSignal(""),
		volSig:          ui.NewSignal(1.0),
		rateSig:         ui.NewSignal(1.0),
		mutedSig:        ui.NewSignal(false),
		playlistVer:     ui.NewSignal(0),
		autoNextSig:     ui.NewSignal(true),
		subTracksVer:    ui.NewSignal(0),
		subSelectedPath: ui.NewSignal(""),
		subCuesVer:      ui.NewSignal(0),
		subOffsetSig:    ui.NewSignal(0.0),
		subFontSizeSig:  ui.NewSignal(wallSubFontSizes[0]),
		subTextSig:      ui.NewSignal(""),
		subStatusSig:    ui.NewSignal(""),
		subPanelOpenSig: ui.NewSignal(false),
		subReloadVer:    ui.NewSignal(0),

		onlineKeyword:   ui.NewSignal(""),
		onlineVer:       ui.NewSignal(0),
		onlineBusySig:   ui.NewSignal(false),
		onlineStatusSig: ui.NewSignal(""),
		onlineSearchReq: ui.NewSignal(wallOnlineSearchKey{}),
		onlineAddReq:    ui.NewSignal(wallOnlineAddKey{}),
		addingOnlineIdx: ui.NewSignal(-1),

		listPanelOpenSig: ui.NewSignal(false),
		fullSig:          ui.NewSignal(false),
		chromeVisibleSig: ui.NewSignal(true),
		cursorHiddenSig:  ui.NewSignal(false),
	}
}

func (sh *Shell) ensureWallPlayer() *wallPlayerModel {
	if sh.wallPlayer == nil {
		sh.wallPlayer = newWallPlayerModel()
	}
	return sh.wallPlayer
}

func (wp *wallPlayerModel) wakeWallChrome() {
	wp.idleTicks = 0
	wp.chromeVisibleSig.Set(true)
	wp.cursorHiddenSig.Set(false)
}

func (sh *Shell) setupWallImmersive(wp *wallPlayerModel) {
	ui.Watch(wp.fullSig.Get, func(full bool, _ bool) {
		if full {
			wp.subPanelOpenSig.Set(false)
			wp.listPanelOpenSig.Set(false)
		}
		wp.wakeWallChrome()
	})
	ui.Watch(wp.openSig.Get, func(open bool, _ bool) {
		if !open {
			wp.idleTicks = 0
			wp.chromeVisibleSig.Set(true)
			wp.cursorHiddenSig.Set(false)
		}
	})

	c := ui.Current()
	alive := true
	var cancelTimer func()
	var tick func()
	tick = func() {
		if !alive {
			return
		}
		if wp.openSig.Peek() {
			if actual := wp.isFullScreenFn(); actual != wp.fullSig.Peek() {
				wp.fullSig.Set(actual)
			}
			if wp.fullSig.Peek() && wp.chromeVisibleSig.Peek() {
				if wp.subPanelOpenSig.Peek() || wp.listPanelOpenSig.Peek() {
					wp.idleTicks = 0
				} else {
					wp.idleTicks++
					if wp.idleTicks >= wallImmersiveIdleMaxSec {
						wp.chromeVisibleSig.Set(false)
						wp.cursorHiddenSig.Set(true)
					}
				}
			}
		}
		cancelTimer = c.After(wallImmersiveTick, tick)
	}
	cancelTimer = c.After(wallImmersiveTick, tick)
	ui.OnCleanup(func() {
		alive = false
		if cancelTimer != nil {
			cancelTimer()
		}
	})
}

func (sh *Shell) wallPlayerLayer() {
	wp := sh.ensureWallPlayer()
	if wp.setFullScreenFn == nil {
		wp.setFullScreenFn = func(v bool) {
			if sh.win != nil {
				sh.win.SetFullScreen(v)
			}
		}
	}
	if wp.isFullScreenFn == nil {
		wp.isFullScreenFn = func() bool {
			return sh.win != nil && sh.win.IsFullScreen()
		}
	}

	closePlayer := func() {
		if old := wp.playerSig.Peek(); old != nil {
			old.Pause()
			old.Close()
			wp.playerSig.Set(nil)
		}
	}
	wp.closePlayerFn = closePlayer

	ui.OnCleanup(closePlayer)
	ui.Watch(wp.openSig.Get, func(open bool, _ bool) {
		if !open {
			closePlayer()
			wp.subPanelOpenSig.Set(false)
			wp.listPanelOpenSig.Set(false)
			wp.subTextSig.Set("")
			if wp.isFullScreenFn() {
				wp.setFullScreenFn(false)
			}
			wp.fullSig.Set(false)
		}
	})
	ui.Watch(wp.itemSig.Get, func(item wallPlayItem, _ wallPlayItem) {
		closePlayer()
		wp.errSig.Set("")
		wp.subCues = nil
		wp.subCuesVer.Update(func(n int) int { return n + 1 })
		if !wp.openSig.Peek() || item.StreamURL == "" {
			return
		}
		p, err := openNativeVideoPlayer(item.StreamURL)
		if err != nil {
			wp.errSig.Set(err.Error())
			return
		}
		p.SetLoop(false)
		p.SetVolume(wp.volSig.Peek())
		p.SetRate(wp.rateSig.Peek())
		p.SetMuted(wp.mutedSig.Peek())
		p.Play()
		wp.playerSig.Set(p)
	})

	sh.setupWallPlayerWatchers(wp)
	sh.setupWallImmersive(wp)

	ui.DialogBase(wp.openSig, func(backdrop, panel ui.Element) {
		pal := sh.viewerPalette()
		backdrop.Style(style.Background(func() style.Color { return pal().Backdrop }))
		panel.Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(14, 18, 28)),
			components.ViewerDialogMotionStyle(),
			style.Cursor(func() style.CursorShape {
				if wp.cursorHiddenSig.Get() {
					return style.CursorNone
				}
				return 0
			}),
		).OnPointerMove(func(_, _ float32) {
			wp.wakeWallChrome()
		})

		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			wp.wakeWallChrome()
			switch {
			case wp.subPanelOpenSig.Peek():
				wp.subPanelOpenSig.Set(false)
			case wp.listPanelOpenSig.Peek():
				wp.listPanelOpenSig.Set(false)
			case wp.isFullScreenFn():
				sh.setWallFullScreen(wp, false)
			default:
				wp.openSig.Set(false)
			}
		}).
			OverlayShortcut(0, ui.KeyF11, func() { wp.wakeWallChrome(); sh.toggleWallFullScreen(wp) }).
			OverlayShortcut(0, ui.KeySpace, func() {
				wp.wakeWallChrome()
				wallPlayerTogglePlay(wp)
			}).
			OverlayShortcut(0, ui.KeyLeft, func() { wp.wakeWallChrome(); wallPlayerSeekBy(wp, -10*time.Second) }).
			OverlayShortcut(0, ui.KeyRight, func() { wp.wakeWallChrome(); wallPlayerSeekBy(wp, 10*time.Second) })

		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Show(func() bool { return !wp.fullSig.Get() }, func() {
				sh.wallPlayerTopBar(wp, false)
			})

			// 视频区域：非全屏占上下栏之间，全屏铺满整列，控制栏以绝对定位叠在画面上不挤压画面。
			videoArea := ui.Box().Style(
				style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
				style.Background(style.RGB(8, 10, 16)), style.Overflow(style.Clip),
			)
			videoArea.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerPress || ev.Button != 0 {
					return
				}
				wp.wakeWallChrome()
				if ev.Clicks == 2 {
					sh.toggleWallFullScreen(wp)
				}
				wallPlayerTogglePlay(wp)
			}).Children(func() {
				ui.Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.Align(style.Center), style.Justify(style.Center),
				).Children(func() {
					ui.DynamicOn(func() *ui.VideoPlayer { return wp.playerSig.Get() }, func(p *ui.VideoPlayer) {
						if p != nil {
							ui.Video(p).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
							return
						}
						ui.Column().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
							ui.Show(func() bool { return wp.errSig.Get() != "" }, func() {
								ui.Dynamic(func() {
									ui.Text("原生播放器无法解码该视频或读取流失败，可改用外部播放").Style(style.FontSize(theme.FontLabel), style.TextColor(style.RGB(235, 238, 245)))
									ui.Text(wp.errSig.Get()).Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(170, 180, 200)), style.MaxWidth(640))
								})
							}, func() {
								ui.Text("正在准备视频流…").Style(style.FontSize(theme.FontBody), style.TextColor(style.RGB(170, 180, 200)))
							})
						})
					})
				})

				sh.wallSubtitleOverlay(wp)
				sh.wallSubPanelLayer(wp)
				sh.wallListPanelLayer(wp)

				ui.Show(func() bool { return wp.fullSig.Get() && wp.chromeVisibleSig.Get() }, func() {
					sh.wallPlayerTopBar(wp, true)
				})
				ui.Show(func() bool { return wp.fullSig.Get() && wp.chromeVisibleSig.Get() }, func() {
					sh.wallPlayerControls(wp, true)
				})
			})

			ui.Show(func() bool { return !wp.fullSig.Get() }, func() {
				sh.wallPlayerControls(wp, false)
			})
		})
	})
}

func wallPlayerTogglePlay(wp *wallPlayerModel) {
	p := wp.playerSig.Peek()
	if p == nil {
		return
	}
	if p.IsPlaying() {
		p.Pause()
		return
	}
	if p.Ended() {
		p.Seek(0)
	}
	p.Play()
}

func (sh *Shell) wallPlayerTopBar(wp *wallPlayerModel, floating bool) {
	rowStyle := []style.Attr{
		style.Width(style.Fill), style.Height(theme.VideoControlBarH + theme.Space2),
		style.Padding(0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space3),
	}
	if floating {
		rowStyle = append(rowStyle,
			style.Position(style.Absolute), style.Left(0), style.Top(0),
			style.Background(style.RGBA(14, 18, 28, 0.88)),
		)
	} else {
		rowStyle = append(rowStyle, style.Background(style.RGB(14, 18, 28)))
	}
	ui.Row().Style(rowStyle...).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			wp.wakeWallChrome()
		}
	}).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
			ui.Text(func() string { return wp.itemSig.Get().Name }).Style(
				style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold),
				style.TextColor(style.RGB(245, 247, 250)), style.SingleLine(true),
			)
			ui.Text(func() string {
				it := wp.itemSig.Get()
				_ = wp.playlistVer.Get()
				total := it.Total
				if len(wp.playlist) > 0 {
					total = len(wp.playlist)
				}
				if total > 1 {
					return "本机 Media Foundation 解码 · 播放列表第 " + formatInt(it.Index+1) + " / " + formatInt(total) + " 项 · F11 全屏"
				}
				return "本机 Media Foundation 解码 · 左键画面暂停/播放 · 双击全屏 · F11 全屏"
			}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(170, 180, 200)), style.SingleLine(true))
		})
		components.SecondaryButtonDynamic(func() string {
			if wp.fullSig.Get() {
				return "退出全屏"
			}
			return "全屏"
		}, func() { sh.toggleWallFullScreen(wp) })
		components.SecondaryButton("外部播放", func() {
			it := wp.itemSig.Peek()
			if it.Path != "" && sh.fileService != nil {
				if wp.closePlayerFn != nil {
					wp.closePlayerFn()
				}
				sh.fileOpenExternal(app.FileEntry{Name: it.Name, Path: it.Path, Category: "video"})
			}
		})
		components.SoftButton("关闭", func() { wp.openSig.Set(false) })
	})
}

func (sh *Shell) wallSubtitleOverlay(wp *wallPlayerModel) {
	ui.Box().Style(
		style.Position(style.Absolute), style.Left(0), style.Right(0),
		style.Dynamic(func() style.Attr {
			if wp.fullSig.Get() && wp.chromeVisibleSig.Get() {
				return style.Bottom(theme.VideoControlBarH + theme.Space3)
			}
			return style.Bottom(theme.Space6)
		}),
		style.Align(style.Center), style.Justify(style.Center), style.Padding(0, theme.Space6),
	).Children(func() {
		ui.Show(func() bool { return wp.subTextSig.Get() != "" }, func() {
			ui.Box().Style(
				style.MaxWidth(style.Percent(86)), style.Radius(theme.RadiusSmall),
				style.Background(style.RGBA(0, 0, 0, 0.65)), style.Padding(theme.Space2, theme.Space3),
				style.Align(style.Center), style.Justify(style.Center),
			).Children(func() {
				ui.Text(func() string { return wp.subTextSig.Get() }).Style(
					style.Dynamic(func() style.Attr { return style.FontSize(wp.subFontSizeSig.Get()) }),
					theme.EmphasisWeight(style.Bold), style.TextColor(style.RGB(252, 253, 255)),
					style.TextAlign(style.Center),
				)
			})
		})
	})
}

func wallPlayerSeekBy(wp *wallPlayerModel, d time.Duration) {
	p := wp.playerSig.Peek()
	if p == nil {
		return
	}
	next := p.Position() + d
	if next < 0 {
		next = 0
	}
	p.Seek(next)
}

func wallPlayerSeekFraction(wp *wallPlayerModel, frac float64) {
	p := wp.playerSig.Peek()
	if p == nil || p.Duration() <= 0 {
		return
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	p.Seek(time.Duration(frac * float64(p.Duration())))
}

func formatInt(n int) string {
	return fmt.Sprint(n)
}

func wallPlayerButton(label func() string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Padding(theme.Space1, theme.Space2), style.Radius(theme.RadiusPill), style.NoShrink(true),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontCaption), theme.EmphasisWeight(style.Bold), style.TextColor(style.RGB(235, 238, 245)))
	})
}

func (sh *Shell) wallPlayerControls(wp *wallPlayerModel, floating bool) {
	rowStyle := []style.Attr{
		style.Width(style.Fill), style.Height(theme.VideoControlBarH),
		style.Padding(0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space3),
	}
	if floating {
		rowStyle = append(rowStyle,
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
			style.Background(style.RGBA(22, 28, 42, 0.88)),
		)
	} else {
		rowStyle = append(rowStyle, style.Background(style.RGB(22, 28, 42)))
	}
	ui.Row().Style(rowStyle...).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			wp.wakeWallChrome()
		}
	}).Children(func() {
		wallPlayerButton(func() string {
			if p := wp.playerSig.Get(); p != nil && p.IsPlaying() {
				return "暂停"
			}
			return "播放"
		}, func() { wallPlayerTogglePlay(wp) })
		wallPlayerButton(func() string { return "-10s" }, func() { wallPlayerSeekBy(wp, -10*time.Second) })
		wallPlayerButton(func() string { return "+10s" }, func() { wallPlayerSeekBy(wp, 10*time.Second) })

		wallPlayerButton(func() string { return "上一集" }, func() { sh.switchWallTrack(wp, -1) }).Disabled(func() bool {
			it := wp.itemSig.Get()
			_ = wp.playlistVer.Get()
			return wallTrackIndexOf(wp.playlist, it) <= 0
		})
		wallPlayerButton(func() string { return "下一集" }, func() { sh.switchWallTrack(wp, 1) }).Disabled(func() bool {
			it := wp.itemSig.Get()
			_ = wp.playlistVer.Get()
			idx := wallTrackIndexOf(wp.playlist, it)
			return idx < 0 || idx+1 >= len(wp.playlist)
		})
		wallPlayerButton(func() string {
			if wp.listPanelOpenSig.Get() {
				return "收起选集"
			}
			return "选集"
		}, func() {
			next := !wp.listPanelOpenSig.Peek()
			wp.subPanelOpenSig.Set(false)
			wp.listPanelOpenSig.Set(next)
		}).Disabled(func() bool {
			_ = wp.playlistVer.Get()
			return len(wp.playlist) <= 1
		})

		ui.Text(func() string {
			p := wp.playerSig.Get()
			if p == nil {
				return "00:00 / 00:00"
			}
			return formatVideoClock(p.Position()) + " / " + formatVideoClock(p.Duration())
		}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(200, 210, 225)), style.NoShrink(true))

		seekBox := ui.Box().Style(style.Grow(1), style.Height(theme.VideoSeekHitBoxH), style.Align(style.Start), style.Justify(style.Center))
		progress := ui.NewSignal(float32(0))
		ui.WatchFunc(func() float32 {
			p := wp.playerSig.Get()
			if p == nil {
				return 0
			}
			return playbackProgressFraction(p.Position(), p.Duration())
		}, func(v float32, _ float32) { progress.Set(v) }, nil)
		seekDragging := false
		seekBox.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 && ev.Kind != ui.PointerMove {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				seekDragging = true
			case ui.PointerMove:
				if !seekDragging {
					return
				}
			case ui.PointerRelease, ui.PointerCancel:
				seekDragging = false
			}
			frac := seekBarFraction(ev.X, seekBox.LayoutBounds().W)
			wallPlayerSeekFraction(wp, frac)
			progress.Set(float32(frac))
		}).Children(func() {
			ui.Box().Style(
				style.Width(style.Fill), style.Height(theme.VideoSeekBarTrackH),
				style.Radius(theme.RadiusPill), style.Background(style.RGB(60, 70, 92)), style.Overflow(style.Clip),
			).Children(func() {
				ui.Box().Style(
					style.Height(theme.VideoSeekBarTrackH), style.Radius(theme.RadiusPill), style.Background(style.Palette.Accent),
					style.Dynamic(func() style.Attr { return style.Width(style.Percent(progress.Get() * 100)) }),
				)
			})
		})

		wallPlayerButton(func() string {
			if wp.mutedSig.Get() {
				return "取消静音"
			}
			return "静音"
		}, func() {
			next := !wp.mutedSig.Peek()
			wp.mutedSig.Set(next)
			if p := wp.playerSig.Peek(); p != nil {
				p.SetMuted(next)
			}
		})
		ui.Watch(wp.volSig.Get, func(v float64, _ float64) {
			if p := wp.playerSig.Peek(); p != nil && math.Abs(p.Volume()-v) > 0.001 {
				p.SetVolume(v)
			}
		})
		ui.Slider(wp.volSig, 0, 1).Style(style.Width(theme.VideoVolumeSliderW), style.NoShrink(true))
		wallPlayerButton(func() string { return fmt.Sprintf("%.1fx", wp.rateSig.Get()) }, func() {
			next := nextPlaybackRate(wp.rateSig.Peek())
			wp.rateSig.Set(next)
			if p := wp.playerSig.Peek(); p != nil {
				p.SetRate(next)
			}
		})
		wallPlayerButton(func() string {
			if wp.subPanelOpenSig.Get() {
				return "收起字幕"
			}
			return "字幕"
		}, func() {
			next := !wp.subPanelOpenSig.Peek()
			wp.listPanelOpenSig.Set(false)
			wp.subPanelOpenSig.Set(next)
		})
	})
}
