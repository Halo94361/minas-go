package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestWallPlayerAutoSubtitleFollowsEpisodeSwitchAndAutoNextToggle(t *testing.T) {
	p1 := "/dir/S01E01.mkv"
	p2 := "/dir/S01E02.mkv"
	wh := &fakeWebHostService{
		subTracks: map[string][]app.SubtitleTrack{
			p1: {{Path: "/dir/S01E01.srt", Name: "S01E01.srt", AutoMatch: true, Score: 100}},
			p2: {{Path: "/dir/S01E02.srt", Name: "S01E02.srt", AutoMatch: true, Score: 100}},
		},
		subTexts: map[string]string{
			"/dir/S01E01.srt": "1\n00:00:00,000 --> 00:01:00,000\n第一集的字幕\n",
			"/dir/S01E02.srt": "1\n00:00:00,000 --> 00:01:00,000\n第二集的字幕\n",
		},
		streamURLs: map[string]string{
			p1: "http://127.0.0.1:19999/stream/s1e1",
			p2: "http://127.0.0.1:19999/stream/s1e2",
		},
	}
	var openedURLs []string
	var players []*ui.VideoPlayer
	shell, tt := newWallPlayerTestShell(t, wh, &openedURLs, &players)
	playlist := []app.WebPlayItem{{Path: p1, Name: "S01E01.mkv"}, {Path: p2, Name: "S01E02.mkv"}}
	emitWallOpenVideo(wh, app.WebHostEvent{
		Type: "openvideo", Name: "S01E01.mkv", MediaPath: p1,
		StreamURL: "http://127.0.0.1:19999/stream/s1e1", Index: 0, Total: 2, Playlist: playlist,
	})
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer != nil && shell.wallPlayer.subTextSig.Peek() == "第一集的字幕" && tt.HasExactText("第一集的字幕")
	}, 50*time.Millisecond, "ep1 subtitle auto loaded")

	// 切到第二集后自动匹配并加载第二集字幕。
	if err := tt.Click("下一集"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return shell.wallPlayer.itemSig.Peek().Path == p2 && tt.HasExactText("第二集的字幕")
	}, 50*time.Millisecond, "ep2 subtitle auto switched")

	// 关闭连播后自然播完不自动跳集。
	if err := tt.Click("选集"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("连播：开") }, 50*time.Millisecond, "playlist panel open")
	if err := tt.Click("连播：开"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("收起选集"); err != nil {
		t.Fatal(err)
	}
	wp := shell.wallPlayer
	if wp.autoNextSig.Peek() {
		t.Fatal("auto next should be disabled after toggle")
	}
	p := wp.playerSig.Peek()
	p.Seek(p.Duration() + time.Second)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if wp.itemSig.Peek().Path != p2 {
		t.Fatalf("track advanced despite autoNext disabled: %s", wp.itemSig.Peek().Path)
	}
}
