# minas-go

minas-go 是面向本人局域网智能存储设备的 Go 桌面客户端，编译为单个可执行文件运行。程序通过局域网连接设备（mTLS 与 WebDAV），提供设备概览监控、SMB/WebDAV 快捷访问、相册浏览、多选、回收站、原图查看、视频与 Live 实况照片播放，以及文件管理、上传下载队列与任务中心等功能。

- 技术栈：Go 1.27.3+、MyGo 原生 GUI 框架（MIT）、CrychicUI 组件库（MIT）。
- 网络范围：只连接局域网地址（私有网段、链路本地或回环地址），云账号登录、SSO 与远程中转不纳入项目范围。
- 便携模式：配置、缩略图缓存、日志与下载文件保存在可执行文件同级目录，不往系统应用数据目录写入自己的运行数据。
- 项目主页：https://github.com/Halo94361/minas-go

## 界面预览

以下截图由仓库内的 mock 数据生成测试离屏渲染：照片、壁纸、相册名称、账号与网络速率均为程序合成的示例数据与几何山景图，不含真实照片或真实设备凭据。

| 设备概览（浅色主题） | 设备概览（深色主题） |
| --- | --- |
| ![设备概览（浅色主题）](docs/screenshots/overview-light.png) | ![设备概览（深色主题）](docs/screenshots/overview-dark.png) |

| 分相册选择页 | 相册瀑布流时间线（按月分组） |
| --- | --- |
| ![分相册选择页](docs/screenshots/album-picker.png) | ![相册瀑布流时间线](docs/screenshots/album-waterfall.png) |

| 照片查看器与详情侧栏 | 设置页（主题、壁纸、字体与玻璃遮罩） |
| --- | --- |
| ![照片查看器](docs/screenshots/viewer.png) | ![设置页](docs/screenshots/settings.png) |

## 主要功能

- **设备概览**：上传/下载速率指标与趋势曲线、存储池用量圆环与个人/其他占用、硬盘健康度与通电时长/温度/容量、CPU 温度与使用率、风扇转速、休眠开关、UPS 与设备证书状态（卡片均分左对齐），局域网 SMB 打开与路径复制、WebDAV 地址与账号密码显隐复制。
- **相册浏览**：先选相册再进入照片流（系统/我的/备份/旅行/智能分类/人物等分组封面卡片，空相册统一收进底部折叠分组）；支持按日时间线、方格与等比瀑布流视图（日/周/月/年分组跨天混排）、全部/照片/视频筛选与毛玻璃月历日期跳转（支持年/月快速选择）。
- **批量操作与查看器**：缩略图长按（0.5 秒）或右键进入多选，支持按组全选、批量下载到本地 `download/`、移入设备回收站（30 天内可恢复）；多选时可按 `Esc` 或左上角「退出多选」原地退出并保持滚动位置。
- **查看与播放**：原图异步加载与滚轮缩放、拖拽平移、双击适应窗口、EXIF 详情侧栏；视频默认通过本机回环流代理原分辨率在线播放（Media Foundation），支持调用 PotPlayer 或系统默认播放器；Live 实况照片支持内嵌视频提取播放与 `mov_id` 配对视频。
- **文件管理**：整个功能区统一使用 12 列网格与一致外边距，文件页工具栏按 4 列区组排成两行（文件操作、位置管理、选择、导航、位置、排序、显示与视图），各组等宽等高对齐；目录列表放入独立底层卡片；支持列表与网格视图、名称/时间/大小排序、隐藏文件开关、长按多选与批量操作、右键菜单、新建文件夹、重命名、复制、移动、移入回收站、永久删除、回收站恢复/彻底删除/清空；右侧详情面板展示路径、大小、时间与所有者，并支持文本和图片内联预览、媒体外部播放；列表表头与所有行共用固定列宽轨道，逐列左缘对齐。
- **任务中心**：本地传输队列（上传/下载、进度、速度、取消、重试、持久化到便携 `tasks.json`）与设备侧只读任务列表。
- **外观定制**：跟随系统/浅色/深色全局主题，极光光晕/系统壁纸/自定义图片/纯色四种背景，毛玻璃色调与不透明度实时调节，MiSans 优先的字体栈与 100–900 字重调节，窗口尺寸位置记忆。

## 运行环境

- **操作系统**：Windows 10 / Windows 11（x64）。构建脚本、图标资源链接、`-H windowsgui` 子系统与视频播放（Windows Media Foundation）当前面向 Windows。
- **Go 版本**：Go 1.27.3 及以上（与 `go.mod` 一致）。
- **设备证书**：程序默认读取 `%LOCALAPPDATA%\minasCert` 下的 `*_cert.pem`、`*_private_key.pem` 与 `ca_chain.pem` 建立 mTLS。这套客户端证书由本机官方 Windows 客户端生成与续签，因此使用前请先在电脑上安装并登录一次官方客户端，确认 `%LOCALAPPDATA%\minasCert` 内已有证书文件。
- **网络可达**：NAS 与电脑在同一局域网，设备的 443（LuCI mTLS）与 5000（WebDAV）端口可访问。

