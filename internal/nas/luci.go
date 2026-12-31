package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultTimeout 是设备请求的默认超时时间。
	DefaultTimeout  = 60 * time.Second
	defaultUA       = "minas-go/0.1"
	maxResponseSize = 16 << 20
)

type envelope struct {
	Code   int             `json:"code"`
	Result json.RawMessage `json:"result"`
	Data   json.RawMessage `json:"data"`
}

// ClientOptions 描述设备 LuCI 客户端的连接参数。
type ClientOptions struct {
	Host        string
	LuCIPort    int
	WebDAVPort  int
	CertOptions CertOptions
	Timeout     time.Duration
	UserAgent   string
}

// Client 封装设备 LuCI 与 WebDAV 的 mTLS 请求。
type Client struct {
	host       string
	port       int
	webdavPort int
	serverName string
	addresses  []LANAddress
	certs      *CertStore
	timeout    time.Duration
	userAgent  string

	mu           sync.Mutex
	httpClient   *http.Client
	webdavClient *http.Client
	pluginClient *http.Client

	statusMu   sync.Mutex
	statusSubs map[int]func(code int, path string)
	statusSeq  int
}

// NewClient 校验设备地址与证书并创建 LuCI 客户端。
func NewClient(opts ClientOptions) (*Client, error) {
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		return nil, errors.New("设备地址为空")
	}
	port := opts.LuCIPort
	if port == 0 {
		port = 443
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("LuCI 端口超出范围: %d", port)
	}
	webdavPort := opts.WebDAVPort
	if webdavPort == 0 {
		webdavPort = 5000
	}
	if webdavPort < 1 || webdavPort > 65535 {
		return nil, fmt.Errorf("WebDAV 端口超出范围: %d", webdavPort)
	}
	resolveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addresses, err := ResolveLAN(resolveCtx, host)
	if err != nil {
		return nil, err
	}
	certs, err := NewCertStore(opts.CertOptions)
	if err != nil {
		return nil, err
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" {
		userAgent = defaultUA
	}
	client := &Client{
		host:       host,
		port:       port,
		webdavPort: webdavPort,
		serverName: certs.Bundle().Info.ServerName,
		addresses:  addresses,
		certs:      certs,
		timeout:    opts.Timeout,
		userAgent:  userAgent,
	}
	client.httpClient = client.newHTTPClientWithPool(certs.Bundle(), 8, 4, 16)
	return client, nil
}

// Host 返回配置的设备局域网主机地址。
func (c *Client) Host() string { return c.host }

// WebDAVPort 返回配置的 WebDAV 端口（默认 5000）。
func (c *Client) WebDAVPort() int {
	if c.webdavPort > 0 {
		return c.webdavPort
	}
	return 5000
}

// CertificateInfo 返回当前客户端证书信息。
func (c *Client) CertificateInfo() CertInfo {
	return c.certs.Bundle().Info
}

// ResolvedAddresses 返回经过局域网校验的设备地址列表。
func (c *Client) ResolvedAddresses() []string {
	addresses := make([]string, 0, len(c.addresses))
	for _, address := range c.addresses {
		addresses = append(addresses, address.String())
	}
	return addresses
}

// Do 发送 LuCI POST 请求并解析统一响应。
func (c *Client) Do(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, path, body, out, false)
}

// DoRead 发送只读 LuCI POST 请求并在可恢复网络错误时重试一次。
func (c *Client) DoRead(ctx context.Context, path string, body, out any) error {
	return c.doRead(ctx, path, body, out)
}

func (c *Client) doRead(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, path, body, out, true)
}

func (c *Client) do(ctx context.Context, path string, body, out any, retry bool) error {
	if !strings.HasPrefix(path, "/cgi-bin/luci/") {
		return fmt.Errorf("接口路径超出设备 LuCI 范围: %s", path)
	}
	if body == nil {
		body = struct{}{}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("编码请求: %w", err)
	}
	attempts := 1
	if retry {
		attempts = 2
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		lastErr = c.doOnce(ctx, path, payload, out)
		if lastErr == nil {
			return nil
		}
		if attempt+1 >= attempts || !isRetryable(lastErr) {
			return lastErr
		}
	}
	return lastErr
}

func (c *Client) doOnce(ctx context.Context, path string, payload []byte, out any) error {
	httpClient, err := c.httpClientForRequest()
	if err != nil {
		return err
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = timeoutForPath(path)
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	requestURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.port)) + path
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, requestURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("创建请求 %s: %w", path, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", c.userAgent)
	request.Host = c.serverName
	response, err := httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("请求设备接口 %s: %w", path, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("读取设备响应 %s: %w", path, err)
	}
	if len(body) > maxResponseSize {
		return fmt.Errorf("设备响应 %s 超出大小限制", path)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("解析设备响应 %s: %w", path, err)
	}
	c.emitStatusCode(env.Code, path)
	if env.Code != 0 {
		return &APIError{Code: env.Code, Message: resultMessage(env.Result)}
	}
	if out == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("解析设备数据 %s: %w", path, err)
	}
	return nil
}

