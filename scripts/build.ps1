# 生成品牌图标资源、Windows .syso 并构建带图标且不带控制台窗口的可执行文件。
# 用法：pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/build.ps1

[Console]::OutputEncoding = [Text.Encoding]::UTF8
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

Write-Output "1/3 生成品牌 SVG、PNG 与 ICO 图标..."
go run ./scripts/genicon

Write-Output "2/3 生成 Windows .syso 资源文件..."
go tool rsrc -ico assets/icon.ico -o cmd/minas-go/icon_windows_amd64.syso

Write-Output "3/3 构建 GUI 可执行文件 bin/minas-go.exe..."
go build -ldflags "-H windowsgui" -o bin/minas-go.exe ./cmd/minas-go
Write-Output "构建完成：$(Join-Path $repoRoot 'bin\minas-go.exe')"