## 依赖准备

```powershell
# 拉取 Go 模块依赖（MyGo、CrychicUI 等版本已在 go.mod 固定）
go mod download

# 可选但推荐：下载 MiSans 字体到本地 fonts/ 目录（字体文件不入 git，版权与许可见下文）
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/download-fonts.ps1
```

`fonts/` 目录用于启动时自动注册本地字体；未准备字体文件时，界面按字体栈回退到 Noto Sans SC、微软雅黑 UI 等系统字体。

## 编译与构建

### 一键正式构建（推荐）

```powershell
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/build.ps1
```

脚本依次完成四步：生成自绘品牌 SVG/PNG/ICO、用 `rsrc` 生成 `.syso`、以 `go build -ldflags "-H windowsgui"` 编译出带图标且无控制台弹窗的 `bin/minas-go.exe`、把 `LICENSE` 与 `THIRD_PARTY_NOTICES.md` 复制到 `bin/`。

### 其他构建方式

```powershell
# 编译全部包（编译检查）
go build ./...

# 手动构建 GUI 子系统可执行文件（不带 .syso 图标资源时也可用）
go build -ldflags "-H windowsgui" -o bin/minas-go.exe ./cmd/minas-go

# MyGo 官方命令行构建与静态检查
go tool mygo build
go tool mygo vet .

# 构建连通性与首次配置探针
go build -o bin/minas-probe.exe ./cmd/minas-probe
```

## 首次配置与运行

### 方式一：用探针自动写入配置（推荐）

将探针编译到 `bin/` 后执行 `-save`，配置文件会写到探针可执行文件同级目录（即 `bin/config.json`，与 `bin/minas-go.exe` 同级）：

```powershell
go build -o bin/minas-probe.exe ./cmd/minas-probe
.\bin\minas-probe.exe -host 192.168.1.100 -name 我的NAS -save
```

把 `192.168.1.100` 换成你设备的局域网 IP。探针会校验 mTLS 连接并输出设备、存储池与相册时间线的脱敏摘要，成功后在 `bin/config.json` 写入 `devices` 与 `active_device`。

说明：`go run ./cmd/minas-probe` 使用的临时可执行文件位于系统临时目录，默认会把 `config.json` 写到临时目录。开发时习惯用 `go run` 的话，请追加 `-config bin/config.json` 指定配置文件路径，或设置环境变量 `MINAS_DATA_DIR`。

### 方式二：手动编写 `bin/config.json`

在 `bin/minas-go.exe` 同级目录创建 `config.json`：

```json
{
  "version": 1,
  "active_device": "我的NAS",
  "devices": [
    {
      "name": "我的NAS",
      "host": "192.168.1.100",
      "luci_port": 443,
      "webdav_port": 5000
    }
  ]
}
```

证书目录默认取 `%LOCALAPPDATA%\minasCert`，需要指定其他目录时可在设备对象里加 `"cert_dir": "D:\\path\\to\\certs"`，或设置环境变量 `MINAS_CERT_DIR`。

### 启动

```powershell
.\bin\minas-go.exe
```

便携运行产生的目录与文件：

| 位置（相对于可执行文件所在目录） | 内容 |
| --- | --- |
| `config.json` | 设备地址、外观偏好与窗口状态 |
| `tasks.json` | 本地传输队列的任务记录 |
| `cache/thumb/` | 相册缩略图磁盘缓存 |
| `logs/` | 运行日志（对 token、Cookie、密码等字段做脱敏） |
| `download/` | 相册与文件下载默认保存目录 |

字体查找顺序为可执行文件同级 `fonts/`、上级目录 `fonts/`、当前工作目录 `fonts/`。在仓库内直接运行 `bin/minas-go.exe` 会自动找到仓库根目录的 `fonts/`；单独把 exe 拷到别的文件夹使用时，把 `fonts/` 一起放到 exe 同级即可。

常用环境变量：

| 变量 | 作用 |
| --- | --- |
| `MINAS_DATA_DIR` | 覆盖便携数据根目录（开发与测试隔离用） |
| `MINAS_CERT_DIR` | 覆盖客户端证书目录 |

## 开发与测试

提交前验证命令：

```powershell
gofmt -l .
go vet ./...
go tool mygo vet .
go build ./...
go test -race ./...
```

项目约定摘要：目录分层为 `cmd -> internal/ui -> internal/app -> internal/nas`（`internal/ui` 只依赖 `app` 层接口，CrychicUI 包集中在 `internal/ui/components` 与 `internal/ui/theme` 导入）；单个 `.go` 源文件与测试文件不超过 1000 行（由根目录 `repo_test.go` 自动检查）；右侧应用区使用 12 列网格与底层卡片、工具栏分组、列表固定列轨道；所有自动化测试使用 mock 后端，不连接真实设备；文档、注释、界面文案与提交信息使用说明性陈述句。完整规则见 `AGENTS.md`。

### 重新生成 README 的 mock 截图

