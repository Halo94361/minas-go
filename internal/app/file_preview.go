package app

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"mime"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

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
		text, truncated, sliceErr := decodeTextPreviewPrefix(data, maxTextPreviewBytes)
		if sliceErr != nil {
			return FilePreview{}, wrapAppError(sliceErr, "FILE_PREVIEW", "文本编码不受支持（支持 UTF-8、UTF-16、GBK）")
		}
		preview.Kind = "text"
		preview.Text = text
		preview.Truncated = truncated
		return preview, nil
	case "document":
		preview.Kind = "document"
		return preview, nil
	case "video", "audio":
		preview.Kind = "media"
		return preview, nil
	default:
		preview.Kind = "unsupported"
		return preview, nil
	}
}

// OriginalImage 返回文件图片查看器使用的原图字节。
// HEIC/AVIF 等桌面端难以直接解码的格式走设备 preview 档转码图，其余优先读取 WebDAV 原图。
func (s *Services) OriginalImage(ctx context.Context, filePath string, sizeBytes uint64) ([]byte, error) {
	cleaned, err := s.ensureUnderRoots(ctx, filePath)
	if err != nil {
		return nil, err
	}
	if fileCategory(cleaned, false) != "image" {
		return nil, wrapAppError(fmt.Errorf("非图片文件不支持原图预览: %s", path.Base(cleaned)), "FILE_PREVIEW", "该文件不是图片")
	}
	data, err := s.OriginalPreview(ctx, PhotoItem{
		Name: path.Base(cleaned), Path: cleaned, SizeBytes: sizeBytes,
	})
	if err != nil {
		return nil, wrapAppError(err, "FILE_PREVIEW", "读取原图失败")
	}
	return data, nil
}

type textByteOrder uint8

const (
	textOrderUTF8 textByteOrder = iota
	textOrderLE
	textOrderBE
)

// decodeTextPreviewPrefix 截取前 maxBytes 原始字节并解码为合法 UTF-8 字符串。
// 支持 UTF-8（含 BOM）、UTF-16 LE/BE（含 BOM，或按交替 NUL 特征识别无 BOM 文本）与 GBK/GB18030；
// 截断对齐到完整字符边界，并清除 NUL 等控制字符——DirectWrite 对密集 NUL 文本逐行布局会耗时上百毫秒。
func decodeTextPreviewPrefix(data []byte, maxBytes int) (string, bool, error) {
	order, bomLen := detectTextByteOrder(data)
	bomEnd := min(bomLen, len(data))
	payload := data[bomEnd:]
	truncated := len(data) > maxBytes
	if truncated {
		limit := maxBytes - bomLen
		if limit < 0 {
			limit = 0
		}
		payload = payload[:min(len(payload), limit)]
	}

	if order == textOrderUTF8 {
		utf8Data := payload
		for cut := 0; cut < 3 && truncated && len(utf8Data) > 0 && !utf8.Valid(utf8Data); cut++ {
			utf8Data = utf8Data[:len(utf8Data)-1]
		}
		if utf8.Valid(utf8Data) {
			return sanitizePreviewText(string(utf8Data)), truncated, nil
		}
		// 非 UTF-8 文本按简体中文 Windows 常见的 GBK/GB18030 尝试解码。
		s, gbkErr := decodeGB18030Prefix(payload)
		if gbkErr != nil {
			return "", false, gbkErr
		}
		return s, truncated, nil
	}

	payload = payload[:len(payload)&^1]
	u := make([]uint16, len(payload)/2)
	for i := range u {
		if order == textOrderLE {
			u[i] = binary.LittleEndian.Uint16(payload[i*2:])
		} else {
			u[i] = binary.BigEndian.Uint16(payload[i*2:])
		}
	}
	if truncated && len(u) > 0 && u[len(u)-1] >= 0xD800 && u[len(u)-1] <= 0xDBFF {
		u = u[:len(u)-1]
	}
	return sanitizePreviewText(string(utf16.Decode(u))), truncated, nil
}

func decodeGB18030Prefix(payload []byte) (string, error) {
	// GBK 双字节最多展开为 3 个 UTF-8 字节，2 倍容量足够容纳。
	dst := make([]byte, len(payload)*2+16)
	nDst, _, err := simplifiedchinese.GB18030.NewDecoder().Transform(dst, payload, false)
	if err != nil && err != transform.ErrShortSrc {
		return "", fmt.Errorf("GBK/GB18030 解码失败: %w", err)
	}
	s := string(dst[:nDst])
	// 解码器对非法字节序列产出 U+FFFD；出现即说明不是有效 GBK 文本（如二进制文件误判为文本）。
	if strings.ContainsRune(s, utf8.RuneError) {
		return "", fmt.Errorf("内容不是有效的 GBK/GB18030 文本")
	}
	return sanitizePreviewText(s), nil
}

func sanitizePreviewText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return -1
		}
		if r == 0x7f {
			return -1
		}
		return r
	}, s)
}

func detectTextByteOrder(data []byte) (textByteOrder, int) {
	if len(data) >= 2 {
		if data[0] == 0xFF && data[1] == 0xFE {
			return textOrderLE, 2
		}
		if data[0] == 0xFE && data[1] == 0xFF {
			return textOrderBE, 2
		}
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return textOrderUTF8, 3
	}
	n := min(len(data), 4096) &^ 1
	pairs := n / 2
	if pairs < 2 {
		return textOrderUTF8, 0
	}
	var evenZeros, oddZeros int
	for i := 0; i < n; i += 2 {
		if data[i] == 0 {
			evenZeros++
		}
		if data[i+1] == 0 {
			oddZeros++
		}
	}
	if oddZeros*5 >= pairs && oddZeros > evenZeros*2+2 {
		return textOrderLE, 0
	}
	if evenZeros*5 >= pairs && evenZeros > oddZeros*2+2 {
		return textOrderBE, 0
	}
	return textOrderUTF8, 0
}

func (s *Services) readWebDAVPrefix(ctx context.Context, filePath string, maxBytes int64) ([]byte, error) {
	var data []byte
	rangeHeader := fmt.Sprintf("bytes=0-%d", maxBytes-1)
	err := s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		rc, _, _, openErr := client.OpenWebDAVStream(ctx, creds, filePath, rangeHeader, false)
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
			s.recordOpenHistoryAsync(entry.Path)
			return nil
		}
	}
	if err := startDetachedProcess("rundll32.exe", "url.dll,FileProtocolHandler", streamURL); err != nil {
		return wrapAppError(err, "FILE_EXTERNAL", "调用外部播放器失败，请改用下载到本地播放")
	}
	s.recordOpenHistoryAsync(entry.Path)
	return nil
}

func (s *Services) recordOpenHistoryAsync(filePath string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client, _, err := s.clientForDevice()
		if err != nil {
			return
		}
		_ = client.AddOpenHistory(ctx, filePath)
	}()
}
