package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type wallEndDecoder struct {
	fakeVideoDecoder
}

func (d *wallEndDecoder) Seek(t time.Duration) (time.Duration, error) {
	if t > 120*time.Second {
		t = 120 * time.Second
	}
	if t < 0 {
		t = 0
	}
	return d.fakeVideoDecoder.Seek(t)
}

func newWallPlayerTestShell(t *testing.T, wh *fakeWebHostService, openedURLs *[]string, players *[]*ui.VideoPlayer) (*Shell, *ui.Tester) {
	t.Helper()
	origOpen := openNativeVideoPlayer
	openNativeVideoPlayer = func(url string) (*ui.VideoPlayer, error) {
		p, err := ui.NewVideoPlayer(&wallEndDecoder{})
		if err != nil {
			return nil, err
		}
		*openedURLs = append(*openedURLs, url)
		*players = append(*players, p)
		return p, nil
	}
	t.Cleanup(func() { openNativeVideoPlayer = origOpen })

	shell := NewShell(&fakeDashboardService{})
	shell.webHostService = wh
	shell.webViewFactory = func() (webViewHandle, error) { return newFakeWebViewHandle(), nil }
	tt := ui.NewTester(shell.Home, 1585, 1067)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Click("影视墙"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return shell.wallWeb.handle != nil }, 50*time.Millisecond, "wall loaded")
	return shell, tt
}

func emitWallOpenVideo(wh *fakeWebHostService, ev app.WebHostEvent) {
	wh.mu.Lock()
	listeners := append([]func(app.WebHostEvent){}, wh.listeners...)
	wh.mu.Unlock()
	for _, fn := range listeners {
		fn(ev)
	}
}

func TestWallPlayerSubtitleAutoMatchSwitchAndOffset(t *testing.T) {
	videoPath := "/dir/ep1.mkv"
	wh := &fakeWebHostService{
		subTracks: map[string][]app.SubtitleTrack{
			videoPath: {
				{Path: "/dir/ep1.chs.srt", Name: "ep1.chs.srt", AutoMatch: true, Score: 90},
				{Path: "/dir/manual.srt", Name: "manual.srt", AutoMatch: false, Score: 10},
			},
		},
		subTexts: map[string]string{
			"/dir/ep1.chs.srt": "1\n00:00:00,000 --> 00:00:05,000\n第一句字幕\n\n2\n00:00:05,000 --> 00:00:30,000\n第二句字幕\n",
			"/dir/manual.srt":  "1\n00:00:00,000 --> 00:00:30,000\n手动切换的字幕\n",
		},
	}
	var openedURLs []string
	var players []*ui.VideoPlayer
	shell, tt := newWallPlayerTestShell(t, wh, &openedURLs, &players)

	emitWallOpenVideo(wh, app.WebHostEvent{
		Type: "openvideo", Name: "ep1.mkv", MediaPath: videoPath,
		StreamURL: "http://127.0.0.1:19999/stream/ep1.mkv", Index: 0, Total: 1,
	})
	waitCondition(t, tt, func() bool {
		wp := shell.wallPlayer
		return wp != nil && wp.subTextSig.Peek() == "第一句字幕" && tt.HasExactText("第一句字幕")
	}, 50*time.Millisecond, "auto matched subtitle rendered")

	// 播放位置推进到 6 秒命中第二条字幕。
	shell.wallPlayer.playerSig.Peek().Seek(6 * time.Second)
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("第二句字幕") && shell.wallPlayer.subTextSig.Peek() == "第二句字幕"
	}, 50*time.Millisecond, "subtitle follows seek position")

	// 打开字幕面板并手动切换字幕。
	if err := tt.Click("字幕"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("无字幕") && tt.HasExactText("manual.srt") }, 50*time.Millisecond, "subtitle menu opened")

	if err := tt.Click("+0.5s"); err != nil {
		t.Fatal(err)
	}
	if got := shell.wallPlayer.subOffsetSig.Peek(); got != 0.5 {
		t.Fatalf("offset after +0.5s = %v, want 0.5", got)
	}
	if err := tt.Click("字号 24"); err != nil {
		t.Fatal(err)
	}
	if got := shell.wallPlayer.subFontSizeSig.Peek(); got != 30 || !tt.HasExactText("字号 30") {
		t.Fatalf("font size cycle got %v", got)
	}

	if err := tt.Click("manual.srt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return !shell.wallPlayer.subPanelOpenSig.Peek() && tt.HasExactText("手动切换的字幕")
	}, 50*time.Millisecond, "manual subtitle applied and menu closed")

	// 无字幕关闭叠加。
	if err := tt.Click("字幕"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("无字幕") }, 50*time.Millisecond, "subtitle menu reopened")
	if err := tt.Click("无字幕"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.subSelectedPath.Peek() == "" && !tt.HasExactText("手动切换的字幕")
	}, 50*time.Millisecond, "subtitle turned off")

	// Esc 关闭面板优先于关闭播放器，再按 Esc 才关闭播放器。
	if err := tt.Click("字幕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool { return !shell.wallPlayer.subPanelOpenSig.Peek() }, 50*time.Millisecond, "esc closes subtitle panel first")
	if !shell.wallPlayer.openSig.Peek() {
		t.Fatal("player should stay open when closing subtitle panel with esc")
	}
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool { return !shell.wallPlayer.openSig.Peek() }, 50*time.Millisecond, "second esc closes player")
}

