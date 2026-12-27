package views

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

// readmeMockService 用纯程序合成图像与假数据驱动 README 界面截图，不读取真实设备与真实照片。
type readmeMockService struct {
	*fakeAlbumBackend
	access   app.AccessInfo
	wall     image.Image
	netN     atomic.Int32
	artMu    sync.Mutex
	artCache map[string][]byte
	fonts    []app.LocalFont
	byPath   map[string]app.PhotoItem
}

func mockThumbRatio(path string) float32 {
	ratios := []float32{1.5, 1.33, 0.75, 1.0, 1.78}
	return ratios[int(hashSeed(path)%uint32(len(ratios)))]
}

func (m *readmeMockService) AccessInfo(ctx context.Context) (app.AccessInfo, error) {
	return m.access, nil
}

func (m *readmeMockService) OpenSMB(ctx context.Context) error { return nil }

func (m *readmeMockService) LoadWindowStates(ctx context.Context) (map[string]app.WindowState, error) {
	return nil, nil
}

func (m *readmeMockService) SaveWindowStates(ctx context.Context, states map[string]app.WindowState) error {
	return nil
}

func (m *readmeMockService) SampleNetwork(ctx context.Context) (app.NetworkSample, error) {
	n := float64(m.netN.Add(1))
	t := n * 0.52
	down := 1_600_000 + 950_000*math.Sin(t) + 420_000*math.Sin(t*2.1)
	up := 720_000 + 480_000*math.Sin(t*0.85+1.2) + 240_000*math.Sin(t*1.7)
	if int(n)%9 < 3 {
		down += 6_800_000 * (1 + math.Sin(t*1.3)) * 0.5
		up += 1_800_000 * (1 + math.Cos(t*1.1)) * 0.5
	}
	rt := m.snapshot.Status
	rt.CPUTemp = "48℃"
	rt.CPUUsePercent = 12.4
	rt.FanRPM = "1120"
	return app.NetworkSample{
		Time:                m.snapshot.UpdatedAt.Add(time.Duration(n) * 2 * time.Second),
		DownloadBytesPerSec: math.Max(down, 120_000),
		UploadBytesPerSec:   math.Max(up, 40_000),
		Runtime:             rt,
	}, nil
}

func (m *readmeMockService) artwork(key string, w, h int) []byte {
	m.artMu.Lock()
	defer m.artMu.Unlock()
	if b, ok := m.artCache[key]; ok {
		return b
	}
	b := renderLandscapeArt(key, w, h)
	if m.artCache == nil {
		m.artCache = make(map[string][]byte)
	}
	m.artCache[key] = b
	return b
}

func (m *readmeMockService) PhotosForSpan(ctx context.Context, span app.PhotoSpan, filter app.AlbumFilter) ([]app.PhotoItem, error) {
	matchPrefix := ""
	switch {
	case strings.HasPrefix(span.Key, "d:"):
		matchPrefix = strings.TrimPrefix(span.Key, "d:")
	case strings.HasPrefix(span.Key, "m:"):
		matchPrefix = strings.TrimPrefix(span.Key, "m:")
	case strings.HasPrefix(span.Key, "y:"):
		matchPrefix = strings.TrimPrefix(span.Key, "y:")
	}
	out := make([]app.PhotoItem, 0, span.Count)
	for _, d := range m.days {
		if matchPrefix != "" && !strings.HasPrefix(d.Date, matchPrefix) {
			continue
		}
		if strings.HasPrefix(span.Key, "w:") {
			monday, err := time.ParseInLocation("2006-01-02", strings.TrimPrefix(span.Key, "w:"), time.Local)
			if err == nil {
				dayT, err2 := time.ParseInLocation("2006-01-02", d.Date, time.Local)
				if err2 != nil || dayT.Before(monday) || dayT.After(monday.AddDate(0, 0, 6)) {
					continue
				}
			}
		}
		out = append(out, m.dayPhotos[d.Date]...)
	}
	if len(out) > span.Count && span.Count > 0 {
		out = out[:span.Count]
	}
	if filter.Type == app.MediaFilterPhoto {
		filtered := make([]app.PhotoItem, 0, len(out))
		for _, p := range out {
			if !p.IsVideo {
				filtered = append(filtered, p)
			}
		}
		out = filtered
	}
	return out, nil
}

