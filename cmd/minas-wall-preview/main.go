// Command minas-wall-preview 启动本地回环代理并在浏览器中预览设备影视墙页面。
// 代理终结 mTLS、注入插件 token，并向页面注入桥接 shim，供开发阶段查看影视墙页面外观。
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

const shimTemplate = `(function () {
  var TOKEN = %s;
  function log() {
    try { console.log.apply(console, ['[wall-preview]'].concat([].slice.call(arguments))); } catch (e) {}
  }
  function rewriteURL(u) {
    try {
      var parsed = new URL(u, window.location.href);
      if (parsed.origin !== window.location.origin && /^https?:$/.test(parsed.protocol) &&
          /^\/(cgi-bin|plugin|mediacenter|image)\//.test(parsed.pathname)) {
        return parsed.pathname + parsed.search + parsed.hash;
      }
    } catch (e) {}
    return u;
  }
  var xhrOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url) {
    var args = Array.prototype.slice.call(arguments);
    args[1] = rewriteURL(url);
    return xhrOpen.apply(this, args);
  };
  if (window.fetch) {
    var origFetch = window.fetch;
    window.fetch = function (input, init) {
      if (typeof input === 'string') {
        input = rewriteURL(input);
      } else if (input && typeof input.url === 'string') {
        var rewritten = rewriteURL(input.url);
        if (rewritten !== input.url) input = rewritten;
      }
      return origFetch.call(this, input, init);
    };
  }
  function respond(cb, payload) {
    setTimeout(function () {
      try { cb && cb(JSON.stringify(payload)); } catch (e) { log('callback error', e); }
    }, 0);
  }
  window.hs_callHandler = function (name, data, cb) {
    log('call', name, data);
    var params = data || {};
    switch (name) {
      case 'normal_getDeviceInfo':
        respond(cb, { code: 0, cmd: 'getDeviceInfo', deviceInfo: {
          cgiPort: '443', deviceIp: window.location.hostname, webdavPort: '5000',
          deviceToken: '', cgiToken: TOKEN } });
        return;
      case 'normal_getAppInfo':
        respond(cb, { code: 0, cmd: 'getPcInfo', data: { deviceType: 'pc', appVersion: '1.0.0' } });
        return;
      case 'normal_getAccountInfo':
        respond(cb, { code: 0, cmd: 'getUserInfo', userInfo: [] });
        return;
      case 'IPC_getWebDavInfo':
        respond(cb, { code: 0, cmd: 'getWebDavInfo', webDav: {
          username: '', password: '', uri: '/', alias_root: '', port: 5000, port_2: 8081 } });
        return;
      case 'normal_check_error':
        respond(cb, { code: 0, cmd: 'getDeviceStatus', data: { code: 0 } });
        return;
      case 'videoWall_getUserList':
        respond(cb, { code: 0, cmd: 'getUserList', data: { list: [] } });
        return;
      case 'go_fileManager':
      case 'normal_goback':
      case 'normal_download':
      case 'openvideo':
        respond(cb, { code: 0, cmd: params.cmd || name, msg: 'preview' });
        return;
      default:
        respond(cb, { code: 0, cmd: params.cmd || name, msg: 'default',
          capability: { module_enable: 1, features: { lib_share: { enable: 1 } } } });
        return;
    }
  };
  log('shim ready');
})();
`

