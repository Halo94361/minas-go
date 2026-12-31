package app

import (
	"context"
	"fmt"
	"strings"

	"minas-go/internal/nas"
)

// 文件搜索 type 取值与设备 filemgr/search 一致（实机只读探测确认）。
const (
	FileSearchTypeAll      = "all"
	FileSearchTypePhoto    = "photo"
	FileSearchTypeVideo    = "video"
	FileSearchTypeDocument = "document"
	FileSearchTypeAudio    = "audio"
	FileSearchTypeOther    = "exfile"
	FileSearchTypeFavorite = "favorite"
)

func normalizeFileSearchType(fileType string) string {
	switch strings.TrimSpace(fileType) {
	case FileSearchTypeAll, "":
		return FileSearchTypeAll
	case FileSearchTypePhoto:
		return FileSearchTypePhoto
	case FileSearchTypeVideo:
		return FileSearchTypeVideo
	case FileSearchTypeDocument:
		return FileSearchTypeDocument
	case FileSearchTypeAudio:
		return FileSearchTypeAudio
	case FileSearchTypeOther, "other":
		return FileSearchTypeOther
	case FileSearchTypeFavorite:
		return FileSearchTypeFavorite
	default:
		return FileSearchTypeAll
	}
}

func outPageSize(size int) int {
	if size <= 0 {
		return 200
	}
	return size
}

// buildFileSearchRequest 组装 filemgr/search 请求；parent 为空时不限定目录范围。
// 无关键字时保持 option 为空且不传 name，避免产生空关键字的搜索历史。
func buildFileSearchRequest(query FileSearchQuery, parent string) nas.FileSearchRequest {
	options := nas.FileSearchOptions{Option: []string{}}
	keyword := strings.TrimSpace(query.Keyword)
	if keyword != "" {
		options.Option = append(options.Option, "name")
		options.Name = &nas.FileNameFilter{Value: keyword, WholeWordMatch: false}
	}
	if strings.TrimSpace(parent) != "" {
		options.Option = append([]string{"path"}, options.Option...)
		options.Path = &nas.FilePathSpec{Parent: parent, Recursion: true}
	}
	pageSize := outPageSize(query.PageSize)
	orderBy := query.OrderBy
	switch orderBy {
	case nas.FileOrderName, nas.FileOrderModified, nas.FileOrderSize:
	default:
		orderBy = nas.FileOrderModified
	}
	return nas.FileSearchRequest{
		Type:        normalizeFileSearchType(query.Type),
		Page:        nas.FilePageRequest{Size: pageSize, Token: strings.TrimSpace(query.Token)},
		Order:       nas.FileOrder{Basis: orderBy, Desc: query.Desc},
		ShowDotfile: false,
		Options:     options,
	}
}

// buildFavoriteSearchRequest 组装收藏列表请求（type=favorite，options.option=[]）。
func buildFavoriteSearchRequest(query FileQuery) nas.FileSearchRequest {
	orderBy := normalizeFileOrder(query.OrderBy)
	return nas.FileSearchRequest{
		Type:        FileSearchTypeFavorite,
		Page:        nas.FilePageRequest{Size: outPageSize(query.PageSize), Token: strings.TrimSpace(query.Token)},
		Order:       nas.FileOrder{Basis: orderBy, Desc: query.Desc},
		ShowDotfile: false,
		Options:     nas.FileSearchOptions{Option: []string{}},
	}
}

// Favorites 读取收藏列表。
func (s *Services) Favorites(ctx context.Context, query FileQuery) (FilePage, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return FilePage{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	page, err := client.SearchFiles(ctx, buildFavoriteSearchRequest(query))
	if err != nil {
		return FilePage{}, wrapAppError(err, "FILE_FAVORITE", "读取收藏列表失败")
	}
	out := mapFilePage(page)
	out.HasMore = out.NextToken != "" && len(out.Entries) >= outPageSize(query.PageSize)
	return out, nil
}

// SetFavorite 批量收藏或取消收藏文件。
func (s *Services) SetFavorite(ctx context.Context, paths []string, favorite bool) error {
	if err := s.ensureDeviceWritable(); err != nil {
		return err
	}
	cleaned, err := s.validatePaths(ctx, paths)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if favorite {
		err = client.FavoriteFiles(ctx, cleaned)
	} else {
		err = client.UnfavoriteFiles(ctx, cleaned)
	}
	if err != nil {
		label := "收藏"
		if !favorite {
			label = "取消收藏"
		}
		return wrapAppError(err, "FILE_FAVORITE", label+"文件失败")
	}
	return nil
}

// SearchHistory 读取设备搜索关键字历史。
func (s *Services) SearchHistory(ctx context.Context) ([]string, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	history, err := client.GetSearchHistory(ctx)
	if err != nil {
		return nil, wrapAppError(err, "FILE_SEARCH_HISTORY", "读取搜索历史失败")
	}
	return history, nil
}

// ClearSearchHistory 清空设备搜索关键字历史。
func (s *Services) ClearSearchHistory(ctx context.Context) error {
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.CleanSearchHistory(ctx); err != nil {
		return wrapAppError(err, "FILE_SEARCH_HISTORY", "清空搜索历史失败")
	}
	return nil
}

// OpenHistory 读取设备最近打开记录（扁平列表，无分页）。
func (s *Services) OpenHistory(ctx context.Context) ([]FileEntry, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	items, err := client.GetOpenHistory(ctx)
	if err != nil {
		return nil, wrapAppError(err, "FILE_OPEN_HISTORY", "读取最近打开记录失败")
	}
	out := make([]FileEntry, 0, len(items))
	for _, item := range items {
		entry := mapFileEntry(item)
		if strings.TrimSpace(entry.Path) != "" {
			out = append(out, entry)
		}
	}
	return out, nil
}

// DeleteOpenHistory 从最近打开记录中移除指定路径；只删除记录，不删除设备文件。
func (s *Services) DeleteOpenHistory(ctx context.Context, paths []string) error {
	clean := make([]string, 0, len(paths))
	for _, item := range paths {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" || strings.Contains(trimmed, "..") {
			continue
		}
		clean = append(clean, trimmed)
	}
	if len(clean) == 0 {
		return wrapAppError(fmt.Errorf("未提供记录路径"), "FILE_OPEN_HISTORY", "未选择要移除的最近打开记录")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.DeleteOpenHistory(ctx, clean); err != nil {
		return wrapAppError(err, "FILE_OPEN_HISTORY", "删除最近打开记录失败")
	}
	return nil
}
