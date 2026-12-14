<#
.SYNOPSIS
  WorkBuddy 兜底卸载脚本（当「设置 → 应用和功能 → 卸载」只弹 NSIS Error / Error launching installer 时使用）。

.DESCRIPTION
  背景（2026-12-07 实测，本机 WorkBuddy 5.12.3 按用户安装）：
    官方卸载器 %LOCALAPPDATA%\Programs\WorkBuddy\Uninstall WorkBuddy.exe 是个 271 KB 的 NSIS 引导程序，
    它在真正开始卸载前就失败并弹 “NSIS Error / Error launching installer”（NSIS 错误码 5 = 无法拉起子进程）。
    实测表现：
      * 进程启动约 0.7~1.4 秒弹框，随后一直挂起；
      * 期间没有任何子进程被创建、TEMP 下没有任何工作目录、注册表/文件零改动；
      * 加 /S 静默运行 → 4 秒后静默退出，什么也不做；
      * 提权运行 → 9 秒后静默退出（退出码 2），连弹框都没有。
    结论：该卸载器在本机这份安装上完全跑不起来，与「静默安装」本身无关（安装产物、签名、注册表项都正常）。
    → 因此只能做「等价于官方卸载动作」的兜底清理，本脚本就是这件事。

.PARAMETER Execute
  真正执行删除。不加该开关时只打印将要做什么（dry-run）。

.PARAMETER PurgeUserData
  同时删除 %USERPROFILE%\.workbuddy（聊天记录、会话、settings、models.json 等用户数据）。
  默认保留——因为配置工具写入的 models.json 也在里面。

.PARAMETER KeepFirewallRules
  保留官方安装时加的 WorkBuddy / editor_sdk 防火墙规则（默认删除）。

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File tools\uninstall-workbuddy.ps1
  # 只看计划

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File tools\uninstall-workbuddy.ps1 -Execute
  # 真删（保留用户数据）

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File tools\uninstall-workbuddy.ps1 -Execute -PurgeUserData
  # 彻底清理（连 .workbuddy 一起删）
#>
[CmdletBinding()]
param(
    [switch]$Execute,
    [switch]$PurgeUserData,
    [switch]$KeepFirewallRules
)

$ErrorActionPreference = 'Continue'
$script:failed = @()

function Step {
    param([string]$Name, [scriptblock]$What)
    if (-not $Execute) {
        Write-Host ("  [dry-run] " + $Name) -ForegroundColor DarkGray
        return
    }
    try {
        $r = & $What
        if ($null -ne $r -and "$r" -ne '') {
            Write-Host ("  [ok] " + $Name + "  " + $r) -ForegroundColor Green
        } else {
            Write-Host ("  [ok] " + $Name) -ForegroundColor Green
        }
    } catch {
        Write-Host ("  [FAIL] " + $Name + "  " + $_.Exception.Message) -ForegroundColor Red
        $script:failed += $Name
    }
}

$installDir = Join-Path $env:LOCALAPPDATA 'Programs\WorkBuddy'
$legacyDir  = 'D:\PROGRAM\workbuddy'
$userData   = Join-Path $env:USERPROFILE '.workbuddy'
$marker     = Join-Path $env:LOCALAPPDATA '润物AI\installed-wb.json'

Write-Host ''
Write-Host '==== WorkBuddy 兜底卸载 ====' -ForegroundColor Cyan
Write-Host ("模式: " + $(if ($Execute) { '执行删除' } else { 'dry-run（加 -Execute 才真删）' }))
Write-Host ("安装目录: " + $installDir + "  存在=" + (Test-Path -LiteralPath $installDir))
if (Test-Path -LiteralPath $installDir) {
    $sz = (Get-ChildItem -LiteralPath $installDir -Recurse -Force -File -ErrorAction SilentlyContinue | Measure-Object Length -Sum).Sum
    Write-Host ("占用: " + [math]::Round($sz / 1MB) + " MB")
}
Write-Host ''

