package nas

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const webdavWriteTimeout = 30 * time.Minute

type webdavProgressReader struct {
	reader   io.Reader
	total    int64
	done     int64
	last     time.Time
	progress func(done, total int64)
}

func (r *webdavProgressReader) Read(buf []byte) (int, error) {
	n, err := r.reader.Read(buf)
	r.done += int64(n)
	if r.progress != nil && n > 0 {
		now := time.Now()
		if r.done == r.total || now.Sub(r.last) >= 200*time.Millisecond {
			r.last = now
			r.progress(r.done, r.total)
		}
	}
	return n, err
}

func (c *Client) webdavWriteRequest(ctx context.Context, creds WebDAVCredentials, method, devicePath string, body io.Reader, contentLength int64, headers map[string]string) (*http.Response, error) {
	if strings.TrimSpace(creds.Username) == "" {
		return nil, errors.New("WebDAV 账号为空")
	}
	requestPath := WebDAVRequestPath(devicePath, creds.AliasRoot)
	if !strings.HasPrefix(requestPath, "/") || strings.Contains(requestPath, "://") || strings.ContainsAny(requestPath, "\r\n") {
		return nil, fmt.Errorf("WebDAV 请求路径格式错误")
	}
	_, httpClient, err := c.httpClientsForRequest()
	if err != nil {
		return nil, err
	}
	timeout := webdavWriteTimeout
	if c.timeout > timeout {
		timeout = c.timeout
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	rawURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.webdavPort)) + requestPath
	request, err := http.NewRequestWithContext(requestCtx, method, rawURL, body)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("创建 WebDAV 写请求: %w", err)
	}
	request.SetBasicAuth(creds.Username, creds.Password)
	request.Header.Set("User-Agent", c.userAgent)
	if contentLength >= 0 {
		request.ContentLength = contentLength
	}
	for k, v := range headers {
		request.Header.Set(k, v)
	}
	response, err := httpClient.Do(request)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("WebDAV %s 请求失败: %w", method, err)
	}
	response.Body = &cancelOnCloseBody{ReadCloser: response.Body, cancel: cancel}
	return response, nil
}

type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func webdavResponseError(response *http.Response, method string) error {
	if response == nil {
		return fmt.Errorf("WebDAV %s 未返回响应", method)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	_ = response.Body.Close()
	return &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
}

func webdavStatusAccepted(code int, accepted ...int) bool {
	for _, item := range accepted {
		if code == item {
			return true
		}
	}
	return false
}

// MakeWebDAVCollection 在设备上创建目录（MKCOL），目标目录已存在时视为成功。
func (c *Client) MakeWebDAVCollection(ctx context.Context, creds WebDAVCredentials, devicePath string) error {
	target := strings.TrimSuffix(devicePath, "/") + "/"
	response, err := c.webdavWriteRequest(ctx, creds, "MKCOL", target, nil, 0, map[string]string{
		"Content-Type": "application/octet-stream",
	})
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusMethodNotAllowed {
		_ = response.Body.Close()
		return nil
	}
	if !webdavStatusAccepted(response.StatusCode, http.StatusOK, http.StatusCreated, http.StatusNoContent) {
		return webdavResponseError(response, "MKCOL")
	}
	_ = response.Body.Close()
	return nil
}

// PutWebDAVFile 通过 PUT 上传本地文件到设备路径，并在读取过程中回调进度。
func (c *Client) PutWebDAVFile(ctx context.Context, creds WebDAVCredentials, devicePath, localPath string, progress func(done, total int64)) error {
	info, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("读取本地文件信息: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("上传源是目录: %s", localPath)
	}
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("打开本地文件: %w", err)
	}
	defer file.Close()
	body := &webdavProgressReader{reader: file, total: info.Size(), progress: progress}
	response, err := c.webdavWriteRequest(ctx, creds, http.MethodPut, devicePath, body, info.Size(), map[string]string{
		"Content-Type": "application/octet-stream",
	})
	if err != nil {
		return err
	}
	if !webdavStatusAccepted(response.StatusCode, http.StatusOK, http.StatusCreated, http.StatusNoContent) {
		return webdavResponseError(response, "PUT")
	}
	_ = response.Body.Close()
	return nil
}

