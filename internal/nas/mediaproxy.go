package nas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

// MediaOpenStreamFunc 按设备完整路径打开上游媒体流，返回响应体、响应头与状态码。
// 调用方（代理）负责关闭返回的 body。
type MediaOpenStreamFunc func(ctx context.Context, devicePath, rangeHeader string, headOnly bool) (body io.ReadCloser, header http.Header, status int, err error)

// MediaResolveFunc 把代理 URL 中的不透明 ID 映射为设备文件路径。
type MediaResolveFunc func(id string) (devicePath string, ok bool)

// MediaProxy 在 127.0.0.1 随机端口提供带随机令牌前缀的本地媒体流转发。
// 播放器访问本地 HTTP URL，后端通过 mTLS 与 Basic 认证从 WebDAV 拉取并透传 Range。
type MediaProxy struct {
	openFn    MediaOpenStreamFunc
	resolveFn MediaResolveFunc
	seqOpen   *sequentialStreamOpener

	mu       sync.Mutex
	listener net.Listener
	server   *http.Server
	token    string
}

// NewMediaProxy 创建本地流代理实例，首次调用 StreamURL 或 Start 时才监听端口。
// 内部对顺序 Range 请求复用上游 WebDAV 长流，避免碎小 Range 请求周转拖慢高码率播放。
func NewMediaProxy(openFn MediaOpenStreamFunc, resolveFn MediaResolveFunc) *MediaProxy {
	seq := newSequentialStreamOpener(openFn)
	return &MediaProxy{openFn: seq.Open, resolveFn: resolveFn, seqOpen: seq}
}

// Start 启动本地回环 HTTP 服务，重复调用幂等。
func (p *MediaProxy) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.server != nil {
		return nil
	}
	tokBytes := make([]byte, 16)
	if _, err := rand.Read(tokBytes); err != nil {
		return fmt.Errorf("生成流代理令牌: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("监听本地流端口: %w", err)
	}
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); !ok || !tcpAddr.IP.IsLoopback() {
		_ = ln.Close()
		return fmt.Errorf("媒体流代理只监听回环地址")
	}
	srv := &http.Server{
		Handler:           http.HandlerFunc(p.handle),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	p.token = hex.EncodeToString(tokBytes)
	p.listener = ln
	p.server = srv
	go func() {
		_ = srv.Serve(ln)
	}()
	return nil
}

// StreamURL 返回指定 ID 对应的本地 HTTP 流地址，文件名携带扩展名便于播放器识别容器。
func (p *MediaProxy) StreamURL(id, ext string) (string, error) {
	if err := p.Start(); err != nil {
		return "", err
	}
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("媒体流 ID 为空")
	}
	ext = normalizeStreamExt(ext)
	p.mu.Lock()
	token := p.token
	addr := p.listener.Addr().String()
	p.mu.Unlock()
	return fmt.Sprintf("http://%s/%s/stream/%s/file%s", addr, token, url.PathEscape(id), ext), nil
}

// Close 关闭本地流服务并断开所有活动连接，重复调用安全。
func (p *MediaProxy) Close() error {
	p.mu.Lock()
	srv := p.server
	p.server = nil
	p.listener = nil
	p.token = ""
	p.mu.Unlock()
	if p.seqOpen != nil {
		_ = p.seqOpen.Close()
	}
	if srv == nil {
		return nil
	}
	return srv.Close()
}

func (p *MediaProxy) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p.mu.Lock()
	token := p.token
	p.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if token == "" || len(parts) < 4 || parts[0] != token || parts[1] != "stream" {
		http.NotFound(w, r)
		return
	}
	id := parts[2]
	devicePath, ok := p.resolveFn(id)
	if !ok || strings.TrimSpace(devicePath) == "" || p.openFn == nil {
		http.NotFound(w, r)
		return
	}

	rc, header, status, err := p.openFn(r.Context(), devicePath, r.Header.Get("Range"), r.Method == http.MethodHead)
	if err != nil {
		code := http.StatusBadGateway
		if status >= 400 && status <= 599 {
			code = status
		}
		http.Error(w, "媒体流读取失败", code)
		return
	}
	defer rc.Close()

	ctype := VideoMIMEType(devicePath)
	if ctype == "" {
		ctype = header.Get("Content-Type")
	}
	if ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	if cl := header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	if cr := header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	acceptRanges := header.Get("Accept-Ranges")
	if acceptRanges == "" {
		acceptRanges = "bytes"
	}
	w.Header().Set("Accept-Ranges", acceptRanges)
	if lm := header.Get("Last-Modified"); lm != "" {
		w.Header().Set("Last-Modified", lm)
	}
	if etag := header.Get("ETag"); etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.WriteHeader(status)

	if r.Method == http.MethodHead {
		return
	}
	buf := make([]byte, 128*1024)
	_, _ = io.CopyBuffer(w, rc, buf)
}

func normalizeStreamExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ".mp4"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if len(ext) < 2 || len(ext) > 8 {
		return ".mp4"
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ".mp4"
		}
	}
	return ext
}

// VideoMIMEType 按扩展名返回常见视频容器的标准 MIME。
func VideoMIMEType(filePath string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(filePath), "."))
	switch ext {
	case "mp4", "m4v":
		return "video/mp4"
	case "mov":
		return "video/quicktime"
	case "mkv":
		return "video/x-matroska"
	case "webm":
		return "video/webm"
	case "avi":
		return "video/x-msvideo"
	case "wmv":
		return "video/x-ms-wmv"
	case "flv":
		return "video/x-flv"
	case "ts", "m2ts":
		return "video/mp2t"
	case "mpg", "mpeg":
		return "video/mpeg"
	case "3gp":
		return "video/3gpp"
	default:
		return ""
	}
}
