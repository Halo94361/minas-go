package app

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/text/encoding/simplifiedchinese"

	"minas-go/internal/nas"
)

func TestParseSubtitleCuesSRTAndVTT(t *testing.T) {
	srt := "\uFEFF2\r\n00:00:05,000 --> 00:00:07,500\r\n第二句 <i>斜体</i> &amp; 符号\r\n{\an8}第二行\r\n\r\n" +
		"1\n00:00:01,200 --> 00:00:03,400\nHello<br>World\n\n" +
		"00:00:08,000 --> 00:00:09,000\n无序号字幕\n00:00:10,000 --> 00:00:11,000\n下一条紧跟"
	cues := ParseSubtitleCues(srt)
	if len(cues) != 4 {
		t.Fatalf("expected 4 cues, got %d: %+v", len(cues), cues)
	}
	if cues[0].Start != 1200*time.Millisecond || cues[0].End != 3400*time.Millisecond || cues[0].Text != "Hello\nWorld" {
		t.Fatalf("cue[0] = %+v", cues[0])
	}
	if cues[1].Text != "第二句 斜体 & 符号\n第二行" {
		t.Fatalf("cue[1] text = %q", cues[1].Text)
	}
	if cues[2].Text != "无序号字幕" || cues[3].Text != "下一条紧跟" {
		t.Fatalf("no-index block handling failed: %+v", cues[2:])
	}

	vtt := "WEBVTT\nKind: captions\n\nNOTE this is a comment\nwith --> arrow\nshould be skipped\n\n" +
		"STYLE\n::cue { color: red }\n\n" +
		"00:05.500 --> 00:07.250 align:start position:10%\nVTT 字幕行\n\n" +
		"01:00:00.100 --> 01:00:01.100\n小时格式"
	vc := ParseSubtitleCues(vtt)
	if len(vc) != 2 || vc[0].Text != "VTT 字幕行" || vc[0].Start != 5500*time.Millisecond || vc[1].Start != time.Hour+100*time.Millisecond {
		t.Fatalf("VTT cues = %+v", vc)
	}
}

func TestParseSubtitleCuesASS(t *testing.T) {
	ass := "[Script Info]\nTitle: test\n\n[Events]\n" +
		"Format: Layer, Start, End, Style, Text\n" +
		"Dialogue: 0,0:00:02.50,0:00:04.00,Default,{\\pos(100,200)\\b1}你好\\N第二行,含逗号\n" +
		"Comment: 0,0:00:01.00,0:00:03.00,Default,评论不显示\n"
	cues := ParseSubtitleCues(ass)
	if len(cues) != 1 || cues[0].Start != 2500*time.Millisecond || cues[0].End != 4*time.Second {
		t.Fatalf("ASS custom format cues = %+v", cues)
	}
	if cues[0].Text != "你好\n第二行,含逗号" {
		t.Fatalf("ASS text = %q", cues[0].Text)
	}

	defASS := "[Events]\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,Default line\n" +
		"Dialogue: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,带逗号,也在文本里"
	dc := ParseSubtitleCues(defASS)
	if len(dc) != 2 || dc[1].Text != "带逗号,也在文本里" {
		t.Fatalf("ASS default format cues = %+v", dc)
	}
}

func TestSubtitleTextAtBoundariesAndOffset(t *testing.T) {
	cues := ParseSubtitleCues("1\n00:00:01,000 --> 00:00:03,000\nA\n\n2\n00:00:02,000 --> 00:00:04,000\nB\n")
	if got := SubtitleTextAt(cues, 500*time.Millisecond, 0); got != "" {
		t.Fatalf("before start = %q", got)
	}
	if got := SubtitleTextAt(cues, time.Second, 0); got != "A" {
		t.Fatalf("at start = %q", got)
	}
	if got := SubtitleTextAt(cues, 2500*time.Millisecond, 0); got != "A\nB" {
		t.Fatalf("overlap = %q", got)
	}
	if got := SubtitleTextAt(cues, time.Second, 0); got != "A" {
		t.Fatalf("boundary B start=2s: %q", got)
	}
	if got := SubtitleTextAt(cues, 3900*time.Millisecond, 0); got != "B" {
		t.Fatalf("boundary End exclusive = %q", got)
	}
	if got := SubtitleTextAt(cues, 4*time.Second, 0); got != "" {
		t.Fatalf("after end = %q", got)
	}
	if got := SubtitleTextAt(cues, time.Second, 2500*time.Millisecond); got != "B" {
		t.Fatalf("positive offset shifts later = %q", got)
	}
	if got := SubtitleTextAt(cues, time.Second, -time.Second); got != "" {
		t.Fatalf("negative shifted position = %q", got)
	}
}

