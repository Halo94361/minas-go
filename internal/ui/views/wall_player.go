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
}

func newWallPlayerModel() *wallPlayerModel {
	return &wallPlayerModel{
		openSig:   ui.NewSignal(false),
		itemSig:   ui.NewSignal(wallPlayItem{}),
		playerSig: ui.NewSignal[*ui.VideoPlayer](nil),
		errSig:    ui.NewSignal(""),
		volSig:    ui.NewSignal(1.0),
		rateSig:   ui.NewSignal(1.0),
		mutedSig:  ui.NewSignal(false),
	}
}

func (sh *Shell) ensureWallPlayer() *wallPlayerModel {
	if sh.wallPlayer == nil {
		sh.wallPlayer = newWallPlayerModel()
	}
	return sh.wallPlayer
}

func (sh *Shell) wallPlayerLayer() {
	wp := sh.ensureWallPlayer()
	closePlayer := func() {
		if old := wp.playerSig.Peek(); old != nil {
			old.Pause()
			old.Close()
			wp.playerSig.Set(nil)
		}
	}
	closeAll := func() {
		closePlayer()
		wp.openSig.Set(false)
	}
	ui.OnCleanup(closePlayer)
	ui.Watch(wp.openSig.Get, func(open bool, _ bool) {
		if !open {
			closePlayer()
		}
	})
	ui.Watch(wp.itemSig.Get, func(item wallPlayItem, _ wallPlayItem) {
		closePlayer()
		wp.errSig.Set("")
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

	ui.DialogBase(wp.openSig, func(backdrop, panel ui.Element) {
		pal := sh.viewerPalette()
		backdrop.Style(style.Background(func() style.Color { return pal().Backdrop }))
		panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(14, 18, 28)), components.ViewerDialogMotionStyle())

		panel.OverlayShortcut(0, ui.KeyEscape, closeAll).
			OverlayShortcut(0, ui.KeySpace, func() {
				p := wp.playerSig.Peek()
				if p == nil {
					return
				}
				if p.IsPlaying() {
					p.Pause()
				} else {
					if p.Ended() {
						p.Seek(0)
					}
					p.Play()
				}
			}).
			OverlayShortcut(0, ui.KeyLeft, func() { wallPlayerSeekBy(wp, -10*time.Second) }).
			OverlayShortcut(0, ui.KeyRight, func() { wallPlayerSeekBy(wp, 10*time.Second) })

		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(
				style.Width(style.Fill), style.Height(theme.VideoControlBarH+theme.Space2),
				style.Padding(0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space3),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space1)).Children(func() {
					ui.Text(func() string { return wp.itemSig.Get().Name }).Style(
						style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold),
						style.TextColor(style.RGB(245, 247, 250)), style.SingleLine(true),
					)
					ui.Text(func() string {
						it := wp.itemSig.Get()
						if it.Total > 1 {
							return "使用本机 Media Foundation 解码 · 播放列表第 " + formatInt(it.Index+1) + " / " + formatInt(it.Total) + " 项"
						}
						return "使用本机 Media Foundation 解码 · 空格播放/暂停 · ← → 快退快进"
					}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.RGB(170, 180, 200)), style.SingleLine(true))
				})
				components.SecondaryButton("外部播放", func() {
					it := wp.itemSig.Peek()
					if it.Path != "" && sh.fileService != nil {
						closePlayer()
						sh.fileOpenExternal(app.FileEntry{Name: it.Name, Path: it.Path, Category: "video"})
					}
				})
				components.SoftButton("关闭", closeAll)
			})

			ui.Box().Style(
				style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
				style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip),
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

			wallPlayerControls(wp)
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

func wallPlayerControls(wp *wallPlayerModel) {
	ui.Row().Style(
		style.Width(style.Fill), style.Height(theme.VideoControlBarH),
		style.Padding(0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space3),
		style.Background(style.RGB(22, 28, 42)),
	).Children(func() {
		wallPlayerButton(func() string {
			if p := wp.playerSig.Get(); p != nil && p.IsPlaying() {
				return "暂停"
			}
			return "播放"
		}, func() {
			p := wp.playerSig.Peek()
			if p == nil {
				return
			}
			if p.IsPlaying() {
				p.Pause()
			} else {
				if p.Ended() {
					p.Seek(0)
				}
				p.Play()
			}
		})
		wallPlayerButton(func() string { return "-10s" }, func() { wallPlayerSeekBy(wp, -10*time.Second) })
		wallPlayerButton(func() string { return "+10s" }, func() { wallPlayerSeekBy(wp, 10*time.Second) })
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
	})
}
