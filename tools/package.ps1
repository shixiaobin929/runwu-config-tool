# package.ps1 - v0.3 打包：同一颗 exe 复制两份改名 → 各写一份 润物AI配置.json → 放入截图 →
# 生成两个 zip → 比对两颗 exe 的 SHA256（不一致就报错）。
# 由 tools\build.cmd 调用；也可单独运行（先 wails build）：
#   powershell -NoProfile -ExecutionPolicy Bypass -File tools\package.ps1 -Server https://www.runwuai.com
# 本文件为 UTF-8 带 BOM，Windows PowerShell 5.1 才能正确读中文字面量。
param(
  [string]$Server = '',    # 写进 json 的服务器地址；空 = 不写 server 字段
  [string]$RepoRoot = ''
)
$ErrorActionPreference = 'Stop'

if (-not $RepoRoot) {
  $sr = $PSScriptRoot
  if (-not $sr) { $sr = Split-Path -Parent $MyInvocation.MyCommand.Path }
  $RepoRoot = Split-Path -Parent $sr
}

$Server = $Server.Trim().TrimEnd('/')
if ($Server -and ($Server -notmatch '^https?://[^\s/]+')) {
  throw "[FAIL] server 地址不合法：$Server（应为 http(s):// 开头的基地址）"
}

$src = Join-Path $RepoRoot 'build\bin\runwu-newbie.exe'
if (-not (Test-Path $src)) { throw "[FAIL] 找不到构建产物：$src（先运行 wails build）" }

$dist  = Join-Path $RepoRoot 'dist'
$guide = Join-Path $RepoRoot 'tools\assets\打不开先看这张图.png'
$utf8  = New-Object System.Text.UTF8Encoding $false   # json 写成 UTF-8 无 BOM
Add-Type -AssemblyName System.IO.Compression.FileSystem

$editions = @(
  @{ Client = 'wb';  Name = 'WorkBuddy' },
  @{ Client = 'dsh'; Name = 'DSH' }
)

if (-not (Test-Path $dist)) { New-Item -ItemType Directory -Path $dist | Out-Null }
$hashes = @{}
foreach ($e in $editions) {
  $pkg     = "润物AI配置工具-$($e.Name)版（请先解压）"
  $staging = Join-Path $dist $pkg
  $zip     = Join-Path $dist "$pkg.zip"
  if (Test-Path $staging) { Remove-Item -Recurse -Force $staging }
  if (Test-Path $zip)     { Remove-Item -Force $zip }
  New-Item -ItemType Directory -Path $staging | Out-Null

  # 1) exe：同一颗二进制，只改文件名
  $exe = Join-Path $staging "润物AI-配置工具-$($e.Name)版.exe"
  Copy-Item $src $exe -Force

  # 2) 配置文件：决定版本与服务器
  $cfg = [ordered]@{ client = $e.Client }
  if ($Server) { $cfg.server = $Server }
  $json = ($cfg | ConvertTo-Json -Compress)
  [System.IO.File]::WriteAllText((Join-Path $staging '润物AI配置.json'), $json + "`r`n", $utf8)

  # 3) SmartScreen 引导截图（设计文档 8.2；缺图只警告，不阻断）
  if (Test-Path $guide) { Copy-Item $guide (Join-Path $staging '打不开先看这张图.png') -Force }
  else { Write-Warning "缺少截图 $guide，本次 zip 里没有「打不开先看这张图.png」" }

  # 4) zip（文件直接放在压缩包根目录；条目名按 UTF-8 写，Windows 自带解压与 360/好压/7-Zip 都能识别）
  [System.IO.Compression.ZipFile]::CreateFromDirectory($staging, $zip,
    [System.IO.Compression.CompressionLevel]::Optimal, $false, [System.Text.Encoding]::UTF8)

  $hashes[$e.Name] = (Get-FileHash -Algorithm SHA256 $exe).Hash
  Write-Host ("{0,-10} {1}  {2}" -f $e.Name, $hashes[$e.Name], $zip)
}

# 5) 两颗 exe 必须完全相同（SmartScreen 按哈希积累信誉，两个包的下载量合并计算）
$srcHash = (Get-FileHash -Algorithm SHA256 $src).Hash
foreach ($k in $hashes.Keys) {
  if ($hashes[$k] -ne $srcHash) { throw "[FAIL] $k 版 exe 哈希与构建产物不一致" }
}
Write-Host "SHA256 一致：$srcHash"
if ($Server) { Write-Host "server = $Server" } else { Write-Host "server 未写入（exe 将按本机记录 / 内置地址连接）" }