func (m *readmeMockService) Thumbnail(ctx context.Context, photo app.PhotoItem, quality string) ([]byte, error) {
	r := float64(mockThumbRatio(photo.Path))
	h := int(math.Round(540 / r))
	return m.artwork(photo.Path+"|thumb", 540, h), nil
}

func (m *readmeMockService) OriginalPreview(ctx context.Context, photo app.PhotoItem) ([]byte, error) {
	return m.artwork(photo.Path+"|orig", 1800, 1200), nil
}

func (m *readmeMockService) PhotoDetail(ctx context.Context, photo app.PhotoItem) (app.PhotoDetail, error) {
	src := photo
	if known, ok := m.byPath[photo.Path]; ok {
		src = known
	}
	return app.PhotoDetail{
		Path:          src.Path,
		Width:         4096,
		Height:        3072,
		Make:          "Example",
		Model:         "Camera Pro 15",
		ISO:           "64",
		FNumber:       "f/1.8",
		Exposure:      "1/240 s",
		Focal:         "23",
		Focal35:       "23",
		Location:      "西湖风景区",
		ShotUnixMilli: src.ShotUnixMilli,
		SizeBytes:     src.SizeBytes,
		AlbumCount:    2,
	}, nil
}

func (m *readmeMockService) LoadWallpaper(ctx context.Context, path string) (image.Image, error) {
	return m.wall, nil
}

func (m *readmeMockService) ListLocalFonts(ctx context.Context) ([]app.LocalFont, error) {
	return m.fonts, nil
}

func (m *readmeMockService) ReadFontFile(ctx context.Context, path string) (app.FontResource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return app.FontResource{}, err
	}
	return app.FontResource{Data: data, Family: "MiSans"}, nil
}

func hashSeed(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func hsvColor(h, s, v float64) color.RGBA {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return color.RGBA{uint8((r + m) * 255), uint8((g + m) * 255), uint8((b + m) * 255), 255}
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

func renderLandscapeArt(seedKey string, w, h int) []byte {
	seed := hashSeed(seedKey)
	palettes := [][3]float64{
		{18, 42, 200},
		{205, 48, 145},
		{330, 40, 25},
		{160, 38, 215},
		{265, 35, 18},
		{42, 52, 195},
	}
	p := palettes[int(seed%uint32(len(palettes)))]
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	topC := hsvColor(p[0], p[1]/100, 0.97)
	horC := hsvColor(p[0]+p[2], (p[1]/100)*0.65, 0.95)
	for y := 0; y < h; y++ {
		rowC := lerpRGBA(topC, horC, float64(y)/float64(h))
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, rowC)
		}
	}

	sunX := float64(w) * (0.22 + 0.56*float64((seed>>4)%100)/100)
	sunY := float64(h) * (0.24 + 0.16*float64((seed>>8)%100)/100)
	sunR := float64(min(w, h)) * 0.085
	sunColor := color.RGBA{255, 244, 214, 255}
	for y := max(int(sunY-sunR*2.2), 0); y < min(int(sunY+sunR*2.2), h); y++ {
		for x := max(int(sunX-sunR*2.2), 0); x < min(int(sunX+sunR*2.2), w); x++ {
			d := math.Hypot(float64(x)-sunX, float64(y)-sunY) / sunR
			if d <= 1 {
				img.SetRGBA(x, y, sunColor)
			} else if d < 2.2 {
				alpha := (2.2 - d) / 1.2 * 0.22
				base := img.RGBAAt(x, y)
				img.SetRGBA(x, y, lerpRGBA(base, sunColor, alpha))
			}
		}
	}

	layers := 3
	for k := 0; k < layers; k++ {
		fk := float64(k)
		baseY := float64(h) * (0.52 + 0.13*fk)
		amp := float64(h) * (0.08 - 0.015*fk)
		f1 := (2.2 + 0.7*fk) / float64(w)
		f2 := (5.1 + 1.3*fk) / float64(w)
		ph1 := float64((seed>>uint(k*5))%628) / 100
		ph2 := float64((seed>>uint(k*7+2))%628) / 100
		ridgeC := hsvColor(p[0]+18+fk*12, 0.48-fk*0.06, 0.62-fk*0.14)
		heights := make([]int, w)
		for x := 0; x < w; x++ {
			v := math.Sin(float64(x)*f1+ph1)*0.7 + math.Sin(float64(x)*f2+ph2)*0.3
			heights[x] = int(baseY + amp*v)
		}
		for x := 0; x < w; x++ {
			top := heights[x]
			for y := max(top, 0); y < h; y++ {
				shade := 1 - 0.12*float64(y-top)/float64(h-top+1)
				c := img.RGBAAt(x, y)
				img.SetRGBA(x, y, lerpRGBA(c, ridgeC, shade))
			}
		}
	}

	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	return buf.Bytes()
}

