package nas

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// DownloadWebDAVFileProgress 把设备文件流式下载到本地，支持基于 .part 文件的 Range 续传与进度回调。
// 下载成功时把 .part 原子重命名为目标文件；失败或取消时保留 .part 供重试续传（取消由调用方清理）。
func (c *Client) DownloadWebDAVFileProgress(ctx context.Context, creds WebDAVCredentials, devicePath, destFile string, expectedSize int64, progress func(done, total int64)) error {
	if destFile == "" {
		return errors.New("下载目标路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(destFile), 0o755); err != nil {
		return fmt.Errorf("创建下载目录: %w", err)
	}
	partFile := destFile + ".part"
	existing := int64(0)
	if info, err := os.Stat(partFile); err == nil && !info.IsDir() {
		existing = info.Size()
		if expectedSize > 0 && existing >= expectedSize {
			if existing == expectedSize {
				_ = os.Remove(destFile)
				if renameErr := os.Rename(partFile, destFile); renameErr == nil {
					if progress != nil {
						progress(existing, existing)
					}
					return nil
				}
			}
			existing = 0
			_ = os.Remove(partFile)
		}
	}
	rangeHeader := ""
	if existing > 0 {
		rangeHeader = fmt.Sprintf("bytes=%d-", existing)
	}
	rc, header, status, err := c.OpenWebDAVStream(ctx, creds, devicePath, rangeHeader, false)
	if err != nil {
		return fmt.Errorf("打开 WebDAV 下载流: %w", err)
	}
	defer rc.Close()
	if rangeHeader != "" && status == http.StatusOK {
		existing = 0
	}
	flags := os.O_CREATE | os.O_WRONLY
	if existing > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	out, err := os.OpenFile(partFile, flags, 0o644)
	if err != nil {
		return fmt.Errorf("创建下载临时文件: %w", err)
	}
	total := expectedSize
	if total <= 0 {
		if cl := header.Get("Content-Length"); cl != "" {
			var parsed int64
			_, _ = fmt.Sscanf(cl, "%d", &parsed)
			if parsed > 0 {
				total = existing + parsed
			}
		}
	}
	written := existing
	last := time.Time{}
	buf := make([]byte, 128<<10)
	for {
		n, readErr := rc.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				_ = out.Close()
				return fmt.Errorf("写入下载文件: %w", writeErr)
			}
			written += int64(n)
			if progress != nil {
				now := time.Now()
				if now.Sub(last) >= 200*time.Millisecond || (total > 0 && written >= total) {
					last = now
					progress(written, total)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = out.Close()
			return fmt.Errorf("读取下载流: %w", readErr)
		}
	}
	if closeErr := out.Close(); closeErr != nil {
		return fmt.Errorf("关闭下载文件: %w", closeErr)
	}
	if expectedSize > 0 && written != expectedSize {
		return fmt.Errorf("下载文件大小不一致：收到 %d 字节，预期 %d 字节", written, expectedSize)
	}
	if progress != nil {
		progress(written, written)
	}
	_ = os.Remove(destFile)
	if renameErr := os.Rename(partFile, destFile); renameErr != nil {
		return fmt.Errorf("保存下载文件: %w", renameErr)
	}
	return nil
}
