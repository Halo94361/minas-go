# 本地字体目录

本目录保存客户端可直接加载的字体文件。程序启动时会自动扫描并注册本目录中的 TTF、OTF、TTC、OTC 字体文件，无需安装到 Windows 系统字体目录。

## MiSans

- 来源：小米官方字体网站 `https://hyperos.mi.com/font/zh/`，官方字体包直链 `https://hyperos.mi.com/font-download/MiSans.zip`。
- 版权归属：小米科技有限责任公司及相关权利人（联合汉仪字库、蒙纳字库）。
- 许可依据：《MiSans 字体知识产权许可协议》，协议原件保存在 `licenses/MiSans-LICENSE.pdf`（官方原件 SHA-256 为 `4a93a27cd2bd81b3b5ecfd0a853144a876fa26938a93a68443c67d74172fcb86`），官方下载地址为 `https://hyperos.mi.com/font-download/MiSans字体知识产权许可协议.pdf`。
- 主要许可要点：全球免费商用，可用于商业项目与嵌入软件；使用时注明使用了 MiSans 字体；字体文件保持原始未修改状态。完整条款以 `licenses/MiSans-LICENSE.pdf` 为准。
- 当前本地下载的字体文件：
  - 10 个静态字重：`MiSans-Thin.ttf`、`MiSans-ExtraLight.ttf`、`MiSans-Light.ttf`、`MiSans-Normal.ttf`、`MiSans-Regular.ttf`、`MiSans-Medium.ttf`、`MiSans-Demibold.ttf`、`MiSans-Semibold.ttf`、`MiSans-Bold.ttf`、`MiSans-Heavy.ttf`（家族名均为 `MiSans`）。
  - 可变字体：`MiSansVF.ttf`（家族名为 `MiSans VF`）。

## 字体文件与版本控制

字体二进制文件体积较大（合计约 100 MB），已通过 `.gitignore` 排除，不提交到 git 仓库。本机 `fonts/` 目录中的文件已下载齐全，程序可直接读取。在新环境或清理目录后，运行以下命令即可从官方重新下载：

```powershell
pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/download-fonts.ps1
```

便携分发时，可将需要的 `.ttf` 文件放到 `minas-go.exe` 同级目录的 `fonts/` 子目录中，程序启动时同样会自动加载。

## 关于小米兰亭

小米兰亭与小米兰亭 Pro 由小米与方正字库合作开发，授权为个人非商业用途免费，商业授权与再分发需要单独向方正字库取得授权。本仓库不提供小米兰亭字体文件，避免涉及商业授权与再分发条款；个人用户如需自行体验，可通过正规授权渠道获取字体文件后放入本目录加载。