// WebDAVRemoteFileSize 使用 HEAD 返回远端文件字节大小；不存在（404/410/451）时 found 为 false。
func (c *Client) WebDAVRemoteFileSize(ctx context.Context, creds WebDAVCredentials, devicePath string) (size int64, found bool, err error) {
	response, err := c.webdavWriteRequest(ctx, creds, http.MethodHead, devicePath, nil, -1, nil)
	if err != nil {
		return 0, false, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		if response.ContentLength >= 0 {
			return response.ContentLength, true, nil
		}
		return 0, true, nil
	}
	switch response.StatusCode {
	case http.StatusNotFound, http.StatusGone, http.StatusUnavailableForLegalReasons:
		return 0, false, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	return 0, false, &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
}

// PutWebDAVFileRange 从本地文件 offset 字节处续传上传至远端临时路径，带 Content-Range 头。
// progress 回调的 done/total 以整个文件为基准（done 包含已上传的 offset 字节）。
func (c *Client) PutWebDAVFileRange(ctx context.Context, creds WebDAVCredentials, devicePath, localPath string, offset int64, progress func(done, total int64)) error {
	info, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("读取本地文件信息: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("上传源是目录: %s", localPath)
	}
	size := info.Size()
	if offset < 0 || offset > size {
		return fmt.Errorf("上传偏移超出文件范围: offset=%d size=%d", offset, size)
	}
	remaining := size - offset
	if remaining == 0 {
		return nil
	}
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("打开本地文件: %w", err)
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return fmt.Errorf("定位本地文件偏移: %w", err)
	}
	body := &webdavProgressReader{reader: io.LimitReader(file, remaining), total: remaining, progress: func(done, _ int64) {
		if progress != nil {
			progress(offset+done, size)
		}
	}}
	endByte := size - 1
	headers := map[string]string{
		"Content-Type":  "application/octet-stream",
		"Content-Range": fmt.Sprintf("bytes %d-%d/%d", offset, endByte, size),
		"X-OC-Mtime":    strconv.FormatInt(info.ModTime().UnixMilli(), 10),
		"Last-Modified": info.ModTime().UTC().Format(http.TimeFormat),
	}
	response, err := c.webdavWriteRequest(ctx, creds, http.MethodPut, devicePath, body, remaining, headers)
	if err != nil {
		return err
	}
	if !webdavStatusAccepted(response.StatusCode, http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent, http.StatusPartialContent) {
		return webdavResponseError(response, "PUT")
	}
	_ = response.Body.Close()
	return nil
}

// MoveWebDAVPath 通过 MOVE 移动或重命名设备路径。
func (c *Client) MoveWebDAVPath(ctx context.Context, creds WebDAVCredentials, srcDevicePath, dstDevicePath string, overwrite bool) error {
	dstRequestPath := WebDAVRequestPath(dstDevicePath, creds.AliasRoot)
	destination := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.webdavPort)) + dstRequestPath
	overwriteHeader := "F"
	if overwrite {
		overwriteHeader = "T"
	}
	response, err := c.webdavWriteRequest(ctx, creds, "MOVE", srcDevicePath, nil, 0, map[string]string{
		"Destination": destination,
		"Overwrite":   overwriteHeader,
	})
	if err != nil {
		return err
	}
	if !webdavStatusAccepted(response.StatusCode, http.StatusOK, http.StatusCreated, http.StatusNoContent) {
		return webdavResponseError(response, "MOVE")
	}
	_ = response.Body.Close()
	return nil
}

// DeleteWebDAVPath 通过 DELETE 删除设备路径，目标不存在时视为成功。
func (c *Client) DeleteWebDAVPath(ctx context.Context, creds WebDAVCredentials, devicePath string) error {
	response, err := c.webdavWriteRequest(ctx, creds, http.MethodDelete, devicePath, nil, 0, nil)
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusNotFound {
		_ = response.Body.Close()
		return nil
	}
	if !webdavStatusAccepted(response.StatusCode, http.StatusOK, http.StatusNoContent) {
		return webdavResponseError(response, "DELETE")
	}
	_ = response.Body.Close()
	return nil
}

// WebDAVPathExists 使用 HEAD 判断设备路径是否存在。
// 设备对不存在的路径可能返回 404、410 或 451，均按不存在处理。
func (c *Client) WebDAVPathExists(ctx context.Context, creds WebDAVCredentials, devicePath string) (bool, error) {
	rc, _, _, err := c.OpenWebDAVStream(ctx, creds, devicePath, "", true)
	if err == nil {
		_ = rc.Close()
		return true, nil
	}
	if isHTTPStatusIn(err, http.StatusNotFound, http.StatusGone, http.StatusUnavailableForLegalReasons) {
		return false, nil
	}
	return false, err
}
