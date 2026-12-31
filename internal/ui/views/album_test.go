package views

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type fakeAlbumBackend struct {
	*fakeDashboardService
	mu            sync.Mutex
	days          []app.TimelineDay
	daysByAlbum   map[string][]app.TimelineDay
	albums        []app.AlbumSummary
	albumsErr     error
	filterUUIDs   []string
	spanUUIDs     []string
	dayPhotos     map[string][]app.PhotoItem
	timelineErr   error
	thumbErr      error
	origErr       error
	dlErr         error
	delErr        error
	photoCalls    atomic.Int32
	thumbCalls    atomic.Int32
	lastFilter    atomic.Value
	downloaded    []string
	deleted       []string
	thumbJPEG     []byte
	origJPEG      []byte
	invalidated   atomic.Int32
	videoURLErr   error
	externalErr   error
	externalOpens atomic.Int32
	liveMP4       []byte
	liveStreamURL string
	liveErr       error
	liveCalls     atomic.Int32
}

func (f *fakeAlbumBackend) Albums(ctx context.Context) ([]app.AlbumSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.albumsErr != nil {
		return nil, f.albumsErr
	}
	return append([]app.AlbumSummary(nil), f.albums...), nil
}

func (f *fakeAlbumBackend) TimelineDays(ctx context.Context, filter app.AlbumFilter) ([]app.TimelineDay, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.lastFilter.Store(filter.Type)
	f.mu.Lock()
	f.filterUUIDs = append(f.filterUUIDs, filter.UUID)
	f.mu.Unlock()
	if f.timelineErr != nil {
		return nil, f.timelineErr
	}
	if f.daysByAlbum != nil {
		if days, ok := f.daysByAlbum[filter.UUID]; ok {
			return append([]app.TimelineDay(nil), days...), nil
		}
	}
	return append([]app.TimelineDay(nil), f.days...), nil
}

func (f *fakeAlbumBackend) lastFilterUUIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.filterUUIDs...)
}

func (f *fakeAlbumBackend) spanFilterUUIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.spanUUIDs...)
}

var errTimelineFake = errors.New("fake timeline error")

func (f *fakeAlbumBackend) PhotosForSpan(ctx context.Context, span app.PhotoSpan, filter app.AlbumFilter) ([]app.PhotoItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.photoCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spanUUIDs = append(f.spanUUIDs, filter.UUID)
	lookupKey := span.Key
	if strings.HasPrefix(span.Key, "d:") {
		lookupKey = strings.TrimPrefix(span.Key, "d:")
	}
	if photos, ok := f.dayPhotos[lookupKey]; ok {
		out := append([]app.PhotoItem(nil), photos...)
		return filterFakeByType(out, filter.Type), nil
	}
	// 未预置的分组键（如周/月/年粒度键）合成对应数量的确定性测试照片。
	out := make([]app.PhotoItem, span.Count)
	for i := 0; i < span.Count; i++ {
		isV := i%4 == 3
		out[i] = app.PhotoItem{
			Path:          fmt.Sprintf("/synth/%s/%d.jpg", span.Key, i),
			Name:          fmt.Sprintf("%s_%d.jpg", strings.ReplaceAll(span.Key, ":", "_"), i),
			SizeBytes:     2048,
			ShotUnixMilli: (span.EndDayT - int64(i)*60) * 1000,
			ModifyRaw:     fmt.Sprintf("m%d", i),
			IsVideo:       isV,
		}
	}
	return filterFakeByType(out, filter.Type), nil
}

func filterFakeByType(out []app.PhotoItem, typ string) []app.PhotoItem {
	if typ == app.MediaFilterPhoto {
		filtered := out[:0]
		for _, p := range out {
			if !p.IsVideo {
				filtered = append(filtered, p)
			}
		}
		return filtered
	}
	return out
}

