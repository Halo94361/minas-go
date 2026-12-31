package app

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"minas-go/internal/nas"
)

// FileEntry 是文件列表或搜索结果中的单个条目。
type FileEntry struct {
	Name           string
	Parent         string
	Path           string
	SizeBytes      uint64
	ModifiedMillis int64
	ModifiedAt     time.Time
	IsDir          bool
	Children       int
	AccessMillis   int64
	Favorite       bool
	DualBackup     bool
	Shared         bool
	SysFile        bool
	Category       string
}

// FilePage 是文件列表或搜索结果的一页。
type FilePage struct {
	Entries   []FileEntry
	NextToken string
	TotalSize uint64
	HasMore   bool
}

// FileDetail 是文件详情面板使用的数据。
type FileDetail struct {
	Path           string
	Type           string
	IsDir          bool
	SizeBytes      uint64
	AccessMillis   int64
	CreateMillis   int64
	ModifiedMillis int64
	AccessAt       time.Time
	CreateAt       time.Time
	ModifiedAt     time.Time
	DirCount       int
	FileCount      int
	Owner          string
	Category       string
}

// FileQuery 描述目录列表查询参数。
type FileQuery struct {
	Parent       string
	Token        string
	OrderBy      string
	Desc         bool
	PageSize     int
	ShowDotfiles bool
}

// FileSearchQuery 描述文件搜索参数。
type FileSearchQuery struct {
	Type         string
	Keyword      string
	Parent       string
	ScopeCurrent bool
	Token        string
	OrderBy      string
	Desc         bool
	PageSize     int
}

// FileService 提供目录浏览、文件操作、回收站与预览用例。
type FileService interface {
	Roots(ctx context.Context) ([]FileRoot, error)
	List(ctx context.Context, query FileQuery) (FilePage, error)
	Detail(ctx context.Context, filePath string) (FileDetail, error)
	Search(ctx context.Context, query FileSearchQuery) (FilePage, error)
	Favorites(ctx context.Context, query FileQuery) (FilePage, error)
	SetFavorite(ctx context.Context, paths []string, favorite bool) error
	SearchHistory(ctx context.Context) ([]string, error)
	ClearSearchHistory(ctx context.Context) error
	OpenHistory(ctx context.Context) ([]FileEntry, error)
	DeleteOpenHistory(ctx context.Context, paths []string) error
	CreateFolder(ctx context.Context, parent, name string) error
	Rename(ctx context.Context, filePath, newName string) error
	Copy(ctx context.Context, paths []string, destDir string) error
	Move(ctx context.Context, paths []string, destDir string) error
	MoveToTrash(ctx context.Context, paths []string) error
	DeletePermanently(ctx context.Context, paths []string) error
	TrashBins(ctx context.Context) ([]TrashBin, error)
	TrashFiles(ctx context.Context, query FileTrashQuery) (FileTrashPage, error)
	RestoreTrash(ctx context.Context, req TrashRequest) error
	RestoreTrashTo(ctx context.Context, req TrashRequest, destDir string) error
	DeleteTrash(ctx context.Context, req TrashRequest) error
	EmptyTrash(ctx context.Context) error
	Preview(ctx context.Context, filePath string) (FilePreview, error)
	OriginalImage(ctx context.Context, filePath string, sizeBytes uint64) ([]byte, error)
	FileStreamURL(ctx context.Context, entry FileEntry) (string, error)
	OpenExternalFile(ctx context.Context, entry FileEntry) error
	OpenWithSystemApp(ctx context.Context, entry FileEntry) error
}

