package nas

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 内嵌 Web 宿主承载的页面类型。
const (
	PluginKindWall     = "wall"
	PluginKindXunlei   = "xunlei"
	PluginKindBaiduPan = "baidupan"
)

// PluginAppEntry 是 plugincenter/get_app_list 返回的应用条目摘要。
type PluginAppEntry struct {
	Name      string `json:"name"`
	Plugin    string `json:"plugin"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Installed bool   `json:"installed"`
}

// ListPluginApps 读取设备插件/内置应用列表。
func (c *Client) ListPluginApps(ctx context.Context) ([]PluginAppEntry, error) {
	var resp struct {
		App []PluginAppEntry `json:"app"`
	}
	if err := c.DoRead(ctx, "/cgi-bin/luci/plugincenter/get_app_list", map[string]any{"widget_only": false}, &resp); err != nil {
		return nil, fmt.Errorf("读取设备应用列表: %w", err)
	}
	return resp.App, nil
}

// FindPluginApp 按页面类型查找设备应用条目并返回原始页面地址（主机名为 localhost）。
func (c *Client) FindPluginApp(ctx context.Context, kind string) (PluginAppEntry, error) {
	apps, err := c.ListPluginApps(ctx)
	if err != nil {
		return PluginAppEntry{}, err
	}
	for _, entry := range apps {
		if matchPluginKind(entry, kind) {
			if !entry.Installed {
				return PluginAppEntry{}, fmt.Errorf("设备上的插件「%s」尚未安装", entry.Name)
			}
			if strings.TrimSpace(entry.URL) == "" {
				return PluginAppEntry{}, fmt.Errorf("插件「%s」未返回页面地址", entry.Name)
			}
			return entry, nil
		}
	}
	return PluginAppEntry{}, fmt.Errorf("设备应用列表中未找到 %s 对应的页面条目", kind)
}

func matchPluginKind(entry PluginAppEntry, kind string) bool {
	u := strings.ToLower(entry.URL)
	switch kind {
	case PluginKindWall:
		return entry.Plugin == "mediacenter" || strings.Contains(u, "/mediacenter/") || entry.Name == "影视"
	case PluginKindXunlei:
		return entry.Plugin == "xunlei" || strings.Contains(u, "/xunlei/") || entry.Name == "迅雷"
	case PluginKindBaiduPan:
		return entry.Plugin == "baidupan" || strings.Contains(u, "/baidupan/") || strings.Contains(entry.Name, "百度网盘")
	default:
		return false
	}
}

// PluginBridgeRequest 是从页面 shim 发到本地代理的桥接请求。
type PluginBridgeRequest struct {
	Source  string         `json:"-"`                 // 根据 Referer 路径推导的页面来源，供来源白名单校验
	Channel string         `json:"channel,omitempty"` // hs（hs_callHandler 回调）或 micro/message（宿主异步推送）
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

type pluginTokenSource struct {
	mu     sync.Mutex
	client *Client
	token  string
}

func (t *pluginTokenSource) Token(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" {
		return t.token, nil
	}
	return t.fetchLocked(ctx)
}

func (t *pluginTokenSource) Refresh(ctx context.Context, old string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && t.token != old {
		return t.token, nil
	}
	t.token = ""
	return t.fetchLocked(ctx)
}

func (t *pluginTokenSource) fetchLocked(ctx context.Context) (string, error) {
	var res struct {
		Token string `json:"token"`
	}
	if err := t.client.DoRead(ctx, "/cgi-bin/luci/plugincenter/get_access_token", map[string]any{}, &res); err != nil {
		return "", fmt.Errorf("获取插件 token: %w", err)
	}
	if strings.TrimSpace(res.Token) == "" {
		return "", errors.New("设备未返回插件 token")
	}
	t.token = strings.TrimSpace(res.Token)
	return t.token, nil
}

// PluginProxyOptions 配置插件页面本地反向代理。
type PluginProxyOptions struct {
	// Prefix 为本地 URL 的随机路径前缀；留空时自动生成。所有设备请求都要求在路径前缀下。
	Prefix string
	// BridgeHandler 处理页面桥接方法；为 nil 时返回通用默认回包。
	BridgeHandler func(ctx context.Context, req PluginBridgeRequest) (any, error)
}

// PluginProxy 监听本机回环地址，终结设备 mTLS、注入/刷新插件 token 并注入页面桥接 shim。
type PluginProxy struct {
	client *Client
	prefix string
	bridge func(ctx context.Context, req PluginBridgeRequest) (any, error)
	tokens *pluginTokenSource

	mu       sync.Mutex
	listener net.Listener
	server   *http.Server
	baseURL  string
}

// NewPluginProxy 创建本地反向代理（尚未监听端口；调用 Start 或直接用 ServeHTTP 测试）。
func (c *Client) NewPluginProxy(opts PluginProxyOptions) *PluginProxy {
	prefix := strings.TrimSpace(opts.Prefix)
	if prefix == "" {
		var b [8]byte
		_, _ = rand.Read(b[:])
		prefix = "p_" + hex.EncodeToString(b[:])
	}
	prefix = "/" + strings.Trim(prefix, "/")
	return &PluginProxy{
		client: c,
		prefix: prefix,
		bridge: opts.BridgeHandler,
		tokens: &pluginTokenSource{client: c},
	}
}

// Prefix 返回当前代理的路径前缀（形如 /p_abcd1234）。
func (p *PluginProxy) Prefix() string { return p.prefix }

// Token 返回当前缓存或新获取的插件 token，供页面桥接 cgiToken 回包使用。
func (p *PluginProxy) Token(ctx context.Context) (string, error) {
	return p.tokens.Token(ctx)
}

// Start 在本机回环随机端口启动代理，返回带前缀的基地址（形如 http://127.0.0.1:port/p_xxx）；重复调用幂等。
func (p *PluginProxy) Start() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.baseURL != "" {
		return p.baseURL, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("监听本地插件代理端口失败: %w", err)
	}
	p.listener = ln
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 15 * time.Second}
	p.baseURL = "http://" + ln.Addr().String() + p.prefix
	go func() {
		_ = p.server.Serve(ln)
	}()
	return p.baseURL, nil
}

// Close 停止本地代理监听（页面内嵌视图销毁由 UI 负责）。
func (p *PluginProxy) Close(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.server == nil {
		return nil
	}
	err := p.server.Shutdown(ctx)
	p.server = nil
	p.listener = nil
	p.baseURL = ""
	return err
}

// PageURL 返回指定类型页面在本地代理下的完整加载地址（保留设备原始路径、查询与 hash 路由）。
func (p *PluginProxy) PageURL(ctx context.Context, kind string) (string, error) {
	entry, err := p.client.FindPluginApp(ctx, kind)
	if err != nil {
		return "", err
	}
	return p.LocalURLFor(entry.URL)
}

// LocalURLFor 把设备页面 URL 映射为本地代理地址；代理未 Start 时返回错误。
func (p *PluginProxy) LocalURLFor(deviceURL string) (string, error) {
	p.mu.Lock()
	base := p.baseURL
	p.mu.Unlock()
	if base == "" {
		return "", errors.New("插件本地代理尚未启动")
	}
	u, err := url.Parse(strings.TrimSpace(deviceURL))
	if err != nil || !strings.HasPrefix(u.Path, "/") {
		return "", fmt.Errorf("设备页面地址格式错误: %q", deviceURL)
	}
	out := base + u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		out += "#" + u.Fragment
	}
	return out, nil
}

func (p *PluginProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, p.prefix+"/") && r.URL.Path != p.prefix {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, p.prefix)
	if rest == "" {
		rest = "/"
	}

	switch rest {
	case "/__minas/shim.js":
		p.serveShim(w, r)
		return
	case "/__minas/bridge":
		p.serveBridge(w, r)
		return
	}
	if rest == "/__webdav" || strings.HasPrefix(rest, "/__webdav/") {
		p.serveWebDAV(w, r)
		return
	}
	if !allowedPluginUpstreamPath(rest) {
		http.NotFound(w, r)
		return
	}

	httpClient, err := p.client.pluginHTTPClientForRequest()
	if err != nil {
		http.Error(w, "设备连接未就绪: "+err.Error(), http.StatusBadGateway)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, "读取请求体失败: "+err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	token, err := p.tokens.Token(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := p.forward(ctx, httpClient, r, rest, body, token)
		if err != nil {
			http.Error(w, "请求设备页面失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && attempt == 0 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			next, refreshErr := p.tokens.Refresh(ctx, token)
			if refreshErr == nil {
				token = next
				continue
			}
		}
		p.writeResponse(w, r, resp)
		return
	}
	http.Error(w, "设备鉴权失败", http.StatusBadGateway)
}

func allowedPluginUpstreamPath(rest string) bool {
	for _, prefix := range []string{"/plugin/", "/mediacenter/", "/cgi-bin/", "/image/", "/static/"} {
		if strings.HasPrefix(rest, prefix) {
			return true
		}
	}
	return false
}

func (p *PluginProxy) forward(ctx context.Context, httpClient *http.Client, in *http.Request, rest string, body []byte, token string) (*http.Response, error) {
	port := p.client.port
	if port == 0 {
		port = 443
	}
	upstream := "https://" + net.JoinHostPort(p.client.host, strconv.Itoa(port)) + rest
	if in.URL.RawQuery != "" {
		upstream += "?" + in.URL.RawQuery
	}
	req, err := http.NewRequestWithContext(ctx, in.Method, upstream, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for key, values := range in.Header {
		if isPluginHopHeader(key) || strings.EqualFold(key, "Host") || strings.EqualFold(key, "Cookie") ||
			strings.EqualFold(key, "Authorization") || strings.EqualFold(key, "Accept-Encoding") ||
			strings.EqualFold(key, "Origin") || strings.EqualFold(key, "Referer") || strings.EqualFold(key, "Content-Length") {
			continue
		}
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Host = p.client.serverName
	if p.client.userAgent != "" {
		req.Header.Set("User-Agent", p.client.userAgent)
	}
	if ct := in.Header.Get("Content-Type"); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if strings.HasPrefix(rest, "/plugin/") || strings.HasPrefix(rest, "/mediacenter/") || strings.HasPrefix(rest, "/cgi-bin/") {
		req.Header.Set("Authorization", token)
		req.Header.Set("Cookie", "token="+token)
	}
	return httpClient.Do(req)
}

func (p *PluginProxy) writeResponse(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	defer resp.Body.Close()
	contentType := resp.Header.Get("Content-Type")
	isHTML := strings.Contains(strings.ToLower(contentType), "text/html")
	for key, values := range resp.Header {
		if isPluginHopHeader(key) || strings.EqualFold(key, "Content-Length") || strings.EqualFold(key, "Content-Encoding") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if isHTML {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			http.Error(w, "读取页面内容失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		sourceKind := pluginSourceFromPath(r.URL.Path)
		pageHTML := string(data)
		if sourceKind == PluginKindBaiduPan {
			pageHTML = injectBaiduRemRootFix(pageHTML)
		}
		scriptSrc := p.prefix + "/__minas/shim.js"
		if sourceKind != "" {
			scriptSrc += "?kind=" + sourceKind
		}
		html := injectPluginShim(pageHTML, scriptSrc)
		w.Header().Set("Content-Length", strconv.Itoa(len(html)))
		w.WriteHeader(resp.StatusCode)
		_, _ = io.WriteString(w, html)
		return
	}
	if resp.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (p *PluginProxy) serveShim(w http.ResponseWriter, r *http.Request) {
	token, err := p.tokens.Token(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	kind := r.URL.Query().Get("kind")
	isPlugin := kind == PluginKindXunlei || kind == PluginKindBaiduPan
	shim := fmt.Sprintf(pluginShimTemplate, strconv.Quote(p.prefix), strconv.Quote(token), strconv.Quote(p.prefix+"/__minas/bridge"), isPlugin, strconv.Quote(kind), strconv.Quote(strconv.Itoa(p.client.WebDAVPort())))
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, shim)
}

func (p *PluginProxy) serveBridge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = io.WriteString(w, `{"code":-1,"msg":"bridge only accepts POST"}`)
		return
	}
	var req PluginBridgeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": -1, "msg": "桥接请求 JSON 解析失败: " + err.Error()})
		return
	}
	req.Source = pluginSourceFromReferer(r.Header.Get("Referer"))
	payload := defaultPluginBridgePayload(req)
	if p.bridge != nil {
		result, err := p.bridge(r.Context(), req)
		if err != nil {
			payload = map[string]any{"code": -1, "cmd": bridgeCmdName(req), "msg": err.Error()}
		} else if result != nil {
			payload = result
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func bridgeCmdName(req PluginBridgeRequest) string {
	if v, ok := req.Params["cmd"].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return req.Method
}

func defaultPluginBridgePayload(req PluginBridgeRequest) any {
	return map[string]any{"code": 0, "cmd": bridgeCmdName(req)}
}

// pluginSourceFromReferer 从页面 Referer 路径推导页面来源，用于桥接方法白名单校验。
func pluginSourceFromReferer(referer string) string {
	if strings.TrimSpace(referer) == "" {
		return ""
	}
	u, err := url.Parse(referer)
	if err != nil {
		return ""
	}
	return pluginSourceFromPath(u.Path)
}

func pluginSourceFromPath(path string) string {
	lower := strings.ToLower(path)
	switch {
	case strings.Contains(lower, "/xunlei/") || strings.HasSuffix(lower, "/xunlei.cgi"):
		return PluginKindXunlei
	case strings.Contains(lower, "/baidupan/"):
		return PluginKindBaiduPan
	case strings.Contains(lower, "mediacenter"):
		return PluginKindWall
	default:
		return ""
	}
}

// baiduRemFixStyle 钉住百度网盘 PC 页的 rem 根字号。
// 该页模块 8333 在 Desktop 下把 html 内联根字号设为 clientWidth/1234*39.2，但 px 转 rem 固定除以 39.2；
// 窗口 clientWidth 偏离 1234（如大屏最大化到 2384）时 rem 尺寸成倍失真而内联 px 行高不变，导致行高错位重叠。
// 用 CSS !important 覆盖页面 JS 反复写入的内联 font-size，使 1rem 恒等于 39.2px（原生 SetZoomFactor 再整体等比缩放）。
const baiduRemFixStyle = `<style data-minas-rem-fix="1">html { font-size: 39.2px !important; }</style>`

func injectBaiduRemRootFix(html string) string {
	lower := strings.ToLower(html)
	if idx := strings.LastIndex(lower, "</head>"); idx >= 0 {
		return html[:idx] + baiduRemFixStyle + html[idx:]
	}
	if headIdx := strings.Index(lower, "<head"); headIdx >= 0 {
		if closeIdx := strings.IndexByte(html[headIdx:], '>'); closeIdx >= 0 {
			end := headIdx + closeIdx + 1
			return html[:end] + baiduRemFixStyle + html[end:]
		}
	}
	return baiduRemFixStyle + html
}

func injectPluginShim(html, scriptSrc string) string {
	tag := `<script src="` + scriptSrc + `"></script>`
	lower := strings.ToLower(html)
	if idx := strings.LastIndex(lower, "</html>"); idx >= 0 {
		return html[:idx] + tag + html[idx:]
	}
	return html + tag
}

// serveWebDAV 把页面内预播放 HEAD 校验等只读 WebDAV 请求经 mTLS 转发到真实设备 WebDAV 端口。
// 只允许 GET/HEAD，避免通过页面 WebDAV 校验通道执行写操作。
func (p *PluginProxy) serveWebDAV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "本地 WebDAV 通道仅允许只读 GET/HEAD 请求", http.StatusMethodNotAllowed)
		return
	}
	escapedPath := strings.TrimPrefix(r.URL.EscapedPath(), p.prefix+"/__webdav")
	if escapedPath == "" || !strings.HasPrefix(escapedPath, "/") {
		escapedPath = "/" + strings.TrimLeft(escapedPath, "/")
	}
	upstream := "https://" + net.JoinHostPort(p.client.host, strconv.Itoa(p.client.WebDAVPort())) + escapedPath
	if r.URL.RawQuery != "" {
		upstream += "?" + r.URL.RawQuery
	}
	httpClient, err := p.client.pluginHTTPClientForRequest()
	if err != nil {
		http.Error(w, "设备 WebDAV 连接未就绪: "+err.Error(), http.StatusBadGateway)
		return
	}
	req, err := p.client.newRequest(r.Context(), r.Method, upstream, nil, false)
	if err != nil {
		http.Error(w, "创建 WebDAV 转发请求失败: "+err.Error(), http.StatusBadGateway)
		return
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		req.Header.Set("Authorization", auth)
	} else if pool, poolErr := p.client.GetPoolInfo(r.Context()); poolErr == nil {
		req.SetBasicAuth(pool.WebDAV.Username, pool.WebDAV.Password)
	}
	req.Header.Set("Accept", "*/*")
	for _, key := range []string{"Range", "If-Modified-Since", "If-None-Match", "If-Range"} {
		if v := r.Header.Get(key); v != "" {
			req.Header.Set(key, v)
		}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		http.Error(w, "请求设备 WebDAV 失败: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for key, values := range resp.Header {
		if isPluginHopHeader(key) || strings.EqualFold(key, "Content-Length") || strings.EqualFold(key, "Content-Encoding") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if resp.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func isPluginHopHeader(key string) bool {
	switch strings.ToLower(key) {
	case "connection", "proxy-connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade":
		return true
	}
	return false
}
