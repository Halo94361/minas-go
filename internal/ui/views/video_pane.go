package views

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

var openNativeVideoPlayer = func(url string) (*ui.VideoPlayer, error) {
	return video.OpenURL(url)
}

func formatVideoClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int64(d / time.Second)
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func nextPlaybackRate(current float64) float64 {
	switch {
	case math.Abs(current-1.0) < 0.05:
		return 1.5
	case math.Abs(current-1.5) < 0.05:
		return 2.0
	case math.Abs(current-2.0) < 0.05:
		return 0.5
	default:
		return 1.0
	}
}

func seekBarFraction(x, width float32) float64 {
	if width <= 0 {
		return 0
	}
	f := float64(x / width)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func playbackProgressFraction(pos, dur time.Duration) float32 {
	if dur <= 0 || pos <= 0 {
		return 0
	}
	f := float64(pos) / float64(dur)
	if f > 1 {
		return 1
	}
	return float32(f)
}

type videoStreamKey struct {
	Path    string
	Modify  string
	Size    uint64
	IsVideo bool
}

type videoURLResult struct {
	Path    string
	URL     string
	ErrText string
}

type videoOpenResult struct {
	Player  *ui.VideoPlayer
	ErrText string
}

// videoPaneController 在查看器作用域内管理原生视频播放器生命周期与控制条状态。
// 所有 VideoPlayer 方法均在主线程调用。
type videoPaneController struct {
	svc app.AlbumService

	playerSig *ui.Signal[*ui.VideoPlayer]
	errSig    *ui.Signal[string]
	volSig    *ui.Signal[float64]
	rateSig   *ui.Signal[float64]
	mutedSig  *ui.Signal[bool]
}

func newVideoPaneController(svc app.AlbumService, currentPhoto func() (app.PhotoItem, bool)) *videoPaneController {
	ctrl := &videoPaneController{
		svc:       svc,
		playerSig: ui.NewSignal[*ui.VideoPlayer](nil),
		errSig:    ui.NewSignal(""),
		volSig:    ui.NewSignal(1.0),
		rateSig:   ui.NewSignal(1.0),
		mutedSig:  ui.NewSignal(false),
	}

	closeCurrent := func() {
		if old := ctrl.playerSig.Peek(); old != nil {
			old.Pause()
			old.Close()
			ctrl.playerSig.Set(nil)
		}
	}

	srcKey := func() videoStreamKey {
		p, ok := currentPhoto()
		if !ok || !p.IsVideo || p.Path == "" {
			return videoStreamKey{}
		}
		return videoStreamKey{Path: p.Path, Modify: p.ModifyRaw, Size: p.SizeBytes, IsVideo: true}
	}

	urlAsync := ui.NewAsync(srcKey, func(ctx context.Context, key videoStreamKey) (videoURLResult, error) {
		if key.Path == "" || !key.IsVideo {
			return videoURLResult{}, nil
		}
		u, err := svc.VideoStreamURL(ctx, app.PhotoItem{Path: key.Path, ModifyRaw: key.Modify, SizeBytes: key.Size, IsVideo: true})
		if err != nil {
			return videoURLResult{Path: key.Path, ErrText: err.Error()}, nil
		}
		return videoURLResult{Path: key.Path, URL: u}, nil
	})

	// 当前视频路径一切换立即停掉旧播放器声音，避免切换间隙串音。
	ui.Watch(func() string {
		p, ok := currentPhoto()
		if !ok || !p.IsVideo {
			return ""
		}
		return p.Path
	}, func(_, _ string) {
		closeCurrent()
		ctrl.errSig.Set("")
	})

	ui.WatchFunc(func() videoURLResult { return urlAsync.Get() }, func(res videoURLResult, _ videoURLResult) {
		if res.Path == "" {
			return
		}
		if cur, ok := currentPhoto(); !ok || !cur.IsVideo || cur.Path != res.Path {
			return
		}
		closeCurrent()
		if res.ErrText != "" {
			ctrl.errSig.Set(res.ErrText)
			return
		}
		p, err := openNativeVideoPlayer(res.URL)
		if err != nil {
			ctrl.errSig.Set(err.Error())
			return
		}
		p.SetLoop(false)
		p.SetVolume(ctrl.volSig.Peek())
		p.SetRate(ctrl.rateSig.Peek())
		if ctrl.mutedSig.Peek() {
			p.SetMuted(true)
		}
		ctrl.errSig.Set("")
		ctrl.playerSig.Set(p)
	}, nil)

	ui.OnCleanup(closeCurrent)
	return ctrl
}

func (c *videoPaneController) togglePlay() {
	p := c.playerSig.Peek()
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

func (c *videoPaneController) seekBy(d time.Duration) {
	p := c.playerSig.Peek()
	if p == nil {
		return
	}
	next := p.Position() + d
	if next < 0 {
		next = 0
	}
	p.Seek(next)
}

func (c *videoPaneController) seekFraction(frac float64) {
	p := c.playerSig.Peek()
	if p == nil {
		return
	}
	dur := p.Duration()
	if dur <= 0 {
		return
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	p.Seek(time.Duration(frac * float64(dur)))
}

func (c *videoPaneController) toggleMute() {
	p := c.playerSig.Peek()
	next := !c.mutedSig.Peek()
	c.mutedSig.Set(next)
	if p != nil {
		p.SetMuted(next)
	}
}

func (c *videoPaneController) cycleRate() {
	next := nextPlaybackRate(c.rateSig.Peek())
	c.rateSig.Set(next)
	if p := c.playerSig.Peek(); p != nil {
		p.SetRate(next)
	}
}

// renderVideoStage 在查看器画面区域内渲染视频画面与控制条。
func (sh *Shell) renderVideoStage(ctrl *videoPaneController, currentPhoto func() (app.PhotoItem, bool), openExternal func(app.PhotoItem), pal func() theme.ViewerPalette) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Overflow(style.Clip),
		).Children(func() {
			ui.DynamicOn(func() *ui.VideoPlayer { return ctrl.playerSig.Get() }, func(p *ui.VideoPlayer) {
				if p != nil {
					ui.Video(p).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
					return
				}
				ui.Column().Style(style.Align(style.Center), style.Gap(theme.Space3)).Children(func() {
					ui.Show(func() bool { return ctrl.errSig.Get() != "" }, func() {
						ui.Text("原生播放器无法解码该视频或读取流失败").Style(style.FontSize(theme.FontLabel), style.TextColor(func() style.Color { return pal().ChipText }))
						ui.Text(func() string { return ctrl.errSig.Get() }).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().Muted }), style.MaxWidth(560))
						viewerButton("用外部播放器播放", func() {
							if photo, ok := currentPhoto(); ok {
								openExternal(photo)
							}
						}, false, nil, pal)
					}, func() {
						ui.Text("正在准备视频流…").Style(style.FontSize(theme.FontBody), style.TextColor(func() style.Color { return pal().Muted }))
					})
				})
			})
		})

		// 视频控制栏
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(theme.VideoControlBarH),
			style.Padding(0, theme.Space3),
			style.Align(style.Center),
			style.Gap(theme.Space3),
			style.Background(func() style.Color { return pal().ChipBg }),
			style.BorderColor(func() style.Color { return pal().Border }),
		).Children(func() {
			playLabel := func() string {
				p := ctrl.playerSig.Get()
				if p != nil && p.IsPlaying() {
					return "暂停"
				}
				return "播放"
			}
			// 使用文本函数按钮使标签随播放状态刷新
			videoTextButton(playLabel, ctrl.togglePlay, pal)
			videoTextButton(func() string { return "-10s" }, func() { ctrl.seekBy(-10 * time.Second) }, pal)
			videoTextButton(func() string { return "+10s" }, func() { ctrl.seekBy(10 * time.Second) }, pal)
			ui.Text(func() string {
				p := ctrl.playerSig.Get()
				if p == nil {
					return "00:00 / 00:00"
				}
				return formatVideoClock(p.Position()) + " / " + formatVideoClock(p.Duration())
			}).Style(style.FontSize(theme.FontCaption), style.TextColor(func() style.Color { return pal().ChipText }), style.NoShrink(true))

			// 进度条（可点击跳转与拖动）
			seekBox := ui.Box().Style(
				style.Grow(1),
				style.Height(theme.VideoSeekHitBoxH),
				style.Align(style.Start),
				style.Justify(style.Center),
			)
			progress := ui.NewSignal(float32(0))
			ui.WatchFunc(func() float32 {
				p := ctrl.playerSig.Get()
				if p == nil {
					return 0
				}
				return playbackProgressFraction(p.Position(), p.Duration())
			}, func(v float32, _ float32) {
				progress.Set(v)
			}, nil)
			seekDragging := false
			seekBox.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 && ev.Kind != ui.PointerMove {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					seekDragging = true
					frac := seekBarFraction(ev.X, seekBox.LayoutBounds().W)
					ctrl.seekFraction(frac)
					progress.Set(float32(frac))
				case ui.PointerMove:
					if seekDragging {
						frac := seekBarFraction(ev.X, seekBox.LayoutBounds().W)
						ctrl.seekFraction(frac)
						progress.Set(float32(frac))
					}
				case ui.PointerRelease, ui.PointerCancel:
					if seekDragging {
						seekDragging = false
						frac := seekBarFraction(ev.X, seekBox.LayoutBounds().W)
						ctrl.seekFraction(frac)
						progress.Set(float32(frac))
					}
				}
			}).Children(func() {
				ui.Box().Style(
					style.Width(style.Fill),
					style.Height(theme.VideoSeekBarTrackH),
					style.Radius(theme.RadiusPill),
					style.Background(func() style.Color { return pal().Border }),
					style.Overflow(style.Clip),
				).Children(func() {
					ui.Box().Style(
						style.Height(theme.VideoSeekBarTrackH),
						style.Radius(theme.RadiusPill),
						style.Background(style.Palette.Accent),
						style.Dynamic(func() style.Attr { return style.Width(style.Percent(progress.Get() * 100)) }),
					)
				})
			})

			videoTextButton(func() string {
				if ctrl.mutedSig.Get() {
					return "取消静音"
				}
				return "静音"
			}, ctrl.toggleMute, pal)
			ui.Watch(ctrl.volSig.Get, func(v float64, _ float64) {
				if p := ctrl.playerSig.Peek(); p != nil && math.Abs(p.Volume()-v) > 0.001 {
					p.SetVolume(v)
				}
			})
			ui.Slider(ctrl.volSig, 0, 1).Style(style.Width(theme.VideoVolumeSliderW), style.NoShrink(true))
			videoTextButton(func() string {
				r := ctrl.rateSig.Get()
				return fmt.Sprintf("%.1fx", r)
			}, ctrl.cycleRate, pal)
		})
	})
}

func videoTextButton(label func() string, onClick func(), pal func() theme.ViewerPalette) ui.Element {
	return ui.ButtonBase().Style(
		style.Padding(theme.Space1, theme.Space2),
		style.Radius(theme.RadiusPill),
		style.NoShrink(true),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(style.FontSize(theme.FontCaption), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }))
	})
}
