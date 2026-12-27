package views

import (
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

func TestWaterfallLayoutMath(t *testing.T) {
	photos := make([]app.PhotoItem, 0)
	ratios := map[string]float32{}
	rawRatios := []float32{1.6, 0.75, 1.0, 1.33, 4.0, 0.5, 0.67, 1.78, 1.1, 0.8, 2.0, 0.9}
	for i, r := range rawRatios {
		p := app.PhotoItem{Path: string(rune('a'+i)) + ".jpg"}
		photos = append(photos, p)
		ratios[p.Path] = r
	}
	availW := float32(900)
	specs := computeWaterfallRows(photos, ratios, availW)
	if len(specs) == 0 {
		t.Fatal("no specs produced")
	}
	count := 0
	for rowIdx, spec := range specs {
		if len(spec.Widths) == 0 || spec.Height <= 0 {
			t.Fatalf("empty spec at row %d", rowIdx)
		}
		var sum float32
		for i, w := range spec.Widths {
			sum += w
			clampedR := min(max(ratios[photos[count+i].Path], 0.45), 2.6)
			gotRatio := w / spec.Height
			if math.Abs(float64(gotRatio-clampedR)) > 0.02 {
				t.Fatalf("row %d item %d ratio = %.3f, want %.3f", rowIdx, i, gotRatio, clampedR)
			}
		}
		totalW := sum + theme.AlbumGridGap*(float32(len(spec.Widths))-1)
		if totalW > availW+2 {
			t.Fatalf("row %d overflows width: totalW=%.1f availW=%.1f", rowIdx, totalW, availW)
		}
		if rowIdx < len(specs)-1 && totalW < availW*0.88 {
			t.Fatalf("non-last row %d under-filled: %.1f", rowIdx, totalW)
		}
		count += len(spec.Widths)
	}
	if count != len(photos) {
		t.Fatalf("distributed count = %d, want %d", count, len(photos))
	}
}

func TestMultiSelectContextMenuAndBatchActions(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()
	tt.SetSystemMenus(true)

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")

	// 等待本日列表加载
	m := shell.ensureAlbumModel()
	deadline := time.Now().Add(4 * time.Second)
	for len(m.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("day photos not loaded: %d", len(m.photos))
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	// 进入多选模式
	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "已选 0 项")
	if !tt.HasText("选择本日") {
		t.Fatalf("select day button should show in select mode: %q", tt.Texts())
	}

	// 多选模式点击照片是勾选而不是打开查看器
	if err := tt.Click("a.jpg"); err != nil {
		t.Fatalf("click a.jpg in select mode: %v", err)
	}
	tt.Frame()
	if shell.viewerOpen.Get() {
		t.Fatal("select mode click must not open viewer")
	}
	waitForText(t, tt, "已选 1 项")
	if !m.selected.PeekHas("/p/a.jpg") {
		t.Fatal("a.jpg should be selected")
	}

	// 全选已加载（共 3 项）
	if err := tt.Click("全选已加载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "已选 3 项")

	// 批量下载选中项
	if err := tt.Click("下载选中"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已将 3 项保存到")
	if backend.downloadedLen() != 3 {
		t.Fatalf("batch download count = %d, want 3", backend.downloadedLen())
	}

	// 右键已选中的项：菜单应包含批量删除选项
	if err := tt.RightClick("a.jpg"); err != nil {
		t.Fatalf("right click selected item: %v", err)
	}
	tt.Frame()
	if !tt.HasText("将选中的 3 项移入回收站") || !tt.HasText("下载选中的 3 项") {
		t.Fatalf("multi-select context menu missing batch items: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 批量删除并确认
	if err := tt.Click("删除选中"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "将选中的 3 项移入回收站？")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("confirm batch delete: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for len(backend.deletedSnapshot()) != 3 {
		if time.Now().After(deadline) {
			t.Fatalf("batch delete not finished: %v", backend.deletedSnapshot())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	deadline = time.Now().Add(3 * time.Second)
	for m.selected.PeekLen() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("selection should clear after delete: %d", m.selected.PeekLen())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}

	// 右键单张照片直接删除（非多选模式）
	// 删除后模型重新加载时间线
	waitForText(t, tt, "共 2 天")
	deadline = time.Now().Add(4 * time.Second)
	for len(m.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("timeline reload after delete timed out")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("退出多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 手动往 fake 补回一张照片用于单张右键删除测试
	backend.mu.Lock()
	d2 := backend.days[1].Date
	backend.dayPhotos[d2] = []app.PhotoItem{{Path: "/p/single.jpg", Name: "single.jpg", SizeBytes: 999, ModifyRaw: "s1"}}
	backend.mu.Unlock()
	shell.albumService.InvalidateAlbum()
	m.resetContent()
	m.reloadTick.Update(func(n int) int { return n + 1 })
	waitForText(t, tt, "共 2 天")
	deadline = time.Now().Add(4 * time.Second)
	for m.photos["d:"+d2] == nil {
		if time.Now().After(deadline) {
			t.Fatal("single.jpg day not reloaded")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()

	if err := tt.RightClick("single.jpg"); err != nil {
		t.Fatalf("right click single.jpg: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"查看大图", "下载原图", "移入回收站", "选中此张并进入多选"} {
		if !tt.HasText(want) {
			t.Fatalf("context menu missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("click menu 移入回收站: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "确定将「single.jpg」移入回收站吗？回收站保留 30 天。")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for {
		deleted := backend.deletedSnapshot()
		found := slices.Contains(deleted, "/p/single.jpg")
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("single right-click delete did not run: %v", deleted)
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
}

func TestViewModeSwitchWaterfallAndGrid(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.ensureAlbumModel()
	deadline := time.Now().Add(4 * time.Second)
	for len(m.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("photos not loaded")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	if err := tt.Click("瀑布流"); err != nil {
		t.Fatalf("click 瀑布流: %v", err)
	}
	tt.Frame()
	if m.viewModeSig.Get() != ViewModeWaterfall {
		t.Fatal("view mode should be waterfall")
	}
	hasWaterfallRow := false
	for _, r := range m.rows {
		if r.Kind == albumRowChunk {
			if !r.Waterfall || r.RowHeight <= 0 {
				t.Fatalf("waterfall chunk row invalid: %+v", r)
			}
			hasWaterfallRow = true
		}
	}
	if !hasWaterfallRow {
		t.Fatal("no waterfall chunk rows built")
	}

	if err := tt.Click("方格"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.viewModeSig.Get() != ViewModeGrid {
		t.Fatal("view mode should switch back to grid")
	}
}

type fakeVideoDecoder struct {
	mu      sync.Mutex
	pos     time.Duration
	closed  bool
	seekLog []time.Duration
}

func (d *fakeVideoDecoder) Next() (ui.VideoFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ui.VideoFrame{}, io.EOF
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	img.Set(0, 0, color.RGBA{R: 30, G: 60, B: 90, A: 255})
	return ui.VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (d *fakeVideoDecoder) Rewind() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pos = 0
	return nil
}

func (d *fakeVideoDecoder) Seek(t time.Duration) (time.Duration, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pos = t
	d.seekLog = append(d.seekLog, t)
	return t, nil
}

func (d *fakeVideoDecoder) Duration() time.Duration { return 120 * time.Second }

func (d *fakeVideoDecoder) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func (d *fakeVideoDecoder) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

func TestVideoPlaybackPaneControlsAndCleanup(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	videoPhoto := app.PhotoItem{Path: "/p/movie.mp4", Name: "movie.mp4", SizeBytes: 50_000_000, ShotUnixMilli: time.Now().Add(-time.Minute).UnixMilli(), ModifyRaw: "v1", IsVideo: true}
	d1 := backend.days[0].Date
	backend.dayPhotos[d1] = append([]app.PhotoItem{videoPhoto}, backend.dayPhotos[d1]...)
	backend.days[0].Count = len(backend.dayPhotos[d1])

	origOpen := openNativeVideoPlayer
	var createdDecoders []*fakeVideoDecoder
	var openedURLs []string
	var openMu sync.Mutex
	openNativeVideoPlayer = func(url string) (*ui.VideoPlayer, error) {
		openMu.Lock()
		openedURLs = append(openedURLs, url)
		dec := &fakeVideoDecoder{}
		createdDecoders = append(createdDecoders, dec)
		openMu.Unlock()
		p, err := ui.NewVideoPlayer(dec)
		return p, err
	}
	t.Cleanup(func() { openNativeVideoPlayer = origOpen })

	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 960)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.ensureAlbumModel()
	deadline := time.Now().Add(4 * time.Second)
	for len(m.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("day photos not loaded")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	// 照片模式下不应显示「外部播放」按钮
	if tt.HasExactText("外部播放") {
		t.Fatal("external play button should be hidden for photos")
	}

	if err := tt.Click("movie.mp4"); err != nil {
		t.Fatalf("click video cell: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "外部播放")
	waitForText(t, tt, "00:00 / 02:00")

	deadline = time.Now().Add(4 * time.Second)
	for {
		openMu.Lock()
		n := len(openedURLs)
		openMu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native video player was not opened")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	openMu.Lock()
	gotURL := openedURLs[0]
	openMu.Unlock()
	if gotURL != "http://127.0.0.1:39999/stream/test.mp4" {
		t.Fatalf("player opened unexpected URL: %q", gotURL)
	}
	waitForText(t, tt, "00:00 / 02:00")
	// 播放几秒后时间与进度前进
	tt.Advance(2 * time.Second)
	tt.Frame()

	// 静音与倍速切换
	if err := tt.Click("静音"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "取消静音")
	if err := tt.Click("1.0x"); err != nil {
		t.Fatalf("click rate button: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "1.5x")

	// 外部播放器按钮调用后端
	if err := tt.Click("外部播放"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已交给外部播放器播放视频流")
	if backend.externalOpens.Load() != 1 {
		t.Fatalf("external opens = %d", backend.externalOpens.Load())
	}

	// 切到下一张照片：视频播放器应关闭并隐藏外部播放按钮
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	waitForText(t, tt, "第 2 /")
	deadline = time.Now().Add(3 * time.Second)
	for {
		openMu.Lock()
		firstClosed := len(createdDecoders) == 0 || createdDecoders[0].isClosed()
		openMu.Unlock()
		if firstClosed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("video decoder should close after leaving video")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	waitForText(t, tt, "适应窗口")
	if tt.HasExactText("外部播放") {
		t.Fatal("external play button should hide after switching to photo")
	}
}

func TestVideoStreamErrorShowsFallback(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	backend.videoURLErr = errors.New("流代理不可用")
	videoPhoto := app.PhotoItem{Path: "/p/bad.mp4", Name: "bad.mp4", SizeBytes: 100, ShotUnixMilli: time.Now().UnixMilli(), ModifyRaw: "v2", IsVideo: true}
	d1 := backend.days[0].Date
	backend.dayPhotos[d1] = []app.PhotoItem{videoPhoto}

	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()
	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.ensureAlbumModel()
	m.photos = map[string][]app.PhotoItem{"d:" + d1: {videoPhoto}}
	m.dayVersions["d:"+d1]++
	m.refreshSections()
	m.rebuildRows()
	shell.openPhotoViewer(m, videoPhoto)
	tt.Frame()

	waitForText(t, tt, "原生播放器无法解码该视频或读取流失败")
	waitForText(t, tt, "流代理不可用")
	if err := tt.Click("用外部播放器播放"); err != nil {
		t.Fatalf("click fallback external play: %v", err)
	}
	waitForText(t, tt, "已交给外部播放器播放视频流")
	if backend.externalOpens.Load() != 1 {
		t.Fatal("fallback external play should invoke OpenExternalVideo")
	}
}

func TestBuildSectionsWeekMonthYear(t *testing.T) {
	sec := func(date string, count int) app.TimelineDay {
		ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		parsed, _ := time.ParseInLocation("2006-01-02", date, time.Local)
		ts = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
		return app.TimelineDay{Date: date, T: ts.Unix(), Count: count, Area: "广州市"}
	}
	// 2026-12-28 是周一，2027-01-04 是下周一；2026-12-27 是上一周周日（周一为 2026-12-21）
	days := []app.TimelineDay{
		sec("2027-01-02", 3), // 周六，属于 2026-12-28 这周
		sec("2026-12-31", 2), // 周四，同组
		sec("2026-12-28", 4), // 周一，同组
		sec("2026-12-27", 5), // 周日，属于 2026-12-21 这周
		sec("2026-12-26", 1), // 与 12-27 同周，但会跨月合并（在月分组里与 12-31 同属 12 月）
	}

	weeks := buildSections(days, GranularityWeek, "", time.Now())
	if len(weeks) != 2 {
		t.Fatalf("week groups = %d, want 2 (%+v)", len(weeks), weeks)
	}
	if weeks[0].Key != "w:2026-12-28" || weeks[0].Count != 9 {
		t.Fatalf("first week key/count = %s/%d, want w:2026-12-28/9", weeks[0].Key, weeks[0].Count)
	}
	if weeks[0].Title != "2026年12月28日 – 2027年1月3日" {
		t.Fatalf("cross-year week title = %q", weeks[0].Title)
	}
	if weeks[0].PickLabel != "选择本周" || weeks[0].Subtitle != "9 项" {
		t.Fatalf("week labels = %q %q", weeks[0].PickLabel, weeks[0].Subtitle)
	}
	if weeks[1].Key != "w:2026-12-21" || weeks[1].Count != 6 {
		t.Fatalf("second week = %s/%d", weeks[1].Key, weeks[1].Count)
	}
	// SpanEndT 应为组内最晚一天的 T（2027-01-02）
	maxT := days[0].T
	if weeks[0].SpanEndT != maxT {
		t.Fatalf("SpanEndT = %d, want %d", weeks[0].SpanEndT, maxT)
	}

	months := buildSections(days, GranularityMonth, app.MediaFilterPhoto, time.Now())
	if len(months) != 2 || months[0].Key != "m:2027-01" || months[0].Count != 3 || months[1].Key != "m:2026-12" || months[1].Count != 12 {
		t.Fatalf("month groups = %+v", months)
	}
	if months[0].Title != "2027年1月" || months[0].PickLabel != "选择本月" || months[0].Subtitle != "3 张" {
		t.Fatalf("month title/label = %q %q %q", months[0].Title, months[0].PickLabel, months[0].Subtitle)
	}

	years := buildSections(days, GranularityYear, "", time.Now())
	if len(years) != 2 || years[0].Key != "y:2027" || years[1].Key != "y:2026" || years[1].Count != 12 || years[0].PickLabel != "选择本年" {
		t.Fatalf("year groups = %+v", years)
	}
}

func TestWaterfallGroupModeMergesDaysAndSwitchesGranularity(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.ensureAlbumModel()

	// 进入瀑布流默认按月分组，两个同月日期应合并为一个分组标题
	if err := tt.Click("瀑布流"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.viewModeSig.Get() != ViewModeWaterfall || m.groupBySig.Get() != GranularityMonth {
		t.Fatalf("waterfall default mode/group = %s/%s", m.viewModeSig.Get(), m.groupBySig.Get())
	}
	if len(m.sections) != 1 || m.sections[0].Key[:2] != "m:" {
		t.Fatalf("expected 1 merged month section, got %+v", m.sections)
	}
	headerCount := 0
	for _, r := range m.rows {
		if r.Kind == albumRowHeader {
			headerCount++
		}
	}
	if headerCount != 1 {
		t.Fatalf("month mode should have 1 header (no per-day headers), got %d", headerCount)
	}

	// 切到周粒度并等待分组列表加载跨天照片
	if err := tt.Click("周"); err != nil {
		t.Fatalf("click 周 pill: %v", err)
	}
	if m.groupBySig.Get() != GranularityWeek {
		t.Fatal("groupBy should be week after clicking 周")
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		loadedWeekPhotos := 0
		hasWeekKey := false
		for k, photos := range m.photos {
			if strings.HasPrefix(k, "w:") {
				hasWeekKey = true
				loadedWeekPhotos += len(photos)
			}
		}
		if hasWeekKey && loadedWeekPhotos >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("week group photos not loaded via PhotosForSpan: keys=%v photos=%d", m.photos, loadedWeekPhotos)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	// 切到年粒度
	if err := tt.Click("年"); err != nil {
		t.Fatalf("click 年 pill: %v", err)
	}
	if m.groupBySig.Get() != GranularityYear || len(m.sections) != 1 || m.sections[0].Key[:2] != "y:" {
		t.Fatalf("year group state wrong: %s %+v", m.groupBySig.Get(), m.sections)
	}
	// 切到日粒度后回到方格，方格仍保持按日分组
	if err := tt.Click("方格"); err != nil {
		t.Fatal(err)
	}
	if m.viewModeSig.Get() != ViewModeGrid || len(m.sections) != len(m.days) {
		t.Fatalf("grid mode sections should be per day: sections=%d days=%d", len(m.sections), len(m.days))
	}
}