func renderMockWallpaper(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	blobs := []struct {
		x, y, r float64
		hue     float64
	}{
		{0.2, 0.25, 0.55, 205},
		{0.78, 0.2, 0.5, 315},
		{0.55, 0.8, 0.6, 150},
		{0.15, 0.85, 0.45, 38},
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			nx, ny := float64(x)/float64(w), float64(y)/float64(h)
			c := color.RGBA{228, 236, 248, 255}
			for _, b := range blobs {
				d := math.Hypot(nx-b.x, ny-b.y) / b.r
				if d < 1 {
					c = lerpRGBA(c, hsvColor(b.hue, 0.55, 0.96), (1-d)*(1-d)*0.75)
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func newReadmeMockService() *readmeMockService {
	snap := testSnapshot()
	now := time.Now().In(time.Local)
	days := make([]app.TimelineDay, 36)
	dayPhotos := make(map[string][]app.PhotoItem, len(days))
	var total int
	for i := range days {
		day := now.AddDate(0, 0, -i)
		date := day.Format("2006-01-02")
		tUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Unix()
		count := 5 + (i*3)%6
		days[i] = app.TimelineDay{Date: date, T: tUTC, Count: count, Area: "中国/浙江省/杭州市/西湖区"}
		list := make([]app.PhotoItem, count)
		for j := range list {
			isVideo := (i+j)%11 == 4
			name := fmt.Sprintf("IMG_%s_%02d.jpg", day.Format("20060102"), j+1)
			if isVideo {
				name = fmt.Sprintf("VID_%s_%02d.mp4", day.Format("20060102"), j+1)
			}
			list[j] = app.PhotoItem{
				Path:          "/pool0/data/mock/" + date + "/" + name,
				Name:          name,
				SizeBytes:     uint64(2_400_000 + (i*count+j)*137_000),
				ShotUnixMilli: time.Date(day.Year(), day.Month(), day.Day(), 9+j, 12+j*3, 0, 0, time.Local).UnixMilli(),
				ModifyRaw:     fmt.Sprintf("mock-%d-%d", i, j),
				IsVideo:       isVideo,
				IsLive:        !isVideo && (i+j)%6 == 0,
				Location:      "中国/浙江省/杭州市/西湖区",
			}
		}
		dayPhotos[date] = list
		total += count
	}

	covers := []string{"sys", "fav", "trip", "home", "cam", "work", "face", "travel1", "travel2", "scene1"}
	mkAlbum := func(uuid, name, cat string, count int, coverIdx int) app.AlbumSummary {
		ci := coverIdx % len(covers)
		return app.AlbumSummary{
			UUID:        uuid,
			Name:        name,
			Category:    cat,
			PhotoCount:  count,
			CoverPath:   "/pool0/data/mock/cover/" + covers[ci] + ".jpg",
			CoverModify: "cm1",
			CoverSize:   204800,
		}
	}
	albums := []app.AlbumSummary{
		{UUID: "1", Name: "全部照片", Category: app.AlbumCategorySystem, PhotoCount: total, CoverPath: "/pool0/data/mock/cover/all.jpg", CoverModify: "cm1", CoverSize: 204800},
		mkAlbum("2", "收藏", app.AlbumCategorySystem, 328, 1),
		mkAlbum("3", "截图", app.AlbumCategorySystem, 412, 2),
		mkAlbum("4", "视频", app.AlbumCategorySystem, 156, 3),
		mkAlbum("u1", "旅行随拍", app.AlbumCategoryUser, 286, 7),
		mkAlbum("u2", "生活记录", app.AlbumCategoryUser, 640, 4),
		mkAlbum("u3", "灵感参考", app.AlbumCategoryUser, 94, 9),
		mkAlbum("b1", "手机相机备份", app.AlbumCategoryBackup, 4320, 5),
		mkAlbum("b2", "家庭相册", app.AlbumCategoryBackup, 860, 6),
		mkAlbum("t1", "杭州 · 2026年4月", app.AlbumCategoryTravel, 182, 7),
		mkAlbum("t2", "海边日落", app.AlbumCategoryTravel, 126, 8),
		mkAlbum("s1", "美食记录", app.AlbumCategoryScene, 75, 2),
		mkAlbum("p1", "人物相册 A", app.AlbumCategoryPeople, 210, 0),
	}
	emptyAlbum := mkAlbum("e1", "空示例相册", app.AlbumCategoryOther, 0, 3)
	emptyAlbum.Empty = true
	albums = append(albums, emptyAlbum)

	repoFonts := filepath.Join("..", "..", "..", "fonts")
	var localFonts []app.LocalFont
	for _, fn := range []string{"MiSans-Regular.ttf", "MiSans-Medium.ttf", "MiSans-Semibold.ttf", "MiSans-Demibold.ttf", "MiSans-Bold.ttf", "MiSans-Light.ttf"} {
		p := filepath.Join(repoFonts, fn)
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			localFonts = append(localFonts, app.LocalFont{Path: abs, Family: "MiSans"})
		}
	}

	base := &fakeAlbumBackend{
		fakeDashboardService: &fakeDashboardService{
			snapshot: snap,
			sample:   app.NetworkSample{Time: snap.UpdatedAt, DownloadBytesPerSec: 1_200_000, UploadBytesPerSec: 480_000},
		},
		days:      days,
		dayPhotos: dayPhotos,
		albums:    albums,
	}
	svc := &readmeMockService{
		fakeAlbumBackend: base,
		access: app.AccessInfo{
			LANIP:          "192.168.1.100",
			SMBUncPath:     `\\192.168.1.100`,
			WebDAVURL:      "https://192.168.1.100:5000/",
			WebDAVUsername: "u123456",
			WebDAVPassword: "mock12345",
			SambaAccounts: []app.SambaAccountSummary{
				{Username: "family", Enabled: true, Dirs: []string{"/pool0/data/share1", "/pool0/data/share2"}},
			},
		},
		wall:     renderMockWallpaper(1600, 1000),
		artCache: make(map[string][]byte),
		fonts:    localFonts,
		byPath:   make(map[string]app.PhotoItem),
	}
	for _, list := range dayPhotos {
		for _, p := range list {
			svc.byPath[p.Path] = p
		}
	}
	svc.snapshot.Host = "192.168.1.100"
	svc.snapshot.Status = app.DeviceRuntimeStatus{
		CPUUsePercent: 12.4, CPUTemp: "48℃", FanMode: "standard", FanRPM: "1120",
		UPSHealth: "health", UPSStatus: "enable", DiskHibernate: "enable",
	}
	if len(svc.snapshot.Storage.Disks) > 0 {
		svc.snapshot.Storage.Disks[0].TemperatureC = 36
	}
	if len(svc.snapshot.Storage.Disks) > 1 {
		svc.snapshot.Storage.Disks[1].TemperatureC = 37
	}
	return svc
}

func readmeAppearance(mode string) app.AppearanceSettings {
	a := app.DefaultAppearance()
	a.ThemeMode = mode
	a.FontFamily = "MiSans"
	a.FontWeight = 400
	a.Background = app.BackgroundGlow
	a.GlowStrength = 0.85
	a.WashOpacity = 0.32
	a.CardOpacity = 0.72
	a.BlurRadius = 20
	return a
}

func pumpFrames(tt *ui.Tester, steps int, stepDur time.Duration) {
	for i := 0; i < steps; i++ {
		tt.Advance(stepDur)
		tt.Frame()
		time.Sleep(4 * time.Millisecond)
	}
	tt.Frame()
}

func saveScreenshot(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	pumpFrames(tt, 3, 50*time.Millisecond)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
	info, _ := os.Stat(path)
	t.Logf("saved %s (%.1f KB)", path, float64(info.Size())/1024)
}

func TestGenerateReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("MINAS_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("设置 MINAS_SCREENSHOT_DIR 后生成 README 界面截图")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join("..", "..", "..", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newReadmeMockService()
	svc.appearance = readmeAppearance("light")
	shell := NewShell(svc, svc)
	tt := ui.NewTester(shell.Home, 1500, 1050)

	pumpFrames(tt, 30, 2*time.Second)
	waitForText(t, tt, "设备概览")
	saveScreenshot(t, tt, filepath.Join(dir, "overview-light.png"))

	shell.appearance.Set(readmeAppearance("dark"))
	pumpFrames(tt, 8, 200*time.Millisecond)
	saveScreenshot(t, tt, filepath.Join(dir, "overview-dark.png"))
	tt.Close()

	// 相册选择页
	svc.appearance = readmeAppearance("light")
	shell2 := NewShell(svc, svc)
	tt2 := ui.NewTester(shell2.Home, 1500, 1050)
	defer tt2.Close()
	theme.SetBaseFontWeightSource(func() (int, string) { return 400, theme.DefaultFontStack })
	if err := tt2.Click("相册"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt2, "系统相册")
	pumpFrames(tt2, 60, 150*time.Millisecond)
	saveScreenshot(t, tt2, filepath.Join(dir, "album-picker.png"))

	// 相册瀑布流视图：预填精确宽高比，避免解码回写比例时反复重建行。
	m := shell2.albumModel
	m.enterAlbum("1", "全部照片")
	for path := range svc.byPath {
		m.ratios[path] = mockThumbRatio(path)
	}
	m.setViewMode(ViewModeWaterfall)
	m.setGroupBy(GranularityMonth)
	pumpFrames(tt2, 40, 150*time.Millisecond)
	waitForText(t, tt2, "全部照片")
	saveScreenshot(t, tt2, filepath.Join(dir, "album-waterfall.png"))

	// 查看器与详情侧栏：选一张普通静态照片避免自动进入 Live 播放。
	var pick app.PhotoItem
	for _, sec := range m.sections {
		for _, p := range m.photos[sec.Key] {
			if !p.IsLive && !p.IsVideo {
				pick = p
				break
			}
		}
		if pick.Path != "" {
			break
		}
	}
	shell2.openPhotoViewer(m, pick)
	pumpFrames(tt2, 40, 100*time.Millisecond)
	if err := tt2.Click("详情"); err != nil {
		t.Logf("详情按钮点击提示: %v", err)
	}
	pumpFrames(tt2, 20, 100*time.Millisecond)
	saveScreenshot(t, tt2, filepath.Join(dir, "viewer.png"))

	// 设置页
	tt2.Key(0, ui.KeyEscape)
	tt2.Frame()
	shell2.page.Set("settings")
	pumpFrames(tt2, 25, 100*time.Millisecond)
	saveScreenshot(t, tt2, filepath.Join(dir, "settings.png"))
}
