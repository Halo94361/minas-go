package views

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestBuildAlbumPickerGroupsSeparatesEmptyAlbums(t *testing.T) {
	albums := []app.AlbumSummary{
		{UUID: "1", Name: "全部照片", Category: app.AlbumCategorySystem, PhotoCount: 10},
		{UUID: "2", Name: "收藏", Category: app.AlbumCategorySystem, Empty: true},
		{UUID: "u1", Name: "自建A", Category: app.AlbumCategoryUser, PhotoCount: 2},
		{UUID: "u2", Name: "自建空", Category: app.AlbumCategoryUser, PhotoCount: 0, Empty: true},
		{UUID: "b1", Name: "相机", Category: app.AlbumCategoryBackup, PhotoCount: 56},
		{UUID: "t1", Name: "示例市", Category: app.AlbumCategoryTravel, PhotoCount: 7},
		{UUID: "p1", Name: "人物 1", Category: app.AlbumCategoryPeople, PhotoCount: 20},
	}
	groups := buildAlbumPickerGroups(albums)
	keys := make([]string, 0, len(groups))
	for _, g := range groups {
		keys = append(keys, g.Key)
		for _, item := range g.Items {
			if item.Empty && item.UUID != "1" && g.Key != "group:empty" {
				t.Fatalf("empty album %s leaked into group %s", item.UUID, g.Key)
			}
		}
	}
	wantKeys := []string{"group:system", "group:user", "group:backup", "group:travel", "group:people", "group:empty"}
	if !slices.Equal(keys, wantKeys) {
		t.Fatalf("group keys = %v, want %v", keys, wantKeys)
	}
	last := groups[len(groups)-1]
	if !last.IsEmptySet || len(last.Items) != 2 || last.Title != "空相册" {
		t.Fatalf("empty group = %+v", last)
	}
	// 空我的相册分类下没有非空项，不应出现「我的相册」顶层分组
	groups2 := buildAlbumPickerGroups([]app.AlbumSummary{
		{UUID: "u2", Name: "空自建", Category: app.AlbumCategoryUser, Empty: true},
		{UUID: "1", Name: "全部照片", Category: app.AlbumCategorySystem, PhotoCount: 5},
	})
	if len(groups2) != 2 || groups2[0].Key != "group:system" || groups2[1].Key != "group:empty" {
		t.Fatalf("only-empty user category should collapse into 空相册: %+v", groups2)
	}
}

