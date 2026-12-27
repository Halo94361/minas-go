package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"minas-go/internal/config"
)

func TestWindowStatesPersistInPortableConfig(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{
		Root:       dir,
		ConfigFile: filepath.Join(dir, "config.json"),
		CacheDir:   filepath.Join(dir, "cache"),
		LogDir:     filepath.Join(dir, "logs"),
	}
	s := NewWithPaths(paths)
	ctx := context.Background()

	appearance := appTestAppearance(t, s)
	if err := s.SaveWindowStates(ctx, map[string]WindowState{
		"main": {X: 100, Y: 80, Width: 1440, Height: 900, Maximized: false, PixelX: 150, PixelY: 120, PixelWidth: 2160, PixelHeight: 1350},
	}); err != nil {
		t.Fatalf("SaveWindowStates error = %v", err)
	}
	states, err := s.LoadWindowStates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := states["main"]
	if !ok || got.Width != 1440 || got.Height != 900 || got.PixelWidth != 2160 || got.X != 100 {
		t.Fatalf("loaded window state = %+v", states)
	}

	// 窗口状态保存不得覆盖已有外观与设备配置
	loadedAppearance, err := s.Appearance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if loadedAppearance.Background != appearance.Background {
		t.Fatalf("appearance clobbered: got %q want %q", loadedAppearance.Background, appearance.Background)
	}
	cfg, err := config.Load(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Devices) != 1 || cfg.Devices[0].Host != "192.168.56.100" {
		t.Fatalf("devices clobbered: %+v", cfg.Devices)
	}
}

func appTestAppearance(t *testing.T, s *Services) AppearanceSettings {
	t.Helper()
	a := DefaultAppearance()
	a.Background = BackgroundSolid
	saved, err := s.SaveAppearance(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	// 预先放一个设备配置验证互不覆盖
	dir := filepath.Dir(s.ConfigFile())
	cfg, err := config.Load(s.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	cfg.UpsertDevice(config.Device{Name: "NAS", Host: "192.168.56.100"})
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestValidateSMBUNC(t *testing.T) {
	cases := []struct {
		in      string
		wantErr bool
	}{
		{`\\192.168.56.100`, false},
		{`\\192.168.56.100\share`, true}, // OpenSMB 只打开设备根路径
		{`\\8.8.8.8`, true},
		{`192.168.56.100`, true},
		{`\\localhost`, true},
		{`\\192.168.56.100\..\evil`, true},
		{"", true},
	}
	for _, tc := range cases {
		got, err := validateSMBUNC(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("validateSMBUNC(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
		if err == nil && got != tc.in {
			t.Errorf("normalized = %q, want %q", got, tc.in)
		}
	}

	orig := startExplorer
	called := ""
	startExplorer = func(path string) error {
		called = path
		return nil
	}
	t.Cleanup(func() { startExplorer = orig })

	// 空 config 下 clientForDevice 无设备会报错，验证错误链为 AppError
	s := NewWithPaths(config.Paths{ConfigFile: filepath.Join(t.TempDir(), "config.json")})
	err := s.OpenSMB(context.Background())
	var appErr *AppError
	if !errors.As(err, &appErr) || called != "" {
		t.Fatalf("expected AppError without launching explorer, got err=%v called=%q", err, called)
	}
}

func TestDownloadManyWithAndStreamURLs(t *testing.T) {
	photos := appPhotoItems(5)
	var calls int
	res := downloadManyWith(context.Background(), photos, "/dl", func(ctx context.Context, p PhotoItem, dir string) (string, error) {
		calls++
		if p.Path == "/p/2.jpg" || p.Path == "" {
			return "", errors.New("fail")
		}
		return dir + "/" + p.Name, nil
	})
	if calls != 5 || res.Success != 4 || res.Failed != 1 || res.Dir != "/dl" {
		t.Fatalf("summary = %+v calls=%d", res, calls)
	}

	dir := t.TempDir()
	s := NewWithPaths(config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json")})
	u, err := s.VideoStreamURL(context.Background(), PhotoItem{Path: "/home/u1/pool0/data/视频.mp4", SizeBytes: 100})
	if err != nil || !strings.HasPrefix(u, "http://127.0.0.1:") || !strings.HasSuffix(u, ".mp4") {
		t.Fatalf("VideoStreamURL = %q err=%v", u, err)
	}

	origStart := startDetachedProcess
	origFind := findPotPlayer
	t.Cleanup(func() { startDetachedProcess = origStart; findPotPlayer = origFind })
	var ran []string
	startDetachedProcess = func(name string, args ...string) error {
		ran = append([]string{name}, args...)
		return nil
	}
	findPotPlayer = func() string { return `C:\Tools\PotPlayerMini64.exe` }
	if err := s.OpenExternalVideo(context.Background(), PhotoItem{Path: "/a.mp4"}); err != nil {
		t.Fatal(err)
	}
	if ran[0] != `C:\Tools\PotPlayerMini64.exe` || len(ran) != 2 || !strings.HasPrefix(ran[1], "http://127.0.0.1:") {
		t.Fatalf("potplayer cmd = %v", ran)
	}
	findPotPlayer = func() string { return "" }
	ran = nil
	if err := s.OpenExternalVideo(context.Background(), PhotoItem{Path: "/a.mp4"}); err != nil {
		t.Fatal(err)
	}
	if ran[0] != "rundll32.exe" {
		t.Fatalf("fallback cmd = %v", ran)
	}
}

func appPhotoItems(n int) []PhotoItem {
	out := make([]PhotoItem, n)
	for i := 0; i < n; i++ {
		out[i] = PhotoItem{Path: "/p/" + string(rune('0'+i)) + ".jpg", Name: string(rune('0'+i)) + ".jpg"}
	}
	return out
}