func TestWallPlayerOnlineSubtitleSearchAndAdd(t *testing.T) {
	videoPath := "/dir/S01E01.mkv"
	wh := &fakeWebHostService{
		subTracks: map[string][]app.SubtitleTrack{videoPath: {}},
		onlineResults: []app.OnlineSubtitleResult{
			{Name: "online-first.srt-简体", Index: 0},
			{Name: "online-second.ass", Index: 1},
		},
		addOnlineResult: app.OnlineSubtitleAddResult{
			Tracks:       []app.SubtitleTrack{{Path: "/dir/S01E01-online.ass", Name: "online-second.ass", Source: app.SubtitleSourceDir}},
			SelectedPath: "/dir/S01E01-online.ass",
		},
		subTexts: map[string]string{
			"/dir/S01E01-online.ass": "[Events]\nDialogue: 0,0:00:00.00,0:00:30.00,Default,,0,0,0,,在线字幕已生效\n",
		},
	}
	var openedURLs []string
	var players []*ui.VideoPlayer
	shell, tt := newWallPlayerTestShell(t, wh, &openedURLs, &players)

	emitWallOpenVideo(wh, app.WebHostEvent{
		Type: "openvideo", Name: "S01E01.mkv", MediaPath: videoPath,
		StreamURL: "http://127.0.0.1:19999/stream/s1e1", Index: 0, Total: 1,
	})
	waitCondition(t, tt, func() bool { return shell.wallPlayer != nil && shell.wallPlayer.playerSig.Peek() != nil }, 50*time.Millisecond, "player opened")

	if err := tt.Click("字幕"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("搜索字幕") }, 50*time.Millisecond, "subtitle panel open")
	shell.wallPlayer.onlineKeyword.Set("Cyberpunk S01E01")
	if err := tt.Click("搜索字幕"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("online-second.ass") }, 50*time.Millisecond, "online search results shown")
	wh.mu.Lock()
	searchedKey := wh.lastSearchKey
	wh.mu.Unlock()
	if searchedKey != "Cyberpunk S01E01" {
		t.Fatalf("search keyword = %q", searchedKey)
	}

	// 修改输入框内容后再点添加，应仍使用产生该结果列表的关键词与原始 index。
	shell.wallPlayer.onlineKeyword.Set("用户改了一半的其它词")
	if err := tt.Click("online-second.ass"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasExactText("在线字幕已生效") && !shell.wallPlayer.subPanelOpenSig.Peek()
	}, 50*time.Millisecond, "online subtitle added and rendered")

	wh.mu.Lock()
	defer wh.mu.Unlock()
	if len(wh.addOnlineReqs) != 1 {
		t.Fatalf("add requests = %d", len(wh.addOnlineReqs))
	}
	req := wh.addOnlineReqs[0]
	if req.Keyword != "Cyberpunk S01E01" || req.Index != 1 || req.ExpectedName != "online-second.ass" {
		t.Fatalf("add request fields = %+v", req)
	}
}

