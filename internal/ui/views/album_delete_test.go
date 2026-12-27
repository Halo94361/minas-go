package views

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestAlbumModelRemovePhotosUpdatesInPlace(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	d1 := now.Format("2006-01-02")
	d2 := now.AddDate(0, 0, -1).Format("2006-01-02")
	mk := func(date string, dayOffset, idx int) app.PhotoItem {
		return app.PhotoItem{
			Path:          fmt.Sprintf("/p/%s/%d.jpg", date, idx),
			Name:          fmt.Sprintf("%d.jpg", idx),
			SizeBytes:     1024,
			ShotUnixMilli: now.AddDate(0, 0, -dayOffset).Add(time.Duration(-idx) * time.Minute).UnixMilli(),
		}
	}
	photos1 := []app.PhotoItem{mk(d1, 0, 0), mk(d1, 0, 1), mk(d1, 0, 2)}
	photos2 := []app.PhotoItem{mk(d2, 1, 0), mk(d2, 1, 1)}

	m := newAlbumModel()
	m.photos["d:"+d1] = photos1
	m.photos["d:"+d2] = photos2
	m.setDays([]app.TimelineDay{
		{Date: d1, T: now.Unix(), Count: 3},
		{Date: d2, T: now.AddDate(0, 0, -1).Unix(), Count: 2},
	})
	genBefore := m.gen
	m.selected.Add(photos1[1].Path)

	m.removePhotos([]string{photos1[1].Path})
	if m.gen != genBefore || !m.readySig.Peek() {
		t.Fatalf("removePhotos must not reset timeline state: gen=%d ready=%v", m.gen, m.readySig.Peek())
	}
	if got := len(m.photos["d:"+d1]); got != 2 {
		t.Fatalf("day1 loaded photos = %d, want 2", got)
	}
	if m.selected.PeekHas(photos1[1].Path) {
		t.Fatal("removed photo should leave selection")
	}
	if got := m.summarySig.Peek(); got != "共 2 天 · 4 个文件" {
		t.Fatalf("summary after partial remove = %q", got)
	}

	m.removePhotos([]string{photos1[0].Path, photos1[2].Path})
	if len(m.days) != 1 || m.days[0].Date != d2 {
		t.Fatalf("emptied day should drop from timeline: %+v", m.days)
	}
	if got := m.summarySig.Peek(); got != "共 1 天 · 2 个文件" {
		t.Fatalf("summary after emptying day1 = %q", got)
	}
	for _, row := range m.rows {
		if row.Date == "d:"+d1 {
			t.Fatalf("emptied day rows should be gone, found %+v", row)
		}
	}
}

func TestAlbumRightClickDeleteKeepsListAndScrollPosition(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	days := make([]app.TimelineDay, 80)
	dayPhotos := make(map[string][]app.PhotoItem, len(days))
	for i := range days {
		day := now.AddDate(0, 0, -i)
		date := day.Format("2006-01-02")
		days[i] = app.TimelineDay{Date: date, T: day.Unix(), Count: 6}
		list := make([]app.PhotoItem, 6)
		for j := range list {
			list[j] = app.PhotoItem{
				Path:          fmt.Sprintf("/p/%s/%d.jpg", date, j),
				Name:          fmt.Sprintf("img_%02d_%d.jpg", i, j),
				SizeBytes:     1024,
				ShotUnixMilli: day.Add(time.Duration(-j) * time.Minute).UnixMilli(),
				ModifyRaw:     fmt.Sprintf("%d", i*10+j),
			}
		}
		dayPhotos[date] = list
	}
	backend := &fakeAlbumBackend{
		fakeDashboardService: &fakeDashboardService{},
		days:                 days,
		dayPhotos:            dayPhotos,
		albums: []app.AlbumSummary{
			{UUID: "1", Name: "全部照片", Type: "all", Category: app.AlbumCategorySystem, PhotoCount: 480},
		},
		thumbJPEG: makeTestJPEG(t, 120, 120),
		origJPEG:  makeTestJPEG(t, 200, 200),
	}
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 780)
	defer tt.Close()

	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 80 天")
	m := shell.albumModel

	targetDate := days[40].Date
	targetKey := "d:" + targetDate
	deadline := time.Now().Add(4 * time.Second)
	var targetRow int
	for {
		targetRow = m.rowIndexOfGroupKey(targetKey)
		if targetRow >= 0 && m.list != nil {
			m.list.ScrollTo(targetRow, style.Start)
		}
		if targetRow >= 0 && len(m.photos[targetKey]) == 6 {
			tt.Frame()
			first, _ := m.list.Visible()
			if first >= targetRow-1 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("target group %s did not settle in view: row=%d first=%v", targetKey, targetRow, m.list)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
	}
	for range 4 {
		tt.Frame()
	}
	firstBefore, _ := m.list.Visible()
	if firstBefore == 0 {
		t.Fatal("list should be scrolled away from top before delete")
	}

	targetName := fmt.Sprintf("img_40_%d.jpg", 0)
	// 目标分组首行照片可见时执行右键删除；若首格已随锚定移出屏幕则退回目标分组第二行。
	if err := tt.RightClick(targetName); err != nil {
		targetName = "img_40_1.jpg"
		if err := tt.RightClick(targetName); err != nil {
			t.Fatalf("right click target photo: %v", err)
		}
	}
	tt.Frame()
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("click context menu delete: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "回收站保留 30 天")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}

	listBefore := m.list
	genBefore := m.gen
	deletedPath := "/p/" + targetDate + "/0.jpg"
	if targetName == "img_40_1.jpg" {
		deletedPath = "/p/" + targetDate + "/1.jpg"
	}
	deadline = time.Now().Add(4 * time.Second)
	for {
		loaded := m.photos[targetKey]
		alreadyGone := !slices.ContainsFunc(loaded, func(p app.PhotoItem) bool { return p.Path == deletedPath })
		if len(backend.deletedSnapshot()) == 1 && alreadyGone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("delete did not remove %s locally: loaded=%d deleted=%v", deletedPath, len(loaded), backend.deletedSnapshot())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	for range 4 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}

	if m.list != listBefore {
		t.Fatal("virtual list element was recreated during delete")
	}
	if m.gen != genBefore || !m.readySig.Peek() {
		t.Fatalf("timeline was reset during delete: gen=%d ready=%v", m.gen, m.readySig.Peek())
	}
	firstAfter, _ := m.list.Visible()
	diff := firstAfter - firstBefore
	if diff < -2 || diff > 2 {
		t.Fatalf("scroll position jumped after delete: first visible row %d -> %d", firstBefore, firstAfter)
	}
}
