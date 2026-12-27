package app

import (
	"context"
	"fmt"
	"io"
	"mime"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"minas-go/internal/nas"
)

const maxTextPreviewBytes = 256 << 10

// FilePreview 是文件基础预览结果。
type FilePreview struct {
	Kind      string
	Name      string
	Path      string
	Text      string
	Data      []byte
	MimeType  string
	Truncated bool
}

// Preview 返回图片缩略图字节、文本内容或类型提示。
func (s *Services) Preview(ctx context.Context, filePath string) (FilePreview, error) {
	cleaned, err := s.ensureUnderRoots(ctx, filePath)
	if err != nil {
		return FilePreview{}, err
	}
	category := fileCategory(cleaned, false)
	preview := FilePreview{
		Name:     path.Base(cleaned),
		Path:     cleaned,
		MimeType: mime.TypeByExtension(strings.ToLower(path.Ext(cleaned))),
	}
	switch category {
	case "image":
		client, _, clientErr := s.clientForDevice()
		if clientErr != nil {
			return FilePreview{}, wrapAppError(clientErr, "CONFIG", "读取设备连接配置失败")
		}
		data, thumbErr := client.GetThumbnail(ctx, cleaned, nas.QualityBig)
		if thumbErr != nil {
			return FilePreview{}, wrapAppError(thumbErr, "FILE_PREVIEW", "读取图片预览失败")
		}
		preview.Kind = "image"
		preview.Data = data
		return preview, nil
	case "text":
		data, readErr := s.readWebDAVPrefix(ctx, cleaned, maxTextPreviewBytes+1)
		if readErr != nil {
			return FilePreview{}, wrapAppError(readErr, "FILE_PREVIEW", "读取文本预览失败")
		}
		truncated := len(data) > maxTextPreviewBytes
		if truncated {
			data = data[:maxTextPreviewBytes]
		}
		if !utf8.Valid(data) {
			return FilePreview{}, wrapAppError(fmt.Errorf("文本内容不是有效的 UTF-8"), "FILE_PREVIEW", "该文本文件编码不受支持")
		}
		preview.Kind = "text"
		preview.Text = string(data)
		preview.Truncated = truncated
		return preview, nil
	case "video", "audio":
		preview.Kind = "media"
		return preview, nil
	default:
		preview.Kind = "unsupported"
		return preview, nil
	}
}

func (s *Services) readWebDAVPrefix(ctx context.Context, filePath string, maxBytes int64) ([]byte, error) {
	var data []byte
	err := s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		rc, _, _, openErr := client.OpenWebDAVStream(ctx, creds, filePath, "", false)
		if openErr != nil {
			return openErr
		}
		defer rc.Close()
		buf, readErr := io.ReadAll(io.LimitReader(rc, maxBytes))
		if readErr != nil {
			return readErr
		}
		data = buf
		return nil
	})
	return data, err
}

// FileStreamURL 为文件页中的视频或音频返回本地回环流地址。
func (s *Services) FileStreamURL(ctx context.Context, entry FileEntry) (string, error) {
	cleaned, err := s.ensureUnderRoots(ctx, entry.Path)
	if err != nil {
		return "", err
	}
	modifyRaw := strconv.FormatInt(entry.ModifiedMillis, 10)
	if entry.ModifiedMillis <= 0 {
		modifyRaw = strconv.FormatInt(entry.ModifiedAt.UnixMilli(), 10)
	}
	return s.VideoStreamURL(ctx, PhotoItem{
		Path:      cleaned,
		Name:      entry.Name,
		ModifyRaw: modifyRaw,
		SizeBytes: entry.SizeBytes,
	})
}

// OpenExternalFile 用本机外部播放器打开文件页中的媒体流地址。
func (s *Services) OpenExternalFile(ctx context.Context, entry FileEntry) error {
	streamURL, err := s.FileStreamURL(ctx, entry)
	if err != nil {
		return err
	}
	if pot := findPotPlayer(); pot != "" {
		if err := startDetachedProcess(pot, streamURL); err == nil {
			return nil
		}
	}
	if err := startDetachedProcess("rundll32.exe", "url.dll,FileProtocolHandler", streamURL); err != nil {
		return wrapAppError(err, "FILE_EXTERNAL", "调用外部播放器失败，请改用下载到本地播放")
	}
	return nil
}