# ---------- 1. 结束进程 ----------
Write-Host '1) 结束 WorkBuddy 相关进程' -ForegroundColor Yellow
$exeNames = @('WorkBuddy', 'WorkBuddy-app', 'WorkBuddyUpdateService', 'WorkBuddyShareTarget', 'WorkBuddyRepair')
$procs = Get-Process -ErrorAction SilentlyContinue | Where-Object {
    $exeNames -contains $_.ProcessName -or
    ($_.Path -and ($_.Path -like "$installDir*" -or $_.Path -like "$legacyDir*"))
}
if (-not $procs) {
    Write-Host '   (没有在跑的进程)' -ForegroundColor DarkGray
} else {
    foreach ($p in $procs) { Step ("kill PID " + $p.Id + " " + $p.ProcessName) { Stop-Process -Id $p.Id -Force -PassThru | Out-Null; 'killed' } }
    Start-Sleep -Milliseconds 800
}

# ---------- 2. 注销 Share Target MSIX ----------
Write-Host '2) 注销 MSIX: WorkBuddyShareTarget' -ForegroundColor Yellow
$pkgs = @(Get-AppxPackage -Name 'WorkBuddyShareTarget' -ErrorAction SilentlyContinue)
if ($pkgs.Count -eq 0) {
    Write-Host '   (未注册)' -ForegroundColor DarkGray
} else {
    foreach ($pk in $pkgs) {
        Step ("Remove-AppxPackage " + $pk.PackageFullName) { Remove-AppxPackage -Package $pk.PackageFullName -ErrorAction Stop; 'removed' }
    }
}

# ---------- 3. 删除卸载注册表项 ----------
Write-Host '3) 删除「应用和功能」里的卸载项' -ForegroundColor Yellow
$uninstRoots = @(
    'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
    'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
    'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall'
)
$found = @()
foreach ($root in $uninstRoots) {
    if (-not (Test-Path $root)) { continue }
    foreach ($sub in (Get-ChildItem $root -ErrorAction SilentlyContinue)) {
        $prop = Get-ItemProperty $sub.PSPath -ErrorAction SilentlyContinue
        if ($prop -and ($prop.DisplayName -like '*WorkBuddy*' -or $prop.UninstallString -like '*WorkBuddy*')) {
            $found += $sub.PSPath
        }
    }
}
if (-not $found) {
    Write-Host '   (没有卸载项)' -ForegroundColor DarkGray
} else {
    foreach ($f in $found) {
        $name = (Split-Path $f -Leaf)
        Step ("删除卸载项 " + $name) { Remove-Item -LiteralPath $f -Recurse -Force -ErrorAction Stop; 'deleted' }
    }
}

# ---------- 4. 开机自启 / 协议 / 文件关联 ----------
Write-Host '4) 删除开机自启、workbuddy:// 协议与文件关联' -ForegroundColor Yellow
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$runProps = Get-ItemProperty $runKey -ErrorAction SilentlyContinue
if ($runProps) {
    foreach ($n in $runProps.PSObject.Properties) {
        if ($n.Name -like 'WorkBuddy*' -or ($n.Value -is [string] -and $n.Value -like '*WorkBuddy*')) {
            Step ("删除 Run 值 " + $n.Name) { Remove-ItemProperty -Path $runKey -Name $n.Name -Force -ErrorAction Stop; 'deleted' }
        }
    }
}
$classRoot = 'HKCU:\Software\Classes'
foreach ($c in (Get-ChildItem $classRoot -ErrorAction SilentlyContinue)) {
    if ($c.PSChildName -match '^(workbuddy|WorkBuddy|WorkBuddy\s)') {
        Step ("删除 Classes 项 " + $c.PSChildName) { Remove-Item -LiteralPath $c.PSPath -Recurse -Force -ErrorAction Stop; 'deleted' }
    }
}

