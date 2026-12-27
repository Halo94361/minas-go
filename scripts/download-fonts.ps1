# 下载小米官方 MiSans 简体中文字体包与许可协议到仓库 fonts 目录。
# 用法：pwsh -NoProfile -ExecutionPolicy Bypass -File scripts/download-fonts.ps1

[Console]::OutputEncoding = [Text.Encoding]::UTF8
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.IO.Compression.FileSystem

$repoRoot = Split-Path -Parent $PSScriptRoot
$fontsDir = Join-Path $repoRoot "fonts"
$licensesDir = Join-Path $fontsDir "licenses"
New-Item -ItemType Directory -Force -Path $licensesDir | Out-Null

$zipUrl = "https://hyperos.mi.com/font-download/MiSans.zip"
$licenseUrl = "https://hyperos.mi.com/font-download/MiSans%E5%AD%97%E4%BD%93%E7%9F%A5%E8%AF%86%E4%BA%A7%E6%9D%83%E8%AE%B8%E5%8F%AF%E5%8D%8F%E8%AE%AE.pdf"
$expectedLicenseSha256 = "4a93a27cd2bd81b3b5ecfd0a853144a876fa26938a93a68443c67d74172fcb86"

$tempZip = Join-Path $env:TEMP ("MiSans_official_" + [Guid]::NewGuid().ToString("N") + ".zip")
$tempLicense = Join-Path $env:TEMP ("MiSans_license_" + [Guid]::NewGuid().ToString("N") + ".pdf")

try {
    Write-Output "正在下载 MiSans 许可协议原件..."
    Invoke-WebRequest -Uri $licenseUrl -OutFile $tempLicense -UseBasicParsing
    $licenseHash = (Get-FileHash -Algorithm SHA256 -Path $tempLicense).Hash.ToLowerInvariant()
    if ($licenseHash -ne $expectedLicenseSha256) {
        Write-Warning "许可协议 SHA-256 与记录值不同：$licenseHash，请核对官网最新条款"
    }
    Copy-Item $tempLicense (Join-Path $licensesDir "MiSans-LICENSE.pdf") -Force

    Write-Output "正在下载官方 MiSans 字体包（约 218 MB）..."
    Invoke-WebRequest -Uri $zipUrl -OutFile $tempZip -UseBasicParsing

    $zip = [System.IO.Compression.ZipFile]::OpenRead($tempZip)
    try {
        $extracted = 0
        foreach ($entry in $zip.Entries) {
            $isStaticTtf = $entry.FullName.StartsWith("MiSans/ttf/") -and $entry.FullName.EndsWith(".ttf") -and -not $entry.FullName.Contains("__MACOSX")
            $isVfTtf = $entry.Name -eq "MiSansVF.ttf" -and -not $entry.FullName.Contains("__MACOSX")
            if ($isStaticTtf -or $isVfTtf) {
                $dest = Join-Path $fontsDir ([System.IO.Path]::GetFileName($entry.FullName))
                [System.IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $dest, $true)
                Write-Output ("已提取 {0}（{1:N1} MB）" -f $dest, ($entry.Length / 1MB))
                $extracted++
            }
        }
        if ($extracted -eq 0) {
            throw "官方压缩包内未找到 MiSans TTF 文件，请检查官网包结构是否调整"
        }
        Write-Output "完成：共提取 $extracted 个 MiSans TTF 字体文件到 $fontsDir"
    } finally {
        $zip.Dispose()
    }
} finally {
    Remove-Item $tempZip -Force -ErrorAction SilentlyContinue
    Remove-Item $tempLicense -Force -ErrorAction SilentlyContinue
}
