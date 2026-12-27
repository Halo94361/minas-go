package app

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"minas-go/internal/nas"
)

// 相册分类常量，用于相册选择页按来源与用途分组展示。
const (
	AlbumCategorySystem = "system"
	AlbumCategoryUser   = "user"
	AlbumCategoryBackup = "backup"
	AlbumCategoryPeople = "people"
	AlbumCategoryTravel = "travel"
	AlbumCategoryScene  = "scene"
	AlbumCategoryOther  = "other"
)

// AlbumSummary 是相册选择页使用的相册摘要。
type AlbumSummary struct {
	UUID        string
	Name        string
	Type        string
	Category    string
	Meta        string
	PhotoCount  int
	VideoCount  int
	CoverPath   string
	CoverModify string
	CoverSize   uint64
	Order       int
	Empty       bool
}

// Albums 读取设备相册列表并映射为界面摘要，结果缓存 30 秒。
func (s *Services) Albums(ctx context.Context) ([]AlbumSummary, error) {
	st := s.albumState()
	st.mu.Lock()
	if st.albums != nil && time.Since(st.albumsAt) < albumTimelineTTL {
		out := append([]AlbumSummary(nil), st.albums...)
		st.mu.Unlock()
		return out, nil
	}
	st.mu.Unlock()

	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	raw, err := client.ListAlbums(ctx)
	if err != nil {
		return nil, wrapAppError(err, "ALB_LIST_ALBUMS", "读取相册列表失败")
	}
	out := make([]AlbumSummary, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		uuid := strings.TrimSpace(item.AlbumUUID.String())
		if uuid == "" || seen[uuid] {
			continue
		}
		seen[uuid] = true
		out = append(out, mapAlbumSummary(item))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return albumCategoryRank(out[i].Category) < albumCategoryRank(out[j].Category)
		}
		if out[i].Category == AlbumCategorySystem {
			return systemAlbumRank(out[i].UUID, out[i].Type) < systemAlbumRank(out[j].UUID, out[j].Type)
		}
		if out[i].Order != out[j].Order {
			return out[i].Order > out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	assignUnnamedFaceNames(out)

	st.mu.Lock()
	st.albums = append([]AlbumSummary(nil), out...)
	st.albumsAt = time.Now()
	st.mu.Unlock()
	return out, nil
}

func albumCategoryRank(category string) int {
	switch category {
	case AlbumCategorySystem:
		return 0
	case AlbumCategoryUser:
		return 1
	case AlbumCategoryBackup:
		return 2
	case AlbumCategoryTravel:
		return 3
	case AlbumCategoryScene:
		return 4
	case AlbumCategoryPeople:
		return 5
	default:
		return 6
	}
}

func systemAlbumRank(uuid, rawName string) int {
	order := []string{"1", "2", "5", "4", "3", "6"}
	key := uuid
	if key == "" {
		switch rawName {
		case "all":
			key = "1"
		case "favor":
			key = "2"
		case "screenshot":
			key = "3"
		case "video":
			key = "4"
		case "live":
			key = "5"
		case "map":
			key = "6"
		}
	}
	for i, id := range order {
		if id == key {
			return i
		}
	}
	return len(order) + 1
}

func mapAlbumSummary(raw nas.AlbumInfo) AlbumSummary {
	uuid := strings.TrimSpace(raw.AlbumUUID.String())
	rawName := strings.TrimSpace(raw.Name)
	albumType := strings.TrimSpace(raw.Type)
	pc, vc := int(raw.PhotoCount), int(raw.VideoCount)
	summary := AlbumSummary{
		UUID:        uuid,
		Name:        rawName,
		Type:        albumType,
		PhotoCount:  pc,
		VideoCount:  vc,
		CoverPath:   strings.TrimSpace(raw.CoverPath),
		CoverModify: raw.CoverMTime.String(),
		CoverSize:   uint64(raw.CoverSize),
		Empty:       pc+vc == 0 && uuid != "1",
	}
	attrs := parsePhotoAttr(raw.Attr)

	switch {
	case uuid == "1" || albumType == "all":
		summary.Category = AlbumCategorySystem
		summary.Name = "全部照片"
	case albumType == "sys" || uuid == "2" || uuid == "3" || uuid == "4" || uuid == "5" || uuid == "6":
		summary.Category = AlbumCategorySystem
		summary.Name = systemAlbumDisplayName(uuid, rawName)
	case albumType == "user" || albumType == "baby":
		summary.Category = AlbumCategoryUser
		if summary.Name == "" {
			summary.Name = "未命名相册"
		}
		summary.Order = int(microStringToMilli(raw.UpdateTime.String()) / 1000)
	case albumType == "backup":
		summary.Category = AlbumCategoryBackup
		if summary.Name == "" {
			summary.Name = "备份相册"
		}
		summary.Order = int(microStringToMilli(raw.UpdateTime.String()) / 1000)
	case albumType == "ref/face":
		summary.Category = AlbumCategoryPeople
		if summary.Name == "" {
			summary.Name = "未命名人物"
		}
		summary.Order = pc
	case albumType == "AI/face":
		summary.Category = AlbumCategoryPeople
		if summary.Name == "" {
			summary.Name = "未命名人物"
		}
		summary.Order = pc
	case albumType == "AI/travel":
		summary.Category = AlbumCategoryTravel
		city := strings.TrimSpace(attrs["travel_city"])
		if city == "" {
			city = rawName
		}
		if city == "" {
			city = "旅行相册"
		}
		summary.Name = city
		summary.Meta, summary.Order = formatTravelTime(attrs["travel_time"])
	default:
		if strings.HasPrefix(albumType, "AI/") {
			summary.Category = AlbumCategoryScene
		} else {
			summary.Category = AlbumCategoryOther
		}
		if summary.Name == "" {
			summary.Name = "智能分类相册"
		}
	}
	if summary.Name == "" {
		summary.Name = "未命名相册"
	}
	return summary
}

func systemAlbumDisplayName(uuid, rawName string) string {
	switch uuid {
	case "1":
		return "全部照片"
	case "2":
		return "收藏"
	case "3":
		return "截图"
	case "4":
		return "视频"
	case "5":
		return "动态照片"
	case "6":
		return "地图"
	}
	switch rawName {
	case "all":
		return "全部照片"
	case "favor":
		return "收藏"
	case "screenshot":
		return "截图"
	case "video":
		return "视频"
	case "live":
		return "动态照片"
	case "map":
		return "地图"
	}
	if rawName == "" {
		return "系统相册"
	}
	return rawName
}

func formatTravelTime(raw string) (string, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '.' || r == '-' || r == '/' })
	if len(parts) < 1 {
		return "", 0
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil || year <= 0 {
		return raw, 0
	}
	month := 0
	if len(parts) >= 2 {
		month, _ = strconv.Atoi(parts[1])
	}
	if month >= 1 && month <= 12 {
		return strconv.Itoa(year) + "年" + strconv.Itoa(month) + "月", year*100 + month
	}
	return strconv.Itoa(year) + "年", year * 100
}

func assignUnnamedFaceNames(items []AlbumSummary) {
	seq := 0
	for i := range items {
		if items[i].Type == "AI/face" && items[i].Name == "未命名人物" {
			seq++
			items[i].Name = "人物 " + strconv.Itoa(seq)
		}
	}
}
