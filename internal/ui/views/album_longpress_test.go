package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

func pressCenter(t *testing.T, tt *ui.Tester, label string) ui.Point {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
		var best *ui.Rect
		for _, a := range tt.AccessAll() {
			if a.Name != label || a.Bounds.W <= 0 || a.Bounds.H <= 0 {
				continue
			}
			r := a.Bounds
			if best == nil || r.W*r.H < best.W*best.H {
				best = &r
			}
		}
		if best != nil {
			return ui.Point{X: best.X + best.W/2, Y: best.Y + best.H/2}
		}
		if time.Now().After(deadline) {
			t.Fatalf("element %q not found or offscreen", label)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAlbumLongPressEntersSelectMode(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 780)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.albumModel

	// 短按正常打开查看器，不进入多选。
	aPt := pressCenter(t, tt, "a.jpg")
	tt.Press(aPt, 0)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Release(aPt)
	tt.Frame()
	if m.selectModeSig.Peek() {
		t.Fatal("short click must not enter select mode")
	}
	waitForText(t, tt, "第 1 /")
	if !shell.viewerOpen.Peek() {
		t.Fatal("short click should open viewer")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	waitForText(t, tt, "多选")

	// 长按进入多选并勾选该照片，松手不再触发查看器或取消勾选。
	aPt = pressCenter(t, tt, "a.jpg")
	tt.Press(aPt, 0)
	tt.Frame()
	tt.Advance(theme.AlbumLongPressDuration + 30*time.Millisecond)
	tt.Frame()
	if !m.selectModeSig.Peek() || !m.selected.PeekHas("/p/a.jpg") {
		t.Fatalf("long press should enter select mode with photo selected: mode=%v selected=%v",
			m.selectModeSig.Peek(), m.selected.PeekKeys())
	}
	tt.Release(aPt)
	tt.Frame()
	if shell.viewerOpen.Peek() {
		t.Fatal("release after long press must not open viewer")
	}
	if !m.selected.PeekHas("/p/a.jpg") {
		t.Fatal("release after long press must not deselect the photo")
	}
	waitForText(t, tt, "已选 1 项")

	// 长按后紧接着的普通点击仍能正常切换勾选。
	_ = pressCenter(t, tt, "b.mp4")
	if err := tt.Click("b.mp4"); err != nil {
		t.Fatalf("click b.mp4 in select mode: %v", err)
	}
	tt.Frame()
	if !m.selected.PeekHas("/p/b.mp4") {
		t.Fatal("short click after long press should toggle selection normally")
	}

	// 已处于多选时长按另一张追加选中，不清空已选项。
	cPt := pressCenter(t, tt, "c.jpg")
	tt.Press(cPt, 0)
	tt.Frame()
	tt.Advance(theme.AlbumLongPressDuration + 30*time.Millisecond)
	tt.Release(cPt)
	tt.Frame()
	for _, path := range []string{"/p/a.jpg", "/p/b.mp4", "/p/c.jpg"} {
		if !m.selected.PeekHas(path) {
			t.Fatalf("expected %s selected after multi long press: %v", path, m.selected.PeekKeys())
		}
	}

	// 按压被取消（如列表滚动接管）时定时器失效。
	if err := tt.Click("清除选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	dPt := pressCenter(t, tt, "a.jpg")
	tt.Press(dPt, 0)
	tt.Frame()
	tt.CancelPress()
	tt.Advance(time.Second)
	tt.Frame()
	if m.selected.PeekLen() != 0 {
		t.Fatalf("cancelled press should not select after long duration: %v", m.selected.PeekKeys())
	}
}

func TestAlbumSelectModeEscapeAndTopLeftExit(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 780)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")
	m := shell.albumModel
	_ = pressCenter(t, tt, "a.jpg")

	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("a.jpg"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "退出多选")
	if tt.HasText("返回") {
		t.Fatal("top-left button should read 退出多选 in select mode")
	}

	// 点左上角「退出多选」只退出多选，停留在当前相册时间线。
	if err := tt.Click("退出多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.selectModeSig.Peek() || !m.inAlbum || m.selected.PeekLen() != 0 {
		t.Fatalf("top-left exit failed: mode=%v inAlbum=%v selected=%v",
			m.selectModeSig.Peek(), m.inAlbum, m.selected.PeekKeys())
	}
	waitForText(t, tt, "返回")

	// 多选状态下 Esc 退出多选；查看器打开时 Esc 只关闭查看器。
	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("a.jpg"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sh := shell
	sh.viewerOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if sh.viewerOpen.Peek() {
		t.Fatal("first Escape should close viewer")
	}
	if !m.selectModeSig.Peek() {
		t.Fatal("Escape closing viewer should keep select mode active")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.selectModeSig.Peek() || m.selected.PeekLen() != 0 || !m.inAlbum {
		t.Fatalf("Escape should exit select mode in place: mode=%v selected=%v inAlbum=%v",
			m.selectModeSig.Peek(), m.selected.PeekKeys(), m.inAlbum)
	}
}
