# AGENTS.md

本文件约定 minas-go 仓库的技术边界、目录结构、编码方式与提交规则。所有改动按此执行。

## 项目概况

- 项目：面向用户本人智能存储设备的 Go 桌面客户端。
- 技术栈：Go 1.27.3 及以上、MyGo 原生 UI、CrychicUI 组件库，纯 Go 构建，单可执行文件发布。
- 网络范围：客户端只访问局域网设备地址；小米云账号登录、SSO、小米云接口、P2P 信令与远程中转不纳入项目范围。
- 模块路径：`minas-go`。创建 `go.mod` 后，包引用使用 `minas-go/internal/...` 的完整路径。
- 本机环境：Windows，Git Bash，Go 1.27.5，Git 身份已配置。
- 项目级技能：`.agents/skills/mygo-*` 提供 MyGo 用法、组件、桌面、Web、插件、动效与绘制指引。
- 当前阶段：M1 概览、M2 相册、M3 文件与传输（含 P1）、M4 任务与系统与 M5 影视墙与插件均已完成代码与 mock 验证，影视墙本机播放（原画 MF 解码、外挂字幕自动匹配叠加、在线字幕搜索添加、选集与自动连播、全屏与沉浸式自动隐藏控制栏、单击画面暂停/双击全屏）已完成代码与测试。用户已明确收尾：M6 剩余的低性价比项（设备转码与清晰度切换、`mediacenter/file_update_last_seen` 最近观看进度上报、文件页内嵌同一播放弹层）**暂不推进**，保持现有本机原画播放与「外部播放」（PotPlayer 等，处理内封图形字幕轨/多音轨）的边界。
- 界面导航固定为七个入口：概览、相册、文件、任务、影视墙、插件、设置（任务第 4 位，影视墙第 5 位）。影视墙页面由设备提供并通过 Web 视图加载，播放走本地媒体流代理与本机原生播放器；插件页只管理迅雷与百度网盘两个插件，应用中心、插件市场与摄像头入口不纳入当前版本。影视墙与插件页工具栏只保留标题（插件未安装时才显示未安装提示），不再常驻加载策略说明副标题。

`README.md` 保存项目简介、mock 界面预览截图、主要功能、运行环境、依赖准备、编译构建、首次配置运行、测试与许可证说明以及进度表。修改界面布局或功能后同步检查 README 对应章节与截图是否过时；`docs/screenshots/` 下的 10 张截图由 `internal/ui/views/readme_screenshots_test.go`（概览、相册、查看器、设置 6 张）与 `internal/ui/views/workspace_screenshots_test.go`（文件列表、文件详情、本机任务、设备任务历史 4 张）中的合成 mock 数据生成（界面测试与截图统一使用 mock 后端，不连接真实设备；测试默认跳过，PowerShell 设置 `$env:MINAS_SCREENSHOT_DIR = "docs/screenshots"` 后执行 `go test ./internal/ui/views -run 'TestGenerate(Readme|Workspace)Screenshots' -count=1 -v` 重新生成全部，或只运行 `TestGenerateWorkspaceScreenshots` 只更新文件与任务 4 张，相对路径按仓库根目录解析，本地 `fonts/` 有 MiSans 时中文显示最佳）。截图与文档一律使用合成数据，不截真实照片流；截图保存前把测试指针移到无悬停卡片/行位置并推进帧，避免 tooltip 与悬停高亮进入成品图。

## 常用命令

代码落地后使用以下命令验证：

```
gofmt -l .
go vet ./...
go test ./...
go build ./...
go run ./cmd/minas-go
go run ./cmd/minas-probe
go build -o bin/minas-probe.exe ./cmd/minas-probe
go build -ldflags "-H windowsgui" -o bin/minas-go.exe ./cmd/minas-go
go tool mygo build
```

Windows 桌面可执行文件使用 `-ldflags "-H windowsgui"`，生成 GUI 子系统程序，启动时不创建控制台窗口。`go build ./...` 用于编译检查，产出可执行文件时使用带链接参数的构建命令。图标与窗口标题由 `scripts/build.ps1` 一键生成并构建；脚本通过 `scripts/genicon` 生成 SVG、PNG 与 `assets/icon.ico`，再通过 `go tool rsrc` 生成 `cmd/minas-go/icon_windows_amd64.syso`，`go build` 会自动链接同包目录下的 `.syso` 文件，`.syso` 本身已被 `.gitignore` 忽略；脚本最后把根目录 `LICENSE` 与 `THIRD_PARTY_NOTICES.md` 复制到 `bin/`，保证便携目录携带完整许可证声明。

`go.mod` 通过 `tool github.com/egoist/mygo/cmd/mygo` 固定 MyGo 命令行工具版本。发布构建使用 `go tool mygo build`，界面调试使用 `go tool mygo dev`。

## 目录结构

```
cmd/minas-go/        程序入口，加载配置、组装依赖并调用 ui.Run
cmd/minas-probe/     局域网连通性验证与脱敏诊断命令
internal/app/        UI 使用的接口、DTO、错误类型、事件与订阅
internal/nas/        证书与 mTLS、LuCI、WebDAV、MQTT、缩略图缓存、插件代理
internal/config/     配置结构、路径计算、日志初始化
internal/ui/         MyGo 窗口、页面、状态、主题与组件封装
  components/        CrychicUI 组件封装
  theme/             颜色、间距、圆角与字号常量
  views/             相册、文件、影视墙、任务、插件、设置等页面
docs/                需求清单、协议说明与设计文档
```

## 分层边界

依赖方向固定为：

```
cmd/minas-go  ->  internal/ui  ->  internal/app  ->  internal/nas
```

- `internal/ui` 只导入 `internal/app` 提供的接口与类型。网络请求、证书读取、缓存读写和插件令牌由后端完成。
- `internal/ui` 是唯一导入 MyGo 与 CrychicUI 的层级。`cmd/minas-go/main.go` 通过 `ui.Run(services)` 启动界面。
- CrychicUI 的导入集中在 `internal/ui/components` 与 `internal/ui/theme`。页面文件导入这两层暴露的组件与主题常量，组件库升级或替换的影响范围限定在 `internal/ui`。
- `internal/app` 定义 `DeviceService`、`AlbumService`、`FileService`、`TaskService`、`PluginService`、`SettingsService` 等接口，以及请求、响应、错误和事件类型。该层只依赖标准库与 `internal/nas`。
- `internal/nas` 封装设备协议与传输细节，包含 LuCI 客户端、WebDAV 客户端、MQTT 客户端、mTLS 配置、证书热加载、缩略图缓存和插件反向代理。该层只依赖标准库与协议相关第三方库。
- `internal/config` 提供配置加载、路径计算与日志构造，供入口和后端使用。

### 接口约定

- app 层方法接收 `context.Context` 作为第一个参数，返回 `(结果, error)` 或 `error`。
- 耗时操作提供取消能力。进度、任务状态和设备推送通过 app 层的订阅接口发送，订阅返回取消函数。
- 后端错误转换为 app 层的结构化错误类型，包含 `Code`、`Message`、`Cause`。界面根据 `Code` 选择提示文案，日志保留原始错误链。
- UI 层维护界面状态与 MyGo signal，后端维护设备连接、缓存与任务状态。页面卸载时调用订阅返回的取消函数。
- 跨层传递的数据类型定义在 `internal/app`，后端原始响应结构保留在 `internal/nas` 内，由 app 层完成映射。
- app 层接口按页面用例组织，例如获取相册时间线、列出目录、启动上传、读取任务列表、创建插件代理会话。

## 后端实现约定

### 设备连接

