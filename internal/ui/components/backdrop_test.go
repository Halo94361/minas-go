package components

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

func TestBackdropUpdatesWallpaperWhileStayingInImageMode(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 16, 16))
	blue := image.NewRGBA(image.Rect(0, 0, 16, 16))
	fillSolid(red, color.RGBA{R: 230, G: 20, B: 20, A: 255})
	fillSolid(blue, color.RGBA{R: 20, G: 40, B: 230, A: 255})

	settings := ui.NewSignal(app.AppearanceSettings{
		Background:  app.BackgroundImage,
		Wallpaper:   "first.png",
		CardOpacity: 0.6,
		BlurRadius:  -theme.BackdropBaseBlur,
	})
	vibrant := ui.NewSignal(true)
	loadWallpaper := func(ctx context.Context, path string) (image.Image, error) {
		if path == "first.png" {
			return red, nil
		}
		return blue, nil
	}

	tt := ui.NewTester(func() {
		Backdrop(settings.Get, loadWallpaper, vibrant)
	}, 200, 200)
	defer tt.Close()
	tt.Frame()

	matchCenter := func(pred func(r, g, b uint8) bool) bool {
		tt.Frame()
		img := tt.Image()
		c := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
		return pred(c.R, c.G, c.B)
	}
	pumpUntil := func(cond func() bool, timeout time.Duration) bool {
		deadline := time.Now().Add(timeout)
		for {
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			if cond() {
				return true
			}
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	if !pumpUntil(func() bool { return matchCenter(func(r, g, b uint8) bool { return r > 180 && b < 80 }) }, 3*time.Second) {
		t.Fatalf("initial red wallpaper not rendered, center=%v", tt.Image().RGBAAt(100, 100))
	}

	// 关键场景：不切换背景模式，只把 Wallpaper 路径换成第二张图
	settings.Update(func(cur app.AppearanceSettings) app.AppearanceSettings {
		cur.Wallpaper = "second.png"
		return cur
	})
	if !pumpUntil(func() bool { return matchCenter(func(r, g, b uint8) bool { return b > 180 && r < 80 }) }, 3*time.Second) {
		t.Fatalf("wallpaper did not update to blue image without mode switch, center=%v", tt.Image().RGBAAt(100, 100))
	}
}

func fillSolid(img *image.RGBA, c color.RGBA) {
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}
