package app

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

// 内嵌页面类型常量，供界面层引用（避免 ui 导入 nas）。
const (
	WebPageKindWall     = nas.PluginKindWall
	WebPageKindXunlei   = nas.PluginKindXunlei
	WebPageKindBaiduPan = nas.PluginKindBaiduPan
)

// WebHostEvent 是页面桥接指令转换后发给界面的动作事件。
type WebHostEvent struct {
	Type      string // openvideo、openMediaDir、download、goback
	Source    string
	MediaPath string
	Name      string
	StreamURL string
	Index     int
	Total     int
	Playlist  []WebPlayItem
	Summary   DownloadSubmitResult
}

// WebPlayItem 是 openvideo 携带的播放列表单项（路径与展示名，切集时按需注册流地址）。
type WebPlayItem struct {
	Path string
	Name string
}

// WebPluginInfo 是插件页展示的插件入口与安装状态。
type WebPluginInfo struct {
	Kind      string
	Name      string
	Installed bool
	HasURL    bool
}

// WebHostService 提供内嵌 Web 宿主的本地页面地址、插件入口信息与桥接事件订阅。
type WebHostService interface {
	WebPageURL(ctx context.Context, kind string) (string, error)
	WebPlugins(ctx context.Context) ([]WebPluginInfo, error)
	SubscribeWebHostEvents(fn func(WebHostEvent)) func()
	WebZoom(ctx context.Context) (float64, error)
	SaveWebZoom(ctx context.Context, ratio float64) error
	VideoSubtitleTracks(ctx context.Context, videoPath string) ([]SubtitleTrack, error)
	ReadSubtitleText(ctx context.Context, subtitlePath string) (string, error)
	SearchOnlineSubtitles(ctx context.Context, videoPath, keyword string) ([]OnlineSubtitleResult, error)
	AddOnlineSubtitle(ctx context.Context, req AddOnlineSubtitleRequest) (OnlineSubtitleAddResult, error)
	PrepareWebVideoStream(ctx context.Context, videoPath, name string) (string, error)
}

type webVideoItem struct {
	Name     string
	Path     string
	MtimeRaw string
	Size     uint64
}

type webHostState struct {
	mu      sync.Mutex
	proxy   *nas.PluginProxy
	subs    map[int]func(WebHostEvent)
	nextSub int

	// 可注入测试桩；nil 时使用默认真实实现。
	deviceInfoFn func(ctx context.Context) (map[string]any, error)
	webdavFn     func(ctx context.Context) (map[string]any, error)
	streamURLFn  func(ctx context.Context, item webVideoItem) (string, error)
	downloadFn   func(ctx context.Context, specs []FileDownloadSpec) (DownloadSubmitResult, error)
}

func (s *Services) webHost() *webHostState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.webhost == nil {
		s.webhost = &webHostState{subs: make(map[int]func(WebHostEvent))}
	}
	return s.webhost
}

func validWebKind(kind string) bool {
	switch kind {
	case nas.PluginKindWall, nas.PluginKindXunlei, nas.PluginKindBaiduPan:
		return true
	default:
		return false
	}
}

// WebPageURL 在首次调用时才懒启动本地反向代理（启动时不预创建任何 WebView 或页面加载）。
func (s *Services) WebPageURL(ctx context.Context, kind string) (string, error) {
	if !validWebKind(kind) {
		return "", wrapAppError(fmt.Errorf("未知内嵌页面类型 %q", kind), "WEB_KIND", "不支持的页面类型")
	}
	st := s.webHost()
	st.mu.Lock()
	if st.proxy == nil {
		client, _, err := s.clientForDevice()
		if err != nil {
			st.mu.Unlock()
			return "", wrapAppError(err, "CONFIG", "读取设备连接配置失败")
		}
		proxy := client.NewPluginProxy(nas.PluginProxyOptions{BridgeHandler: s.handlePluginBridge})
		if _, err := proxy.Start(); err != nil {
			st.mu.Unlock()
			return "", wrapAppError(err, "WEB_PROXY", "启动本地页面代理失败")
		}
		st.proxy = proxy
	}
	proxy := st.proxy
	st.mu.Unlock()
	return proxy.PageURL(ctx, kind)
}

