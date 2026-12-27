package views

import (
	"context"
	"errors"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

var openLiveDataPlayer = func(data []byte) (*ui.VideoPlayer, error) {
	return video.OpenData(data)
}

var openLiveURLPlayer = func(url string) (*ui.VideoPlayer, error) {
	return video.OpenURL(url)
}

type liveVideoRequest struct {
	Seq   int
	Photo app.PhotoItem
}

type liveVideoResult struct {
	Seq     int
	Path    string
	Source  app.LiveVideoSource
	ErrText string
}

type liveWatchKey struct {
	Path string
	Open bool
}

// livePhotoController 在查看器内管理 Live 实况视频的加载、内存播放与播完回到静态照片的切换。
// VideoPlayer 的创建、控制与关闭均在主线程执行。
type livePhotoController struct {
	svc app.AlbumService

	playerSig     *ui.Signal[*ui.VideoPlayer]
	activeSig     *ui.Signal[bool]
	loadingSig    *ui.Signal[bool]
	errSig        *ui.Signal[string]
	reqSig        *ui.Signal[liveVideoRequest]
	seq           int
	mp4Keep       []byte
	requestReload func()
}

func newLivePhotoController(svc app.AlbumService, currentPhoto func() (app.PhotoItem, bool), viewerOpen *ui.Signal[bool]) *livePhotoController {
	ctrl := &livePhotoController{
		svc:        svc,
		playerSig:  ui.NewSignal[*ui.VideoPlayer](nil),
		activeSig:  ui.NewSignal(false),
		loadingSig: ui.NewSignal(false),
		errSig:     ui.NewSignal(""),
		reqSig:     ui.NewSignal(liveVideoRequest{}),
	}

	closePlayer := func() {
		if old := ctrl.playerSig.Peek(); old != nil {
			old.Pause()
			old.Close()
			ctrl.playerSig.Set(nil)
		}
		ctrl.mp4Keep = nil
	}
	stop := func() {
		ctrl.activeSig.Set(false)
		ctrl.loadingSig.Set(false)
		closePlayer()
	}
	requestCurrent := func() {
		p, ok := currentPhoto()
		if !ok || !p.IsLive || p.IsVideo || p.Path == "" || !viewerOpen.Peek() {
			stop()
			return
		}
		stop()
		ctrl.errSig.Set("")
		ctrl.loadingSig.Set(true)
		ctrl.seq++
		ctrl.reqSig.Set(liveVideoRequest{Seq: ctrl.seq, Photo: p})
	}
	ctrl.requestReload = requestCurrent

	liveAsync := ui.NewAsync(func() liveVideoRequest { return ctrl.reqSig.Get() }, func(ctx context.Context, req liveVideoRequest) (liveVideoResult, error) {
		if req.Seq == 0 || req.Photo.Path == "" {
			return liveVideoResult{}, nil
		}
		src, err := svc.LiveVideo(ctx, req.Photo)
		if err != nil {
			return liveVideoResult{Seq: req.Seq, Path: req.Photo.Path, ErrText: err.Error()}, nil
		}
		return liveVideoResult{Seq: req.Seq, Path: req.Photo.Path, Source: src}, nil
	})

	ui.WatchFunc(func() liveVideoResult { return liveAsync.Get() }, func(res liveVideoResult, _ liveVideoResult) {
		if res.Seq == 0 || res.Seq != ctrl.reqSig.Peek().Seq {
			return
		}
		cur, ok := currentPhoto()
		if !ok || cur.Path != res.Path || !cur.IsLive || !viewerOpen.Peek() {
			return
		}
		ctrl.loadingSig.Set(false)
		if res.ErrText != "" {
			stop()
			ctrl.errSig.Set(res.ErrText)
			components.Toast("实况播放失败：" + res.ErrText)
			return
		}
		closePlayer()
		var p *ui.VideoPlayer
		var openErr error
		switch {
		case len(res.Source.MP4) > 0:
			p, openErr = openLiveDataPlayer(res.Source.MP4)
			ctrl.mp4Keep = res.Source.MP4
		case res.Source.StreamURL != "":
			p, openErr = openLiveURLPlayer(res.Source.StreamURL)
		default:
			openErr = errors.New("未获取到可播放的实况视频内容")
		}
		if openErr != nil {
			closePlayer()
			ctrl.errSig.Set(openErr.Error())
			components.Toast("实况视频打开失败：" + openErr.Error())
			return
		}
		p.SetLoop(false)
		p.SetVolume(1.0)
		p.Play()
		ctrl.errSig.Set("")
		ctrl.playerSig.Set(p)
		ctrl.activeSig.Set(true)
	}, func(a, b liveVideoResult) bool { return a.Seq == b.Seq })

	// 切换到 Live 照片或重新打开查看器时自动播放一次实况；切到普通照片立即关闭播放。
	ui.Watch(func() liveWatchKey {
		p, ok := currentPhoto()
		open := viewerOpen.Get()
		if !ok || !p.IsLive || p.IsVideo {
			return liveWatchKey{Open: open}
		}
		return liveWatchKey{Path: p.Path + "|" + p.ModifyRaw, Open: open}
	}, func(k liveWatchKey, _ liveWatchKey) {
		if k.Path == "" || !k.Open {
			stop()
			return
		}
		requestCurrent()
	})

	ui.Watch(func() bool {
		if !ctrl.activeSig.Get() {
			return false
		}
		p := ctrl.playerSig.Get()
		if p == nil {
			return false
		}
		_ = p.Position()
		return p.Ended()
	}, func(ended bool, _ bool) {
		if ended {
			stop()
		}
	})

	ui.Watch(func() string {
		if !ctrl.activeSig.Get() {
			return ""
		}
		p := ctrl.playerSig.Get()
		if p == nil || p.Err() == nil {
			return ""
		}
		return p.Err().Error()
	}, func(msg string, _ string) {
		if msg != "" {
			stop()
			ctrl.errSig.Set(msg)
			components.Toast("实况播放出错：" + msg)
		}
	})

	ui.OnCleanup(stop)
	return ctrl
}

func (c *livePhotoController) startPlayback() {
	if c.loadingSig.Peek() {
		return
	}
	if c.requestReload != nil {
		c.requestReload()
	}
}

func (c *livePhotoController) stopPlayback() {
	c.activeSig.Set(false)
	c.loadingSig.Set(false)
	if old := c.playerSig.Peek(); old != nil {
		old.Pause()
		old.Close()
		c.playerSig.Set(nil)
	}
	c.mp4Keep = nil
}

func (c *livePhotoController) togglePlay() {
	if c.loadingSig.Peek() {
		return
	}
	if c.activeSig.Peek() {
		if p := c.playerSig.Peek(); p != nil {
			if p.IsPlaying() {
				p.Pause()
			} else {
				p.Play()
			}
		}
		return
	}
	c.startPlayback()
}

func (sh *Shell) renderLiveStage(ctrl *livePhotoController, pal func() theme.ViewerPalette) {
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.DynamicOn(func() *ui.VideoPlayer { return ctrl.playerSig.Get() }, func(p *ui.VideoPlayer) {
			if p != nil {
				ui.Video(p).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
			}
		})
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(theme.Space4),
			style.Top(theme.Space4),
			style.Padding(theme.ThumbBadgePaddingV, theme.ThumbBadgePaddingH),
			style.Radius(theme.RadiusPill),
			style.Background(func() style.Color { return pal().ChipBg }),
			style.BorderWidth(theme.BorderWidthThin),
			style.BorderColor(func() style.Color { return pal().Border }),
		).Children(func() {
			ui.Text("LIVE 播放中").Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }))
		})
	})
}

func liveToggleButton(ctrl *livePhotoController, pal func() theme.ViewerPalette) ui.Element {
	return ui.ButtonBase().Style(
		style.Padding(theme.Space2, theme.Space3),
		style.Radius(theme.RadiusPill),
		style.BorderWidth(theme.BorderWidthThin),
		style.BorderColor(func() style.Color { return pal().Border }),
		style.Background(func() style.Color { return pal().ChipBg }),
		style.NoShrink(true),
	).Disabled(ctrl.loadingSig.Get).OnClick(func() {
		if ctrl.loadingSig.Peek() {
			return
		}
		if ctrl.activeSig.Peek() {
			ctrl.stopPlayback()
			return
		}
		ctrl.startPlayback()
	}).Children(func() {
		ui.Text(func() string {
			if ctrl.loadingSig.Get() {
				return "实况加载中"
			}
			if ctrl.activeSig.Get() {
				return "停止实况"
			}
			return "播放实况"
		}).Style(style.FontSize(theme.FontLabel), theme.EmphasisWeight(style.Bold), style.TextColor(func() style.Color { return pal().ChipText }), style.NoWrap(true))
	})
}
