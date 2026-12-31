package nas

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

// 文件排序字段，与设备 list_directory 的 order.basis 取值一致。
const (
	FileOrderName     = "name"
	FileOrderModified = "modified_time"
	FileOrderSize     = "size"
	FileOrderDeleted  = "deleted_time"
)

// FilePoolRoot 描述 get_pool_info 返回的存储池数据目录。
type FilePoolRoot struct {
	Name        string `json:"name"`
	DataDir     string `json:"data_dir"`
	DocumentDir string `json:"document_dir"`
}

// FileXAttr 描述文件条目的扩展属性。
type FileXAttr struct {
	Children   int  `json:"children"`
	Directory  bool `json:"directory"`
	DualBackup bool `json:"dual_backup"`
	Favorite   bool `json:"favorite"`
	Share      bool `json:"share"`
	Sysfile    bool `json:"sysfile"`
}

// FileEntry 是目录列表与搜索结果中的单个文件条目。
type FileEntry struct {
	Name         string     `json:"name"`
	Parent       string     `json:"parent"`
	Size         ByteSize   `json:"size"`
	ModifiedTime FlexString `json:"modified_time"`
	AccessTime   FlexString `json:"access_time,omitempty"`
	XAttr        FileXAttr  `json:"xattr"`
}

// FullPath 返回条目的完整设备路径。
func (e FileEntry) FullPath() string {
	parent := strings.TrimRight(strings.TrimSpace(e.Parent), "/")
	if parent == "" {
		return "/" + strings.TrimLeft(e.Name, "/")
	}
	return parent + "/" + e.Name
}

// FilePageInfo 描述分页信息。
type FilePageInfo struct {
	Size      int      `json:"size"`
	Token     string   `json:"token"`
	TotalSize ByteSize `json:"total_size"`
}

// FilePage 保存目录列表或搜索结果。
type FilePage struct {
	Files []FileEntry  `json:"files"`
	Page  FilePageInfo `json:"page"`
}

// FilePageRequest 描述分页请求参数。
type FilePageRequest struct {
	Size  int    `json:"size"`
	Token string `json:"token"`
}

// FileOrder 描述排序请求参数。
type FileOrder struct {
	Basis string `json:"basis"`
	Desc  bool   `json:"desc"`
}

// FilePathSpec 描述目录路径参数。
type FilePathSpec struct {
	Parent    string `json:"parent"`
	Recursion bool   `json:"recursion"`
}

// FileListRequest 是 list_directory 的请求体。
type FileListRequest struct {
	Page        FilePageRequest `json:"page"`
	Order       FileOrder       `json:"order"`
	Path        FilePathSpec    `json:"path"`
	ShowDotfile bool            `json:"show_dotfile"`
}

// FileNameFilter 描述按文件名搜索的条件。
type FileNameFilter struct {
	Value          string `json:"value"`
	WholeWordMatch bool   `json:"whole_word_match"`
}

// FileSearchOptions 是搜索请求的 options 参数；ExtName 按官方前端传字符串或字符串数组。
type FileSearchOptions struct {
	Option  []string        `json:"option"`
	Path    *FilePathSpec   `json:"path,omitempty"`
	Name    *FileNameFilter `json:"name,omitempty"`
	ExtName any             `json:"ext_name,omitempty"`
}

// FileSearchRequest 是 filemgr/search 的请求体。
type FileSearchRequest struct {
	Type        string            `json:"type"`
	Page        FilePageRequest   `json:"page"`
	Order       FileOrder         `json:"order"`
	ShowDotfile bool              `json:"show_dotfile"`
	Options     FileSearchOptions `json:"options"`
}

// FileDetailInfo 是文件详情接口返回的 info 字段。
type FileDetailInfo struct {
	AccessTime   FlexString `json:"access_time"`
	CreateTime   FlexString `json:"create_time"`
	ModifiedTime FlexString `json:"modified_time"`
	DirCount     FlexString `json:"dir_count"`
	FileCount    FlexString `json:"file_count"`
	Size         ByteSize   `json:"size"`
	Owner        string     `json:"owner"`
	Path         string     `json:"path"`
}

