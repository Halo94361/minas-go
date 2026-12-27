package views

import (
	"math"
	"testing"

	"minas-go/internal/app"

	"github.com/egoist/mygo/ui"
)

func TestClampViewerPanMath(t *testing.T) {
	fitW, fitH, availW, availH := float32(800), float32(600), float32(800), float32(600)
	// zoom = 1（图片正好适应窗口）时平移被夹紧为 0，保证精确居中
	nx, ny := clampViewerPan(1, 300, -400, fitW, fitH, availW, availH)
	if nx != 0 || ny != 0 {
		t.Fatalf("at zoom 1 pan must clamp to 0, got %f %f", nx, ny)
	}
	// 缩小到 0.8 倍时同样归零
	nx, ny = clampViewerPan(0.8, 200, 150, fitW, fitH, availW, availH)
	if nx != 0 || ny != 0 {
		t.Fatalf("at zoom 0.8 pan must clamp to 0, got %f %f", nx, ny)
	}
	// 放大到 2 倍：可视宽高 1600×1200，最大平移量分别为 (1600-800)/2=400、(1200-600)/2=300
	nx, ny = clampViewerPan(2, 9999, -9999, fitW, fitH, availW, availH)
	if nx != 400 || ny != -300 {
		t.Fatalf("at zoom 2 clamped pan = %f %f, want 400 -300", nx, ny)
	}
}

func TestPanAroundZoomPointKeepsCursorPoint(t *testing.T) {
	oldZ, newZ := float32(1.2), float32(2.4)
	panX, panY := float32(35), float32(-20)
	cx, cy := float32(120), float32(-80) // 光标相对舞台中心坐标

	// 缩放前光标下的图像局部点（相对图像中心，单位图像坐标）
	imgX := (cx - panX) / oldZ
	imgY := (cy - panY) / oldZ

	nx, ny := panAroundZoomPoint(panX, panY, cx, cy, oldZ, newZ)
	// 缩放后同一图像局部点映射到屏幕的位置应仍等于光标位置
	gotX := nx + imgX*newZ
	gotY := ny + imgY*newZ
	if math.Abs(float64(gotX-cx)) > 1e-3 || math.Abs(float64(gotY-cy)) > 1e-3 {
		t.Fatalf("cursor point moved: got (%f, %f), want (%f, %f)", gotX, gotY, cx, cy)
	}
}

func TestViewerZoomInOutKeepsCenterAndBounds(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	m := newAlbumModel()
	m.photos = map[string][]app.PhotoItem{"d:" + backend.days[0].Date: backend.dayPhotos[backend.days[0].Date]}
	m.setDays(backend.days)
	shell.albumModel = m
	shell.ensureViewer()
	shell.openPhotoViewer(m, backend.dayPhotos[backend.days[0].Date][0])

	tt := ui.NewTester(shell.viewerLayer, 1000, 800)
	defer tt.Close()
	tt.Frame()
	waitForText(t, tt, "400×300")
	tt.Frame()

	img := shCanvasEl(t, shell)
	stage := shStageEl(t, shell)

	centerDelta := func() (float32, float32) {
		ib := img.Bounds()
		sb := stage.Bounds()
		icx, icy := ib.X+ib.W/2, ib.Y+ib.H/2
		scx, scy := sb.X+sb.W/2, sb.Y+sb.H/2
		return icx - scx, icy - scy
	}

	dx0, dy0 := centerDelta()
	if math.Abs(float64(dx0)) > 1.5 || math.Abs(float64(dy0)) > 1.5 {
		t.Fatalf("initial image not centered: d=(%.2f, %.2f) img=%+v stage=%+v", dx0, dy0, img.Bounds(), stage.Bounds())
	}
	baseW := img.Bounds().W

	// 放大按钮放大 3 次 + 大幅度拖拽
	for i := 0; i < 3; i++ {
		if err := tt.Click("放大"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if img.Bounds().W <= baseW {
		t.Fatalf("image width should grow after zoom in via Scale: base=%.1f now=%.1f", baseW, img.Bounds().W)
	}
	sb := stage.Bounds()
	cx, cy := sb.X+sb.W/2, sb.Y+sb.H/2
	tt.Drag(ui.Point{X: cx, Y: cy}, ui.Point{X: cx + 400, Y: cy - 500})
	tt.Frame()

	// 滚轮在偏心位置缩小多次直至回到适应大小
	pt := ui.Point{X: cx + 120, Y: cy - 90}
	for i := 0; i < 6; i++ {
		tt.Scroll(pt, 0, 40)
		tt.Frame()
	}

	dx1, dy1 := centerDelta()
	if math.Abs(float64(dx1)) > 2 || math.Abs(float64(dy1)) > 2 {
		t.Fatalf("after zoom out image offset from center: d=(%.2f, %.2f) img=%+v stage=%+v", dx1, dy1, img.Bounds(), stage.Bounds())
	}

	// 再次放大并往极端方向拖拽，图片边缘不得脱离可视区边界
	for i := 0; i < 4; i++ {
		if err := tt.Click("放大"); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	tt.Drag(ui.Point{X: cx, Y: cy}, ui.Point{X: cx + 5000, Y: cy + 5000})
	tt.Frame()
	ib := img.Bounds()
	sb = stage.Bounds()
	// 极端方向狂拖后，舞台中心点仍被图片覆盖（不会把图片拖丢露出全黑背景）
	cx, cy = sb.X+sb.W/2, sb.Y+sb.H/2
	if !(cx >= ib.X && cx <= ib.X+ib.W && cy >= ib.Y && cy <= ib.Y+ib.H) {
		t.Fatalf("clamped pan let stage center fall outside image: img=%+v center=(%.1f,%.1f)", ib, cx, cy)
	}
	// 平移量严格受夹紧公式限制（往右下狂拖 5000px 时 pan 等于最大正边界）
	aw := sb.W - 2*16
	ah := sb.H - 2*16
	fitW, _ := viewerFitSize(400, 300, aw, ah, 1)
	limitX := (fitW*1.25 - aw) / 2
	// 当前图片中心相对舞台中心的偏移不得超过 limitX（此处 zoom 精确等于 1.25）
	centerOffsetX := (ib.X + ib.W/2) - (sb.X + sb.W/2)
	if centerOffsetX > limitX+1 {
		t.Fatalf("pan exceeded clamp limit: offsetX=%.2f limitX=%.2f", centerOffsetX, limitX)
	}

	// 点击适应窗口恢复精确居中
	if err := tt.Click("适应窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	dx2, dy2 := centerDelta()
	if math.Abs(float64(dx2)) > 1 || math.Abs(float64(dy2)) > 1 {
		t.Fatalf("reset fit not centered: d=(%.2f, %.2f)", dx2, dy2)
	}
}

func shCanvasEl(t *testing.T, sh *Shell) ui.Element {
	t.Helper()
	if !sh.viewerCanvasEl.Valid() {
		t.Fatal("viewerCanvasEl not bound")
	}
	return sh.viewerCanvasEl
}

func shStageEl(t *testing.T, sh *Shell) ui.Element {
	t.Helper()
	if !sh.viewerStageEl.Valid() {
		t.Fatal("viewerStageEl not bound")
	}
	return sh.viewerStageEl
}