截图生成测试默认跳过。设置 `MINAS_SCREENSHOT_DIR` 后运行一次即可用合成数据刷新 `docs/screenshots/` 下的 6 张 PNG（相对路径按仓库根目录解析）：

```powershell
$env:MINAS_SCREENSHOT_DIR = "docs/screenshots"
go test ./internal/ui/views -run TestGenerateReadmeScreenshots -count=1 -v
Remove-Item Env:\MINAS_SCREENSHOT_DIR
```

## 仓库说明

- 仓库保存独立编写的 Go 源码、测试、文档、构建脚本与自绘图标（`scripts/genicon` 生成）。
- 架构分层、编码规范、动效与毛玻璃约定、隐私保护约束与提交规则见 `AGENTS.md`；协议说明、需求清单与开发计划见 `docs/`（如 `docs/需求清单.md`、`docs/开发计划.md`、`docs/相册接口说明.md`、`docs/文件接口说明.md`）。
- 设备证书、私钥、抓包文件、运行日志、官方客户端文件、反混淆产物与字体二进制文件保存在仓库外或被 `.gitignore` 忽略的本地目录。
- 测试、文档示例与界面预览截图统一使用合成数据，隐私与公开推送复查要求见 `AGENTS.md` 的「隐私与公开仓库约束」。

## 网络范围与第三方声明

- 本项目为独立编写的第三方开源客户端，与小米科技有限责任公司无隶属、合作或背书关系；相关商标与 MiSans 字体的权利归原权利人所有。
- 程序仅访问局域网设备地址，设备登录鉴权、云端同步与设备端证书签发续签由设备与官方客户端完成；请妥善保管本地证书与配置文件，仅在你拥有或被授权管理的设备上使用。

## 许可证与第三方授权

- 本项目代码采用 MIT 许可证，全文见根目录 `LICENSE`。
- UI 框架与组件：MyGo（MIT，`MyGo contributors`）、CrychicUI（MIT，`CrychicUI contributors`）。MyGo 内嵌的 Kage 着色器编译器为 Apache-2.0，CrychicUI 内嵌的 Lucide/Feather 图标为 ISC/MIT；其余链接模块（`purego`、`typesetting`、`x/image`、`x/text`）的授权声明与逐字许可证原文统一收录在 `THIRD_PARTY_NOTICES.md`，汇总表见 `docs/第三方许可与字体说明.md`。
- MiSans 字体版权归小米科技有限责任公司所有，按《MiSans 字体知识产权许可协议》使用；许可协议原件保存在 `fonts/licenses/MiSans-LICENSE.pdf`，字体二进制通过官方地址下载脚本获取、不随 git 分发。
- 分发编译好的便携目录时，请保留 `minas-go.exe` 同级的 `LICENSE` 与 `THIRD_PARTY_NOTICES.md`（`scripts/build.ps1` 已自动复制）。

## 进度

| 阶段 | 状态 | 内容 |
| --- | --- | --- |
| 项目初始化 | 已完成 | 建立仓库、项目文档与 Go 项目骨架 |
| 需求清单 | 已完成 | 确定局域网范围、功能清单与优先级 |
| M0 连通性验证 | 已完成 | 完成本机证书读取、mTLS 连接、存储池与相册时间线验证 |
| M1 应用外壳与概览 | 已完成 | 应用外壳、概览监控卡片、局域网快捷访问（SMB 打开与复制、WebDAV 地址与凭据显隐复制）、设置页全局主题模式（跟随系统/浅色/深色）、背景壁纸、字体族与字重调节、高对比强调按钮配色、通用状态组件与便携窗口尺寸位置记忆已完成 |
| M2 相册 | 已完成 | 已完成分相册选择页（先选相册再浏览照片、空相册统一归入底部空相册分组）、按日时间线、全部/照片/视频筛选与毛玻璃月历日期选择器（年月快速选择）、方格与瀑布流视图（日/周/月/年分组跨天混排、按原比例不裁剪）、长按/右键多选与批量操作（批量下载与回收站删除、按组全选、Esc 与左上角退出多选、删除后保持滚动位置）、照片查看器与原生视频播放、Live 实况照片自动与手动播放，并经真机验证 |
| M3 文件与传输 | 主体已完成 | 目录浏览、列表/网格视图、排序与隐藏文件、详情与图片/文本预览、上传下载队列与便携 `tasks.json`、文件新建/重命名/复制/移动/移入回收站/永久删除、回收站恢复与清空、任务中心页面；搜索、收藏、最近打开、拖拽与文件夹上传等 P1 项待补 |
| M4 任务与系统 | 待开始 | 任务控制、设备状态、电源与系统设置 |
| M5 影视墙与插件 | 待开始 | 通用 Web 宿主与本地代理、影视墙独立入口（设备影视页面与原画本机播放桥接）、迅雷与百度网盘插件页面 |
| M6 视频播放 | 待开始 | 本机原生解码与字幕优先，本机不支持的格式回退设备转码与设备字幕接口；播放进度与播放器完善 |
| M7 完善与打包 | 待开始 | 托盘、通知、诊断、安装包与性能检查 |
