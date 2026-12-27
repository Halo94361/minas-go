package components

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestControlsSecondarySegmentsBreadcrumbsAndIcon(t *testing.T) {
	selected := ui.NewSignal("列表")
	secondaryClicks := 0
	segmentChanges := 0
	chosenCrumb := -1
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			SecondaryButton("刷新", func() { secondaryClicks++ })
			Segments("视图", []string{"列表", "网格"}, selected, func() { segmentChanges++ })
			Breadcrumbs(func() []string { return []string{"存储空间", "文档"} }, func(i int) { chosenCrumb = i })
			Icon("folder", 20)
			SoftBadge("进行中", BadgeAccent)
		})
	}, 640, 320)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatal(err)
	}
	if secondaryClicks != 1 {
		t.Fatalf("secondary clicks = %d", secondaryClicks)
	}
	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}
	if selected.Peek() != "网格" || segmentChanges != 1 {
		t.Fatalf("segment selected=%q changes=%d", selected.Peek(), segmentChanges)
	}
	if err := tt.Click("网格"); err != nil {
		t.Fatal(err)
	}
	if segmentChanges != 1 {
		t.Fatalf("clicking already selected segment fired OnChange: %d", segmentChanges)
	}

	if err := tt.Focus("网格"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyLeft)
	if selected.Peek() != "列表" || segmentChanges != 2 {
		t.Fatalf("keyboard left did not switch segment: selected=%q changes=%d", selected.Peek(), segmentChanges)
	}

	if err := tt.Click("存储空间"); err != nil {
		t.Fatal(err)
	}
	if chosenCrumb != 0 {
		t.Fatalf("chosen crumb = %d", chosenCrumb)
	}
	if len(tt.Untracked()) > 0 || len(tt.StaticEffects()) > 0 {
		t.Fatalf("untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestSegmentsHighlightMatchesSelectedItemBounds(t *testing.T) {
	selected := ui.NewSignal("本机传输")
	tt := ui.NewTester(func() {
		Segments("任务来源", []string{"本机传输", "设备任务"}, selected, nil)
	}, 420, 200)
	defer tt.Close()
	tt.Frame()

	var groupRect, itemRect ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == "任务来源" && a.Role == ui.RoleRadioGroup {
			groupRect = a.Bounds
		}
		if a.Name == "本机传输" && a.Role == ui.RoleRadio {
			itemRect = a.Bounds
		}
	}
	if groupRect.W == 0 || itemRect.W == 0 {
		t.Fatalf("missing segment group/item bounds: group=%+v item=%+v", groupRect, itemRect)
	}
	if math.Abs(float64(itemRect.Y+itemRect.H/2-(groupRect.Y+groupRect.H/2))) > 0.5 {
		t.Fatalf("segment item not vertically centered in track: group=%+v item=%+v", groupRect, itemRect)
	}

	img := tt.Image()
	// 浅色主题 AccentPillBg = RGB(224, 236, 255)；高亮直接画在选项背景上，其填充包围盒中心应与选项中心重合。
	minX, maxX, minY, maxY := 100000, 0, 100000, 0
	for y := int(itemRect.Y); y < int(itemRect.Y+itemRect.H); y++ {
		for x := int(itemRect.X); x < int(itemRect.X+itemRect.W); x++ {
			p := img.RGBAAt(x, y)
			if p.R == 224 && p.G == 236 && p.B == 255 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		t.Fatalf("selected highlight fill not found in item bounds %+v", itemRect)
	}
	cx := float64(minX+maxX) / 2
	cy := float64(minY+maxY) / 2
	ix, iy := float64(itemRect.X)+float64(itemRect.W)/2, float64(itemRect.Y)+float64(itemRect.H)/2
	if math.Abs(cx-ix) > 1.5 || math.Abs(cy-iy) > 1.5 {
		t.Fatalf("highlight center (%.1f,%.1f) != item center (%.1f,%.1f), fill x=%d..%d y=%d..%d", cx, cy, ix, iy, minX, maxX, minY, maxY)
	}
}
