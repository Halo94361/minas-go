# 生成品牌图标资源、Windows .syso、可执行文件并复制许可证声明到便携输出目录。
# 用法：pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/build.ps1

[Console]::OutputEncoding = [Text.Encoding]::UTF8
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

Write-Output "1/4 生成品牌 SVG、PNG 与 ICO 图标..."
go run ./scripts/genicon

Write-Output "2/4 生成 Windows .syso 资源文件..."
go tool rsrc -ico assets/icon.ico -o cmd/minas-go/icon_windows_amd64.syso

Write-Output "3/4 构建 GUI 可执行文件 bin/minas-go.exe..."
go build -ldflags "-H windowsgui" -o bin/minas-go.exe ./cmd/minas-go

Write-Output "4/4 复制 LICENSE 与 THIRD_PARTY_NOTICES.md 到 bin/..."
Copy-Item (Join-Path $repoRoot "LICENSE") (Join-Path $repoRoot "bin\LICENSE") -Force
Copy-Item (Join-Path $repoRoot "THIRD_PARTY_NOTICES.md") (Join-Path $repoRoot "bin\THIRD_PARTY_NOTICES.md") -Force
Write-Output "构建完成：$(Join-Path $repoRoot 'bin\minas-go.exe')"