- LuCI 基地址为 `https://<ip>:443/cgi-bin/luci/`，请求方法为 POST，请求与响应使用 JSON。响应统一解析为 `{code, result, data}`，`code == 0` 视为成功。
- 设备忙状态通过 `nas.Client` 的 LuCI 包络 `code` 观察者（`OnStatusCode`，在 `doOnce` 解析包络后回调，非零全推、`code==0` 按官方清单排除 `get_device_status`/`get_power_status`/`nas_power` 等接口）驱动，不是 `get_device_status` 的字段。`internal/app/system_state.go` 的 `deviceSystemState` 合并电源、风扇/UPS 与存储池 `modify` 状态，提供 `SystemService`（`SystemStatus`/`RefreshSystemStatus`/`PowerControl`/`SubscribeSystemStatus`，后台轮询按订阅数引用计数启停，正常 10s、关机 5s）。`NewShell` 通过类型断言可选绑定 `sh.systemService`，未绑定时 `deviceWriteEnabled` 恒为 true；所有经 `NewShell`/`ui.Run` 类型断言绑定的接口必须在 `internal/app/interfaces_check.go` 加 `var _ Iface = (*Services)(nil)` 编译期断言（`SystemService.SubscribeSystemStatus` 曾因只定义在内部 `deviceSystemState` 上导致断言静默失败），并配套用真实 `app.NewWithPaths` 跑 `NewShell` 组装的视图测试（见 `service_binding_test.go`）；全局横幅在 `deviceGlobalBanner`（仅在非 CanWrite 或 UPS 健康异常时挂载，正常状态零占位）。文件写操作按钮 `.Disabled(!sh.deviceWriteEnabled())`、UI handler 先过 `checkFileWriteAllowed()`（会弹 Toast，必须在 UI 上下文调用，测试用按钮点击触发）、后端写方法先过 `s.ensureDeviceWritable()`。电源按钮仅 `CanPower`（正常开机非忙）可用，必须二次确认弹窗；`nas.NASPower` 只对 `off`/`reboot` 白名单发 `POST /system/nas_power` 且绝不重试；自动化测试严禁对真实设备发送电源或任何写命令（`PowerControl` 测试只测本地状态拒绝，实机调用由用户手动验证）。
- WebDAV 基地址为 `https://<ip>:5000/`，使用 Basic 认证。上传流程先写临时文件，调用 `filemgr/xxHashsum` 校验后通过 MOVE 落到目标路径。
- MQTT 地址为 `wss://<ip>:443/mqtt`，使用客户端证书 mTLS，clientId 使用 `SmartStorage-<deviceUid>` 格式，用户名使用 `<uid>_<deviceUid>`，密码使用设备 token。
- 固件与设备状态码、业务错误码在 `internal/nas` 与 `internal/app` 中集中定义，界面通过结构化错误读取。
- 网络范围限定在局域网设备地址。建立连接前校验解析后的 IP 属于私有网段、链路本地或回环地址，公网地址终止连接。云账号登录、SSO、小米云接口、P2P 信令与远程中转不纳入实现。

### 证书与 TLS

- 证书目录默认为 `%LOCALAPPDATA%\minasCert`，开发测试可通过环境变量 `MINAS_CERT_DIR` 覆盖。
- 读取 `*_cert.pem`、`*_private_key.pem` 与 `ca_chain.pem`，构建客户端证书与 CA 池。
- 设备证书使用自定义 `VerifyPeerCertificate`，校验有效期与 CN 格式 `nas.<uid>.<sha1(did)>.0`，其中 `sha1(did)` 与当前设备标识对应。
- TLS 的 `ServerName` 使用设备 CN，局域网连接地址与 SNI 分开配置。
- 证书目录变化时重建 `http.Transport` 与 MQTT 拨号配置。证书文件由本机官方客户端维护，程序读取并热加载，续签与删除由官方客户端完成。

### 缓存与并发

- 缩略图缓存写入便携数据目录下的 `cache/thumb/`（默认在可执行文件同级 `cache/thumb/`），缓存键由 `mtime`、文件大小、路径与质量档位组成，算法使用 MD5 摘要。
- 同一资源的并发请求合并为一次设备请求，结果广播给等待方。
- 设备原生请求并发度由 app 层信号量限制（缩略图 `thumbConcurrency=4`、上传/下载各 `transferConcurrency=3`）。底层 `nas.Client` 维护三个互不混用的 mTLS HTTP/1.1 连接池（`httpClientsAll` 统一在证书热加载时重建）：LuCI 控制面/原生缩略图 `httpClient`（`MaxConnsPerHost=8`）、WebDAV 流与传输 `webdavClient`（`MaxConnsPerHost=16`）、内嵌 `PluginProxy` 专用 `pluginClient`（`MaxConnsPerHost=24`，供 `PluginProxy` 的普通页面/海报/XHR 转发和 `serveWebDAV` 共用）。新增功能不要跨池借用 `httpClient`，避免无信号量限制的 WebView2 请求挤占系统轮询与 token 刷新。
- 设备状态更新由 app 层合并后通过事件通道推送，单次业务响应触发的刷新按设备状态事件处理。
- 长列表使用分页 token，页面滚动按需加载。

### Web 宿主（影视墙与插件）