func (f *fakeAlbumBackend) PhotosForDay(ctx context.Context, day app.TimelineDay, filter app.AlbumFilter) ([]app.PhotoItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.photoCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	photos := f.dayPhotos[day.Date]
	if photos == nil {
		return []app.PhotoItem{}, nil
	}
	out := make([]app.PhotoItem, len(photos))
	copy(out, photos)
	if filter.Type == app.MediaFilterPhoto {
		filtered := out[:0]
		for _, p := range out {
			if !p.IsVideo {
				filtered = append(filtered, p)
			}
		}
		return filtered, nil
	}
	return out, nil
}

func (f *fakeAlbumBackend) Thumbnail(ctx context.Context, photo app.PhotoItem, quality string) ([]byte, error) {
	f.thumbCalls.Add(1)
	if f.thumbErr != nil {
		return nil, f.thumbErr
	}
	return f.thumbJPEG, nil
}

func (f *fakeAlbumBackend) OriginalPreview(ctx context.Context, photo app.PhotoItem) ([]byte, error) {
	if f.origErr != nil {
		return nil, f.origErr
	}
	return f.origJPEG, nil
}

func (f *fakeAlbumBackend) PhotoDetail(ctx context.Context, photo app.PhotoItem) (app.PhotoDetail, error) {
	return app.PhotoDetail{
		Path:          photo.Path,
		Width:         400,
		Height:        300,
		Make:          "Xiaomi",
		Model:         "Test Cam",
		ISO:           "100",
		FNumber:       "2.6",
		Exposure:      "0.02",
		Focal:         "23",
		Location:      "广州",
		ShotUnixMilli: photo.ShotUnixMilli,
		SizeBytes:     photo.SizeBytes,
	}, nil
}

func (f *fakeAlbumBackend) DownloadPhoto(ctx context.Context, photo app.PhotoItem, destDir string) (string, error) {
	if f.dlErr != nil {
		return "", f.dlErr
	}
	f.mu.Lock()
	f.downloaded = append(f.downloaded, photo.Path)
	f.mu.Unlock()
	return "/tmp/download/" + photo.Name, nil
}

func (f *fakeAlbumBackend) downloadedLen() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.downloaded)
}

func (f *fakeAlbumBackend) deletedSnapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

