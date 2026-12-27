package views

import (
	"context"
	"errors"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type fakeDashboardService struct {
	snapshot   app.DashboardSnapshot
	sample     app.NetworkSample
	err        error
	appearance app.AppearanceSettings
	saved      []app.AppearanceSettings
	wallpaper  image.Image
	imgErr     error
	localFonts []app.LocalFont
	fontErr    error
}

func (f *fakeDashboardService) Appearance(ctx context.Context) (app.AppearanceSettings, error) {
	if f.appearance.Background == "" {
		return app.DefaultAppearance(), nil
	}
	return f.appearance, nil
}

func (f *fakeDashboardService) SaveAppearance(ctx context.Context, settings app.AppearanceSettings) (app.AppearanceSettings, error) {
	f.appearance = settings
	f.saved = append(f.saved, settings)
	return settings, nil
}

func (f *fakeDashboardService) LoadWallpaper(ctx context.Context, path string) (image.Image, error) {
	if f.imgErr != nil {
		return nil, f.imgErr
	}
	if f.wallpaper != nil {
		return f.wallpaper, nil
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	return img, nil
}

func (f *fakeDashboardService) ListLocalFonts(ctx context.Context) ([]app.LocalFont, error) {
	return f.localFonts, nil
}

func (f *fakeDashboardService) ReadFontFile(ctx context.Context, path string) (app.FontResource, error) {
	if f.fontErr != nil {
		return app.FontResource{}, f.fontErr
	}
	return app.FontResource{}, errors.New("测试未提供字体文件")
}

func (f *fakeDashboardService) Snapshot(ctx context.Context) (app.DashboardSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return app.DashboardSnapshot{}, err
	}
	if f.err != nil {
		return app.DashboardSnapshot{}, f.err
	}
	return f.snapshot, nil
}

func (f *fakeDashboardService) SampleNetwork(ctx context.Context) (app.NetworkSample, error) {
	if err := ctx.Err(); err != nil {
		return app.NetworkSample{}, err
	}
	if f.err != nil {
		return app.NetworkSample{}, f.err
	}
	return f.sample, nil
}

func testSnapshot() app.DashboardSnapshot {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	total := uint64(16_003_118_784_512)
	used := uint64(3_256_611_471_360)
	return app.DashboardSnapshot{
		DeviceName:     "NAS",
		DeviceModel:    "RP05",
		Host:           "192.168.56.100",
		Version:        "1.0.10.499",
		VersionChannel: "release",
		UpdatedAt:      now,
		Certificate: app.CertificateStatus{
			NotAfter:      now.Add(20 * 24 * time.Hour),
			DaysRemaining: 20,
		},
		Status: app.DeviceRuntimeStatus{
			CPUUsePercent:       3,
			CPUTemp:             "51℃",
			FanMode:             "standard",
			FanRPM:              "1710",
			UPSHealth:           "health",
			UPSStatus:           "enable",
			DownloadBytesPerSec: 207,
			UploadBytesPerSec:   137,
		},
		Storage: app.StorageSummary{
			Pools: []app.StoragePool{{
				ID:            1,
				Name:          "存储空间",
				Type:          "cfs",
				Status:        "normal",
				TotalBytes:    total,
				UsedBytes:     used,
				FreeBytes:     total - used,
				UsedPercent:   20.35,
				PersonalBytes: 3_146_102_398_976,
				OtherBytes:    63_788_605_440,
			}},
			Disks: []app.DiskInfo{
				{Slot: 1, Dev: "sda", Model: "WDC WD80EFPX", Type: "HDD", State: "inuse", Health: "normal", TemperatureC: 40, TotalBytes: 8_001_563_222_016, UsedBytes: 1_647_561_732_096, UsedPercent: 20.59, RunTimeHours: 4082},
				{Slot: 2, Dev: "sdb", Model: "WDC WD80EFPX", Type: "HDD", State: "inuse", Health: "normal", TemperatureC: 39, TotalBytes: 8_001_563_222_016, UsedBytes: 1_613_967_970_304, UsedPercent: 20.17, RunTimeHours: 4082},
			},
			TotalBytes:  total,
			UsedBytes:   used,
			FreeBytes:   total - used,
			UsedPercent: 20.35,
			HealthScore: 100,
		},
		Network: app.NetworkSample{Time: now, DownloadBytesPerSec: 207, UploadBytesPerSec: 137},
	}
}

func waitForText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !tt.HasText(text) {
		if time.Now().After(deadline) {
			t.Fatalf("等待文本 %q 超时，当前文本: %q", text, tt.Texts())
		}
		runtime.Gosched()
		time.Sleep(2 * time.Millisecond)
		tt.Frame()
	}
}