- 设备页面地址通过 `plugincenter/get_app_list` 获取：影视墙取「影视」条目（资源路径 `/plugin/<uid>/mediacenter/...`），插件页取迅雷与百度网盘条目（`/plugin/<uid>/<key>/...`）。设备返回地址中的 `localhost` 替换为设备局域网地址。
- 设备页面通过 `internal/nas` 的本地反向代理访问，代理在 `127.0.0.1` 随机端口监听并使用随机路径前缀；上游 HTTP 请求统一走独立的 `pluginClient` 连接池（上限 24 连接，`pluginHTTPClientForRequest`），不复用 `httpClient`/`webdavClient`，避免海报墙大量小图片/静态请求与 LuCI 状态轮询或原生传输互相排队。
- 访问设备页面时终结 mTLS，调用 `plugincenter/get_access_token` 获取 `data.data.token`，向 `/plugin/*`、`/mediacenter/*` 与 `/cgi-bin/*` 注入 `Authorization` 与 `Cookie: token=<token>`。遇到 401 或 403 时刷新令牌并重试一次。
- 代理向页面注入 shim（`</html>` 前、设备 `js-bridge.js` 之后；HTML 请求 `<script src="<prefix>/__minas/shim.js?kind=...">`）：影视墙 `IS_PLUGIN=false` 只用 `window.hs_callHandler` 回调 JSON 字符串且不定义 `window.microApp`；插件页 `IS_PLUGIN=true` 额外提供 `microApp` 数据通道（`dispatch`/`addDataListener`）与 `postMessage` 监听桥接，非 `hs` 通道经 `window.__minasPush` 回传（`payload.silent==true` 时跳过 ACK 推送）。桥接走本地 `POST <prefix>/__minas/bridge`，代理从 Referer 推导 Source，`app.handlePluginBridge` 按来源白名单分发；桥接事件经 `WebHostService.SubscribeWebHostEvents` → `c.Post` → `Shell.handleWebHostEvent` 在主线程驱动页面跳转与播放器。
- 迅雷 OAuth：官方授权 URL 由 `app.BuildXunleiOAuthURL(state)` 生成（`redirect_uri=http://xiaomi.station.local`），在独立模态 OAuth WebView 中打开；用 `Page().OnWillNavigate` 拦截回调、经 `app.ParseXunleiOAuthCallback` 取 `code` 并 `PreventDefault`，**必须**用 `c.After(50ms, ...)` 延迟到导航回调栈外再销毁 OAuth WebView 并经 `__minasPush` 回传 `{cmd:"xunleiAuthorize", xunleiAuthorizeCode}`（禁止在 `OnWillNavigate` 回调内直接 `Destroy` 自身 WebView，避免 WebView2 重入死锁）。百度 OAuth 由 `app.BuildBaiduOAuthURL()` 生成（`redirect_uri=http://HSTest`），`ParseBaiduOAuthCallback` 提取 fragment/query 中原始大小写 `access_token`，再经 `BaiduURLWithToken` 把 `token`/`t` 查询参数拼到 hash 前重载插件页。主插件 WebView 的内联回调 URL 由同一 `pluginMainNavGuard` 拦截。
- 内嵌 WebView 内存策略（用户明确要求）：启动时不创建任何 WebView、不预拉任何页面；进入影视墙/插件才创建并加载，离开页面或切换插件类型立即 `stopEmbeddedWeb`（关闭 handle、注销 `OnWillNavigate`、递增代次丢弃未完成的异步 URL 结果），绝不后台驻留。页面只通过 `ui.WebView` 挂载到主窗口，影视墙与插件页共用 `sh.webZoomSig`（首次未配置默认 `defaultEmbeddedPageZoom = 0.8`），顶栏 `webZoomControls()` 提供「缩小 / 当前百分比 / 放大」按 **5% 步进**加减（整数百分比运算防浮点漂移，范围 50%~200% 到界禁用），每次变化经 `SaveWebZoom` 在 `s.configMu` 内 `loadConfig` 合并写 `config.json` 的 `web_zoom`（整数百分比；`Config.Save` 手工 snapshot 与 `Normalize` 已同步 `WebZoom` 字段），`NewShell` 启动时经 `WebZoom` 读取持久化值，页面加载时 `SetZoomFactor` 并在 300ms 后再应用一次防 WebView2 首次导航重置（`mygoWebHandle.SetZoomFactor` 先用 `zoomDiffers` 去重，值未变不重复 `put_ZoomFactor`；OAuth 弹窗固定 1.0）。**百度网盘根字号兼容（已在真实窗口 DOM 与截图实测）**：百度网盘 `nasdisk` bundle 模块 `8333` 在 Desktop 下把 `<html>` 内联 `font-size` 设为 `clientWidth/1234*39.2`，但 `px→rem` 函数固定除以 `39.2`（且虚拟行内联高度固定 `65px`）；内嵌窗口宽 `clientWidth` 偏离 1234（如 2384）时根字号涨到 75.73px，rem 尺寸翻倍而 px 行高不变，导致行内容重叠、表头/灰底/滚动条错位——不是 WebView2 合成层故障。`nas.PluginProxy` 仅对 baidupan HTML 在 `</head>` 前注入 `<style data-minas-rem-fix="1">html { font-size: 39.2px !important; }</style>`（CSS `!important` 压过页面 JS 反复写的内联样式，`writeResponse` 的 sourceKind 必须来自上游请求路径 `r.URL.Path` 而非 Referer）；原生 `SetZoomFactor` 再对修正后的布局整体等比缩放；影视墙和迅雷不注入该样式；`Shell.SetWindow(window)` 在 `ui.Run` 创建窗口后注入；`sh.webViewFactory` / `webViewHandle` 支持测试注入（fake handle 返回 `ui.TestWebView`），`ui.NewTester` 测试中绝不调用 `Window.NewWebView` 真实创建 WebView2。
- 影视墙页面的 `openvideo` / `videoWall_playVideo` 指令包含播放列表与当前索引；`app.bridgeOpenVideo` 只给当前项注册 `MediaProxy`（WebDAV Range 流）并在 `WebHostEvent.Playlist` 携带全量 `{Path, Name}`，UI 切集时经 `WebHostService.PrepareWebVideoStream` 按需注册新流并用本机 Media Foundation 播放器播放（切换即关闭旧播放器防串音）。字幕与选集逻辑分文件在 `wall_player.go`、`wall_player_subtitle.go`、`wall_player_playlist.go`：
  - 字幕轨合并同目录 `.srt/.ass/.ssa/.vtt`（`FileService.List` 分页）与设备 `player/subtitle_get_list` 登记的 `subtitle_path`，按 `BuildSubtitleTracks` 去重与 `ScoreSubtitleMatch` 匹配度排序（同名 100、语言后缀 90、同集同前缀 85，集数冲突记 0 防串集）；默认只自动选 `AutoMatch`（评分 ≥60）轨道，手动选择记 `manualSubPath` 不被自动覆盖，切集清空。字幕正文经 `ReadSubtitleText` 走 WebDAV 读取（≤16 MiB，UTF-8/UTF-16 LE/BE/GB18030 解码）并用 `ParseSubtitleCues` 解析 SRT/WebVTT/ASS；`subTextSig` 经 `WatchFunc` 订阅 `VideoPlayer.Position()`（自带季度秒刷新）计算 `SubtitleTextAt(pos, offset)`，在视频画面上方绝对定位叠加半透明黑底白字渲染；提供「无字幕」、延迟 ±0.5s 微调与字号循环。
  - 在线字幕：`player/subtitle_search_online {keyword, video_path}` 只读返回 `{subtitle_list:[{name}]}`；点选结果时调 `player/subtitle_add_online {keyword, index, video_path}`（**必须**传产生该结果列表的关键词 `onlineResultKey` 与原始下标 `index`，不能传用户后续改过的输入框文字；NAS 会把 `.srt` 下载到视频所在目录并登记进字幕列表）。该接口 `data` 实测为 JSON **数组**且落盘有副作用，所以 `nas.SubtitleAddOnline` 用非重试 `c.Do` 和 `any` 接收响应。`subtitle_delete` 已从协议与真机闭环确认参数 `{video_path, index}`，但为避免误删用户字幕文件未在界面开放。
  - 本机 MF `VideoPlayer` 不提供内封字幕轨/音轨选择接口，界面字幕面板明确提示内封图形字幕或切音轨用「外部播放」。设备内部转码（`player/transcode_*`）、清晰度切换与 `mediacenter/file_update_last_seen` 最近观看上报经用户确认**暂不推进**。
  - 全屏与画面点击（`wall_player.go`）：非全屏用常规 `Column` 排顶栏/视频区/底栏；全屏时顶栏与底栏不进入 `Column` 流布局，而是 `Position(Absolute)` 悬浮叠在铺满整屏的视频区之上，由 `chromeVisibleSig` 控制挂载——`setupWallImmersive` 用 250ms `c.After` 泵计数，静止 3 秒（12 tick）自动隐藏控制栏并置 `cursorHiddenSig` 使根 `panel` `style.Cursor` 输出 `style.CursorNone` 隐藏鼠标指针，根 `panel.OnPointerMove`（MyGo 沿 hover 父链派发给首个 `onMove` 监听者）任意移动立即唤醒；字幕/选集面板打开期间不计闲置。`videoArea.OnPointer` 处理 `PointerPress` 且 `Button==0`：`Clicks==2` 切全屏并执行一次播放切换（抵消首击的播放切换，净效果只切全屏），其余单击切播放/暂停；顶/底栏行容器与字幕/选集面板根容器自带 `OnPointer` 吸收空白处点击，避免点按钮或面板背景误触暂停；上下集按钮 `Disabled` 闭包内必须读 `wp.itemSig.Get()`（不能只用 `Peek`）以订阅切集刷新。
- 插件页只包含迅雷与百度网盘；应用中心、插件市场、插件安装卸载管理与摄像头入口不纳入当前版本。
- 迅雷、百度网盘的第三方 OAuth 跳转由插件页面发起，客户端负责回调地址拦截与授权结果回传。

### 日志与路径

