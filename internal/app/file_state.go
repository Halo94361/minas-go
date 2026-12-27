package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"minas-go/internal/nas"
)

const fileRootCacheTTL = 30 * time.Second

// FileRoot 描述一个可浏览的设备存储根目录。
type FileRoot struct {
	Name      string
	AliasRoot string
	DataDir   string
	Path      string
}

type fileServiceState struct {
	mu      sync.Mutex
	roots   []FileRoot
	rootsAt time.Time
}

func (s *Services) fileState() *fileServiceState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		s.file = &fileServiceState{}
	}
	return s.file
}

// Roots 返回设备提供的存储根目录列表。
func (s *Services) Roots(ctx context.Context) ([]FileRoot, error) {
	st := s.fileState()
	st.mu.Lock()
	if len(st.roots) > 0 && time.Since(st.rootsAt) < fileRootCacheTTL {
		roots := append([]FileRoot(nil), st.roots...)
		st.mu.Unlock()
		return roots, nil
	}
	st.mu.Unlock()

	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	pool, err := client.GetPoolInfo(ctx)
	if err != nil {
		return nil, wrapAppError(err, "FILE_POOL", "读取存储池信息失败")
	}
	poolRoots, err := client.GetPoolRoots(ctx)
	if err != nil {
		return nil, wrapAppError(err, "FILE_POOL", "读取存储目录失败")
	}
	aliasRoot := strings.TrimRight(strings.TrimSpace(pool.WebDAV.AliasRoot), "/")
	if aliasRoot == "" {
		return nil, wrapAppError(fmt.Errorf("get_pool_info 未返回 alias_root"), "FILE_POOL", "设备未返回存储根路径")
	}
	roots := make([]FileRoot, 0, len(poolRoots))
	for _, item := range poolRoots {
		dataDir := strings.TrimRight(strings.TrimSpace(item.DataDir), "/")
		if dataDir == "" {
			continue
		}
		if !strings.HasPrefix(dataDir, "/") {
			dataDir = "/" + dataDir
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = "存储空间"
		}
		roots = append(roots, FileRoot{
			Name:      name,
			AliasRoot: aliasRoot,
			DataDir:   dataDir,
			Path:      aliasRoot + dataDir,
		})
	}
	if len(roots) == 0 {
		return nil, wrapAppError(fmt.Errorf("get_pool_info 未返回内部存储目录"), "FILE_POOL", "设备未返回可浏览的存储目录")
	}
	st.mu.Lock()
	st.roots = roots
	st.rootsAt = time.Now()
	st.mu.Unlock()
	return append([]FileRoot(nil), roots...), nil
}

func (s *Services) ensureUnderRoots(ctx context.Context, raw string) (string, error) {
	cleaned := path.Clean(strings.TrimSpace(raw))
	if cleaned == "" || cleaned == "." || !strings.HasPrefix(cleaned, "/") {
		return "", wrapAppError(fmt.Errorf("设备路径格式错误"), "FILE_PATH", "文件路径无效")
	}
	roots, err := s.Roots(ctx)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		if cleaned == root.Path || strings.HasPrefix(cleaned, root.Path+"/") {
			return cleaned, nil
		}
	}
	return "", wrapAppError(fmt.Errorf("路径超出存储根目录"), "FILE_PATH", "文件路径不在可访问的存储目录内")
}

func validateEntryName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return wrapAppError(fmt.Errorf("名称为空或非法"), "FILE_NAME", "名称不能为空")
	}
	if strings.ContainsAny(trimmed, `/\`) || strings.ContainsRune(trimmed, 0) {
		return wrapAppError(fmt.Errorf("名称包含路径分隔符"), "FILE_NAME", "名称不能包含斜杠")
	}
	return nil
}

func joinDevicePath(dir, name string) string {
	return path.Join(strings.TrimRight(dir, "/"), name)
}

func (s *Services) withWebDAV(ctx context.Context, fn func(client *nas.Client, creds nas.WebDAVCredentials) error) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		creds, err := s.webdavCredentials(ctx)
		if err != nil {
			return err
		}
		client, _, err := s.clientForDevice()
		if err != nil {
			return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
		}
		lastErr = fn(client, creds)
		if lastErr == nil {
			return nil
		}
		if nas.IsAuthError(lastErr) && attempt == 0 {
			s.invalidateWebDAVCreds()
			continue
		}
		return lastErr
	}
	return lastErr
}

func parseMillisString(raw nas.FlexString) (int64, time.Time) {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return 0, time.Time{}
	}
	var value int64
	if _, err := fmt.Sscanf(text, "%d", &value); err != nil || value <= 0 {
		return 0, time.Time{}
	}
	if value < 1_000_000_000_000 {
		value *= 1000
	}
	return value, time.UnixMilli(value).Local()
}

func parseCountString(raw nas.FlexString) int {
	var value int
	_, _ = fmt.Sscanf(strings.TrimSpace(string(raw)), "%d", &value)
	return value
}

func fileCategory(name string, isDir bool) string {
	if isDir {
		return "folder"
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	switch ext {
	case "jpg", "jpeg", "png", "gif", "bmp", "webp", "heic", "heif", "tif", "tiff", "svg":
		return "image"
	case "mp4", "mkv", "mov", "avi", "flv", "wmv", "m4v", "ts", "m2ts", "webm", "3gp", "rmvb":
		return "video"
	case "mp3", "flac", "wav", "aac", "m4a", "ogg", "ape", "wma":
		return "audio"
	case "txt", "md", "log", "json", "xml", "yaml", "yml", "ini", "conf", "csv", "srt", "ass", "go", "js", "tsx", "jsx", "py", "html", "css":
		return "text"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx":
		return "document"
	case "zip", "rar", "7z", "tar", "gz", "bz2", "xz":
		return "archive"
	default:
		return "other"
	}
}

func ensureJSONSlice(raw json.RawMessage) []any {
	if len(raw) == 0 {
		return nil
	}
	var out []any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
