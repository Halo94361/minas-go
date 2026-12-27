package app

import (
	"testing"

	"minas-go/internal/nas"
)

func TestMapAlbumSummaryCategoriesAndNames(t *testing.T) {
	cases := []struct {
		in        nas.AlbumInfo
		wantName  string
		wantCat   string
		wantEmpty bool
	}{
		{in: nas.AlbumInfo{AlbumUUID: "1", Name: "all", Type: "all", PhotoCount: 10, VideoCount: 2}, wantName: "全部照片", wantCat: AlbumCategorySystem},
		{in: nas.AlbumInfo{AlbumUUID: "2", Name: "favor", Type: "sys", PhotoCount: 0}, wantName: "收藏", wantCat: AlbumCategorySystem, wantEmpty: true},
		{in: nas.AlbumInfo{AlbumUUID: "3", Name: "screenshot", Type: "sys"}, wantName: "截图", wantCat: AlbumCategorySystem, wantEmpty: true},
		{in: nas.AlbumInfo{AlbumUUID: "5", Name: "live", Type: "sys", PhotoCount: 4}, wantName: "动态照片", wantCat: AlbumCategorySystem},
		{in: nas.AlbumInfo{AlbumUUID: "6", Name: "map", Type: "sys", PhotoCount: 4}, wantName: "地图", wantCat: AlbumCategorySystem},
		{in: nas.AlbumInfo{AlbumUUID: "u100", Name: "旅行随拍", Type: "user", PhotoCount: 3}, wantName: "旅行随拍", wantCat: AlbumCategoryUser},
		{in: nas.AlbumInfo{AlbumUUID: "b100", Name: "家庭相册", Type: "backup", PhotoCount: 56}, wantName: "家庭相册", wantCat: AlbumCategoryBackup},
		{in: nas.AlbumInfo{AlbumUUID: "f100", Name: "未命名人物", Type: "ref/face", PhotoCount: 43}, wantName: "未命名人物", wantCat: AlbumCategoryPeople},
		{in: nas.AlbumInfo{AlbumUUID: "0123456789abcde", Type: "AI/face", PhotoCount: 88}, wantName: "未命名人物", wantCat: AlbumCategoryPeople},
		{in: nas.AlbumInfo{AlbumUUID: "s100", Type: "AI/scene/card", PhotoCount: 17}, wantName: "智能分类相册", wantCat: AlbumCategoryScene},
	}
	for _, tc := range cases {
		got := mapAlbumSummary(tc.in)
		if got.Name != tc.wantName || got.Category != tc.wantCat || got.Empty != tc.wantEmpty {
			t.Errorf("mapAlbumSummary(%s/%s) = name=%q cat=%q empty=%v, want %q %q %v",
				tc.in.AlbumUUID, tc.in.Type, got.Name, got.Category, got.Empty, tc.wantName, tc.wantCat, tc.wantEmpty)
		}
	}
}

func TestMapAlbumSummaryTravelMetaAndCover(t *testing.T) {
	raw := nas.AlbumInfo{
		AlbumUUID:  "tr1",
		Type:       "AI/travel",
		Attr:       "travel_time=2021.2&travel_city=%E7%A4%BA%E4%BE%8B%E5%B8%82",
		PhotoCount: 7,
		CoverPath:  "/pool0/a.HEIC",
		CoverSize:  nas.ByteSize(2278056),
		CoverMTime: "1613627988000000",
	}
	got := mapAlbumSummary(raw)
	if got.Name != "示例市" || got.Meta != "2021年2月" || got.Order != 202102 {
		t.Fatalf("travel mapping = %+v", got)
	}
	if got.CoverPath != "/pool0/a.HEIC" || got.CoverSize != 2278056 || got.CoverModify != "1613627988000000" {
		t.Fatalf("cover mapping = %+v", got)
	}

	label, order := formatTravelTime("2023.12")
	if label != "2023年12月" || order != 202312 {
		t.Fatalf("formatTravelTime = %q %d", label, order)
	}
}

func TestAssignUnnamedFaceNamesSequentialAfterSort(t *testing.T) {
	items := []AlbumSummary{
		{UUID: "1", Type: "ref/face", Name: "未命名人物"},
		{UUID: "a", Type: "AI/face", Name: "未命名人物"},
		{UUID: "b", Type: "AI/face", Name: "已命名家人"},
		{UUID: "c", Type: "AI/face", Name: "未命名人物"},
	}
	assignUnnamedFaceNames(items)
	if items[0].Name != "未命名人物" || items[1].Name != "人物 1" || items[2].Name != "已命名家人" || items[3].Name != "人物 2" {
		t.Fatalf("assignUnnamedFaceNames = %+v", items)
	}
}