- 程序采用便携模式，运行数据根目录位于可执行文件同级目录（`os.Executable()` 所在目录）；环境变量 `MINAS_DATA_DIR` 用于开发与测试覆盖该目录。
- 配置写 `<数据目录>/config.json`，本地传输队列写 `<数据目录>/tasks.json`，缓存写 `<数据目录>/cache/`，日志写 `<数据目录>/logs/`。`config.json` 顶层 `download_dir` 保存文件页最近选择的本地下载目录；**`config.Config` 新增字段必须同步修改 `config.Save` 中手工构造的 `snapshot` 字面量与 `Config.Normalize`**，否则 `config.Save` 会静默丢弃该字段；应用层新增持久化字段一律在 `s.configMu` 内 `loadConfig` 合并后 `config.Save`，保留设备、外观与窗口状态。
- 日志字段包含时间、级别、方法、路径、耗时、错误码与脱敏标识。
- 日志脱敏覆盖 token、Cookie、Authorization、证书内容、私钥与设备 UID 的中间片段。
- 测试使用 `t.TempDir()` 创建临时数据目录与配置目录。
- 本地传输队列状态机在 `internal/app/transfer.go` 与 `transfer_worker.go`：接口提供 `PauseTransfer`、`ResumeTransfer`、`CancelTransfer`、`RetryTransfer`。`canceled` 只作为活动 worker 退出清理前的内部临时标记，不进入 `TransferTasks` 快照或 `tasks.json`；无活动 worker 的取消立即删除条目与下载 `.part`。暂停递增 `entry.runID` 并置 `State=paused`，旧 worker 退出时若发现 `runID` 或 `workerDone` 已不匹配则直接返回、不改写当前状态；继续先置 `pending` 并启动新 worker，新 worker 在锁内等待旧 `workerDone` 关闭后再占用 `workerDone`/`cancel` 进入运行，防止两个写流同时写同一 `.part`。下载暂停/重试保留 `.part` 并同步 `.part` 大小，上传暂停/普通失败保留远端 `.temp_upload_dir/.temptd_*` 临时文件（取消任务才删除），继续/重试先 HEAD 临时文件取 `Content-Length` 作 offset，再以 `Content-Range: bytes offset-(size-1)/size` 续传（offset>0 时比对本地 XXH3-64 与设备 `xxHashsum`，不一致删临时文件报错以便下次重头来）；`RetryTransfer` 只接受 `failed`，`ResumeTransfer` 只接受 `paused`。重启加载时 `running`/`pending` 转为失败可重试，`paused` 保持暂停，`canceled` 直接丢弃并重写清理后的持久化文件；活跃取消条目保留在内部 `entries` 直到 worker 关闭文件句柄并删除 `.part`，避免同名 `LocalPath` 被新任务复用冲突。涉及状态切换的改动需跑 `go test -race ./internal/app`。
- 文件与文件夹下载：`TransferService` 提供 `DownloadDirectory(ctx)`、`SaveDownloadDirectory(ctx, dir)`、`SubmitDownload(...) (DownloadSubmitResult, error)` 与 `ClearFinishedTransfers() int`。`SaveDownloadDirectory` 校验已存在本地目录并在 `s.configMu` 下合并写 `config.json` 的 `download_dir`；`DownloadDirectory` 在目录失效时回退并创建便携 `download/` 供选择器初始打开，不在读取时覆盖配置。UI 文件下载统一经 `internal/ui/views/download_picker.go` 的 `fileRequestDownload`：读记忆目录 → `sh.pickDownloadDirectory`（默认 `mygo.Dialog.Open`，`Directory: true`、`DefaultPath`）→ 取消则不下单不改配置 → `SaveDownloadDirectory` → `SubmitDownload`；并发选择由 `m.downloadPicking` 防重入，结果用 `downloadSubmitSummary` 汇总提示新下载数、跳过同名同大小数、队列中已有数与自动改名数量及首个 `原名 → 新名` 示例。**系统原生对话框必须可注入**：测试设置 `shell.downloadDirPicker` 返回合成路径，严禁在 `ui.NewTester` 测试中打开真实系统对话框。冲突与文件夹规则在 `internal/app/download_folder.go` 的 `planDownloadBatch`：分页跟随非空 `NextToken`（不只看 `HasMore`）、含隐藏项、保留子目录与空目录、同名顶层目录合并到 `<所选目录>/<安全文件夹名>`（目录本身不加 ` (n)`）；**文件级冲突严格按本地目标目录文件名比对**：磁盘上同名且 `info.Size() == expectedSize` 直接跳过（`DownloadSkipSameSize`），同名但大小不同或同名是目录则自动改名为下一个未占用的 `名称 (n)`（`DownloadRenamedItem` 且任务 `Note` 写入持久说明并在行内展示）；同批新任务路径用 `usedFiles` 防互相覆盖（同批重复目标名加 ` (n)` 并记提示），活动队列（pending/running/paused）已占用同一目标路径则跳过（`DownloadSkipQueued`）。改名候选必须同时避开磁盘 `os.Stat`、`usedFiles` 与队列占用，绝不覆盖已有文件。文件名清洗 `sanitizeLocalDownloadSegment`（非法字符、`..`、Windows 保留名），可疑跨父目录 `entry.Path` 用 `joinDevicePath` 重建。提交用 `st.commitDownloadBatch` 批量 `insertEntryLocked` 后一次 `persistLocked()`，失败回滚本次新建的空目录。`ClearFinishedTransfers` 只删 `completed`/`failed`/`skipped` 记录、保留 `pending`/`running`/`paused` 与清理中的取消墓碑、不删已下载文件，并删除被清失败任务的残留 `.part`，一次持久化后推送。
- `ui.For` 的 item 只能放稳定身份字段（如任务 ID 字符串列表）：MyGo `ui.For` 在同 key 的 item 不相等（`same` 失败）时会直接 `Dispose` 并删除整行 group，若把含 `DoneBytes`/`BytesPerSecond` 的 struct 作为 item，每 200ms 进度推送都会销毁重建按钮，吞掉按下与抬起之间的鼠标点击（表现为取消/暂停要点好几次）。动态行内文字/进度用属性绑定闭包读取当前值，操作按钮组用 `ui.DynamicOn(func() string { return state }, fn)`（只在 `State` 变化时重建），状态徽章用 `components.SoftBadgeDynamic` 属性绑定；`localTaskRow` 回归测试 `TestTaskCancelOnceWhenProgressArrivesDuringPress` 模拟按下取消后连续来进度再松开，必须一次触发。

## 前端实现约定

