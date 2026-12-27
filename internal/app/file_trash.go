package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"minas-go/internal/nas"
)

// TrashCategory 是回收站中的一个分类说明。
type TrashCategory struct {
	Name string
	Type string
}

// TrashBin 描述一个回收站分组。
type TrashBin struct {
	ID         string
	Categories []TrashCategory
}

// TrashItem 是回收站中的单个条目。
type TrashItem struct {
	Name           string
	Parent         string
	FullPath       string
	TrashID        string
	SizeBytes      uint64
	ModifiedMillis int64
	DeletedMillis  int64
	ModifiedAt     time.Time
	DeletedAt      time.Time
	IsDir          bool
	Category       string
}

// FileTrashPage 是回收站列表的一页。
type FileTrashPage struct {
	Entries   []TrashItem
	NextToken string
	HasMore   bool
	TotalSize uint64
}

// FileTrashQuery 描述回收站列表分页参数。
type FileTrashQuery struct {
	Token    string
	PageSize int
}

// TrashSelection 描述选中的回收站条目集合。
type TrashSelection struct {
	TrashID string
	Names   []string
}

// TrashRequest 描述回收站恢复、删除或清空请求。
type TrashRequest struct {
	All        bool
	Selections []TrashSelection
}

// TrashBins 读取回收站目录分组。
func (s *Services) TrashBins(ctx context.Context) ([]TrashBin, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	resp, err := client.GetTrashBins(ctx)
	if err != nil {
		return nil, wrapAppError(err, "TRASH_LIST", "读取回收站目录失败")
	}
	out := make([]TrashBin, 0, len(resp.Private))
	for _, bin := range resp.Private {
		categories := make([]TrashCategory, 0, len(bin.Trash))
		for _, cat := range bin.Trash {
			categories = append(categories, TrashCategory{Name: cat.Name, Type: cat.Type})
		}
		out = append(out, TrashBin{ID: bin.TrashID, Categories: categories})
	}
	return out, nil
}