type appEntry struct {
	Name      string `json:"name"`
	Plugin    string `json:"plugin"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Installed bool   `json:"installed"`
}

type tokenManager struct {
	mu     sync.Mutex
	client *nas.Client
	token  string
}

func (t *tokenManager) Token(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" {
		return t.token, nil
	}
	return t.fetchLocked(ctx)
}

func (t *tokenManager) Refresh(ctx context.Context, old string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && t.token != old {
		return t.token, nil
	}
	t.token = ""
	return t.fetchLocked(ctx)
}

func (t *tokenManager) fetchLocked(ctx context.Context) (string, error) {
	var res struct {
		Token string `json:"token"`
	}
	if err := t.client.DoRead(ctx, "/cgi-bin/luci/plugincenter/get_access_token", map[string]any{}, &res); err != nil {
		return "", fmt.Errorf("获取插件 token: %w", err)
	}
	if strings.TrimSpace(res.Token) == "" {
		return "", errors.New("设备未返回插件 token")
	}
	t.token = res.Token
	return t.token, nil
}

type previewProxy struct {
	upstream   string
	deviceHost string
	serverName string
	httpClient *http.Client
	tokens     *tokenManager
}

func (p *previewProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/__preview/shim.js" {
		p.serveShim(w, r)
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
		status, resp, err := p.forward(ctx, r, body, token)
		if err != nil {
			http.Error(w, "请求设备页面失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		if (status == http.StatusUnauthorized || status == http.StatusForbidden) && attempt == 0 {
			_ = resp.Body.Close()
			if next, refreshErr := p.tokens.Refresh(ctx, token); refreshErr == nil {
				token = next
				continue
			}
		}
		p.writeResponse(w, r, resp)
		return
	}
	http.Error(w, "设备鉴权失败", http.StatusBadGateway)
}

func (p *previewProxy) forward(ctx context.Context, r *http.Request, body []byte, token string) (int, *http.Response, error) {
	target := p.upstream + r.URL.RequestURI()
	req, err := http.NewRequestWithContext(ctx, r.Method, target, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	for key, values := range r.Header {
		if isHopHeader(key) || strings.EqualFold(key, "Host") || strings.EqualFold(key, "Cookie") ||
			strings.EqualFold(key, "Authorization") || strings.EqualFold(key, "Accept-Encoding") ||
			strings.EqualFold(key, "Origin") || strings.EqualFold(key, "Referer") ||
			strings.EqualFold(key, "Content-Length") {
			continue
		}
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Host = p.serverName
	req.Header.Set("User-Agent", "minas-go-wall-preview/0.1")
	req.Header.Set("Authorization", token)
	req.Header.Set("Cookie", "token="+token)
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, resp, nil
}

func (p *previewProxy) writeResponse(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	defer resp.Body.Close()
	contentType := resp.Header.Get("Content-Type")
	isHTML := strings.Contains(strings.ToLower(contentType), "text/html")
	for key, values := range resp.Header {
		if isHopHeader(key) || strings.EqualFold(key, "Content-Length") || strings.EqualFold(key, "Content-Encoding") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if isHTML {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			http.Error(w, "读取页面失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		html := injectShim(string(data))
		w.Header().Set("Content-Length", strconv.Itoa(len(html)))
		w.WriteHeader(resp.StatusCode)
		_, _ = io.WriteString(w, html)
		return
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (p *previewProxy) serveShim(w http.ResponseWriter, r *http.Request) {
	token, err := p.tokens.Token(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	shim := fmt.Sprintf(shimTemplate, strconv.Quote(token))
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, shim)
}

func injectShim(html string) string {
	tag := `<script src="/__preview/shim.js"></script>`
	lower := strings.ToLower(html)
	if idx := strings.LastIndex(lower, "</html>"); idx >= 0 {
		return html[:idx] + tag + html[idx:]
	}
	return html + tag
}

func isHopHeader(key string) bool {
	switch strings.ToLower(key) {
	case "connection", "proxy-connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade":
		return true
	}
	return false
}

func main() {
	os.Exit(run())
}

func run() int {
	configFlag := flag.String("config", "", "配置文件路径，默认使用便携目录 config.json")
	portFlag := flag.Int("port", 0, "本地代理监听端口，0 表示随机端口")
	openFlag := flag.Bool("open", true, "启动后使用默认浏览器打开预览页面")
	flag.Parse()

	configPath := *configFlag
	if configPath == "" {
		paths, err := config.PortablePaths()
		if err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		configPath = paths.ConfigFile
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: 读取配置 %s 失败: %v\n", configPath, err)
		return 1
	}
	device, err := cfg.ActiveDevice()
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		return 1
	}
	certDir := device.CertDir
	if certDir == "" {
		certDir = config.DefaultCertDir()
	}
	certOpts := nas.CertOptions{Dir: certDir, UID: device.CertUID, DID: device.CertDID}
	bundle, err := nas.LoadCertificate(certOpts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误: 加载设备证书失败:", err)
		return 1
	}
	client, err := nas.NewClient(nas.ClientOptions{
		Host:        device.Host,
		LuCIPort:    device.LuCIPort,
		WebDAVPort:  device.WebDAVPort,
		CertOptions: certOpts,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误: 创建设备客户端失败:", err)
		return 1
	}

	entry, err := findMediaCenter(context.Background(), client)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	pageURL, err := url.Parse(entry.URL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误: 解析影视页面地址失败:", err)
		return 1
	}
	luciPort := device.LuCIPort
	if luciPort == 0 {
		luciPort = 443
	}
	upstream := "https://" + net.JoinHostPort(device.Host, strconv.Itoa(luciPort))
	transport := &http.Transport{
		Proxy:               nil,
		TLSClientConfig:     bundle.TLSConfig(),
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        16,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	proxy := &previewProxy{
		upstream:   upstream,
		deviceHost: device.Host,
		serverName: bundle.Info.ServerName,
		httpClient: &http.Client{Transport: transport},
		tokens:     &tokenManager{client: client},
	}

	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*portFlag))
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误: 监听本地端口失败:", err)
		return 1
	}
	local := "http://" + listener.Addr().String()
	previewURL := local + pageURL.EscapedPath()
	if pageURL.RawQuery != "" {
		previewURL += "?" + pageURL.RawQuery
	}
	if pageURL.Fragment != "" {
		previewURL += "#" + pageURL.Fragment
	}
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		_ = server.Serve(listener)
	}()
	fmt.Println("影视墙预览地址:", previewURL)
	fmt.Println("按 Ctrl+C 停止预览代理")
	if *openFlag {
		if err := openBrowser(previewURL); err != nil {
			fmt.Fprintln(os.Stderr, "提示: 自动打开浏览器失败，请手动打开上方地址:", err)
		}
	}
	select {}
}

// findMediaCenter 从设备应用列表中找到影视墙页面条目。
func findMediaCenter(ctx context.Context, client *nas.Client) (appEntry, error) {
	var list struct {
		App []appEntry `json:"app"`
	}
	if err := client.DoRead(ctx, "/cgi-bin/luci/plugincenter/get_app_list", map[string]any{"widget_only": false}, &list); err != nil {
		return appEntry{}, fmt.Errorf("读取设备应用列表: %w", err)
	}
	for _, entry := range list.App {
		if entry.Plugin == "mediacenter" || entry.Name == "影视" {
			if strings.TrimSpace(entry.URL) == "" {
				return appEntry{}, errors.New("影视墙条目未返回页面地址")
			}
			return entry, nil
		}
	}
	return appEntry{}, errors.New("设备应用列表中未找到影视墙条目")
}

func openBrowser(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}