func (f *fakeAlbumBackend) DeletePhotos(ctx context.Context, photos []app.PhotoItem, filter app.AlbumFilter) error {
	if f.delErr != nil {
		return f.delErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, target := range photos {
		f.deleted = append(f.deleted, target.Path)
		for date, list := range f.dayPhotos {
			kept := list[:0]
			for _, p := range list {
				if p.Path != target.Path {
					kept = append(kept, p)
				}
			}
			f.dayPhotos[date] = kept
		}
	}
	return nil
}

func (f *fakeAlbumBackend) InvalidateAlbum() {
	f.invalidated.Add(1)
}

func (f *fakeAlbumBackend) LiveVideo(ctx context.Context, photo app.PhotoItem) (app.LiveVideoSource, error) {
	f.liveCalls.Add(1)
	if f.liveErr != nil {
		return app.LiveVideoSource{}, f.liveErr
	}
	return app.LiveVideoSource{MP4: f.liveMP4, StreamURL: f.liveStreamURL}, nil
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func setupFakeAlbum(t *testing.T) (*fakeAlbumBackend, *albumModel) {
	t.Helper()
	// 固定在同一月份与同一 ISO 周内的两天（周四、周三），避免月初/元旦跨月导致分组断言漂移。
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.Local)
	d1 := now.Format("2006-01-02")
	d2 := now.AddDate(0, 0, -1).Format("2006-01-02")
	t1 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Unix()
	t2 := t1 - 86400

	photos1 := []app.PhotoItem{
		{Path: "/p/a.jpg", Name: "a.jpg", SizeBytes: 2048, ShotUnixMilli: now.Add(-time.Hour).UnixMilli(), ModifyRaw: "1001"},
		{Path: "/p/b.mp4", Name: "b.mp4", SizeBytes: 4096, ShotUnixMilli: now.Add(-2 * time.Hour).UnixMilli(), ModifyRaw: "1002", IsVideo: true},
	}
	photos2 := []app.PhotoItem{
		{Path: "/p/c.jpg", Name: "c.jpg", SizeBytes: 1024, ShotUnixMilli: now.Add(-25 * time.Hour).UnixMilli(), ModifyRaw: "1003"},
	}
	backend := &fakeAlbumBackend{
		fakeDashboardService: &fakeDashboardService{},
		days: []app.TimelineDay{
			{Date: d1, T: t1, Count: 2, Area: "中国/广东省/广州市/番禺区"},
			{Date: d2, T: t2, Count: 1, Area: "中国/广东省/深圳市/南山区"},
		},
		dayPhotos: map[string][]app.PhotoItem{
			d1: photos1,
			d2: photos2,
		},
		albums: []app.AlbumSummary{
			{UUID: "1", Name: "全部照片", Type: "all", Category: app.AlbumCategorySystem, PhotoCount: 3},
			{UUID: "album-cam", Name: "相机", Type: "backup", Category: app.AlbumCategoryBackup, PhotoCount: 56},
			{UUID: "2", Name: "收藏", Type: "sys", Category: app.AlbumCategorySystem, Empty: true},
			{UUID: "3", Name: "截图", Type: "sys", Category: app.AlbumCategorySystem, Empty: true},
		},
		thumbJPEG: makeTestJPEG(t, 150, 112),
		origJPEG:  makeTestJPEG(t, 400, 300),
	}
	m := newAlbumModel()
	m.photos = map[string][]app.PhotoItem{
		"d:" + d1: photos1,
		"d:" + d2: photos2,
	}
	m.setDays(append([]app.TimelineDay(nil), backend.days...))
	return backend, m
}

func TestAlbumModelRowsAndBatchQueue(t *testing.T) {
	cols, side := albumGridMetrics(900)
	if cols < 3 || side < 132 {
		t.Fatalf("grid metrics = %d, %.1f", cols, side)
	}
	narrowCols, narrowSide := albumGridMetrics(120)
	if narrowCols != 1 || narrowSide < 120 {
		t.Fatalf("narrow grid = %d, %.1f", narrowCols, narrowSide)
	}

	m := newAlbumModel()
	days := []app.TimelineDay{
		{Date: "2026-12-27", T: 1796831999, Count: 5, Area: "中国/广东省/广州市"},
		{Date: "2026-12-26", T: 1796745600, Count: 2},
	}
	m.setDays(days)
	m.setCellWidth(900)
	rows := m.rows
	// 第一天 count=5 按 cols 分块：header + ceil(5/cols) 个 chunk，第二天 header + 1 chunk
	wantRows := 2 + (5+m.cols-1)/m.cols + (2+m.cols-1)/m.cols
	if len(rows) != wantRows {
		t.Fatalf("rows = %d, want %d", len(rows), wantRows)
	}

	m.enqueueAroundRows(0, 3, time.Now())
	if len(m.queue) == 0 {
		t.Fatal("queue should have days to fetch")
	}
	batch := m.takeBatch(1)
	if len(batch) != 1 || !m.batchBusy {
		t.Fatalf("takeBatch = %+v busy=%v", batch, m.batchBusy)
	}
	if second := m.takeBatch(6); second != nil {
		t.Fatal("takeBatch must respect batchBusy")
	}
	firstSeq := m.nextBatchSeq
	// 错误的 Gen 结果应忽略
	m.applyBatchResult(dayBatchResult{Seq: firstSeq, Gen: m.gen - 1, Photos: map[string][]app.PhotoItem{batch[0].Key: {{Path: "/x"}}}}, time.Now())
	if len(m.photos) != 0 {
		t.Fatal("stale gen result must be ignored")
	}
	m.applyBatchResult(dayBatchResult{Seq: firstSeq, Gen: m.gen, Photos: map[string][]app.PhotoItem{batch[0].Key: {{Path: "/a.jpg", Name: "a.jpg"}}}}, time.Now())
	if m.batchBusy || len(m.photos[batch[0].Key]) != 1 {
		t.Fatalf("batch result not applied: busy=%v photos=%v", m.batchBusy, m.photos)
	}
	if photos, count := m.chunkPhotos(albumRow{Date: batch[0].Key, ChunkIdx: 0}); len(photos) != 1 || count != 1 {
		t.Fatalf("chunkPhotos = %v %d", photos, count)
	}

	if got := shortArea("中国/广东省/广州市/番禺区"); got != "广州市/番禺区" {
		t.Fatalf("shortArea = %q", got)
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	if got := formatTimelineDayTitle("2026-12-27", now); got != "2026年12月27日（今天）" {
		t.Fatalf("today title = %q", got)
	}
	if got := formatTimelineDayTitle("2026-12-26", now); got != "2026年12月26日（昨天）" {
		t.Fatalf("yesterday title = %q", got)
	}
}

func TestViewerFitAndFormatHelpers(t *testing.T) {
	w, h := viewerFitSize(400, 200, 800, 600, 1)
	if w != 800 || h != 400 {
		t.Fatalf("fit size = %.1f, %.1f, want 800, 400", w, h)
	}
	w, h = viewerFitSize(400, 800, 800, 600, 2)
	if h > 1200 || w > 600 {
		t.Fatalf("zoomed portrait fit unexpected: %.1f, %.1f", w, h)
	}
	if clampZoom(100) != 8 || clampZoom(0.01) != 0.25 {
		t.Fatalf("clampZoom bounds wrong: %f %f", clampZoom(100), clampZoom(0.01))
	}
	if formatExposure("0.02") != "1/50 s" || formatExposure("2.5") != "2.5 s" {
		t.Fatalf("formatExposure = %q", formatExposure("0.02"))
	}
}

func openAllPhotosAlbum(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("相册"); err != nil {
		t.Fatalf("click album nav: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "系统相册")
	if err := tt.Click("全部照片"); err != nil {
		t.Fatalf("click 全部照片 card: %v\n%q", err, tt.Texts())
	}
	tt.Frame()
}

func TestAlbumPageTimelineGridAndViewerFlow(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 780)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")

	// 推进定时器让批次队列加载照片
	deadline := time.Now().Add(4 * time.Second)
	for backend.photoCalls.Load() == 0 || len(shell.albumModel.photos) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("day photos not loaded, photoCalls=%d dayPhotos=%d texts=%q", backend.photoCalls.Load(), len(shell.albumModel.photos), tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()

	// 缩略图异步解码完成
	deadline = time.Now().Add(4 * time.Second)
	for backend.thumbCalls.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("thumbnails not requested, texts=%q", tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}

	// 点击第一张照片打开查看器
	if err := tt.Click("a.jpg"); err != nil {
		t.Fatalf("click photo cell a.jpg: %v\n%q", err, tt.Texts())
	}
	tt.Frame()
	waitForText(t, tt, "第 1 / 3 项")
	waitForText(t, tt, "400×300")

	// 方向键切换上一张/下一张
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	waitForText(t, tt, "第 2 / 3 项")
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	waitForText(t, tt, "第 1 / 3 项")

	// 打开详情面板并读取 EXIF
	if err := tt.Click("详情"); err != nil {
		t.Fatalf("click detail: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "Xiaomi Test Cam")
	waitForText(t, tt, "1/50 s")

	// 下载原图
	if err := tt.Click("下载"); err != nil {
		t.Fatalf("click download: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for backend.downloadedLen() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("download not called")
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	waitForText(t, tt, "已下载到 /tmp/download/a.jpg")

	// 删除并二次确认移入回收站
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "将照片移入回收站？")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for len(backend.deletedSnapshot()) == 0 || shell.viewerOpen.Get() {
		if time.Now().After(deadline) {
			t.Fatalf("delete not completed: deleted=%v open=%v texts=%q", backend.deletedSnapshot(), shell.viewerOpen.Get(), tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	if backend.deletedSnapshot()[0] != "/p/a.jpg" {
		t.Fatalf("deleted path = %v", backend.deletedSnapshot())
	}
	tt.Frame()
	if !tt.HasText("已移入回收站，可在设备回收站恢复") {
		t.Fatalf("delete toast missing: %q", tt.Texts())
	}
}

func TestAlbumPageErrorAndRetry(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	backend.timelineErr = errors.New("模拟时间线读取失败")
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 760)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "无法读取相册数据")
	if !tt.HasText("模拟时间线读取失败") {
		t.Fatalf("album error detail missing: %q", tt.Texts())
	}
	backend.timelineErr = nil
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "共 2 天")
}

func TestAlbumAndViewerErrorsNeverPanic(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	backend.thumbErr = errors.New("模拟缩略图失败")
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 780)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")

	deadline := time.Now().Add(4 * time.Second)
	for !tt.HasText("点击重试") {
		if time.Now().After(deadline) {
			t.Fatalf("thumbnail error placeholder missing: %q", tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}

	// 点击失败缩略图触发重试而不是直接打开查看器
	beforeCalls := backend.thumbCalls.Load()
	backend.thumbErr = nil
	if err := tt.Click("点击重试"); err != nil {
		t.Fatalf("click retry cell: %v", err)
	}
	tt.Frame()
	if shell.viewerOpen.Get() {
		t.Fatal("failed cell click should retry thumbnail, not open viewer")
	}
	deadline = time.Now().Add(3 * time.Second)
	for backend.thumbCalls.Load() <= beforeCalls {
		if time.Now().After(deadline) {
			t.Fatal("retry did not trigger thumbnail refetch")
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}

	// 打开查看器时原图失败：显示预览图与提示，不崩溃
	backend.origErr = errors.New("模拟原图失败")
	m := shell.albumModel
	m.setDays(backend.days)
	m.photos = make(map[string][]app.PhotoItem, len(backend.dayPhotos))
	for d, list := range backend.dayPhotos {
		m.photos["d:"+d] = append([]app.PhotoItem(nil), list...)
	}
	m.refreshSections()
	m.rebuildRows()
	shell.openPhotoViewer(m, backend.dayPhotos[backend.days[0].Date][0])
	tt.Frame()
	waitForText(t, tt, "原图加载失败，当前显示预览图 · 可点击下载保存原图")

	// 下载失败：提示错误并保持查看器打开
	backend.dlErr = errors.New("模拟下载失败")
	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "下载失败：模拟下载失败")
	if !shell.viewerOpen.Get() {
		t.Fatal("viewer should stay open after download failure")
	}

	// 删除失败：确认弹窗关闭但查看器保持打开，并提示失败原因
	backend.delErr = errors.New("模拟删除失败")
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "将照片移入回收站？")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "删除失败：模拟删除失败")
	if !shell.viewerOpen.Get() {
		t.Fatal("viewer should stay open after delete failure")
	}
}

func TestViewerExpandsAcrossUnloadedDays(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	days := make([]app.TimelineDay, 4)
	dayPhotos := make(map[string][]app.PhotoItem)
	for i := 0; i < 4; i++ {
		date := now.AddDate(0, 0, -i).Format("2006-01-02")
		days[i] = app.TimelineDay{Date: date, T: now.AddDate(0, 0, -i).Unix(), Count: 2}
		dayPhotos[date] = []app.PhotoItem{
			{Path: "/p/d" + string(rune('0'+i)) + "a.jpg", Name: "a.jpg", SizeBytes: 100, ShotUnixMilli: now.UnixMilli()},
			{Path: "/p/d" + string(rune('0'+i)) + "b.jpg", Name: "b.jpg", SizeBytes: 100, ShotUnixMilli: now.UnixMilli()},
		}
	}
	backend := &fakeAlbumBackend{
		fakeDashboardService: &fakeDashboardService{},
		days:                 days,
		dayPhotos:            dayPhotos,
		thumbJPEG:            makeTestJPEG(t, 100, 80),
		origJPEG:             makeTestJPEG(t, 200, 160),
	}
	shell := NewShell(backend)
	m := newAlbumModel()
	m.photos["d:"+days[0].Date] = dayPhotos[days[0].Date]
	m.setDays(days)
	shell.albumModel = m
	shell.ensureViewer()
	shell.openPhotoViewer(m, dayPhotos[days[0].Date][0])

	tt := ui.NewTester(shell.viewerLayer, 1000, 800)
	defer tt.Close()
	tt.Frame()
	waitForText(t, tt, "第 1 / 2 项")

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	waitForText(t, tt, "第 2 / 2 项")

	// 在边界再按一次右箭头，触发续载后续 3 天并前进到新加载的第 1 张
	tt.Key(0, ui.KeyRight)
	waitForText(t, tt, "第 3 / 8 项")
	if len(m.photos) < 4 {
		t.Fatalf("grid day cache should share absorbed days, got %d", len(m.photos))
	}

	// 品牌去重检查
	if got := formatCameraModel("Xiaomi", "Xiaomi 17 Pro Max"); got != "Xiaomi 17 Pro Max" {
		t.Fatalf("formatCameraModel dedup = %q", got)
	}
	if got := formatCameraModel("Canon", "EOS R5"); got != "Canon EOS R5" {
		t.Fatalf("formatCameraModel join = %q", got)
	}
}

type fakeAccessService struct {
	info    app.AccessInfo
	infoErr error
	opens   atomic.Int32
}

func (f *fakeAccessService) AccessInfo(ctx context.Context) (app.AccessInfo, error) {
	if f.infoErr != nil {
		return app.AccessInfo{}, f.infoErr
	}
	return f.info, nil
}

func (f *fakeAccessService) OpenSMB(ctx context.Context) error {
	f.opens.Add(1)
	return nil
}

type fakeDashboardWithAccess struct {
	*fakeDashboardService
	access *fakeAccessService
}

func (f *fakeDashboardWithAccess) AccessInfo(ctx context.Context) (app.AccessInfo, error) {
	return f.access.AccessInfo(ctx)
}

func (f *fakeDashboardWithAccess) OpenSMB(ctx context.Context) error {
	return f.access.OpenSMB(ctx)
}

func TestOverviewAccessSection(t *testing.T) {
	svc := &fakeDashboardWithAccess{
		fakeDashboardService: &fakeDashboardService{snapshot: testSnapshot()},
		access: &fakeAccessService{
			info: app.AccessInfo{
				LANIP:          "192.168.56.100",
				SMBUncPath:     `\192.168.56.100`,
				WebDAVURL:      "https://192.168.56.100:5000/",
				WebDAVUsername: "u123456",
				WebDAVPassword: "pw123",
				SambaAccounts: []app.SambaAccountSummary{
					{Username: "mine", Enabled: true, Dirs: []string{"/pool0/data/BACKUP_DATA"}},
				},
			},
		},
	}
	shell := NewShell(svc)
	tt := ui.NewTester(shell.Home, 1080, 1500)
	defer tt.Close()
	waitForText(t, tt, "局域网快捷访问")
	for _, want := range []string{`\192.168.56.100`, "https://192.168.56.100:5000/", "已开启账号：mine · 共 1 个共享目录"} {
		waitForText(t, tt, want)
	}
	if err := tt.Click("打开共享"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已通过资源管理器打开 SMB 共享")
	if svc.access.opens.Load() != 1 {
		t.Fatalf("OpenSMB calls = %d", svc.access.opens.Load())
	}
	if err := tt.Click("复制 WebDAV 地址"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "已复制 WebDAV 地址")
}

func (f *fakeAlbumBackend) DownloadMany(ctx context.Context, photos []app.PhotoItem, destDir string) (app.BatchDownloadSummary, error) {
	out := app.BatchDownloadSummary{Dir: destDir}
	if out.Dir == "" {
		out.Dir = "/tmp/download"
	}
	for _, p := range photos {
		saved, err := f.DownloadPhoto(ctx, p, out.Dir)
		if err != nil {
			out.Failed++
			continue
		}
		out.Success++
		out.LastPath = saved
	}
	return out, nil
}

func (f *fakeAlbumBackend) VideoStreamURL(ctx context.Context, photo app.PhotoItem) (string, error) {
	if f.videoURLErr != nil {
		return "", f.videoURLErr
	}
	return "http://127.0.0.1:39999/stream/test.mp4", nil
}

func (f *fakeAlbumBackend) OpenExternalVideo(ctx context.Context, photo app.PhotoItem) error {
	f.externalOpens.Add(1)
	return f.externalErr
}