// TrashFiles 读取回收站文件列表。
func (s *Services) TrashFiles(ctx context.Context, query FileTrashQuery) (FileTrashPage, error) {
	bins, err := s.TrashBins(ctx)
	if err != nil {
		return FileTrashPage{}, err
	}
	ids := make([]string, 0, len(bins))
	for _, bin := range bins {
		if strings.TrimSpace(bin.ID) != "" {
			ids = append(ids, bin.ID)
		}
	}
	if len(ids) == 0 {
		return FileTrashPage{Entries: []TrashItem{}}, nil
	}
	pageSize := query.PageSize
	if pageSize <= 0 {
		pageSize = 500
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return FileTrashPage{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	page, err := client.GetTrashFiles(ctx, nas.TrashListRequest{
		TrashID: ids,
		Type:    "filemgr",
		Page:    nas.FilePageRequest{Size: pageSize, Token: strings.TrimSpace(query.Token)},
		Order:   nas.FileOrder{Basis: nas.FileOrderDeleted, Desc: true},
	})
	if err != nil {
		return FileTrashPage{}, wrapAppError(err, "TRASH_LIST", "读取回收站文件列表失败")
	}
	out := FileTrashPage{
		Entries:   make([]TrashItem, 0, len(page.Files)),
		NextToken: strings.TrimSpace(page.Page.Token),
		TotalSize: uint64(page.Page.TotalSize),
	}
	out.HasMore = out.NextToken != "" && len(out.Entries) >= pageSize
	defaultTrashID := ""
	if len(ids) == 1 {
		defaultTrashID = ids[0]
	}
	for _, item := range page.Files {
		parent := strings.TrimSpace(item.Path)
		fullPath := item.Name
		if parent != "" {
			fullPath = joinDevicePath(parent, item.Name)
		}
		modifiedMillis, modifiedAt := parseMillisString(item.ModifiedTime)
		deletedMillis, deletedAt := parseMillisString(item.DeletedTime)
		trashID := strings.TrimSpace(item.TrashID)
		if trashID == "" {
			trashID = defaultTrashID
		}
		isDir := item.XAttr.Directory
		out.Entries = append(out.Entries, TrashItem{
			Name:           item.Name,
			Parent:         parent,
			FullPath:       fullPath,
			TrashID:        trashID,
			SizeBytes:      uint64(item.Size),
			ModifiedMillis: modifiedMillis,
			DeletedMillis:  deletedMillis,
			ModifiedAt:     modifiedAt,
			DeletedAt:      deletedAt,
			IsDir:          isDir,
			Category:       fileCategory(item.Name, isDir),
		})
	}
	return out, nil
}

type trashActionPayload struct {
	ids       []string
	operate   []map[string]any
	hasSelect bool
}

func (s *Services) buildTrashAction(ctx context.Context, req TrashRequest) (trashActionPayload, error) {
	bins, err := s.TrashBins(ctx)
	if err != nil {
		return trashActionPayload{}, err
	}
	allIDs := make([]string, 0, len(bins))
	for _, bin := range bins {
		if strings.TrimSpace(bin.ID) != "" {
			allIDs = append(allIDs, bin.ID)
		}
	}
	if req.All {
		return trashActionPayload{ids: allIDs}, nil
	}
	order := make([]string, 0)
	grouped := map[string][]string{}
	seenName := map[string]map[string]bool{}
	for _, sel := range req.Selections {
		id := strings.TrimSpace(sel.TrashID)
		if id == "" {
			continue
		}
		for _, name := range sel.Names {
			cleanName := strings.TrimRight(strings.TrimSpace(name), "/")
			if cleanName == "" {
				continue
			}
			if _, ok := grouped[id]; !ok {
				order = append(order, id)
				grouped[id] = []string{}
				seenName[id] = map[string]bool{}
			}
			if seenName[id][cleanName] {
				continue
			}
			seenName[id][cleanName] = true
			grouped[id] = append(grouped[id], cleanName)
		}
	}
	if len(order) == 0 {
		return trashActionPayload{}, wrapAppError(fmt.Errorf("未选择回收站条目"), "TRASH_EMPTY", "请选择要操作的回收站条目")
	}
	operate := make([]map[string]any, 0, len(order))
	for _, id := range order {
		operate = append(operate, map[string]any{id: map[string]any{"trash_files": grouped[id]}})
	}
	return trashActionPayload{ids: order, operate: operate, hasSelect: true}, nil
}

// RestoreTrash 把回收站条目恢复到原位置。
func (s *Services) RestoreTrash(ctx context.Context, req TrashRequest) error {
	payload, err := s.buildTrashAction(ctx, req)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.RestoreTrash(ctx, nas.TrashActionRequest{
		All:          req.All,
		TrashID:      payload.ids,
		OperateArray: payload.operate,
	}); err != nil {
		return wrapAppError(err, "TRASH_RESTORE", "恢复回收站文件失败")
	}
	return nil
}

// RestoreTrashTo 把回收站条目恢复到指定目录。
func (s *Services) RestoreTrashTo(ctx context.Context, req TrashRequest, destDir string) error {
	dest, err := s.ensureUnderRoots(ctx, destDir)
	if err != nil {
		return err
	}
	payload, err := s.buildTrashAction(ctx, req)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.RestoreTrashTo(ctx, nas.TrashActionRequest{
		All:          req.All,
		TrashID:      payload.ids,
		DstPath:      dest,
		OperateArray: payload.operate,
	}); err != nil {
		return wrapAppError(err, "TRASH_RESTORE", "恢复回收站文件到指定目录失败")
	}
	return nil
}

// DeleteTrash 彻底删除选中的回收站条目。
func (s *Services) DeleteTrash(ctx context.Context, req TrashRequest) error {
	payload, err := s.buildTrashAction(ctx, req)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.RemoveTrash(ctx, nas.TrashActionRequest{
		All:          req.All,
		TrashID:      payload.ids,
		OperateArray: payload.operate,
	}); err != nil {
		return wrapAppError(err, "TRASH_DELETE", "彻底删除回收站文件失败")
	}
	return nil
}

// EmptyTrash 清空回收站。
func (s *Services) EmptyTrash(ctx context.Context) error {
	return s.DeleteTrash(ctx, TrashRequest{All: true})
}