// FileDetailResponse 是文件详情接口的返回结构。
type FileDetailResponse struct {
	Type string         `json:"type"`
	Info FileDetailInfo `json:"info"`
}

// TrashCategory 是回收站目录中的一个分类。
type TrashCategory struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// TrashBin 是回收站目录分组。
type TrashBin struct {
	TrashID string          `json:"trash_id"`
	Trash   []TrashCategory `json:"trash"`
}

// TrashBinsResponse 是回收站目录接口的返回结构。
type TrashBinsResponse struct {
	Private []TrashBin `json:"private"`
	Public  []TrashBin `json:"public"`
}

// TrashFile 是回收站中的文件条目。
type TrashFile struct {
	Name         string     `json:"name"`
	Path         string     `json:"path"`
	Size         ByteSize   `json:"size"`
	ModifiedTime FlexString `json:"modified_time"`
	DeletedTime  FlexString `json:"deleted_time"`
	TrashID      string     `json:"trash_id"`
	XAttr        FileXAttr  `json:"xattr"`
}

// TrashPage 是回收站文件列表的返回结构。
type TrashPage struct {
	Files []TrashFile  `json:"trash_files"`
	Page  FilePageInfo `json:"page"`
}

// TrashListRequest 是 get_trashes 的请求体。
type TrashListRequest struct {
	TrashID []string        `json:"trash_id"`
	Type    string          `json:"type"`
	Page    FilePageRequest `json:"page"`
	Order   FileOrder       `json:"order"`
	Simple  bool            `json:"simple,omitempty"`
}

// TrashActionRequest 是回收站恢复与删除操作的请求体。
type TrashActionRequest struct {
	All          bool             `json:"all"`
	Type         string           `json:"type"`
	TrashID      []string         `json:"trash_id"`
	DstPath      string           `json:"dst_path,omitempty"`
	OperateArray []map[string]any `json:"operateArray,omitempty"`
}

// XXHashResponse 是 xxHashsum 接口返回的数据字段。
type XXHashResponse struct {
	XXHashSum string `json:"xxhashsum"`
	Timeout   int    `json:"timeout"`
}

// GetPoolRoots 返回内部存储池的数据目录。
func (c *Client) GetPoolRoots(ctx context.Context) ([]FilePoolRoot, error) {
	var info struct {
		InternalPool []FilePoolRoot `json:"internal_pool"`
	}
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_pool_info", struct{}{}, &info); err != nil {
		return nil, fmt.Errorf("读取存储池目录: %w", err)
	}
	return info.InternalPool, nil
}

// ListDirectory 读取指定目录的一页文件列表。
func (c *Client) ListDirectory(ctx context.Context, req FileListRequest) (FilePage, error) {
	normalizeFileListRequest(&req)
	var page FilePage
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/list_directory", req, &page); err != nil {
		return FilePage{}, fmt.Errorf("读取目录列表: %w", err)
	}
	if page.Files == nil {
		page.Files = []FileEntry{}
	}
	return page, nil
}

func normalizeFileListRequest(req *FileListRequest) {
	if req.Page.Size <= 0 {
		req.Page.Size = 100
	}
	if req.Page.Size > 10000 {
		req.Page.Size = 10000
	}
	switch req.Order.Basis {
	case FileOrderName, FileOrderModified, FileOrderSize:
	default:
		req.Order.Basis = FileOrderName
	}
}