func (c *Client) httpClientsAll() (*http.Client, *http.Client, *http.Client, error) {
	changed, err := c.certs.ReloadIfChanged()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("重新加载证书: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if changed || c.httpClient == nil || c.webdavClient == nil || c.pluginClient == nil {
		for _, hc := range []*http.Client{c.httpClient, c.webdavClient, c.pluginClient} {
			if hc != nil {
				if tr, ok := hc.Transport.(*http.Transport); ok {
					tr.CloseIdleConnections()
				}
			}
		}
		bundle := c.certs.Bundle()
		// 原生 LuCI 并发由 app 层信号量限制在 3~4 路；底层连接池只负责隔离不同业务互不挤占。
		c.httpClient = c.newHTTPClientWithPool(bundle, 8, 4, 16)
		c.webdavClient = c.newHTTPClientWithPool(bundle, 16, 8, 32)
		// 内嵌 WebView2 页面（海报、JS、XHR 与 __webdav）请求量大且无原生信号量，使用独立连接池避免挤占控制面。
		c.pluginClient = c.newHTTPClientWithPool(bundle, 24, 16, 48)
	}
	return c.httpClient, c.webdavClient, c.pluginClient, nil
}

func (c *Client) httpClientsForRequest() (*http.Client, *http.Client, error) {
	httpClient, webdavClient, _, err := c.httpClientsAll()
	return httpClient, webdavClient, err
}

func (c *Client) httpClientForRequest() (*http.Client, error) {
	httpClient, _, _, err := c.httpClientsAll()
	return httpClient, err
}

func (c *Client) pluginHTTPClientForRequest() (*http.Client, error) {
	_, _, pluginClient, err := c.httpClientsAll()
	return pluginClient, err
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string, payload []byte, overrideHost bool) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	if overrideHost {
		request.Host = c.serverName
	}
	request.Header.Set("User-Agent", c.userAgent)
	return request, nil
}

func (c *Client) doBinaryOnce(ctx context.Context, path string, payload []byte, maxBytes int64, timeout time.Duration) ([]byte, string, error) {
	httpClient, err := c.httpClientForRequest()
	if err != nil {
		return nil, "", err
	}
	if timeout <= 0 {
		timeout = timeoutForPath(path)
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rawURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.port)) + path
	request, err := c.newRequest(requestCtx, http.MethodPost, rawURL, payload, true)
	if err != nil {
		return nil, "", fmt.Errorf("创建请求 %s: %w", path, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "*/*")
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("请求设备接口 %s: %w", path, err)
	}
	defer response.Body.Close()
	body, err := readLimited(response.Body, maxBytes)
	if err != nil {
		return nil, "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
	}
	return body, response.Header.Get("Content-Type"), nil
}

func (c *Client) doWebDAVGetOnce(ctx context.Context, creds WebDAVCredentials, requestPath string, maxBytes int64) ([]byte, string, int64, error) {
	_, httpClient, err := c.httpClientsForRequest()
	if err != nil {
		return nil, "", 0, err
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rawURL := "https://" + net.JoinHostPort(c.host, strconv.Itoa(c.webdavPort)) + requestPath
	request, err := c.newRequest(requestCtx, http.MethodGet, rawURL, nil, false)
	if err != nil {
		return nil, "", 0, fmt.Errorf("创建 WebDAV 请求: %w", err)
	}
	request.SetBasicAuth(creds.Username, creds.Password)
	request.Header.Set("Accept", "*/*")
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, "", 0, fmt.Errorf("请求 WebDAV: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, "", response.ContentLength, &HTTPError{StatusCode: response.StatusCode, Status: response.Status}
	}
	body, err := readLimited(response.Body, maxBytes)
	if err != nil {
		return nil, "", response.ContentLength, err
	}
	return body, response.Header.Get("Content-Type"), response.ContentLength, nil
}

func readLimited(body io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = maxResponseSize
	}
	data, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取设备响应: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("设备响应超出大小限制 %d 字节", maxBytes)
	}
	return data, nil
}

func (c *Client) newHTTPClientWithPool(bundle *CertBundle, maxConnsPerHost, maxIdleConnsPerHost, maxIdleConns int) *http.Client {
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialLAN(ctx, network, addr, c.addresses, 10*time.Second)
		},
		TLSClientConfig:     bundle.TLSConfig(),
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        maxIdleConns,
		MaxIdleConnsPerHost: maxIdleConnsPerHost,
		MaxConnsPerHost:     maxConnsPerHost,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{Transport: transport}
}

func timeoutForPath(path string) time.Duration {
	switch {
	case strings.HasSuffix(path, "/filemgr/get_pool_info"),
		strings.HasSuffix(path, "/filemgr/get_thumbnail_config"),
		strings.HasSuffix(path, "/home/get_profile"),
		strings.HasSuffix(path, "/plugincenter/get_app_list"):
		return 5 * time.Second
	case strings.HasSuffix(path, "/filemgr/get_thumbnail"):
		return 20 * time.Second
	case strings.HasSuffix(path, "/usermanager/user_list"):
		return 15 * time.Second
	default:
		return DefaultTimeout
	}
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return !opErr.Timeout()
	}
	return false
}
