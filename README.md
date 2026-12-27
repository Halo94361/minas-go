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

| 文件列表（默认全宽） | 文件详情与预览（按需展开） |
| --- | --- |
| ![文件列表](docs/screenshots/files.png) | ![文件详情](docs/screenshots/files-detail.png) |

| 本机传输（暂停/继续） | 设备任务历史（状态与错误语义） |
| --- | --- |
| ![本机传输](docs/screenshots/tasks.png) | ![设备任务历史](docs/screenshots/device-tasks.png) |

## 主要功能

- **设备概览**：上传/下载速率指标与趋势曲线、存储池用量圆环与个人/其他占用、硬盘健康度与通电时长/温度/容量、CPU 温度与使用率、风扇转速、休眠开关、UPS 与设备证书状态（卡片均分左对齐），局域网 SMB 打开与路径复制、WebDAV 地址与账号密码显隐复制。
- **相册浏览**：先选相册再进入照片流（系统/我的/备份/旅行/智能分类/人物等分组封面卡片，空相册统一收进底部折叠分组）；支持按日时间线、方格与等比瀑布流视图（日/周/月/年分组跨天混排）、全部/照片/视频筛选与毛玻璃月历日期跳转（支持年/月快速选择）。
- **批量操作与查看器**：缩略图长按（0.5 秒）或右键进入多选，支持按组全选、批量下载到本地 `download/`、移入设备回收站（30 天内可恢复）；多选时可按 `Esc` 或左上角「退出多选」原地退出并保持滚动位置。
- **查看与播放**：原图异步加载与滚轮缩放、拖拽平移、双击适应窗口、EXIF 详情侧栏；视频默认通过本机回环流代理原分辨率在线播放（Media Foundation），支持调用 PotPlayer 或系统默认播放器；Live 实况照片支持内嵌视频提取播放与 `mov_id` 配对视频。
- **文件管理**：单张紧凑命令栏（两行 12 列网格，标题按内容宽度紧贴后退/前进/上一级与路径面包屑、排序分段控件、列表/网格分段开关与主/次级按钮分级，按钮与分段选择器统一 `ControlHeight` 高度并垂直居中对齐），不再嵌套多层分组小框；默认列表占满 12 列，单击文件后才按需展开右侧详情侧栏，可一键关闭，进入多选时直接由批量操作条替换第二行操作区、页面高度不跳动；列表以文件类型图标区分类型，支持表头点击排序、名称/时间/大小排序、隐藏文件、网格视图（卡片在 184~256 宽度范围内弹性伸缩，不满的末行优先拉伸至最大宽度上限，深路径面包屑自动折叠中间层并省略号截断，窄窗口下列表与工具栏文字不重叠）、右键菜单、新建/重命名/复制/移动/回收站操作与图片/文本预览（文本经 Range 只取前 256 KB 前缀，支持 UTF-8、UTF-16 LE/BE（含无 BOM 识别）与 GBK/GB18030 解码，用只读懒排版编辑框展示，窗口缩放不全量重排，已选中项重复点「查看预览」保持当前预览）；内置图片查看器（列表或网格中双击图片、双击右侧预览图、右键「打开大图」或点「大图查看」打开，先显示缩略图再异步加载原图，支持 HEIC/HEIF/AVIF 设备转码与 SVG，自动分页汇总当前目录全部图片并保持当前排序，支持 ‹ › 按钮与左右方向键翻页、Home/End 跳首尾、滚轮缩放、拖拽平移、双击复位、下载与 Esc 关闭）；方向键移动文件选中框（刚进入文件页即可按上下左右切换选中项并联动详情，网格上下按列移动，选中项自动滚入可见区，不再触发滚动画布，文本输入与弹窗内按键不被劫持）；文件与文件夹下载（右键、详情面板或批量下载）都先唤起系统目录选择器并把位置写入 `config.json` 的 `download_dir`（下次直接在上次目录打开）；文件夹下载直接落到 `<所选目录>/<文件夹名>` 并保留子目录与空目录结构，按本地目标目录中的文件逐个比对文件名与大小：**同名同大小直接跳过，同名不同大小自动改名为 `名称 (n)` 并弹出汇总提示**（改名任务在列表中持久显示重命名说明，本地文件名自动清洗非法字符与 Windows 保留名），右键文件夹也可选「详情」查看目录详情并下载。
- **任务中心**：「本机传输」与「设备任务」分栏展示，本机队列通过订阅实时刷新，展示进度、速度、预计剩余时间与高对比状态软徽章；列表行按任务 ID 稳定复用，进度刷新只更新属性不重建按钮，取消/暂停在按住鼠标期间来进度事件也能一次点击生效；支持暂停、继续、取消、失败重试，其中下载暂停保留 `.part` 供 Range 断点续传、上传继续重新发起 PUT；取消的任务立即从界面和便携 `tasks.json` 移除并清理临时文件；提供「清空记录」按钮一键清除已完成、失败和已跳过的本机记录（保留进行中与已暂停任务、不删除已下载文件并清理失败残留 `.part`）；设备任务分「进行中 / 历史记录」，状态中文显示并按成功/警告/失败着色，仅在真实失败时显示错误信息；底部状态栏显示「传输中 N」快捷入口，点击直达任务页。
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
| `config.json` | 设备地址、外观偏好、窗口状态与记忆的下载目录（`download_dir`） |
| `tasks.json` | 本机传输队列记录（不写入已取消任务；保留暂停与失败任务及下载断点状态） |
| `cache/thumb/` | 相册缩略图磁盘缓存 |
| `logs/` | 运行日志（对 token、Cookie、密码等字段做脱敏） |
| `download/` | 未选择其他目录时相册下载或后端兜底使用的默认目录（文件页下载会先弹目录选择器） |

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

