package nas

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// WebDAVGet 使用 mTLS 与 Basic 认证读取 WebDAV 资源。
// requestPath 为以 / 开头的已转义路径，返回值依次为字节、Content-Type 与 Content-Length。
func (c *Client) WebDAVGet(ctx context.Context, creds WebDAVCredentials, requestPath string, maxBytes int64) ([]byte, string, int64, error) {
	if strings.TrimSpace(creds.Username) == "" {
		return nil, "", 0, errors.New("WebDAV 账号为空")
	}
	if !strings.HasPrefix(requestPath, "/") || strings.Contains(requestPath, "://") || strings.ContainsAny(requestPath, "\r\n") {
		return nil, "", 0, fmt.Errorf("WebDAV 请求路径格式错误")
	}
	attempts := 2
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, "", 0, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		data, contentType, contentLength, err := c.doWebDAVGetOnce(ctx, creds, requestPath, maxBytes)
		if err == nil {
			return data, contentType, contentLength, nil
		}
		lastErr = err
		if !isRetryable(err) {
			return nil, "", 0, err
		}
	}
	return nil, "", 0, lastErr
}

// EncodeWebDAVPath 按路径段转义设备路径，保留斜杠分隔符。
func EncodeWebDAVPath(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// WebDAVRequestPath 把设备完整路径转换为 WebDAV 请求路径。
// 设备照片路径以 alias_root（如 /home/u<uid>）开头时去掉该前缀。
func WebDAVRequestPath(devicePath, aliasRoot string) string {
	aliasRoot = strings.TrimRight(strings.TrimSpace(aliasRoot), "/")
	p := devicePath
	if aliasRoot != "" && aliasRoot != "/" && strings.HasPrefix(p, aliasRoot+"/") {
		p = p[len(aliasRoot):]
	}
	return EncodeWebDAVPath(p)
}

func webdavCandidatePaths(devicePath, aliasRoot string) []string {
	primary := WebDAVRequestPath(devicePath, aliasRoot)
	full := EncodeWebDAVPath(devicePath)
	if primary == full {
		return []string{primary}
	}
	return []string{primary, full}
}

func isHTTPStatusIn(err error, codes ...int) bool {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	for _, code := range codes {
		if httpErr.StatusCode == code {
			return true
		}
	}
	return false
}

// GetWebDAVFile 按设备完整路径读取 WebDAV 文件，路径前缀不匹配时自动回退。
func (c *Client) GetWebDAVFile(ctx context.Context, creds WebDAVCredentials, devicePath string, maxBytes int64) ([]byte, error) {
	candidates := webdavCandidatePaths(devicePath, creds.AliasRoot)
	var lastErr error
	for i, requestPath := range candidates {
		data, _, _, err := c.WebDAVGet(ctx, creds, requestPath, maxBytes)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if !(isHTTPStatusIn(err, 404, 451) && i+1 < len(candidates)) {
			return nil, err
		}
	}
	return nil, lastErr
}

// OpenWebDAVStream 打开一个支持 HTTP Range 的 WebDAV 读取流。
// 调用方负责关闭返回的 ReadCloser；header 为上游响应头副本，status 为 200 或 206。
func (c *Client) OpenWebDAVStream(ctx context.Context, creds WebDAVCredentials, devicePath, rangeHeader string, headOnly bool) (body io.ReadCloser, header http.Header, status int, err error) {
	candidates := webdavCandidatePaths(devicePath, creds.AliasRoot)
	var lastErr error
	for i, requestPath := range candidates {
		rc, h, code, openErr := c.openWebDAVStreamOnce(ctx, creds, requestPath, rangeHeader, headOnly)
		if openErr == nil {
			return rc, h, code, nil
		}
		lastErr = openErr
		if !(isHTTPStatusIn(openErr, 404, 451) && i+1 < len(candidates)) {
			return nil, nil, 0, lastErr
		}
	}
	return nil, nil, 0, lastErr
}

func (c *Client) openWebDAVStreamOnce(ctx context.Context, creds WebDAVCredentials, requestPath, rangeHeader string, headOnly bool) (io.ReadCloser, http.Header, int, error) {
	_, httpClient, err := c.httpClientsForRequest()
	if err != nil {
		return nil, nil, 0, err
	}
	method := http.MethodGet
	if headOnly {
		method = http.MethodHead
	}
	rawURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.webdavPort)) + requestPath
	request, err := c.newRequest(ctx, method, rawURL, nil, false)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("创建 WebDAV 流请求: %w", err)
	}
	request.SetBasicAuth(creds.Username, creds.Password)
	request.Header.Set("Accept", "*/*")
	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("请求 WebDAV 流: %w", err)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		_ = response.Body.Close()
		return nil, nil, 0, &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
	}
	return response.Body, response.Header.Clone(), response.StatusCode, nil
}

// DownloadWebDAVFile 按设备完整路径流式下载文件到本地，先写临时文件再重命名并校验大小。
func (c *Client) DownloadWebDAVFile(ctx context.Context, creds WebDAVCredentials, devicePath, destFile string, expectedSize int64) error {
	if strings.TrimSpace(destFile) == "" {
		return errors.New("下载目标路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(destFile), 0o755); err != nil {
		return fmt.Errorf("创建下载目录: %w", err)
	}
	candidates := webdavCandidatePaths(devicePath, creds.AliasRoot)
	var lastErr error
	for i, requestPath := range candidates {
		err := c.downloadWebDAVOnce(ctx, creds, requestPath, destFile, expectedSize)
		if err == nil {
			return nil
		}
		lastErr = err
		if !(isHTTPStatusIn(err, 404, 451) && i+1 < len(candidates)) {
			return err
		}
	}
	return lastErr
}

func (c *Client) downloadWebDAVOnce(ctx context.Context, creds WebDAVCredentials, requestPath, destFile string, expectedSize int64) error {
	_, httpClient, err := c.httpClientsForRequest()
	if err != nil {
		return err
	}
	timeout := 5 * time.Minute
	if c.timeout > timeout {
		timeout = c.timeout
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rawURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.webdavPort)) + requestPath
	request, err := c.newRequest(requestCtx, http.MethodGet, rawURL, nil, false)
	if err != nil {
		return fmt.Errorf("创建 WebDAV 下载请求: %w", err)
	}
	request.SetBasicAuth(creds.Username, creds.Password)
	response, err := httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("WebDAV 下载请求失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
	}
	tmpFile := destFile + ".part"
	out, err := os.Create(tmpFile)
	if err != nil {
		return fmt.Errorf("创建临时下载文件: %w", err)
	}
	written, copyErr := io.Copy(out, response.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpFile)
		if copyErr != nil {
			return fmt.Errorf("写入下载文件: %w", copyErr)
		}
		return fmt.Errorf("关闭下载文件: %w", closeErr)
	}
	if expectedSize > 0 && written != expectedSize {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("下载文件大小不一致：收到 %d 字节，预期 %d 字节", written, expectedSize)
	}
	_ = os.Remove(destFile)
	if err := os.Rename(tmpFile, destFile); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("保存下载文件: %w", err)
	}
	return nil
}