func TestSubtitleKeywordAndTrackMatching(t *testing.T) {
	kw := DefaultOnlineSubtitleKeyword("Cyberpunk.Edgerunners.S02E01.Last.Chance.for.a.Slow.Dance.2160p.NF.WEB-DL.DDP5.1.mkv")
	if kw != "Cyberpunk Edgerunners S02E01" {
		t.Fatalf("keyword = %q", kw)
	}
	if got := DefaultOnlineSubtitleKeyword("流浪地球2.2023.2160p.WEB-DL.mkv"); got != "流浪地球2 2023" {
		t.Fatalf("quality cut keyword = %q", got)
	}

	video := "/home/u1/movies/S02/Cyberpunk.Edgerunners.S02E01.Last.Chance.2160p.mkv"
	if ScoreSubtitleMatch("Cyberpunk.Edgerunners.S02E10.1080p.chs.srt", video) != 0 {
		t.Fatal("different episode must score 0 to avoid wrong-episode auto load")
	}
	entries := []FileEntry{
		{Name: "other.mkv", Path: "/home/u1/movies/S02/other.mkv"},
		{Name: "subfolder.srt", Path: "/home/u1/movies/S02/subfolder.srt", IsDir: true},
		{Name: "Cyberpunk.Edgerunners.S02E10.1080p.srt", Path: "/home/u1/movies/S02/wrong.srt"},
		{Name: "Cyberpunk.Edgerunners.S02E01.2160p.chs.srt", Path: "/home/u1/movies/S02/right-chs.srt"},
		{Name: "Cyberpunk.Edgerunners.S02E01.Last.Chance.2160p.srt", Path: "/home/u1/movies/S02/exact.srt"},
	}
	device := []nas.PlayerSubtitleItem{
		{Name: "exact-dup", SubtitlePath: "/home/u1/movies/S02/exact.srt"},
		{Name: "online-added.srt-简体", SubtitlePath: "/tmp/cache/online-1.srt"},
	}
	tracks := BuildSubtitleTracks(video, entries, device)
	if len(tracks) != 4 {
		t.Fatalf("tracks count = %d, want 4: %+v", len(tracks), tracks)
	}
	if tracks[0].Path != "/home/u1/movies/S02/exact.srt" || !tracks[0].AutoMatch || tracks[0].Score != 100 {
		t.Fatalf("first track should be exact match: %+v", tracks[0])
	}
	if tracks[1].Path != "/home/u1/movies/S02/right-chs.srt" || !tracks[1].AutoMatch {
		t.Fatalf("second track should be language suffix match: %+v", tracks[1])
	}
	// 错集字幕与设备缓存字幕保留可选，但排在自动匹配之后
	if tracks[2].AutoMatch || tracks[3].AutoMatch {
		t.Fatalf("non-matching tracks should not be AutoMatch: %+v", tracks)
	}
	seenWrong := false
	seenOnline := false
	for _, tr := range tracks[2:] {
		if tr.Path == "/home/u1/movies/S02/wrong.srt" {
			seenWrong = true
		}
		if tr.Path == "/tmp/cache/online-1.srt" && tr.Source == SubtitleSourceDevice {
			seenOnline = true
		}
	}
	if !seenWrong || !seenOnline {
		t.Fatalf("expected wrong-ep and online tracks selectable: %+v", tracks)
	}

	before := map[string]bool{"/a.srt": true}
	if got := pickAddedSubtitlePath(before, tracks[:1], "x"); got != tracks[0].Path {
		t.Fatalf("new track not selected: %q", got)
	}
	after := []SubtitleTrack{{Path: "/a.srt", Name: "foo.srt"}, {Path: "/b.srt", Name: "new.srt-简体.srt"}}
	if got := pickAddedSubtitlePath(before, after, "new.srt-简体.srt"); got != "/b.srt" {
		t.Fatalf("expected-name fallback = %q", got)
	}
}

func TestDecodeSubtitleBytesEncodings(t *testing.T) {
	if got := decodeSubtitleBytes([]byte{0xEF, 0xBB, 0xBF, 'a', 'b'}); got != "ab" {
		t.Fatalf("utf8 bom = %q", got)
	}
	u16 := utf16.Encode([]rune("你好\n字幕"))
	le := []byte{0xFF, 0xFE}
	for _, v := range u16 {
		le = binary.LittleEndian.AppendUint16(le, v)
	}
	if got := decodeSubtitleBytes(le); got != "你好\n字幕" {
		t.Fatalf("utf16le = %q", got)
	}
	be := []byte{0xFE, 0xFF}
	for _, v := range u16 {
		be = binary.BigEndian.AppendUint16(be, v)
	}
	if got := decodeSubtitleBytes(be); got != "你好\n字幕" {
		t.Fatalf("utf16be = %q", got)
	}
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("字幕中文内容"))
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeSubtitleBytes(gbk); !strings.Contains(got, "字幕中文内容") {
		t.Fatalf("gb18030 = %q", got)
	}
}