func TestWallPlayerPlaylistSwitchAutoNextAndFullscreen(t *testing.T) {
	wh := &fakeWebHostService{
		subTracks: map[string][]app.SubtitleTrack{},
		subTexts:  map[string]string{},
		streamURLs: map[string]string{
			"/dir/ep1.mkv": "http://127.0.0.1:19999/stream/ep1",
			"/dir/ep2.mkv": "http://127.0.0.1:19999/stream/ep2",
			"/dir/ep3.mkv": "http://127.0.0.1:19999/stream/ep3",
		},
	}
	var openedURLs []string
	var players []*ui.VideoPlayer
	shell, tt := newWallPlayerTestShell(t, wh, &openedURLs, &players)

	playlist := []app.WebPlayItem{
		{Path: "/dir/ep1.mkv", Name: "第一集.mkv"},
		{Path: "/dir/ep2.mkv", Name: "第二集.mkv"},
		{Path: "/dir/ep3.mkv", Name: "第三集.mkv"},
	}
	emitWallOpenVideo(wh, app.WebHostEvent{
		Type: "openvideo", Name: "第一集.mkv", MediaPath: "/dir/ep1.mkv",
		StreamURL: "http://127.0.0.1:19999/stream/ep1", Index: 0, Total: 3, Playlist: playlist,
	})
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer != nil && len(players) == 1 && shell.wallPlayer.playerSig.Peek() != nil
	}, 50*time.Millisecond, "ep1 playing")
	if !tt.HasExactText("下一集") {
		t.Fatal("next episode button missing")
	}

	// 下一集切换并关闭旧播放器。
	if err := tt.Click("下一集"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.itemSig.Peek().Path == "/dir/ep2.mkv" && len(players) == 2 && players[1].IsPlaying()
	}, 50*time.Millisecond, "switched to ep2 via next button")
	if shell.wallPlayer.itemSig.Peek().Index != 1 || shell.wallPlayer.itemSig.Peek().StreamURL != "http://127.0.0.1:19999/stream/ep2" {
		t.Fatalf("ep2 item state = %+v", shell.wallPlayer.itemSig.Peek())
	}

	// 选集面板直接跳到第三集。
	if err := tt.Click("选集"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("第三集.mkv") }, 50*time.Millisecond, "playlist panel open")
	if err := tt.Click("第三集.mkv"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.itemSig.Peek().Path == "/dir/ep3.mkv" && len(players) == 3
	}, 50*time.Millisecond, "jumped to ep3 from picker")

	// 最后一集开启自动连播也不会越界回第一集。
	lastPlayer := shell.wallPlayer.playerSig.Peek()
	lastPlayer.Seek(lastPlayer.Duration() + time.Second)
	waitCondition(t, tt, func() bool { return lastPlayer.Ended() }, 50*time.Millisecond, "last player ended")
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if shell.wallPlayer.itemSig.Peek().Path != "/dir/ep3.mkv" {
		t.Fatalf("last episode should not wrap on auto-next: %s", shell.wallPlayer.itemSig.Peek().Path)
	}

	// 回第二集测试自然播完自动连播到第三集。
	if err := tt.Click("上一集"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.itemSig.Peek().Path == "/dir/ep2.mkv" && len(players) == 4
	}, 50*time.Millisecond, "switched back to ep2")
	ep2Player := shell.wallPlayer.playerSig.Peek()
	ep2Player.Seek(ep2Player.Duration() + time.Second)
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.itemSig.Peek().Path == "/dir/ep3.mkv" && len(players) == 5
	}, 50*time.Millisecond, "auto-next advanced from ep2 end to ep3")

	// 全屏按钮、F11 与 Esc 退出顺序。
	fsState := false
	wp := shell.wallPlayer
	wp.setFullScreenFn = func(v bool) { fsState = v }
	wp.isFullScreenFn = func() bool { return fsState }
	if err := tt.Click("全屏"); err != nil {
		t.Fatal(err)
	}
	if !fsState || !tt.HasExactText("退出全屏") {
		t.Fatalf("fullscreen button did not enter fullscreen: state=%v", fsState)
	}
	// 全屏时 Esc 先退出全屏而不是关闭播放器。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if fsState || !wp.openSig.Peek() {
		t.Fatalf("esc in fullscreen should exit fullscreen only: fs=%v open=%v", fsState, wp.openSig.Peek())
	}
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if !fsState {
		t.Fatal("F11 should enter fullscreen")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if fsState || !wp.openSig.Peek() {
		t.Fatalf("esc after F11 should leave fullscreen: fs=%v", fsState)
	}
	// 非全屏 Esc 关闭播放器。
	tt.Key(0, ui.KeyEscape)
	waitCondition(t, tt, func() bool { return !wp.openSig.Peek() && wp.playerSig.Peek() == nil }, 50*time.Millisecond, "esc closes non-fullscreen player")
}