// List 读取指定目录的一页文件列表。
func (s *Services) List(ctx context.Context, query FileQuery) (FilePage, error) {
	parent := strings.TrimSpace(query.Parent)
	if parent == "" {
		roots, err := s.Roots(ctx)
		if err != nil {
			return FilePage{}, err
		}
		parent = roots[0].Path
	}
	parent, err := s.ensureUnderRoots(ctx, parent)
	if err != nil {
		return FilePage{}, err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return FilePage{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	orderBy := normalizeFileOrder(query.OrderBy)
	pageSize := query.PageSize
	if pageSize <= 0 {
		pageSize = 200
	}
	page, err := client.ListDirectory(ctx, nas.FileListRequest{
		Page:        nas.FilePageRequest{Size: pageSize, Token: strings.TrimSpace(query.Token)},
		Order:       nas.FileOrder{Basis: orderBy, Desc: query.Desc},
		Path:        nas.FilePathSpec{Parent: parent, Recursion: false},
		ShowDotfile: query.ShowDotfiles,
	})
	if err != nil {
		return FilePage{}, wrapAppError(err, "FILE_LIST", "读取目录列表失败")
	}
	out := mapFilePage(page)
	out.HasMore = out.NextToken != "" && len(out.Entries) >= pageSize
	return out, nil
}

// Detail 读取单个文件或目录的详情。
func (s *Services) Detail(ctx context.Context, filePath string) (FileDetail, error) {
	cleaned, err := s.ensureUnderRoots(ctx, filePath)
	if err != nil {
		return FileDetail{}, err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return FileDetail{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	resp, err := client.GetFileDetail(ctx, cleaned)
	if err != nil {
		return FileDetail{}, wrapAppError(err, "FILE_DETAIL", "读取文件详情失败")
	}
	accessMillis, accessAt := parseMillisString(resp.Info.AccessTime)
	createMillis, createAt := parseMillisString(resp.Info.CreateTime)
	modifiedMillis, modifiedAt := parseMillisString(resp.Info.ModifiedTime)
	owner := strings.TrimSpace(resp.Info.Owner)
	return FileDetail{
		Path:           firstNonEmptyStr(resp.Info.Path, cleaned),
		Type:           resp.Type,
		IsDir:          strings.EqualFold(resp.Type, "directory") || resp.Type == "dir",
		SizeBytes:      uint64(resp.Info.Size),
		AccessMillis:   accessMillis,
		CreateMillis:   createMillis,
		ModifiedMillis: modifiedMillis,
		AccessAt:       accessAt,
		CreateAt:       createAt,
		ModifiedAt:     modifiedAt,
		DirCount:       parseCountString(resp.Info.DirCount),
		FileCount:      parseCountString(resp.Info.FileCount),
		Owner:          owner,
		Category:       fileCategory(cleaned, strings.EqualFold(resp.Type, "directory")),
	}, nil
}

// Search 按名称与类型搜索文件。
func (s *Services) Search(ctx context.Context, query FileSearchQuery) (FilePage, error) {
	var parent string
	if query.ScopeCurrent && strings.TrimSpace(query.Parent) != "" {
		cleaned, pathErr := s.ensureUnderRoots(ctx, query.Parent)
		if pathErr != nil {
			return FilePage{}, pathErr
		}
		parent = cleaned
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return FilePage{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	page, err := client.SearchFiles(ctx, buildFileSearchRequest(query, parent))
	if err != nil {
		return FilePage{}, wrapAppError(err, "FILE_SEARCH", "搜索文件失败")
	}
	out := mapFilePage(page)
	out.HasMore = out.NextToken != "" && len(out.Entries) >= outPageSize(query.PageSize)
	return out, nil
}

// CreateFolder 在指定目录下新建文件夹。
func (s *Services) CreateFolder(ctx context.Context, parent, name string) error {
	if err := s.ensureDeviceWritable(); err != nil {
		return err
	}
	parent, err := s.ensureUnderRoots(ctx, parent)
	if err != nil {
		return err
	}
	if err := validateEntryName(name); err != nil {
		return err
	}
	target := joinDevicePath(parent, strings.TrimSpace(name))
	return s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		exists, existErr := client.WebDAVPathExists(ctx, creds, target)
		if existErr != nil {
			return wrapAppError(existErr, "FILE_MKDIR", "检查目标目录失败")
		}
		if exists {
			return wrapAppError(fmt.Errorf("目标已存在"), "FILE_EXISTS", "同名文件或文件夹已存在")
		}
		if mkErr := client.MakeWebDAVCollection(ctx, creds, target); mkErr != nil {
			return wrapAppError(mkErr, "FILE_MKDIR", "新建文件夹失败")
		}
		return nil
	})
}

// Rename 重命名文件或目录，保留调用方传入的完整新名称。
func (s *Services) Rename(ctx context.Context, filePath, newName string) error {
	if err := s.ensureDeviceWritable(); err != nil {
		return err
	}
	cleaned, err := s.ensureUnderRoots(ctx, filePath)
	if err != nil {
		return err
	}
	if err := validateEntryName(newName); err != nil {
		return err
	}
	target := joinDevicePath(path.Dir(cleaned), strings.TrimSpace(newName))
	if target == cleaned {
		return nil
	}
	if _, err := s.ensureUnderRoots(ctx, target); err != nil {
		return err
	}
	return s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		exists, existErr := client.WebDAVPathExists(ctx, creds, target)
		if existErr != nil {
			return wrapAppError(existErr, "FILE_RENAME", "检查目标路径失败")
		}
		if exists {
			return wrapAppError(fmt.Errorf("目标已存在"), "FILE_EXISTS", "同名文件或文件夹已存在")
		}
		if moveErr := client.MoveWebDAVPath(ctx, creds, cleaned, target, false); moveErr != nil {
			return wrapAppError(moveErr, "FILE_RENAME", "重命名失败")
		}
		return nil
	})
}

// Copy 复制文件或目录到目标目录。
func (s *Services) Copy(ctx context.Context, paths []string, destDir string) error {
	if err := s.ensureDeviceWritable(); err != nil {
		return err
	}
	cleaned, dest, err := s.validateTransferPaths(ctx, paths, destDir)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.CopyFiles(ctx, cleaned, dest); err != nil {
		return wrapAppError(err, "FILE_COPY", "复制失败")
	}
	return nil
}

// Move 移动文件或目录到目标目录。
func (s *Services) Move(ctx context.Context, paths []string, destDir string) error {
	if err := s.ensureDeviceWritable(); err != nil {
		return err
	}
	cleaned, dest, err := s.validateTransferPaths(ctx, paths, destDir)
	if err != nil {
		return err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.MoveFiles(ctx, cleaned, dest); err != nil {
		return wrapAppError(err, "FILE_MOVE", "移动失败")
	}
	return nil
}

// MoveToTrash 把文件或目录移入设备回收站。
func (s *Services) MoveToTrash(ctx context.Context, paths []string) error {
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
	if err := client.MoveToTrash(ctx, cleaned); err != nil {
		return wrapAppError(err, "FILE_TRASH", "移入回收站失败")
	}
	return nil
}

// DeletePermanently 永久删除文件或目录。
func (s *Services) DeletePermanently(ctx context.Context, paths []string) error {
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
	if err := client.RemoveFiles(ctx, cleaned); err != nil {
		return wrapAppError(err, "FILE_REMOVE", "永久删除失败")
	}
	return nil
}

func (s *Services) validatePaths(ctx context.Context, paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, item := range paths {
		cleaned, err := s.ensureUnderRoots(ctx, item)
		if err != nil {
			return nil, err
		}
		out = append(out, cleaned)
	}
	if len(out) == 0 {
		return nil, wrapAppError(fmt.Errorf("未选择文件"), "FILE_PATH", "未选择要操作的文件")
	}
	return out, nil
}

func (s *Services) validateTransferPaths(ctx context.Context, paths []string, destDir string) ([]string, string, error) {
	cleaned, err := s.validatePaths(ctx, paths)
	if err != nil {
		return nil, "", err
	}
	dest, err := s.ensureUnderRoots(ctx, destDir)
	if err != nil {
		return nil, "", err
	}
	return cleaned, dest, nil
}

func normalizeFileOrder(orderBy string) string {
	switch orderBy {
	case nas.FileOrderName, nas.FileOrderModified, nas.FileOrderSize:
		return orderBy
	default:
		return nas.FileOrderName
	}
}

func mapFilePage(page nas.FilePage) FilePage {
	out := FilePage{
		Entries:   make([]FileEntry, 0, len(page.Files)),
		NextToken: strings.TrimSpace(page.Page.Token),
		TotalSize: uint64(page.Page.TotalSize),
	}
	for _, item := range page.Files {
		out.Entries = append(out.Entries, mapFileEntry(item))
	}
	return out
}

func mapFileEntry(item nas.FileEntry) FileEntry {
	modifiedMillis, modifiedAt := parseMillisString(item.ModifiedTime)
	accessMillis, _ := parseMillisString(item.AccessTime)
	return FileEntry{
		Name:           item.Name,
		Parent:         item.Parent,
		Path:           item.FullPath(),
		SizeBytes:      uint64(item.Size),
		ModifiedMillis: modifiedMillis,
		ModifiedAt:     modifiedAt,
		IsDir:          item.XAttr.Directory,
		Children:       item.XAttr.Children,
		AccessMillis:   accessMillis,
		Favorite:       item.XAttr.Favorite,
		DualBackup:     item.XAttr.DualBackup,
		Shared:         item.XAttr.Share,
		SysFile:        item.XAttr.Sysfile,
		Category:       fileCategory(item.Name, item.XAttr.Directory),
	}
}