// SearchFiles 按类型与关键字条件搜索文件。
func (c *Client) SearchFiles(ctx context.Context, req FileSearchRequest) (FilePage, error) {
	if strings.TrimSpace(req.Type) == "" {
		req.Type = "all"
	}
	if req.Page.Size <= 0 {
		req.Page.Size = 100
	}
	if req.Page.Size > 10000 {
		req.Page.Size = 10000
	}
	switch req.Order.Basis {
	case FileOrderName, FileOrderModified, FileOrderSize:
	default:
		req.Order.Basis = FileOrderModified
		req.Order.Desc = true
	}
	if req.Options.Option == nil {
		req.Options.Option = []string{}
	}
	var page FilePage
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/search", req, &page); err != nil {
		return FilePage{}, fmt.Errorf("搜索文件: %w", err)
	}
	if page.Files == nil {
		page.Files = []FileEntry{}
	}
	return page, nil
}

// GetFileDetail 读取文件详情；设备返回 1110 时按间隔重试直到完成或超时。
func (c *Client) GetFileDetail(ctx context.Context, filePath string) (FileDetailResponse, error) {
	if strings.TrimSpace(filePath) == "" {
		return FileDetailResponse{}, fmt.Errorf("文件路径为空")
	}
	body := map[string]any{"path": []string{filePath}}
	const attempts = 20
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		var detail FileDetailResponse
		err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_detail_info", body, &detail)
		if err == nil {
			return detail, nil
		}
		lastErr = err
		if !isAPIErrorCode(err, 1110) {
			return FileDetailResponse{}, fmt.Errorf("读取文件详情: %w", err)
		}
		if attempt+1 >= attempts {
			break
		}
		if !sleepContext(ctx, 700*time.Millisecond) {
			return FileDetailResponse{}, ctx.Err()
		}
	}
	return FileDetailResponse{}, fmt.Errorf("读取文件详情: %w", lastErr)
}

func isAPIErrorCode(err error, code int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// MoveToTrash 把文件或目录移入设备回收站。
func (c *Client) MoveToTrash(ctx context.Context, paths []string) error {
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/move2trashbin", "移入回收站", paths)
}

// RemoveFiles 永久删除文件或目录。
func (c *Client) RemoveFiles(ctx context.Context, paths []string) error {
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/remove", "永久删除", paths)
}

// FavoriteFiles 收藏文件。
func (c *Client) FavoriteFiles(ctx context.Context, paths []string) error {
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/favorite", "收藏", paths)
}

// UnfavoriteFiles 取消收藏文件。
func (c *Client) UnfavoriteFiles(ctx context.Context, paths []string) error {
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/unfavorite", "取消收藏", paths)
}

func (c *Client) filePathAction(ctx context.Context, endpoint, action string, paths []string) error {
	clean := cleanDevicePaths(paths)
	if len(clean) == 0 {
		return fmt.Errorf("%s路径为空", action)
	}
	if err := c.Do(ctx, endpoint, map[string]any{"path": clean}, nil); err != nil {
		return fmt.Errorf("%s失败: %w", action, err)
	}
	return nil
}

// CopyFiles 复制文件或目录到目标目录。
func (c *Client) CopyFiles(ctx context.Context, srcPaths []string, dstDir string) error {
	return c.transferPaths(ctx, "/cgi-bin/luci/filemgr/copy", "复制", srcPaths, dstDir)
}

// MoveFiles 移动文件或目录到目标目录。
func (c *Client) MoveFiles(ctx context.Context, srcPaths []string, dstDir string) error {
	return c.transferPaths(ctx, "/cgi-bin/luci/filemgr/move", "移动", srcPaths, dstDir)
}

func (c *Client) transferPaths(ctx context.Context, endpoint, action string, srcPaths []string, dstDir string) error {
	clean := cleanDevicePaths(srcPaths)
	dst := strings.TrimRight(strings.TrimSpace(dstDir), "/") + "/"
	if len(clean) == 0 || strings.Trim(dst, "/") == "" {
		return fmt.Errorf("%s参数为空", action)
	}
	body := map[string]any{"src_path": clean, "dst_path": dst}
	if err := c.Do(ctx, endpoint, body, nil); err != nil {
		return fmt.Errorf("%s失败: %w", action, err)
	}
	return nil
}

func cleanDevicePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, item := range paths {
		cleaned := path.Clean(strings.TrimSpace(item))
		if cleaned == "" || cleaned == "." || !strings.HasPrefix(cleaned, "/") || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		out = append(out, cleaned)
	}
	return out
}