- 页面位于 `internal/ui/views`，按相册、文件、任务、插件、设置拆分。
- 右侧应用区统一按 12 列网格定位（`components.PageScroll`、`PageFill`、`PageGrid`、`PageGridFill`、`GridCell`、`GridCellDynamic`）：所有页面经统一外边距进入功能区，工具栏、主内容、详情等区域分别占据完整网格单元，横平竖直；工具栏按固定列跨度排在整行内，同行等高、同列对齐；页面内容放在 `components.Panel` 底层卡片内，不在没有底层卡片的裸区域堆叠元素。工具栏优先在单张 `Panel` 内用留白、`1px` 分隔线与主次按钮分级组织功能，避免多个带边框的 `ToolGroup` 小框嵌套在大卡里；`ToolGroup` 只用于确需独立边框分组的场景。按钮层级固定为：主操作 `components.SoftButton`、普通次级操作 `components.SecondaryButton`（含动态文案版 `SecondaryButtonDynamic`）、危险操作 `components.DangerButton`；视图、筛选、来源切换优先用 `components.Segments`（基于 `ui.RadioGroup` + `ui.RadioBase` 自绘分段轨道，选中高亮直接绘制在选项自身背景上并使用 `AccentPill` 高对比配色；不用 CrychicUI `choice.Segments` 的绝对定位滑块与投影，避免高亮视觉偏移和滑动动画遮挡相邻选项）。列表表头与数据行共用同一套 CSS Grid 列轨道（`style.Columns` + `style.Tracks`），行不高亮时不加边框，保证表头与所有条目内容左缘逐列对齐。
- 文件页布局与交互：工具栏为两行命令区加内部分隔线（第一行标题与计数摘要、后退/前进/上一级与面包屑、上传与新建文件夹；第二行刷新、回收站、排序、隐藏文件、列表/网格、多选）；详情侧栏只在 `m.detailPanelVisible()` 为真（已选中文件或文件夹、非回收站、非多选）时挂载，未选中或详情关闭时主内容占满 12 列，详情打开时主内容 `theme.FileMainSpan`、详情 `theme.FileDetailSpan`；多选模式直接把工具栏第二行替换为 `filesBatchBar` 批量操作条，不额外增加工具栏行数。列表引导列在非多选时显示类型图标（`fileCategoryIconName` + `components.Icon`），多选时显示勾选圆标；轨道为引导列、名称弹性列、大小、时间、标记（回收站为原目录弹性列），浏览表头点击调用 `m.setOrderBy`。详情栏右上角「关闭」调用 `m.clearDetail`，`m.setSelectMode(true)` 与切路径/回收站也会清空详情；右键文件夹菜单提供「详情」（`m.setDetail`）打开「文件夹详情」面板（含「下载」按钮）。网格卡片用换行 flex 弹簧宽度：`Basis(FileGridCardMinWidth)` + `MinWidth(FileGridCardMinWidth)` + `MaxWidth(FileGridCardMaxWidth)`（184~256）+ `Grow(1)`，使每个弹性行（含不满的末行）在最大宽度内把剩余宽度分配给该行卡片；不用 CSS Grid `RepeatAutoFit`（只折叠全行全空的轨道，无法拉伸多行网格末行）。窄屏防重叠：面包屑用 `filesBreadcrumbItems`（放在 `ui.Dynamic` 内响应 `pathSig`/`rootsSig`，超过 `FileBreadcrumbMax` 折叠中间层为带底 `…` 胶囊，分隔符 `NoShrink(true)`，各段 `SingleLine(true)` + `Overflow(style.Clip)`，容器 `Basis(0)` + `Grow(1)`；静态 `Children` 里读 signal 不会重跑，必须经 `ui.Dynamic`），工具栏第一行导航容器 `Basis(FileToolbarNavBasis)` 过窄时整体换行；列表单元格 `fileListCell` 统一 `Overflow(style.Clip)`，表头 `ButtonBase` 必须显式 `NoShrink(false)` + `Width(style.Fill)` 覆盖其默认 `NoShrink(true)`，固定列宽由 `FileColLead/Size/Time/Flags` 控制。文本预览用固定 `FilePreviewHeight` 的只读 `ui.TextArea`（绑定 `previewTextSig`，不套内层 `ScrollView`），依靠其只排版可视段落的懒排版避免窗口缩放时对长文本全量换行；后端 `Preview` 用 `Range: bytes=0-…` 只取前 256 KB 原始字节前缀，经 `decodeTextPreviewPrefix` 解码 UTF-8（含 BOM）/UTF-16 LE/BE（含 BOM 或交替 NUL 特征识别无 BOM 文本）/GBK（GB18030 解码器超集），截断处对齐完整 UTF-8/UTF-16 码元/GBK 双字节边界，并用 `sanitizePreviewText` 清除 NUL 及其他非空白 C0 控制字符——DirectWrite 对密集 NUL 文本逐行布局单帧可达 200ms 以上，切勿把未解码的 UTF-16 原始字节直接转 string 展示。`m.setDetail` 对已打开的相同路径保持幂等：目标未变化时不得把 `detailSig`/`previewSig` 重置为 `Loading` 再写同值 `detailTargetSig`/`previewTarget`（信号相等不触发 `NewAsync` 重拉，会永久卡在加载态）。方向键移动选中框：列表内容外层 `listBox` 为 `.Focusable().Label("文件列表")` 并在挂载时通过 `ui.Effect` 聚焦一次（否则刚点左侧「文件」导航时焦点在侧栏 FocusGroup，方向键会先移动侧栏焦点），其 `OnKey` 对无修饰键的四个方向键调 `m.moveSelectionByKey` 并返回 `true`（先于 `groupKeys` 与 `ScrollView` 滚动消费），另有 `ui.Shortcut` 兜底非焦点组按钮场景；`moveSelectionByKey` 列表上下（及左右）步进 1、网格上下按 `fileGridColumns(gridWidthSig)` 步进列数、左右步进 1，非多选调幂等 `setDetail`、多选替换勾选项，写 `revealPathSig` 由各行/卡片 `ui.Watch` 调 `ScrollIntoView` 滚入可见区，到末尾且 `HasMore` 时触发 `startLoadMore`；模态弹窗与文本输入由 MyGo 自行拦截，不要绕过。内置图片查看器：`files_rows.go` 行与卡片 `OnPointer` 判断 `ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && isImageFileEntry(e) && !m.selectMode.Peek()`（注意 `OnPointer` 只派发给最内层可交互 target 不冒泡，测试模拟真实双击用同坐标连续 `tt.ClickCount(p, 1)` + `tt.ClickCount(p, 2)`，MyGo 会按上次目标元素折算单次合成 `ClickCount(p, 2)` 的 Clicks），详情预览双击与「大图查看」按钮、右键「打开大图」也调 `sh.openFileImageViewer`；查看器用独立 `DialogBase` 模态层（`file_image_viewer.go`，挂在 `home.go` 根部 `sh.fileImageViewerLayer()`），先用已加载图片立即打开并显示进度 `Preview` 缩略图，后台 `fetchDirectoryImageEntries` 按当前排序跟随非空 `NextToken` 分页拉全目录图片（去重并限制最大页数）后按当前 Path 保持索引；原图走 `FileService.OriginalImage`（复用 `OriginalPreview`：HEIC/HEIF/AVIF 取设备 preview 转码图，其余 WebDAV 原图），经 `decodeFileViewerImageSource` 先 `DecodeBitmapScaled` 再回退 `DecodeImage`（支持 SVG）；查看器内 `OverlayShortcut` 处理 Left/Right/Home/End/Escape，`OverlayShortcut` 优先于窗口快捷键且模态层暂停底层 `ui.Shortcut`，避免翻图时移动背后文件选中框。
- 任务页布局与控制：使用 `components.PageFill` 固定顶部命令面板和内部滚动列表，「本机传输 / 设备任务」经 `components.Segments` 切换，各自独占 12 列内容面板。本机任务行固定 5 条轨道（引导图标、名称/副标题弹性列、进度弹性列、状态列 `theme.TaskStatusColW`、操作列 `theme.TaskActionsColW`），状态徽章在状态列内左对齐，主按钮（暂停/继续/重试）在操作列内左对齐、取消按钮紧随其后，禁止把状态徽章与数量不定的按钮混在同一靠右容器里；视图测试断言徽章与主按钮左缘坐标一致。本地传输通过 `transfer.SubscribeTransfers` 订阅并在 `ui.OnCleanup` 释放，回调经 `c.Post` 回主线程写信号；界面仍防御性过滤 `TransferStateCanceled`，点击取消先本地移除再调用 `CancelTransfer`。状态标签统一用 `components.SoftBadge`（高对比软色底 + 状态圆点），不在界面直接暴露原始英文 `status`，也不把成功任务的 `ErrMsg`（如「成功/success」）渲染为错误；设备任务按 `isActiveDeviceTask` 的 `status` 终态划分进行中/历史并去重。底部 `statusBar` 在有进行中/排队任务时显示「传输中 N」入口跳转任务页。设备任务行同样固定 5 条轨道（末列 `theme.DeviceActionsColW`），按钮组经 `ui.DynamicOn` 按 `deviceTaskControlKey` 重建；暂停/继续/取消调用 `TransferService.CtrlDeviceTasks`，历史行「移除记录」先本地移除再调 `DeleteDeviceTaskHistory`，清除全部成功/失败历史走 `ClearDeviceTaskHistory` 并经二次确认弹窗。侧栏使用 `components.SideNavBadged`（任务项右侧角标绑定 `sh.taskActiveCount`，经 `app.ActiveTransferCount` 统计运行+排队任务），保留根 `FocusGroup(ui.Vertical)` 与 `.Label(it.Label)`；`Home()` 在窗口生命周期内常驻订阅 `SubscribeTransfers` 并用 `transferTransitionNotifier` 做状态迁移去重（初次快照历史终态不通知），完成/失败合并发一次应用内 Toast 与桌面通知（`sh.desktopNotifier` 可注入，默认 `mygo.NewNotification` 包 recover 与 `NotificationsSupported` 判断）。退出确认在 `internal/ui/ui.go` 的 `mygo.App.OnBeforeQuit` 拦截（`SessionEnding` 或 `shell.AllowQuit()` 直接放行），有活跃任务时 `PreventDefault` 并调用 `shell.RequestQuitConfirmation` 弹「暂停并退出」框；确认后先 `PauseTransfer` 活跃任务再调用 `sh.quitApp`（测试注入 `quitApp`/`desktopNotifier`，绝不真实退出测试进程或弹系统通知）。相册批量下载与查看器原图下载在 `sh.transferService != nil` 时统一调 `SubmitDownload(ctx, specs, "")` 入队，为 nil 时回退 `AlbumService.DownloadMany`/`DownloadPhoto`。
- 视图按 MyGo 的状态驱动方式编写：视图函数声明布局与组件，MyGo signal 驱动更新，事件回调调用 app 接口或更新 signal。
- 可复用组件位于 `internal/ui/components`，对外暴露项目内的组件 API，内部调用 CrychicUI。页面通过组件封装实现按钮、输入框、列表、弹窗与提示。
- 设计 tokens 位于 `internal/ui/theme/tokens.go` 与 `theme.go`，覆盖字号、间距、圆角、布局尺寸、颜色与玻璃参数。字号从 `FontBase` 派生，间距使用 4 DIP 刻度；页面与组件引用 token，不写散装字号与间距字面量。
- 全局界面缩放使用 `ui.Context.SetZoom`，布局继续按 token 派生；普通非同行按钮与标签使用内边距或最小高度由内容撑开，**同一工具栏行内的按钮与分段选择器统一使用 `theme.ControlHeight`（36）显式高度保证顶底齐平**，按钮内容 `Align(Center)` + `Justify(Center)`；`components.Segments` 轨道自身必须带 `s.AlignSelf(s.Center)` 与固定 `theme.ControlHeight`，内部选项高亮用选项自身的 `s.Background`/`s.BorderColor` 绘制，标签 `Align(Center)` + `Justify(Center)` 居中，禁止再叠加绝对定位滑块层（高亮像素包围盒中心与选项中心重合由 `controls_test.go` 断言，`Y` 与高度一致性由 `toolbar_alignment_test.go` 在宽屏与 1042 窄屏断言）。
- 毛玻璃分层使用：主窗口通过 `WindowOptions.Vibrancy` 使用系统 Acrylic 材质；侧栏与卡片通过 `components` 内的 `frostedGlass` 材质叠加 `plugins/glass` 的纯模糊（`glass.Blur`）与 `theme` 色调，边框由元素自身的 `BorderWidthThin` 与 `CardBorder` 绘制，使模糊、色调与边框共享同一圆角；`HostBackdropBrush` 双窗口方案保留给非激活浮窗需求。
- 窗口背景由 `components.Backdrop` 按 `config.json` 中的 `appearance` 配置绘制，支持极光光晕、系统壁纸、自定义图片与纯色四种模式；图片与光晕层之上铺全屏 `glass.Blur` 基础模糊层，再叠顶部 `wash` 色调遮罩，使侧栏外缝与面板间隙同样呈现磨砂底面；侧栏、底部 `GlassBar` 状态栏与信息卡片共用 `CardOpacity` 与 `BlurRadius` 材质参数；外观参数通过 `app.AppearanceService` 读写，设置页提供实时预览与持久化，壁纸图片由后端解码后经 `ui.NewAsync` 异步加载并在 `WatchFunc` 的 `apply`（主线程）中写入 `bmSrc` 信号，`ui.Image(bmSrc)` 直接绑定信号并配 `ContentTransition` 过渡；图片控件禁止绑定一次性的 `bitmap.Peek()` 放在静态 `ui.Show` 分支里（`Show` 条件从 false 变 true 后不再重跑，换图会停留在旧位图），壁纸组件的回归测试 `backdrop_test.go` 用纯 CPU 渲染像素断言不换模式只换路径时颜色从红变蓝。`applyWallpaper` 在路径非空时同步把背景模式切到 `BackgroundImage`，浏览选图与手动应用图片后立即生效。
- 监控与信息展示类卡片使用 `components` 中的静态卡片容器（`SummaryCard`、`InfoCard`、`Panel` 等），鼠标悬停保持原位；悬停位移反馈只用于带点击跳转行为的卡片。`InfoCard` 横向键值项使用等宽列（`Grow(1)` 搭配 `Basis(0)`）并统一左对齐，列间距固定 `theme.Space4`，末项不靠右对齐。
- 毛玻璃卡片（带 `Material` 图层）内的自绘曲线、圆环等内容在数据变化时重新调用 `Element.Draw(fn)` 触发 `dirtyPaint` 刷新材质图层缓存；`Element.Repaint()` 只设 `dirtyRedraw`，在材质图层下会复用旧缓存导致曲线不刷新。设备 `disk.hibernate` 字段表示硬盘休眠功能开关，局域网 HTTP 接口未提供盘片实时启停状态，界面以「休眠开关」标注并配 tooltip 说明。UPS 局域网状态只取 `get_device_status` 的 `ups.health` 与 `ups.status` 两个字段（官方主客户端的 UPS 健康检查同样只读这两个字段，并在 `status == "enable"` 且 `health != "health"` 时生成电池健康异常通知）；实测 `POST /system/get_ups_status` 在当前固件无论纯 mTLS、带插件 token、GET/POST 或官方 UA 均返回 403 空响应体（与未注册 LuCI 路径一致），局域网接口不提供电量百分比、电压或续航分钟数，界面以 tooltip 说明数据范围。存储池容量圆环使用自绘组件 `components/storage_donut.go`（双段极坐标圆弧加 `Draw` 刷新），不用 CrychicUI `chart.Donut`，避免其内部写死的 `FontWeight(Bold)` 中心文字脱离全局字重控制。
- 应用显示名称统一取 `theme.AppName`（当前为 `MINAS`），窗口标题由 `ui.Run` 设置并调用 `Window.SetIcon` 设置运行时图标；内嵌图标位于 `internal/ui/brand`（SVG 与 PNG 通过 `//go:embed` 嵌入），源生成器位于 `scripts/genicon`（造型为左右并排复制同款的两块绿色竖向硬盘盘位：绿色托架 `#26A66B`、深绿把手槽 `#187A4C`、底部青色指示灯 `#5CF2EC`，两边颜色完全一致，全部由 `shapes` 数组统一渲染 SVG、PNG 与 ICO）；任务状态等语义徽章使用 `components.SoftBadge`（软色底加圆点，配色取 `theme.AccentPill*`、`theme.DeltaUp*`、`theme.DeltaDown*` 与 `theme.WarningBadge*`），其他徽章使用 `theme.DeltaColors` 定义的高对比配色（文字与底色对比度不低于 4.5）；速率趋势图由 `components.ThroughputChart` 自绘坐标轴与面积曲线，横轴刻度数量由 `ChartMaxXTicks` 控制。
- 界面字体由 `appearance.font_family`（字体族或逗号字体栈）、`appearance.font_weight`（100 到 900 的数值字重，0 规范化补 400，`app.NormalizeFontWeight` 统一收敛）与 `appearance.font_file`（外部字体文件路径）配置，默认栈为 `theme.DefaultFontStack`（MiSans 优先，回退 Noto Sans SC 与微软雅黑 UI）；启动时在 `SetThemes` 前扫描注册 `fonts/` 目录（程序同级、上级或当前目录下）的本地字体文件（同族多字重 MiSans 静态字体按字重面注册到同一字体族），`ui.RegisterFont` 统一在主线程调用；全局基础字重由 `Home` 根节点 `style.FontWeight` 继承下发给未显式设置字重的文本（`textStyleOf` 从叶子向上取最近字重）；实测本仓库 MiSans 静态与可变字体的内部 `wght` 轴坐标范围为 150~700（Light=250、Regular=330、Medium=380、Semibold=520、Bold=630、Heavy=700），`theme.MapFontWeightForStack(css, stack)` 在字体栈含 MiSans 时按分段线性锚点把标准 CSS 100~900 换算到该内部刻度（使 300/400/500/600/700 精确命中 250/330/380/520/630 字体面），其他字体保持标准 100~900；显式加粗的重点文字统一使用 `theme.EmphasisWeight(s.Bold)` 替代写死的 `FontWeight(Bold)`，先按 `目标 CSS 字重 + (基础 CSS 字重 - 400)` 计算偏移（收敛在 100~900）再经 `MapFontWeightForStack` 映射到字体坐标，`Home` 通过 `theme.SetBaseFontWeightSource` 注入 `(基础字重, 字体栈)` 响应式源，调细或调粗时正文与重点字同步变化；设置页「界面字体」面板提供细体(300)、常规(400)、中等(500)、半粗(600)、粗体(700) 按钮与实时字重预览行，并通过 `theme.BuildFontStack` 为单一字体补齐中文回退。
- 全局主题模式由 `appearance.theme_mode` 配置，取值 `system`（跟随系统，默认）、`dark`、`light`；`Shell.Home` 的 `ui.Effect` 读取它并调用 `c.SetThemes` / `c.SetTheme` 作用于整个窗口，卡片、文字、弹窗、查看器统一跟随窗口 `Theme().Dark`（查看器配色板由 `theme.ResolveViewerPalette(dark)` 提供）；设置页「主题模式」面板与查看器顶栏「主题: …」按钮修改并持久化同一个 `appearance.ThemeMode`，两边保持同步。
- 主窗口尺寸与位置通过 `mygo.App.SetWindowStateStore` 与 `WindowOptions.StateKey`（值为 `"main"`）记忆，适配器在 `internal/ui/window_state.go`，持久化到便携 `config.json` 的 `window_states` 字段；`app` 层读写窗口状态时持 `configMu` 锁并合并写回，保留设备与外观字段，MyGo 负责屏幕可见范围校验。
- 概览局域网快捷访问通过 `app.AccessService`（`AccessInfo`、`OpenSMB`）提供：SMB 地址只取后端校验过的局域网 IP 字面量构造 `\\<ip>`，用 `explorer.exe` 打开；WebDAV 凭据由 `get_pool_info` 提供，密码在界面默认掩码显示并支持显隐与复制；剪贴板写入统一走 `ui.Current().WriteClipboard`。
- MyGo `Async.Get()` 在请求失败时会抛出异常交给上层 `ui.Errored` 边界，未捕获时导致程序 panic；网格缩略图与查看器等需要容错展示的后台异步统一让 `fetch` 返回带 `ErrText` 字段的结果结构并保持 `error` 返回 `nil`，通过 `ui.WatchFunc` 的 `apply` 在主线程更新信号。`WatchFunc` 的 `compute` 只读、`apply` 里写信号；切片状态信号使用 `ui.NewSignalFunc` 搭配 `slices.Equal` 或自定义相等函数。
- 相册列表使用 `ui.List` 配合 `.Header(fn)` 吸顶分组头与按天分块的 `albumRow`（字段全部可比较，`Version` 随当天照片加载递增，行内容变化时 MyGo 自动重制该行并触发行内 `ui.OnCleanup`）。后台请求调度在 `c.After` 定时器回调里进行，缩略图 `ui.Image` 绑定 `*ui.Signal[ui.ImageSource]`。
- 相册页先展示相册选择页（`inAlbumSig` 为 `false` 时渲染 `album_picker.go` 的分组封面卡片），点选相册后 `m.enterAlbum(uuid, name)` 设置 `albumUUID` 并加载该相册时间线，工具栏「返回」或切回相册标签页调用 `m.showAlbumPicker()` 返回选择页；时间线、照片列表与批次拉取统一经 `m.filter()` 传递当前相册 `UUID`（默认 `"1"`）。相册选择页用 `app.AlbumService.Albums` 获取 `AlbumSummary`，按 `buildAlbumPickerGroups` 分成系统、我的、备份、人物、旅行、智能分类等顶层分组，超过 `theme.AlbumGroupPreviewCount`（12 个）的分组先展示前 12 张封面卡并提供「展开全部 N 个 / 收起」按钮（状态存于 `m.expandedGroups`）；所有 `PhotoCount+VideoCount==0` 的相册（除 `UUID=="1"`）集中进末尾「空相册」分组并默认收起；封面缩略图复用 `Thumbnail` 与 `cover_path`/`cover_mtime`/`cover_size` 缓存键。
- 相册视图分方格（按日分组）与瀑布流（Justified 等比高度行，按 `groupBy` 支持日/周/月/年分组，默认按月，分组按钮顺序固定为日、周、月、年）；分组键统一带粒度前缀（`d:`、`w:`、`m:`、`y:`）存入 `m.photos` 共享缓存，周分组在客户端按 ISO 周（周一至周日）聚合日时间线（设备 `period:"week"` 返回 1601），分组内照片用组末微秒游标加组内总数通过 `app.AlbumService.PhotosForSpan` 一次拉取跨天连续列表；批次泵按粒度限制拉取批大小与预取范围。缩略图与查看器跨天续载共用 `viewerGroupKeys` 分组键序列。
- 日期跳转使用 `components.DateJumpPicker`（自绘月历弹层，尺寸与配色 tokens 见 `theme/tokens.go` 的 `Calendar*`）：弹层 `panel` 使用透明背景加 `frostedGlass` 材质（模糊半径 `PopoverGlassBlur`、色调不透明度 `PopoverGlassOpacity`、圆角 `RadiusCard` 与 `CardBorder` 边框），避免回退为 `Popover` 默认不透明底色；日视图为 36×34 格子与周一开头的中文星期栏，有内容的日期下方显示圆点，今天带主题色描边、选中日期使用 `AccentPill` 高对比样式；顶部「选择年份」「选择月份」按钮分别进入 12 年网格与 12 个月网格，选年份后自动进月网格再选月回到日网格，左右翻页按钮按当前层级步进月、年或 12 年；底部「今天」按钮直接跳转今天。日格子在 `OnClick` 中直接回调 `OnPick` 并关闭弹层，不使用 `Watch` 监听选中信号；选中日期经 `m.jumpToDate` 按当前粒度定位分组并滚动。CrychicUI 组件包只在 `internal/ui/components` 导入，视图函数体内不直接写信号（`mygo vet` 会报错）。
- 右键菜单使用窗口内主题绘制的 `Element.PopoverMenu`；多选状态存放在 `ui.Set[string]` 与 `selectModeSig`。缩略图卡片 `thumbnailCell` 支持长按进入多选：MyGo 自带 `OnLongPress` 只服务触屏手指，桌面鼠标用 `OnPress` 配合 `c.After(theme.AlbumLongPressDuration)`（500ms）定时器实现；定时触发后进入多选并勾选该照片，设置 `longPressed` 标记在随后的 `OnClick`（`OnPress(false)` 先于 `OnClick` 同步执行）中吞掉一次点击，避免松手误开查看器或取消勾选；`OnPress(false)`、下一次按下与 `ui.OnCleanup` 都会取消未触发定时器。多选状态下左上角原「返回」按钮切换为「退出多选」（调用 `m.setSelectMode(false)`，停留在当前相册时间线），右上角批量栏不再重复放退出按钮；相册页通过 `ui.Shortcut(0, ui.KeyEscape, ...)` 支持 Esc 退出多选，回调里跳过查看器打开或删除确认弹窗打开的情况。列表行内的文字小按钮使用 `components.StaticPill`（普通容器与静态文案，通过 `ui.Show` 分支切换），选中圆标对勾使用 `Draw` 自绘路径；徽章与小胶囊底色文字遵循高对比组合，避免半透明蓝底叠蓝字导致对比度不足。删除（批量右键删除与查看器内删除）成功后调用 `m.removePhotos` 在已加载缓存中原地剔除照片并更新计数与行列表，再递增 `reloadTick` 后台刷新时间线；删除路径不调用 `resetContent`、不改 `readySig`，使虚拟列表保持挂载并由 MyGo 行键锚定当前顶部可见行，滚动位置不回到顶部。
- Live 实况照片播放通过 `AlbumService.LiveVideo` 返回 `LiveVideoSource`：小米 Motion Photo 的短视频直接内嵌在 JPEG 末尾（`nas.ExtractEmbeddedVideo` 按 `ftyp` 盒子大小与品牌定位起点并按 MP4 盒子边界裁齐），提取结果按 `path|mtime|size` 键存入 `liveMP4` LRU 缓存；JPEG 无内嵌视频且有 `mov_id` 时走 `info_member` 解析配套视频路径再复用 `VideoStreamURL` 流代理。查看器 `live_pane.go` 的 `livePhotoController` 在内存中用 `video.OpenData` 打开 `MP4`（备用 `video.OpenURL` 播放 `StreamURL`），主线程管理 `VideoPlayer` 生命周期，进入 Live 照片自动播放一次，底栏「播放实况 / 停止实况」按钮与空格键控制播放，自然播完（`Ended()`）或停止时关闭播放器回到静态图片；查看器未播放实况时保持原有缩放平移交互。
- 视频播放通过 `AlbumService.VideoStreamURL` 返回本地回环 HTTP 流地址：`nas.MediaProxy` 监听 `127.0.0.1:0` 随机端口并使用随机令牌路径前缀，只接受 GET/HEAD，上游走 `nas.OpenWebDAVStream`（mTLS + Basic，支持 401 刷新重试），按扩展名修正视频 `Content-Type` 并透传 `Last-Modified`/`ETag`（**不要加 `Cache-Control: no-store`**）。**顺序 Range 上游复用（解决高码率 MP4 卡顿的关键）**：`internal/nas/media_session.go` 的 `sequentialStreamOpener` 对每个视频路径维护一条可复用的上游 `Range: bytes=<pos>-` 长流——Media Foundation 对非 FastStart MP4 会发大量 64 KiB 级碎 Range（真机 A/B/C 实测每请求新开上游 GET 导致吞吐卡在 1~1.5 MB/s 形成 16 秒中 7 秒卡顿，改为复用上游长流后 16 秒全 1.00s/s 0 卡顿）；相邻 Range 起点在当前游标之后且间隔 ≤16 MiB 时 `io.CopyN` 跳过后直接续读同一 `rc`（段内 `io.LimitReader` 精确限长，按上游 `Content-Range` 解析总大小回填 `Content-Length`/`Content-Range`），向后跳或跳远才重开上游流；共享上游请求必须用 opener 独立生命周期 context（**不能传单次本地请求的 `r.Context()`**，否则首个本地请求结束 context 取消会把共享流掐断）；每段返回的 wrapper `Close` 只解锁不关闭共享 `rc`，空闲 60 秒/超 8 条目 LRU 或 `MediaProxy.Close` 时关闭底层流；HEAD、多区间请求、上游返回非 206 或无合法 `Content-Range` 时一律回退原样透传。查看器在 `video_pane.go` 用 `ui/video.OpenURL`（Windows Media Foundation）在主线程创建 `ui.VideoPlayer` 并用 `ui.DynamicOn` 绑定重建 `ui.Video`，所有播放器方法在主线程调用，切换照片与关闭查看器时通过 `Watch` 与 `ui.OnCleanup` 关闭播放器停止声音。`OpenExternalVideo` 优先调用本机 PotPlayer 打开该本地流 URL，未安装时使用 `rundll32.exe url.dll,FileProtocolHandler` 调系统默认程序。
- 动效参数集中在 `internal/ui/theme/motion.go`（时长、位移、错落步长与按压缩放比例），样式与封装集中在 `internal/ui/components/motion.go`：`PageSwitchStyle` 通过 `ui.Animate` + `s.Enter/s.Exit` 做页面分支淡入淡出与轻微上浮，需放在持续存在的父容器内供 `ui.Show` 切换；`PressMotionStyle` 用 `s.Pressed(s.Scale)` 与 `ui.Snappy` 提供按压回弹，不触发布局跳动；`Arrive`（封装 `kit.Arrive`）与 `StaggerDelay` 用于相册分组首次挂载的错落入场；`PopoverMotionStyle` 与 `ViewerDialogMotionStyle` 分别用于浮层与查看器开合过渡（查看器 `DialogBase` 背景随面板 Enter/Exit 自动淡化）。CrychicUI `kit` 包只在 `components` 导入。
- 强调色软按钮与选中胶囊（`SoftButton`、`FilterPill` 选中态、`StaticPill` accent 态与设置页 `modeButton`）统一引用 `theme.AccentPillBg`/`AccentPillHoverBg`/`AccentPillText`/`AccentPillBorder`：浅色模式为浅蓝实底加深蓝字，深色模式为深蓝实底加亮蓝字，文字与底色对比度不低于 4.5，替代早先半透明蓝底叠蓝字的低对比写法；`GlassAccentTintAlpha` 已移除。
- CrychicUI 的视觉参数在 `theme` 与 `components` 内集中映射。
- 页面进入时通过 app 服务加载数据并订阅事件，页面销毁时释放订阅与取消进行中的请求。
- 影视墙与插件页面使用 MyGo 的 Web 视图加载 app 层返回的本地代理地址，授权结果、设备信息与播放指令通过 app 事件与桥接层回传。
- 界面测试使用 MyGo 的无窗口视图测试能力（`ui.NewTester`），覆盖关键页面的状态变化与交互流程。
- 自动化测试统一使用 mock 后端与合成数据，不连接真实设备环境。真实设备验证由用户在本地手动进行；删除、覆盖写入、清空回收站等高危操作不做自动化验证，其界面流程通过 mock 后端测试覆盖。界面测试使用 MyGo 无窗口视图测试能力（`ui.NewTester`）与 mock service；渲染截图同样使用 mock 数据。涉及系统文件/目录选择器的界面流程必须注入测试替身（如 `shell.downloadDirPicker`），不得在 `ui.NewTester` 测试中打开真实原生对话框。不要调用系统 `SetCursorPos`/`mouse_event` 操作用户物理鼠标。