// WebPlugins 返回迅雷与百度网盘的设备入口及安装状态。
func (s *Services) WebPlugins(ctx context.Context) ([]WebPluginInfo, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	apps, err := client.ListPluginApps(ctx)
	if err != nil {
		return nil, wrapAppError(err, "PLUGIN_LIST", "读取设备插件列表失败")
	}
	out := make([]WebPluginInfo, 0, 2)
	for _, kind := range []string{nas.PluginKindXunlei, nas.PluginKindBaiduPan} {
		name := "迅雷"
		if kind == nas.PluginKindBaiduPan {
			name = "百度网盘"
		}
		info := WebPluginInfo{Kind: kind, Name: name}
		for _, app := range apps {
			found := false
			switch kind {
			case nas.PluginKindXunlei:
				found = strings.EqualFold(app.Plugin, "xunlei") || strings.Contains(strings.ToLower(app.URL), "/xunlei/") || app.Name == "迅雷"
			case nas.PluginKindBaiduPan:
				found = strings.EqualFold(app.Plugin, "baidupan") || strings.Contains(strings.ToLower(app.URL), "/baidupan/") || strings.Contains(app.Name, "百度网盘")
			}
			if found {
				info.Name = firstNonEmptyStr(app.Name, info.Name)
				info.Installed = app.Installed
				info.HasURL = strings.TrimSpace(app.URL) != ""
				break
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// WebZoom 从便携 config.json 的 web_zoom 字段读取内嵌页面缩放比例（1 为 100%）。
func (s *Services) WebZoom(ctx context.Context) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	cfg, err := s.loadConfig()
	if err != nil {
		return 0, wrapAppError(err, "CONFIG", "读取缩放配置失败")
	}
	return float64(cfg.WebZoom) / 100, nil
}

// SaveWebZoom 将缩放比例（50% 到 200%）四舍五入到整数百分比后合并写回 config.json，保留设备、外观与窗口状态。
func (s *Services) SaveWebZoom(ctx context.Context, ratio float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ratio < 0.5 {
		ratio = 0.5
	}
	if ratio > 2.0 {
		ratio = 2.0
	}
	pct := int(math.Round(ratio * 100))
	s.configMu.Lock()
	defer s.configMu.Unlock()
	cfg, err := s.loadConfig()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取配置失败")
	}
	cfg.WebZoom = pct
	if err := config.Save(s.paths.ConfigFile, cfg); err != nil {
		return wrapAppError(err, "CONFIG", "保存缩放配置失败")
	}
	return nil
}

// SubscribeWebHostEvents 订阅桥接动作事件，回调在桥接请求 goroutine 触发，UI 需 Post 回主线程。
func (s *Services) SubscribeWebHostEvents(fn func(WebHostEvent)) func() {
	if fn == nil {
		return func() {}
	}
	st := s.webHost()
	st.mu.Lock()
	st.nextSub++
	id := st.nextSub
	st.subs[id] = fn
	st.mu.Unlock()
	return func() {
		st.mu.Lock()
		delete(st.subs, id)
		st.mu.Unlock()
	}
}

func (st *webHostState) emit(ev WebHostEvent) {
	st.mu.Lock()
	listeners := make([]func(WebHostEvent), 0, len(st.subs))
	for _, fn := range st.subs {
		listeners = append(listeners, fn)
	}
	st.mu.Unlock()
	for _, fn := range listeners {
		fn(ev)
	}
}

func pluginBridgeAction(method, cmd string) string {
	switch {
	case method == "go_fileManager" || method == "openMediaDir" || cmd == "openMediaDir":
		return "openMediaDir"
	case method == "normal_download" || method == "download" || cmd == "download":
		return "download"
	case method == "normal_goback" || method == "goback" || cmd == "goback":
		return "goback"
	case method == "openvideo" || method == "videoWall_playVideo" || cmd == "openvideo":
		return "openvideo"
	case method == "openTaskList" || cmd == "openTaskList":
		return "openTaskList"
	case method == "xunleiAuthorize" || cmd == "xunleiAuthorize":
		return "xunleiAuthorize"
	case method == "openBaiduOauth" || cmd == "openBaiduOauth" || method == "baiduAuthorize" || cmd == "baiduAuthorize" || method == "unbind" || cmd == "unbind":
		return "baiduAuthorize"
	default:
		return ""
	}
}

func pluginSourceAllowedForAction(source, action string) bool {
	switch action {
	case "openvideo", "openMediaDir":
		return source == nas.PluginKindWall
	case "download":
		return source == nas.PluginKindWall || source == nas.PluginKindXunlei || source == nas.PluginKindBaiduPan
	case "goback", "openTaskList":
		return validWebKind(source)
	case "xunleiAuthorize":
		return source == nas.PluginKindXunlei
	case "baiduAuthorize":
		return source == nas.PluginKindBaiduPan
	default:
		return false
	}
}

func (s *Services) handlePluginBridge(ctx context.Context, req nas.PluginBridgeRequest) (any, error) {
	st := s.webHost()
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	method := strings.TrimSpace(req.Method)
	cmd, _ := params["cmd"].(string)

	if action := pluginBridgeAction(method, cmd); action != "" {
		if !pluginSourceAllowedForAction(req.Source, action) {
			return nil, wrapAppError(fmt.Errorf("来源 %q 不允许执行 %s", req.Source, action), "WEB_BRIDGE_SOURCE", "当前页面来源不允许调用该桥接命令")
		}
		switch action {
		case "openvideo":
			return s.bridgeOpenVideo(ctx, st, req.Source, params)
		case "openMediaDir":
			mediaPath := strings.TrimSpace(paramString(params, "mediaPath"))
			if mediaPath == "" {
				mediaPath = strings.TrimSpace(paramString(params, "path"))
			}
			if mediaPath == "" {
				return nil, wrapAppError(fmt.Errorf("mediaPath 为空"), "WEB_BRIDGE", "缺少要定位的媒体目录")
			}
			st.emit(WebHostEvent{Type: "openMediaDir", Source: req.Source, MediaPath: mediaPath})
			return map[string]any{"code": 0, "silent": true}, nil
		case "download":
			return s.bridgeDownload(ctx, st, req.Source, params)
		case "goback":
			st.emit(WebHostEvent{Type: "goback", Source: req.Source})
			return map[string]any{"code": 0, "silent": true}, nil
		case "openTaskList":
			st.emit(WebHostEvent{Type: "openTaskList", Source: req.Source})
			return map[string]any{"code": 0, "silent": true}, nil
		case "xunleiAuthorize":
			st.emit(WebHostEvent{Type: "xunleiAuthorize", Source: req.Source})
			return map[string]any{"code": 0, "silent": true}, nil
		case "baiduAuthorize":
			st.emit(WebHostEvent{Type: "baiduAuthorize", Source: req.Source})
			return map[string]any{"code": 0, "silent": true}, nil
		}
	}

	switch method {
	case "getPcInfo":
		return map[string]any{"code": 0, "cmd": "getPcInfo", "data": map[string]any{"deviceType": "pc", "APPVersion": "1.0.0", "appVersion": "1.0.0", "channel": "stable"}}, nil
	case "normal_getDeviceInfo", "getDeviceInfo":
		info, err := s.pluginDeviceInfo(ctx, st)
		if err != nil {
			return nil, err
		}
		return map[string]any{"code": 0, "cmd": "getDeviceInfo", "deviceInfo": info}, nil
	case "normal_getAppInfo":
		return map[string]any{"code": 0, "cmd": "getPcInfo", "data": map[string]any{"deviceType": "pc", "appVersion": "1.0.0", "APPVersion": "1.0.0", "channel": "stable"}}, nil
	case "normal_getAccountInfo", "getUserInfo":
		return map[string]any{"code": 0, "cmd": "getUserInfo", "userInfo": []any{}}, nil
	case "IPC_getWebDavInfo", "getWebDavInfo":
		info, err := s.pluginWebDAVInfo(ctx, st)
		if err != nil {
			return nil, err
		}
		return map[string]any{"code": 0, "cmd": "getWebDavInfo", "webDav": info}, nil
	case "normal_check_error":
		return map[string]any{"code": 0, "cmd": "getDeviceStatus", "data": map[string]any{"code": 0}}, nil
	case "getDeviceStatus":
		snap := s.systemState().snapshot()
		code, msg := 0, ""
		if !snap.Available || !snap.CanWrite {
			code, msg = 3, snap.Label
			if snap.Code == DeviceCodeOff || snap.Code == DeviceCodeShuttingDown {
				code = 1
			}
		}
		return map[string]any{"code": 0, "cmd": "getDeviceStatus", "data": map[string]any{"code": code, "msg": msg}}, nil
	case "videoWall_getUserList":
		return map[string]any{"code": 0, "cmd": "getUserList", "data": map[string]any{"list": []any{}}}, nil
	case "getCapabilities", "getAbilityStatus":
		return pluginCapabilitiesPayload(), nil
	default:
		if cmd == "getCapabilities" {
			return pluginCapabilitiesPayload(), nil
		}
		return map[string]any{"code": 0, "cmd": bridgeDefaultCmd(method, cmd)}, nil
	}
}

func pluginCapabilitiesPayload() map[string]any {
	return map[string]any{
		"code": 0,
		"cmd":  "getCapabilities",
		"capability": map[string]any{
			"module_enable": 1,
			"features":      map[string]any{"lib_share": map[string]any{"enable": 1}},
		},
	}
}

func bridgeDefaultCmd(method, cmd string) string {
	if strings.TrimSpace(cmd) != "" {
		return cmd
	}
	return method
}

func paramString(params map[string]any, key string) string {
	v, _ := params[key].(string)
	return v
}

func (s *Services) pluginDeviceInfo(ctx context.Context, st *webHostState) (map[string]any, error) {
	if st.deviceInfoFn != nil {
		return st.deviceInfoFn(ctx)
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	st.mu.Lock()
	proxy := st.proxy
	st.mu.Unlock()
	cgiToken := ""
	if proxy != nil {
		if tok, tokErr := proxy.Token(ctx); tokErr == nil {
			cgiToken = tok
		}
	}
	return map[string]any{
		"cgiPort":     "443",
		"deviceIp":    client.Host(),
		"webdavPort":  strconv.Itoa(client.WebDAVPort()),
		"clawPort":    0,
		"deviceToken": "",
		"cgiToken":    cgiToken,
	}, nil
}

func (s *Services) pluginWebDAVInfo(ctx context.Context, st *webHostState) (map[string]any, error) {
	if st.webdavFn != nil {
		return st.webdavFn(ctx)
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	pool, err := client.GetPoolInfo(ctx)
	if err != nil {
		return nil, wrapAppError(err, "WEB_DAV", "读取 WebDAV 连接信息失败")
	}
	creds := pool.WebDAV
	port := creds.Port
	if port <= 0 {
		port = client.WebDAVPort()
	}
	return map[string]any{
		"username":   creds.Username,
		"password":   creds.Password,
		"uri":        "/",
		"alias_root": creds.AliasRoot,
		"port":       port,
		"port_2":     8081,
	}, nil
}

func (s *Services) bridgeOpenVideo(ctx context.Context, st *webHostState, source string, params map[string]any) (any, error) {
	listAny, ok := params["list"].([]any)
	if !ok {
		listAny, ok = params["videoList"].([]any)
	}
	if !ok || len(listAny) == 0 {
		return nil, wrapAppError(fmt.Errorf("播放列表为空"), "WEB_OPENVIDEO", "播放列表为空，无法播放")
	}
	videos := make([]webVideoItem, 0, len(listAny))
	for _, raw := range listAny {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		p := strings.TrimSpace(paramString(m, "path"))
		if p == "" {
			continue
		}
		mtimeRaw := ""
		if m["mtime"] != nil {
			mtimeRaw = fmt.Sprint(m["mtime"])
		}
		videos = append(videos, webVideoItem{
			Name:     paramString(m, "name"),
			Path:     p,
			MtimeRaw: mtimeRaw,
			Size:     uint64(paramFloat(m["size"])),
		})
	}
	if len(videos) == 0 {
		return nil, wrapAppError(fmt.Errorf("播放列表无有效路径"), "WEB_OPENVIDEO", "播放列表中没有有效的视频路径")
	}
	index := int(paramFloat(params["index"]))
	if index < 0 {
		index = 0
	}
	if index >= len(videos) {
		index = len(videos) - 1
	}
	item := videos[index]
	streamFn := st.streamURLFn
	if streamFn == nil {
		streamFn = func(sctx context.Context, v webVideoItem) (string, error) {
			return s.VideoStreamURL(sctx, PhotoItem{
				Path: v.Path, Name: v.Name, SizeBytes: v.Size, ModifyRaw: strings.TrimSpace(v.MtimeRaw),
			})
		}
	}
	streamURL, err := streamFn(ctx, item)
	if err != nil {
		return nil, err
	}
	name := item.Name
	if name == "" {
		name = pathBaseName(item.Path)
	}
	playlist := make([]WebPlayItem, 0, len(videos))
	for _, v := range videos {
		vName := v.Name
		if vName == "" {
			vName = pathBaseName(v.Path)
		}
		playlist = append(playlist, WebPlayItem{Path: v.Path, Name: vName})
	}
	st.emit(WebHostEvent{
		Type: "openvideo", Source: source, MediaPath: item.Path, Name: name,
		StreamURL: streamURL, Index: index, Total: len(videos), Playlist: playlist,
	})
	return map[string]any{"code": 0, "cmd": "openvideo", "timestamp": time.Now().UnixMilli()}, nil
}

func (s *Services) bridgeDownload(ctx context.Context, st *webHostState, source string, params map[string]any) (any, error) {
	rawList, ok := params["pathList"].([]any)
	if !ok {
		rawList, ok = params["spath"].([]any)
	}
	if !ok {
		rawList, _ = params["paths"].([]any)
	}
	specs := make([]FileDownloadSpec, 0, len(rawList))
	for _, raw := range rawList {
		switch v := raw.(type) {
		case string:
			if p := strings.TrimSpace(v); p != "" {
				specs = append(specs, FileDownloadSpec{Path: p, Name: pathBaseName(p)})
			}
		case map[string]any:
			p := strings.TrimSpace(firstNonEmptyStr(paramString(v, "path"), paramString(v, "spath")))
			if p != "" {
				specs = append(specs, FileDownloadSpec{
					Path: p, Name: firstNonEmptyStr(paramString(v, "name"), pathBaseName(p)), SizeBytes: uint64(paramFloat(v["size"])),
				})
			}
		}
	}
	if len(specs) == 0 {
		return nil, wrapAppError(fmt.Errorf("下载路径列表为空"), "WEB_DOWNLOAD", "没有可下载的文件路径")
	}
	downFn := st.downloadFn
	if downFn == nil {
		downFn = func(dctx context.Context, list []FileDownloadSpec) (DownloadSubmitResult, error) {
			return s.SubmitDownload(dctx, list, "")
		}
	}
	res, err := downFn(ctx, specs)
	if err != nil {
		return nil, err
	}
	st.emit(WebHostEvent{Type: "download", Source: source, Summary: res})
	return map[string]any{"code": 0, "cmd": "download", "timestamp": time.Now().UnixMilli(), "data": map[string]any{"count": len(res.Tasks)}}, nil
}

func paramFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f
	default:
		return 0
	}
}

func pathBaseName(p string) string {
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if idx := strings.LastIndexByte(p, '/'); idx >= 0 {
		return p[idx+1:]
	}
	return p
}