项目约定摘要：目录分层为 `cmd -> internal/ui -> internal/app -> internal/nas`（`internal/ui` 只依赖 `app` 层接口，CrychicUI 包集中在 `internal/ui/components` 与 `internal/ui/theme` 导入）；单个 `.go` 源文件与测试文件不超过 1000 行（由根目录 `repo_test.go` 自动检查）；右侧应用区使用 12 列网格与底层卡片、主次按钮分级、分段选择器与列表固定列轨道；所有自动化测试使用 mock 后端，不连接真实设备；文档、注释、界面文案与提交信息使用说明性陈述句。完整规则见 `AGENTS.md`。

### 重新生成 README 的 mock 截图

截图生成测试默认跳过。设置 `MINAS_SCREENSHOT_DIR` 后运行一次即可用合成数据刷新 `docs/screenshots/` 下的 10 张 PNG（概览 2 张、相册 2 张、查看器与设置 2 张、文件 2 张、任务 2 张，相对路径按仓库根目录解析）：

```powershell
$env:MINAS_SCREENSHOT_DIR = "docs/screenshots"
go test ./internal/ui/views -run 'TestGenerate(Readme|Workspace)Screenshots' -count=1 -v
Remove-Item Env:\MINAS_SCREENSHOT_DIR
```

如需只刷新文件与任务预览图，可只运行 `-run TestGenerateWorkspaceScreenshots`，避免重编码其余 6 张截图。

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
| M3 文件与传输 | 主体已完成 | 目录浏览、紧凑命令栏（按钮与分段控件同高对齐）、按需详情侧栏、列表/网格视图、方向键移动选中框、表头与分段排序、隐藏文件、图片/文本预览、图片查看器（双击打开与目录内左右翻页）、文件与文件夹递归下载（系统目录选择器 + `download_dir` 记忆）、上传下载队列与便携 `tasks.json`、本机传输暂停/继续/取消即移除/失败重试、文件操作与回收站、新版任务中心与状态栏传输入口；搜索、收藏、最近打开、拖拽与文件夹上传等 P1 项待补 |
| M4 任务与系统 | 部分完成 | 本机队列任务控制（暂停、继续、取消即移除）已随传输队列完成；设备 `ctrl_task` 任务控制、设备历史清理、删除单条历史、设备状态联动操作禁用、电源与系统设置待做 |
| M5 影视墙与插件 | 待开始 | 通用 Web 宿主与本地代理、影视墙独立入口（设备影视页面与原画本机播放桥接）、迅雷与百度网盘插件页面 |
| M6 视频播放 | 待开始 | 本机原生解码与字幕优先，本机不支持的格式回退设备转码与设备字幕接口；播放进度与播放器完善 |
| M7 完善与打包 | 待开始 | 托盘、通知、诊断、安装包与性能检查 |
