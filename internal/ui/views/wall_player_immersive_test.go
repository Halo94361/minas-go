package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func openImmersiveTestPlayer(t *testing.T, wh *fakeWebHostService) (*Shell, *ui.Tester) {
	t.Helper()
	var openedURLs []string
	var players []*ui.VideoPlayer
	shell, tt := newWallPlayerTestShell(t, wh, &openedURLs, &players)
	emitWallOpenVideo(wh, app.WebHostEvent{
		Type: "openvideo", Name: "ep1.mkv", MediaPath: "/dir/ep1.mkv",
		StreamURL: "http://127.0.0.1:19999/stream/ep1", Index: 0, Total: 1,
	})
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer != nil && shell.wallPlayer.playerSig.Peek() != nil && shell.wallPlayer.playerSig.Peek().IsPlaying()
	}, 50*time.Millisecond, "player playing")
	tt.Frame()
	return shell, tt
}

func TestWallPlayerClickVideoTogglesPlayAndDoubleClickFullscreen(t *testing.T) {
	wh := &fakeWebHostService{subTracks: map[string][]app.SubtitleTrack{}, subTexts: map[string]string{}}
	shell, tt := openImmersiveTestPlayer(t, wh)
	wp := shell.wallPlayer
	p := wp.playerSig.Peek()
	videoPoint := ui.Point{X: 792, Y: 450}

	// 单击画面切换暂停，再单击恢复播放。
	tt.ClickAt(videoPoint)
	tt.Frame()
	if p.IsPlaying() {
		t.Fatal("single click on video should pause playback")
	}
	tt.ClickAt(videoPoint)
	tt.Frame()
	if !p.IsPlaying() {
		t.Fatal("second single click on video should resume playback")
	}

	// 点击底部控制按钮与空白顶栏不会误触播放切换。
	if err := tt.Click("-10s"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !p.IsPlaying() {
		t.Fatal("clicking -10s button should not toggle play state")
	}

	// 双击画面切换全屏且不改变播放状态。
	fsState := false
	wp.setFullScreenFn = func(v bool) { fsState = v }
	wp.isFullScreenFn = func() bool { return fsState }
	tt.ClickCount(videoPoint, 1)
	tt.ClickCount(videoPoint, 2)
	tt.Frame()
	if !fsState || !wp.fullSig.Peek() {
		t.Fatalf("double click on video should enter fullscreen: fs=%v fullSig=%v", fsState, wp.fullSig.Peek())
	}
	if !p.IsPlaying() || wp.playerSig.Peek() != p {
		t.Fatalf("double click should keep playback state and same player instance: playing=%v", p.IsPlaying())
	}

	// 非全屏恢复后按钮状态也正常回来。
	if err := tt.Click("退出全屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if fsState || wp.fullSig.Peek() || !tt.HasExactText("全屏") {
		t.Fatalf("exit fullscreen button failed: fs=%v", fsState)
	}
}

func TestWallPlayerImmersiveFullscreenAutoHideAndWake(t *testing.T) {
	wh := &fakeWebHostService{subTracks: map[string][]app.SubtitleTrack{}, subTexts: map[string]string{}}
	shell, tt := openImmersiveTestPlayer(t, wh)
	wp := shell.wallPlayer
	p := wp.playerSig.Peek()

	fsState := false
	wp.setFullScreenFn = func(v bool) { fsState = v }
	wp.isFullScreenFn = func() bool { return fsState }

	if err := tt.Click("全屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !fsState || !wp.fullSig.Peek() || !wp.chromeVisibleSig.Peek() {
		t.Fatalf("after entering fullscreen chrome should be briefly visible: fs=%v chrome=%v", fsState, wp.chromeVisibleSig.Peek())
	}

	// 静止超过 3 秒后自动隐藏顶栏、底栏与鼠标指针。
	tt.Advance(3500 * time.Millisecond)
	tt.Frame()
	if wp.chromeVisibleSig.Peek() || !wp.cursorHiddenSig.Peek() {
		t.Fatalf("chrome should auto-hide after 3s idle: chrome=%v cursorHidden=%v", wp.chromeVisibleSig.Peek(), wp.cursorHiddenSig.Peek())
	}
	if tt.Cursor() != style.CursorNone {
		t.Fatalf("cursor shape when immersive chrome hidden = %v, want CursorNone", tt.Cursor())
	}
	if tt.HasExactText("退出全屏") || tt.HasExactText("外部播放") {
		t.Fatal("top bar buttons should be unmounted while chrome hidden")
	}
	if !p.IsPlaying() {
		t.Fatal("hiding chrome should not pause video")
	}

	// 鼠标移动立即唤醒控制栏并恢复鼠标指针。
	tt.MoveTo(ui.Point{X: 700, Y: 300})
	tt.MoveTo(ui.Point{X: 720, Y: 320})
	tt.Frame()
	if !wp.chromeVisibleSig.Peek() || wp.cursorHiddenSig.Peek() {
		t.Fatalf("mouse move should wake chrome: chrome=%v cursorHidden=%v", wp.chromeVisibleSig.Peek(), wp.cursorHiddenSig.Peek())
	}
	if tt.Cursor() == style.CursorNone || !tt.HasExactText("退出全屏") {
		t.Fatalf("cursor and floating top bar should be visible after wake: cursor=%v", tt.Cursor())
	}

	// 字幕面板打开期间不自动隐藏控制栏，避免用户看菜单时控件消失。
	if err := tt.Click("字幕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(4 * time.Second)
	tt.Frame()
	if !wp.chromeVisibleSig.Peek() || !wp.subPanelOpenSig.Peek() {
		t.Fatalf("chrome should stay visible while subtitle panel is open: chrome=%v panel=%v", wp.chromeVisibleSig.Peek(), wp.subPanelOpenSig.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if wp.subPanelOpenSig.Peek() || !wp.openSig.Peek() {
		t.Fatal("esc should close subtitle panel without closing player")
	}

	// 再次隐藏后按 Esc 退出全屏并恢复非全屏控制栏。
	tt.Advance(3500 * time.Millisecond)
	tt.Frame()
	if wp.chromeVisibleSig.Peek() {
		t.Fatal("chrome should auto-hide again after panel closed")
	}
	tt.Key(0, ui.KeyEscape) // 先唤醒并退出全屏（全屏下 chrome 隐藏时按 Esc 仍应退出全屏）
	tt.Frame()
	if fsState || wp.fullSig.Peek() {
		// Esc 在全屏下退全屏分支直接处理，不应被 chrome 隐藏状态拦截
		t.Fatalf("esc should exit fullscreen: fs=%v fullSig=%v", fsState, wp.fullSig.Peek())
	}
	if !wp.chromeVisibleSig.Peek() || wp.cursorHiddenSig.Peek() || !wp.openSig.Peek() {
		t.Fatalf("after leaving fullscreen chrome must be restored and cursor visible: chrome=%v cursor=%v open=%v",
			wp.chromeVisibleSig.Peek(), wp.cursorHiddenSig.Peek(), wp.openSig.Peek())
	}
	if !tt.HasExactText("全屏") || !tt.HasExactText("字幕") {
		t.Fatal("non-fullscreen bars should be back after exiting fullscreen")
	}
}
