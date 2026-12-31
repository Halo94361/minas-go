package app

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"minas-go/internal/nas"
)

// OpenWithSystemApp 把远端文档或音频下载到本地预览缓存（复用同大小缓存）后，用系统默认程序打开。
func (s *Services) OpenWithSystemApp(ctx context.Context, entry FileEntry) error {
	if entry.IsDir {
		return wrapAppError(fmt.Errorf("目标是文件夹"), "FILE_OPEN_SYSTEM", "文件夹请直接打开目录，不能用系统程序打开文件")
	}
	cleaned, err := s.ensureUnderRoots(ctx, entry.Path)
	if err != nil {
		return err
	}
	name := entry.Name
	if strings.TrimSpace(name) == "" {
		name = path.Base(cleaned)
	}
	safeName := sanitizeLocalDownloadSegment(name)
	sum := md5.Sum([]byte(cleaned))
	dir := filepath.Join(s.dataRoot(), "cache", "preview", hex.EncodeToString(sum[:8]))
	dest := filepath.Join(dir, safeName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return wrapAppError(err, "FILE_OPEN_SYSTEM", "创建本地预览缓存目录失败")
	}

	expected := int64(entry.SizeBytes)
	needDownload := true
	if info, statErr := os.Stat(dest); statErr == nil && !info.IsDir() {
		if expected <= 0 || info.Size() == expected {
			needDownload = false
		}
	}
	if needDownload {
		downloader := s.filePreviewDownloader
		if downloader == nil {
			downloader = func(dctx context.Context, devicePath, destPath string, size int64) error {
				return s.withWebDAV(dctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
					return client.DownloadWebDAVFileProgress(dctx, creds, devicePath, destPath, size, nil)
				})
			}
		}
		if err := downloader(ctx, cleaned, dest, expected); err != nil {
			return wrapAppError(err, "FILE_OPEN_SYSTEM", "下载本地预览副本失败")
		}
	}

	opener := s.systemFileOpener
	if opener == nil {
		opener = func(localPath string) error {
			return startDetachedProcess("rundll32.exe", "url.dll,FileProtocolHandler", localPath)
		}
	}
	if err := opener(dest); err != nil {
		return wrapAppError(err, "FILE_OPEN_SYSTEM", "调用系统默认程序打开失败，请下载文件后打开")
	}
	s.recordOpenHistoryAsync(cleaned)
	return nil
}