## 资源与数据边界

- 仓库保存独立编写的 Go 源码、测试与文档。
- 设备证书、私钥、抓包文件、运行日志、官方客户端文件、反混淆产物、官方前端 bundle、官方图标与插件静态资源保存在仓库外的本机目录。
- 图标、字体与截图等随仓库分发的素材使用自绘资源或许可证明确的第三方资源，并在 `docs/` 记录来源与许可证。MiSans 字体二进制按官方免费商用许可保存在本地 `fonts/` 目录且不提交 git，仓库保存许可协议原件、`fonts/README.md` 与 `scripts/download-fonts.ps1` 下载脚本；小米兰亭等个人非商业授权字体不纳入仓库。
- 需要内嵌的图标与样式通过 `//go:embed` 编入二进制。
- 协议文档使用自己的语言整理，记录端点、参数、返回结构与错误码，引用公开资料时标注链接。

## 隐私与公开仓库约束

- 源码、测试、文档、截图与提交信息中的账号、路径、位置与设备标识使用合成示例值：示例 WebDAV 用户名使用 `u1`、`u123456` 等虚构编号；测试证书 UID/DID 固定使用 `123456789` / `9876543210`；示例密码使用 `secret123` 等占位串；示例个人相册名使用 `家庭相册`、`相机` 等通用名称；示例经纬度使用虚构值或城市级概略值（如 `23.1291000`）；示例相册 UUID、存储池 UUID 使用 `0123456789abcde`、`<album_uuid>`、`<pool_uuid>` 等合成或占位值。
- 真实设备返回的用户名（如 `u` 加数字账号 ID 的形式）、个人相册名、成员姓名或昵称、住址级精确经纬度、真实 UUID、硬盘序列号、设备 DID、token、Cookie 与密码，在写入代码或文档前替换为示例值。说明接口字段格式时写结构模式（如 `nas.<uid>.<sha1(did)>.0`、`/home/u<uid>/...`），真实值只用于本机运行与临时验证，临时验证脚本与截图在验证结束后清理。
- 证书、私钥、抓包文件、运行日志、官方客户端文件、反混淆产物与字体二进制文件通过 `.gitignore` 与仓库外目录隔离；新增本地产物类型时同步补充 `.gitignore`。
- 项目本体采用 MIT 许可证，许可证全文位于根目录 `LICENSE`。引入或升级第三方代码、依赖模块、技能或素材时，同步记录来源与许可证到 `docs/第三方许可与字体说明.md`、根目录 `THIRD_PARTY_NOTICES.md` 或 `.agents/skills/THIRD_PARTY_NOTICES.md`；`THIRD_PARTY_NOTICES.md` 保存 MyGo、CrychicUI、内嵌图标及链接 Go 模块的逐字许可证原文，`scripts/build.ps1` 在构建后把 `LICENSE` 与 `THIRD_PARTY_NOTICES.md` 复制到 `bin/` 供便携分发。
- 推送到 GitHub 等公开远端前执行隐私复查：用 `git grep -F` 检索个人用户名、真实 UUID、本机用户目录（如 `C:\Users\`）与私人地名昵称，并用 `git log -p` 核对历史提交；历史提交已混入上述信息时先重写或压缩历史，确认新历史无残留后再推送。

## 编码与测试约定

- 单个 `.go` 源文件与测试文件行数上限为 1000 行（含注释与空行）。接近上限时按职责拆分到同包小文件，例如查看器按 `viewer.go`（状态、类型与打开逻辑）、`viewer_pane.go`（查看器主视图与动作调度）、`viewer_widgets.go`（按钮组件与详情侧栏）拆分。模块根目录 `repo_test.go` 的 `TestGoFilesStayWithinLineLimit` 随 `go test ./...` 自动遍历检查所有 `.go` 文件行数，超限即测试失败；`TestNoHardcodedBoldFontWeightInUI` 同时检查 `internal/ui` 非测试代码不包含 `FontWeight(style.Bold)` 或 `FontWeight(s.Bold)`。页面与组件的加粗样式统一走 `theme.EmphasisWeight`（仅在封装内部用 `s.Bold` 作为偏移基准），未加粗文本省略 `FontWeight` 属性以继承根节点字重。

- Go 代码遵循 `gofmt` 与 `go vet`，包名使用小写单词，导出标识符提供 Go doc 注释。
- 第三方依赖在 `go.mod` 中固定版本，选择前确认维护状态与许可证。MyGo 与 CrychicUI 使用 MIT 许可证。
- 错误使用 `fmt.Errorf` 与 `%w` 逐层包装，在 app 层映射为结构化错误。
- 测试覆盖协议解析、错误码映射、缓存键生成、分页、请求合并、证书校验和令牌刷新。
- 涉及并发的方法使用 `-race` 运行测试：`go test -race ./...`。
- 新增功能配套单元测试；涉及界面的功能补充 MyGo 视图测试。

## 文案与注释

- 文档、注释、界面文案与提交信息使用说明性陈述句，直接写明事实、行为、条件与结果。
- 文案保持平实、简短、具体，删除评价性、口号性与对比强调性的句子。
- 注释解释意图、约束、协议来源与兼容处理。代码行为通过命名与结构表达。
- 面向用户的错误提示写明原因与可执行的下一步操作。

## 提交规则

- 提交信息使用中文，格式为 `类型: 摘要`。
- 类型使用：功能、修复、文档、重构、测试、构建、杂项。
- 摘要在 50 个字符以内，正文说明变更动机、主要改动与验证结果。
- 提交前运行 `gofmt -l .`、`go vet ./...`、`go test ./...`，并在提交正文记录验证命令与结果。
- 每个提交对应一个完整变更，构建产物 `bin/`、`dist/` 与本地临时文件保存在版本控制之外。