func TestShellOverview(t *testing.T) {
	snapshot := testSnapshot()
	service := &fakeDashboardService{
		snapshot: snapshot,
		sample:   app.NetworkSample{Time: snapshot.UpdatedAt.Add(2 * time.Second), DownloadBytesPerSec: 307, UploadBytesPerSec: 187},
	}
	shell := NewShell(service)
	tt := ui.NewTester(shell.Home, 1080, 720)
	defer tt.Close()

	waitForText(t, tt, "设备概览")
	tt.Frame()
	for _, text := range []string{
		"NAS", "RP05", "192.168.56.100", "存储空间", "硬盘状态", "上传与下载速率", "健康度 100",
		"下载速率", "上传速率", "存储使用率", "硬盘健康", "WDC WD80EFPX", "51℃", "1710 RPM", "休眠开关", "通电 4,082 小时",
	} {
		if !tt.HasText(text) {
			t.Errorf("概览页缺少文本 %q，当前文本: %q", text, tt.Texts())
		}
	}
	if tt.HasText("硬盘健康度") {
		t.Errorf("独立硬盘健康度圆环卡应已移除，当前文本: %q", tt.Texts())
	}
	if !tt.HasText("存储空间") || !tt.HasText("20.4%") {
		t.Errorf("存储数据未显示，当前文本: %q", tt.Texts())
	}
	if tt.HasText("每 2 秒") || tt.HasText("速率每") {
		t.Errorf("概览页仍显示采样周期文案，当前文本: %q", tt.Texts())
	}
	if !tt.HasText("数据刷新 12:00:00") {
		t.Errorf("概览页缺少数据刷新时间，当前文本: %q", tt.Texts())
	}
	if !tt.HasText("MINAS") {
		t.Errorf("侧栏缺少 MINAS 品牌名称，当前文本: %q", tt.Texts())
	}
	if tt.HasText("局域网存储客户端") {
		t.Errorf("侧栏仍显示旧副标题，当前文本: %q", tt.Texts())
	}

	if err := tt.Click("文件"); err != nil {
		t.Fatalf("点击文件导航失败: %v", err)
	}
	tt.Frame()
	for _, text := range []string{"文件", "该模块在后续里程碑接入"} {
		if !tt.HasText(text) {
			t.Errorf("占位页缺少文本 %q，当前文本: %q", text, tt.Texts())
		}
	}
}

func TestShellOverviewError(t *testing.T) {
	service := &fakeDashboardService{err: errors.New("设备连接失败")}
	shell := NewShell(service)
	tt := ui.NewTester(shell.Home, 1080, 720)
	defer tt.Close()
	waitForText(t, tt, "无法读取设备数据")
	if !tt.HasText("设备连接失败") {
		t.Fatalf("错误页缺少错误信息，当前文本: %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Fatalf("错误页缺少重试按钮，当前文本: %q", tt.Texts())
	}
}

func TestShellOverviewBreakpoints(t *testing.T) {
	cases := []struct {
		name   string
		width  float32
		height float32
	}{
		{name: "regular", width: 820, height: 900},
		{name: "compact", width: 600, height: 700},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := testSnapshot()
			service := &fakeDashboardService{
				snapshot: snapshot,
				sample:   app.NetworkSample{Time: snapshot.UpdatedAt.Add(2 * time.Second), DownloadBytesPerSec: 307, UploadBytesPerSec: 187},
			}
			wrapped := &fakeDashboardWithAccess{fakeDashboardService: service, access: &fakeAccessService{info: app.AccessInfo{LANIP: "192.168.56.100"}}}
			shell := NewShell(wrapped)
			tt := ui.NewTester(shell.Home, tc.width, tc.height)
			defer tt.Close()
			waitForText(t, tt, "设备概览")
			tt.Frame()
			for _, text := range []string{"下载速率", "上传速率", "存储使用率", "硬盘健康", "上传与下载速率", "存储池", "健康度 100", "硬盘状态", "局域网快捷访问"} {
				if !tt.HasText(text) {
					t.Errorf("宽度 %.0f 缺少文本 %q，当前文本: %q", tc.width, text, tt.Texts())
				}
			}
		})
	}
}
