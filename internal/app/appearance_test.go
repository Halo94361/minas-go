package app

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minas-go/internal/config"
)

func TestAppearanceDefaultsAndSaveKeepDevices(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json"), CacheDir: filepath.Join(dir, "cache"), LogDir: filepath.Join(dir, "logs")}
	cfg := config.Default()
	cfg.UpsertDevice(config.Device{Name: "NAS", Host: "192.168.56.100"})
	if err := config.Save(paths.ConfigFile, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	// 模拟旧版本配置只包含设备字段。
	raw := []byte(`{"version":1,"active_device":"NAS","devices":[{"name":"NAS","host":"192.168.56.100"}]}`)
	if err := os.WriteFile(paths.ConfigFile, raw, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	svc := NewWithPaths(paths)
	ctx := context.Background()
	got, err := svc.Appearance(ctx)
	if err != nil {
		t.Fatalf("Appearance() error = %v", err)
	}
	if got != DefaultAppearance() {
		t.Fatalf("默认外观 = %+v, want %+v", got, DefaultAppearance())
	}

	custom := AppearanceSettings{
		Background:   BackgroundImage,
		Wallpaper:    filepath.Join(dir, "wall.png"),
		GlowStrength: 0,
		WashOpacity:  0.25,
		CardOpacity:  0.4,
		BlurRadius:   24,
		FontWeight:   FontWeightMedium,
		ThemeMode:    ThemeModeLight,
	}
	saved, err := svc.SaveAppearance(ctx, custom)
	if err != nil {
		t.Fatalf("SaveAppearance() error = %v", err)
	}
	if saved != custom {
		t.Fatalf("保存结果 = %+v, want %+v", saved, custom)
	}
	reloaded, err := svc.Appearance(ctx)
	if err != nil {
		t.Fatalf("重新读取外观 error = %v", err)
	}
	if reloaded != custom {
		t.Fatalf("重新读取 = %+v, want %+v", reloaded, custom)
	}
	diskCfg, err := config.Load(paths.ConfigFile)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	device, err := diskCfg.ActiveDevice()
	if err != nil || device.Host != "192.168.56.100" {
		t.Fatalf("设备配置被覆盖: device=%+v err=%v", device, err)
	}

	bad := custom
	bad.CardOpacity = 2
	if _, err := svc.SaveAppearance(ctx, bad); err == nil {
		t.Fatalf("超范围的不透明度应当报错")
	}
	badTheme := custom
	badTheme.ThemeMode = "sepia"
	if _, err := svc.SaveAppearance(ctx, badTheme); err == nil {
		t.Fatalf("未知的主题模式应当报错")
	}
}

func TestLoadWallpaper(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "wall.png")
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 30), B: 120, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	_ = f.Close()

	svc := NewWithPaths(config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json")})
	got, err := svc.LoadWallpaper(context.Background(), imgPath)
	if err != nil {
		t.Fatalf("LoadWallpaper() error = %v", err)
	}
	if got.Bounds().Dx() != 8 || got.Bounds().Dy() != 6 {
		t.Fatalf("图片尺寸 = %v", got.Bounds())
	}

	badPath := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(badPath, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, err := svc.LoadWallpaper(context.Background(), badPath); err == nil {
		t.Fatalf("损坏图片应当返回错误")
	}
	if _, err := svc.LoadWallpaper(context.Background(), "  "); err == nil {
		t.Fatalf("空路径应当返回错误")
	}
}

func TestReadFontFile(t *testing.T) {
	svc := NewWithPaths(config.Paths{})
	ctx := context.Background()

	for _, tc := range []struct {
		path   string
		phrase string
	}{
		{filepath.Join(os.Getenv("SystemRoot"), "Fonts", "consola.ttf"), "Consolas"},
		{filepath.Join(os.Getenv("SystemRoot"), "Fonts", "msyh.ttc"), "Microsoft YaHei"},
	} {
		if _, err := os.Stat(tc.path); err != nil {
			t.Logf("系统字体不存在，跳过 %s: %v", tc.path, err)
			continue
		}
		res, err := svc.ReadFontFile(ctx, tc.path)
		if err != nil {
			t.Fatalf("ReadFontFile(%s) error = %v", tc.path, err)
		}
		if res.Family == "" || len(res.Data) == 0 || !strings.Contains(res.Family, tc.phrase) {
			t.Fatalf("字体解析结果异常: family=%q size=%d", res.Family, len(res.Data))
		}
	}

	dir := t.TempDir()
	badExt := filepath.Join(dir, "font.txt")
	if err := os.WriteFile(badExt, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReadFontFile(ctx, badExt); err == nil {
		t.Fatal("非字体后缀应当报错")
	}
	badFont := filepath.Join(dir, "bad.ttf")
	if err := os.WriteFile(badFont, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReadFontFile(ctx, badFont); err == nil {
		t.Fatal("损坏字体应当报错")
	}
	if _, err := svc.ReadFontFile(ctx, ""); err == nil {
		t.Fatal("空路径应当报错")
	}
}

func TestListLocalFontsFromWorkingDir(t *testing.T) {
	src := filepath.Join(os.Getenv("SystemRoot"), "Fonts", "consola.ttf")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("系统字体不存在: %s", src)
	}
	dir := t.TempDir()
	fontsDir := filepath.Join(dir, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(fontsDir, "consola.ttf")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	t.Chdir(dir)

	svc := NewWithPaths(config.Paths{})
	fonts, err := svc.ListLocalFonts(context.Background())
	if err != nil {
		t.Fatalf("ListLocalFonts() error = %v", err)
	}
	found := false
	for _, f := range fonts {
		if filepath.Clean(f.Path) == filepath.Clean(dst) && f.Family == "Consolas" {
			found = true
		}
	}
	if !found {
		t.Fatalf("本地字体列表未找到 consola.ttf，当前列表: %+v", fonts)
	}
}