// GetTrashBins 读取回收站目录分组。
func (c *Client) GetTrashBins(ctx context.Context) (TrashBinsResponse, error) {
	var out TrashBinsResponse
	body := map[string]any{"is_private": true, "is_public": false}
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_trashbins", body, &out); err != nil {
		return TrashBinsResponse{}, fmt.Errorf("读取回收站目录: %w", err)
	}
	return out, nil
}

// GetTrashFiles 读取回收站文件列表。
func (c *Client) GetTrashFiles(ctx context.Context, req TrashListRequest) (TrashPage, error) {
	if len(req.TrashID) == 0 {
		return TrashPage{Files: []TrashFile{}}, nil
	}
	if strings.TrimSpace(req.Type) == "" {
		req.Type = "filemgr"
	}
	if req.Page.Size <= 0 {
		req.Page.Size = 500
	}
	if req.Order.Basis == "" {
		req.Order.Basis = FileOrderDeleted
		req.Order.Desc = true
	}
	var out TrashPage
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_trashes", req, &out); err != nil {
		return TrashPage{}, fmt.Errorf("读取回收站文件列表: %w", err)
	}
	if out.Files == nil {
		out.Files = []TrashFile{}
	}
	return out, nil
}

// RemoveTrash 彻底删除回收站条目或清空回收站。
func (c *Client) RemoveTrash(ctx context.Context, req TrashActionRequest) error {
	req.Type = "filemgr"
	if err := c.Do(ctx, "/cgi-bin/luci/filemgr/remove_trash", req, nil); err != nil {
		return fmt.Errorf("删除回收站文件失败: %w", err)
	}
	return nil
}

// RestoreTrash 把回收站条目恢复到原路径。
func (c *Client) RestoreTrash(ctx context.Context, req TrashActionRequest) error {
	req.Type = "filemgr"
	if err := c.Do(ctx, "/cgi-bin/luci/filemgr/restore_trash", req, nil); err != nil {
		return fmt.Errorf("恢复回收站文件失败: %w", err)
	}
	return nil
}

// RestoreTrashTo 把回收站条目恢复到指定目录。
func (c *Client) RestoreTrashTo(ctx context.Context, req TrashActionRequest) error {
	req.Type = "filemgr"
	if err := c.Do(ctx, "/cgi-bin/luci/filemgr/restore_trash_to", req, nil); err != nil {
		return fmt.Errorf("恢复回收站文件到指定目录失败: %w", err)
	}
	return nil
}

// GetFileXXHash 请求设备计算文件哈希，返回 1110 时按间隔重试。
func (c *Client) GetFileXXHash(ctx context.Context, filePath string) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", fmt.Errorf("文件路径为空")
	}
	const attempts = 30
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		var result XXHashResponse
		err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/xxHashsum", map[string]any{"file": filePath}, &result)
		if err == nil && strings.TrimSpace(result.XXHashSum) != "" {
			return result.XXHashSum, nil
		}
		if err != nil {
			lastErr = err
			if !isAPIErrorCode(err, 1110) {
				return "", fmt.Errorf("计算文件哈希: %w", err)
			}
		} else {
			lastErr = fmt.Errorf("设备未返回哈希值")
		}
		if attempt+1 >= attempts {
			break
		}
		delay := time.Second
		if result.Timeout > 0 && result.Timeout <= 30 {
			delay = time.Duration(result.Timeout) * time.Second
		}
		if !sleepContext(ctx, delay) {
			return "", ctx.Err()
		}
	}
	return "", fmt.Errorf("计算文件哈希: %w", lastErr)
}
