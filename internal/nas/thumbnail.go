package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const maxThumbnailResponseBytes = 64 << 20

// 缩略图质量档位与设备 filemgr/get_thumbnail 的 size 参数一致。
const (
	QualitySmall   = "small"
	QualityMedium  = "medium"
	QualityBig     = "big"
	QualityPreview = "preview"
)

var videoExtensions = map[string]bool{
	"mp4": true, "mkv": true, "mov": true, "avi": true, "wmv": true,
	"flv": true, "webm": true, "m4v": true, "ts": true, "m2ts": true,
	"mpg": true, "mpeg": true, "3gp": true,
}

// IsVideoPath 按扩展名判断路径是否为视频文件。
func IsVideoPath(path string) bool {
	index := strings.LastIndexByte(path, '.')
	if index < 0 || index == len(path)-1 {
		return false
	}
	return videoExtensions[strings.ToLower(path[index+1:])]
}

// GetThumbnail 获取设备生成的图片或视频缩略图字节。
// 设备成功时直接返回图片二进制，失败时返回带 code 的 JSON 对象。
func (c *Client) GetThumbnail(ctx context.Context, path, quality string) ([]byte, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("缩略图路径为空")
	}
	quality = strings.TrimSpace(quality)
	if quality == "" {
		quality = QualityMedium
	}
	switch quality {
	case QualitySmall, QualityMedium, QualityBig, QualityPreview:
	default:
		return nil, fmt.Errorf("不支持的缩略图档位: %s", quality)
	}
	payload, err := json.Marshal(struct {
		Path string `json:"path"`
		Size string `json:"size"`
	}{Path: path, Size: quality})
	if err != nil {
		return nil, fmt.Errorf("编码缩略图请求: %w", err)
	}
	const attempts = 2
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		timeout := 20 * time.Second
		if IsVideoPath(path) {
			timeout = 30 * time.Second
		}
		data, contentType, callErr := c.doBinaryOnce(ctx, "/cgi-bin/luci/filemgr/get_thumbnail", payload, maxThumbnailResponseBytes, timeout)
		if callErr != nil {
			lastErr = fmt.Errorf("获取缩略图: %w", callErr)
			if !isRetryable(callErr) {
				return nil, lastErr
			}
			continue
		}
		kind := SniffImageKind(data)
		if kind != "" {
			return data, nil
		}
		bizErr := thumbnailBusinessError(data, contentType)
		lastErr = bizErr
		return nil, lastErr
	}
	return nil, lastErr
}

func thumbnailBusinessError(data []byte, contentType string) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var body struct {
			Code    *int            `json:"code"`
			Result  json.RawMessage `json:"result"`
			Message string          `json:"message"`
			Msg     string          `json:"msg"`
		}
		if err := json.Unmarshal(trimmed, &body); err == nil {
			msg := body.Message
			if msg == "" {
				msg = body.Msg
			}
			if msg == "" {
				msg = resultMessage(body.Result)
			}
			if body.Code != nil && *body.Code != 0 {
				return &APIError{Code: *body.Code, Message: msg}
			}
			return fmt.Errorf("缩略图接口返回了 JSON 内容（Content-Type=%s）", strings.TrimSpace(contentType))
		}
	}
	return fmt.Errorf("缩略图响应格式不支持（Content-Type=%s，%d 字节）", contentType, len(data))
}

// SniffImageKind 按文件头识别浏览器与 Go 标准库可直接解码的图片格式。
func SniffImageKind(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	if data[0] == 0xFF && data[1] == 0xD8 {
		return "jpeg"
	}
	if data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		return "png"
	}
	if data[0] == 'G' && data[1] == 'I' && data[2] == 'F' {
		return "gif"
	}
	if data[0] == 'B' && data[1] == 'M' {
		return "bmp"
	}
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	return ""
}
