package views

import (
	"errors"
	"image"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type liveTestDecoder struct {
	mu      sync.Mutex
	pos     time.Duration
	dur     time.Duration
	closed  bool
	seekLog []time.Duration
}

func (d *liveTestDecoder) Next() (ui.VideoFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || (d.dur > 0 && d.pos >= d.dur) {
		return ui.VideoFrame{}, io.EOF
	}
	step := 40 * time.Millisecond
	d.pos += step
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	return ui.VideoFrame{Image: img, Duration: step}, nil
}

func (d *liveTestDecoder) Rewind() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pos = 0
	return nil
}

func (d *liveTestDecoder) Seek(t time.Duration) (time.Duration, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pos = t
	d.seekLog = append(d.seekLog, t)
	return t, nil
}

func (d *liveTestDecoder) Duration() time.Duration { return d.dur }

func (d *liveTestDecoder) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func (d *liveTestDecoder) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

func pumpLiveFrames(tt *ui.Tester, cond func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestViewerLivePhotoAutoPlayStopReplayAndEnd(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	livePhoto := app.PhotoItem{
		Path: "/p/live1.jpg", Name: "live1.jpg", ModifyRaw: "l1", SizeBytes: 1024,
		ShotUnixMilli: time.Now().UnixMilli(), IsLive: true,
	}
	plainPhoto := backend.dayPhotos[backend.days[0].Date][0]
	backend.liveMP4 = []byte("fake-mp4-bytes")

	var mu sync.Mutex
	var decoders []*liveTestDecoder
	origOpen := openLiveDataPlayer
	openLiveDataPlayer = func(data []byte) (*ui.VideoPlayer, error) {
		mu.Lock()
		defer mu.Unlock()
		if string(data) != string(backend.liveMP4) {
			return nil, errors.New("unexpected mp4 data")
		}
		dec := &liveTestDecoder{dur: 600 * time.Millisecond}
		decoders = append(decoders, dec)
		p, err := ui.NewVideoPlayer(dec)
		return p, err
	}
	t.Cleanup(func() { openLiveDataPlayer = origOpen })

	shell := NewShell(backend)
	m := newAlbumModel()
	dayKey := "d:" + backend.days[0].Date
	m.photos = map[string][]app.PhotoItem{dayKey: {livePhoto, plainPhoto}}
	m.setDays(backend.days)
	shell.albumModel = m
	shell.ensureViewer()
	shell.openPhotoViewer(m, livePhoto)

	tt := ui.NewTester(shell.viewerLayer, 1000, 800)
	defer tt.Close()
	tt.Frame()

	if !pumpLiveFrames(tt, func() bool { return tt.HasText("LIVE 播放中") && tt.HasExactText("停止实况") }, 4*time.Second) {
		t.Fatalf("live auto-play did not start, texts=%q", tt.Texts())
	}
	if backend.liveCalls.Load() != 1 {
		t.Fatalf("liveCalls = %d, want 1", backend.liveCalls.Load())
	}
	mu.Lock()
	if len(decoders) != 1 {
		mu.Unlock()
		t.Fatalf("decoders = %d, want 1", len(decoders))
	}
	firstDec := decoders[0]
	mu.Unlock()

	// 手动停止后回到静态照片
	if err := tt.Click("停止实况"); err != nil {
		t.Fatalf("click 停止实况: %v", err)
	}
	tt.Frame()
	if tt.HasText("LIVE 播放中") || !tt.HasExactText("播放实况") {
		t.Fatalf("stop live failed: %q", tt.Texts())
	}
	if !firstDec.isClosed() {
		t.Fatal("stopping live should close decoder")
	}

	// 手动重播
	if err := tt.Click("播放实况"); err != nil {
		t.Fatalf("click 播放实况: %v", err)
	}
	if !pumpLiveFrames(tt, func() bool { return tt.HasText("LIVE 播放中") }, 4*time.Second) {
		t.Fatalf("replay did not start: %q", tt.Texts())
	}

	// 播放自然结束后回到静态照片
	if !pumpLiveFrames(tt, func() bool { return !tt.HasText("LIVE 播放中") && tt.HasExactText("播放实况") }, 5*time.Second) {
		t.Fatalf("live did not return to still photo on end: %q", tt.Texts())
	}

	// 切到普通照片后底栏不显示实况按钮
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tt.HasExactText("播放实况") || tt.HasText("LIVE 播放中") {
		t.Fatalf("plain photo must not show live controls: %q", tt.Texts())
	}
}

func TestViewerLivePhotoErrorFallback(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	backend.liveErr = errors.New("未找到内嵌视频")
	livePhoto := app.PhotoItem{Path: "/p/badlive.jpg", Name: "badlive.jpg", IsLive: true, ShotUnixMilli: time.Now().UnixMilli()}

	origOpen := openLiveDataPlayer
	openLiveDataPlayer = func(data []byte) (*ui.VideoPlayer, error) {
		return nil, errors.New("openLiveDataPlayer should not run on error")
	}
	t.Cleanup(func() { openLiveDataPlayer = origOpen })

	shell := NewShell(backend)
	m := newAlbumModel()
	dayKey := "d:" + backend.days[0].Date
	m.photos = map[string][]app.PhotoItem{dayKey: {livePhoto}}
	m.setDays(backend.days)
	shell.albumModel = m
	shell.ensureViewer()
	shell.openPhotoViewer(m, livePhoto)

	tt := ui.NewTester(shell.viewerLayer, 1000, 800)
	defer tt.Close()
	tt.Frame()

	if !pumpLiveFrames(tt, func() bool { return tt.HasText("未找到内嵌视频") }, 4*time.Second) {
		t.Fatalf("live error toast missing: %q", tt.Texts())
	}
	if !tt.HasExactText("播放实况") || tt.HasText("LIVE 播放中") {
		t.Fatalf("error fallback should keep photo and offer retry: %q", tt.Texts())
	}
	if err := tt.Click("播放实况"); err != nil {
		t.Fatalf("retry click failed: %v", err)
	}
}