# ---------- 5. 快捷方式 ----------
Write-Host '5) 删除快捷方式' -ForegroundColor Yellow
$shortcutDirs = @(
    (Join-Path $env:USERPROFILE 'Desktop'),
    (Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs')
)
foreach ($d in $shortcutDirs) {
    foreach ($f in (Get-ChildItem $d -Filter '*WorkBuddy*' -File -ErrorAction SilentlyContinue)) {
        if ($f.Name -like '润物AI*') { continue }   # 别动本工具的启动器
        Step ("删除快捷方式 " + $f.FullName) { Remove-Item -LiteralPath $f.FullName -Force -ErrorAction Stop; 'deleted' }
    }
}

# ---------- 6. 防火墙规则 ----------
if (-not $KeepFirewallRules) {
    Write-Host '6) 删除防火墙规则' -ForegroundColor Yellow
    $fw = @(Get-NetFirewallApplicationFilter -ErrorAction SilentlyContinue |
            Where-Object { $_.Program -like '*WorkBuddy*' } |
            ForEach-Object { $_ | Get-NetFirewallRule -ErrorAction SilentlyContinue } |
            Where-Object { $_ } | Select-Object -Unique)
    if (-not $fw) {
        Write-Host '   (没有相关规则)' -ForegroundColor DarkGray
    } else {
        foreach ($r in $fw) {
            Step ("删除防火墙规则 " + $r.DisplayName) { Remove-NetFirewallRule -Name $r.Name -ErrorAction Stop; 'deleted' }
        }
    }
} else {
    Write-Host '6) 保留防火墙规则（-KeepFirewallRules）' -ForegroundColor DarkGray
}

# ---------- 7. 删除安装目录 ----------
Write-Host '7) 删除安装目录' -ForegroundColor Yellow
foreach ($d in @($installDir, $legacyDir)) {
    if (-not (Test-Path -LiteralPath $d)) { continue }
    Step ("删除目录 " + $d) {
        Remove-Item -LiteralPath $d -Recurse -Force -ErrorAction Stop
        'deleted'
    }
    if ($Execute -and (Test-Path -LiteralPath $d)) {
        # 有文件被占用：改名 + 下次开机删
        $bak = $d + '.rm-' + (Get-Date -Format 'HHmmss')
        try {
            Rename-Item -LiteralPath $d -NewName (Split-Path $bak -Leaf) -ErrorAction Stop
            Write-Host ("   [注意] 有文件被占用，已改名为 " + $bak + "，重启后手动删除") -ForegroundColor Yellow
        } catch {
            Write-Host ("   [注意] 目录删不掉：先重启再删 " + $d) -ForegroundColor Yellow
        }
    }
}

# ---------- 8. 本工具的安装标记 ----------
Write-Host '8) 清理本工具的安装标记' -ForegroundColor Yellow
if (Test-Path -LiteralPath $marker) {
    Step ("删除 " + $marker) { Remove-Item -LiteralPath $marker -Force -ErrorAction Stop; 'deleted' }
} else {
    Write-Host '   (无标记文件)' -ForegroundColor DarkGray
}

# ---------- 9. 用户数据（可选） ----------
Write-Host '9) 用户数据 %USERPROFILE%\.workbuddy' -ForegroundColor Yellow
if (Test-Path -LiteralPath $userData) {
    if ($PurgeUserData) {
        Step ("删除 " + $userData) { Remove-Item -LiteralPath $userData -Recurse -Force -ErrorAction Stop; 'deleted' }
    } else {
        Write-Host ("   保留（加 -PurgeUserData 才删）：" + $userData) -ForegroundColor DarkGray
    }
} else {
    Write-Host '   (不存在)' -ForegroundColor DarkGray
}

# ---------- 校验 ----------
Write-Host ''
Write-Host '==== 校验 ====' -ForegroundColor Cyan
$leftPkg = @(Get-AppxPackage -Name 'WorkBuddyShareTarget' -ErrorAction SilentlyContinue).Count
$leftUninst = 0
foreach ($root in $uninstRoots) {
    if (-not (Test-Path $root)) { continue }
    $leftUninst += @(Get-ChildItem $root -ErrorAction SilentlyContinue | Where-Object {
        (Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue).DisplayName -like '*WorkBuddy*'
    }).Count
}
Write-Host ("  MSIX 残留: " + $leftPkg)
Write-Host ("  卸载项残留: " + $leftUninst)
Write-Host ("  安装目录残留: " + (Test-Path -LiteralPath $installDir))
Write-Host ''
if (-not $Execute) {
    Write-Host '以上为 dry-run 结果。确认无误后加 -Execute 再跑一次。' -ForegroundColor Cyan
} elseif ($script:failed.Count -gt 0) {
    Write-Host ('以下步骤失败，需人工处理：' + ($script:failed -join '; ')) -ForegroundColor Red
} else {
    Write-Host '卸载完成。若「应用和功能」里仍有 WorkBuddy，刷新次数不够，重启资源管理器即可。' -ForegroundColor Green
}
Write-Host ''