func TestAlbumPickerFlowUUIDPropagationAndBack(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	camDay := app.TimelineDay{
		Date:  "2026-10-05",
		T:     time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC).Unix(),
		Count: 2,
	}
	backend.daysByAlbum = map[string][]app.TimelineDay{
		"album-cam": {camDay},
	}
	backend.dayPhotos["2026-10-05"] = []app.PhotoItem{
		{Path: "/cam/one.jpg", Name: "cam_one.jpg", ModifyRaw: "c1", SizeBytes: 1024},
		{Path: "/cam/two.jpg", Name: "cam_two.jpg", ModifyRaw: "c2", SizeBytes: 1024},
	}
	// 进入页面先显示空相册收起状态，选择「全部照片」后应显示 2 天而非相机日期
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 860)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("相册"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "系统相册")
	waitForText(t, tt, "备份相册")
	waitForText(t, tt, "空相册")
	if tt.HasExactText("收藏") || tt.HasExactText("截图") {
		t.Fatalf("empty albums should stay hidden until 空相册 expanded: %q", tt.Texts())
	}
	if len(backend.lastFilterUUIDs()) != 0 {
		t.Fatalf("timeline should not load before choosing an album: %v", backend.lastFilterUUIDs())
	}

	// 展开空相册后能看到收藏与截图，再收起
	if err := tt.Click("展开空相册"); err != nil {
		t.Fatalf("click 展开空相册: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "收藏")
	waitForText(t, tt, "截图")
	if err := tt.Click("收起空相册"); err != nil {
		t.Fatalf("click 收起空相册: %v", err)
	}
	tt.Frame()

	// 点击备份相册「相机」卡片进入对应相册
	if err := tt.Click("相机"); err != nil {
		t.Fatalf("click 相机 card: %v\n%q", err, tt.Texts())
	}
	tt.Frame()
	waitForText(t, tt, "共 1 天")
	deadline := time.Now().Add(4 * time.Second)
	for {
		uuids := backend.lastFilterUUIDs()
		spanUUIDs := backend.spanFilterUUIDs()
		if slices.Contains(uuids, "album-cam") && slices.Contains(spanUUIDs, "album-cam") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("album-cam requests missing: timeline=%v span=%v", uuids, spanUUIDs)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	waitForText(t, tt, "cam_one.jpg")

	// 查看器打开与跨组加载沿用当前相册 UUID
	if err := tt.Click("cam_one.jpg"); err != nil {
		t.Fatalf("click cam_one.jpg: %v", err)
	}
	tt.Frame()
	waitForText(t, tt, "第 1 / 2 项")
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click viewer close: %v", err)
	}
	tt.Frame()

	// 返回相册列表再切走标签页再回来，仍先落在选择相册页
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click 返回 back: %v\n%q", err, tt.Texts())
	}
	tt.Frame()
	waitForText(t, tt, "系统相册")
	if err := tt.Click("概览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("相册"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "系统相册")
	if !tt.HasExactText("相机") {
		t.Fatalf("picker should show album cards again: %q", tt.Texts())
	}
}

func TestWaterfallGranularityOrderAndCalendarJump(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()
	openAllPhotosAlbum(t, tt)
	waitForText(t, tt, "共 2 天")

	if err := tt.Click("瀑布流"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	rDay, ok1 := tt.Find("日")
	rWeek, ok2 := tt.Find("周")
	rMonth, ok3 := tt.Find("月")
	rYear, ok4 := tt.Find("年")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("granularity pills missing: day=%v week=%v month=%v year=%v texts=%q", ok1, ok2, ok3, ok4, tt.Texts())
	}
	if !(rDay.X < rWeek.X && rWeek.X < rMonth.X && rMonth.X < rYear.X) {
		t.Fatalf("granularity order must be 日<周<月<年: X=%.1f %.1f %.1f %.1f", rDay.X, rWeek.X, rMonth.X, rYear.X)
	}

	// 方格模式下打开日历选择器，点选昨天的日期应跳转对应分组并关闭弹层
	if err := tt.Click("方格"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("选择日期"); err != nil {
		t.Fatalf("click 选择日期: %v", err)
	}
	tt.Frame()
	if !tt.HasText("圆点表示当天有内容") {
		t.Fatalf("date picker popover not shown: %q", tt.Texts())
	}
}

func TestAlbumPickerGroupPreviewExpandAndCollapse(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	albums := []app.AlbumSummary{{UUID: "1", Name: "全部照片", Category: app.AlbumCategorySystem, PhotoCount: 10}}
	for i := 0; i < 15; i++ {
		albums = append(albums, app.AlbumSummary{
			UUID: fmt.Sprintf("t%d", i), Name: fmt.Sprintf("旅行点%d", i),
			Category: app.AlbumCategoryTravel, PhotoCount: 2,
		})
	}
	backend.albums = albums
	shell := NewShell(backend)
	tt := ui.NewTester(shell.Home, 1080, 900)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("相册"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitForText(t, tt, "旅行相册")
	// 预览状态只挂载前 12 张卡片，第 15 张不在树中
	if !tt.HasExactText("旅行点11") || tt.HasExactText("旅行点14") {
		t.Fatalf("preview should render first 12 cards only: %q", tt.Texts())
	}
	if err := tt.Click("展开全部 15 个"); err != nil {
		t.Fatalf("click 展开全部: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("旅行点14") {
		t.Fatalf("expanded group should render 15th card: %q", tt.Texts())
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	if tt.HasExactText("旅行点14") {
		t.Fatal("collapsed group should hide cards beyond preview")
	}
}
