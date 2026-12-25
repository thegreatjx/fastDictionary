# android-ui-evidence.ps1 — Android 真机/模拟器 UI 证据采集（对应 docs/DESIGN.md §10.2）
#
# 用法：
#   .\scripts\android-ui-evidence.ps1
#   .\scripts\android-ui-evidence.ps1 -ApkPath build\app-release.apk -OutDir build\android-ui-evidence\check1
#   .\scripts\android-ui-evidence.ps1 -Serial emulator-5554
#
# 每个场景目录包含：
#   manifest.json      场景名 / 动作步骤 / 截图 SHA256 / 原生控件树热区统计 / 采集结果
#   screenshot.png     原生像素截图（经 /sdcard 中转 pull，避免 PowerShell 重定向损坏 PNG）
#   window_dump.xml    uiautomator 原生控件树（对 Kotlin 悬浮卡片完整可见；mygo 自绘界面记录为单画布）
# 根目录 manifest.json 绑定 commit、git_dirty、APK SHA256、设备型号/系统/分辨率/density、包名与场景汇总。
# 没有连接设备时直接报错退出，不生成空证据冒充已验证。

param(
    [string]$ApkPath = "",
    [string]$OutDir = "",
    [string]$Serial = "",
    [string[]]$Scenes = @(),
    [switch]$SkipInstall
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Resolve-Adb {
    $cmd = Get-Command adb -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $fallback = "D:\Android\Sdk\platform-tools\adb.exe"
    if (Test-Path $fallback) { return $fallback }
    throw "找不到 adb（PATH 或 $fallback）"
}

$adb = Resolve-Adb

function Invoke-AdbShell {
    param([string]$Cmd, [switch]$AllowFail)
    $base = @()
    if ($Serial) { $base += @("-s", $Serial) }
    $out = & $adb @base shell $Cmd 2>&1
    if (-not $AllowFail -and $LASTEXITCODE -ne 0) {
        throw "adb shell $Cmd 失败：$($out -join ' ')"
    }
    return @($out)
}

function Invoke-AdbRaw {
    param([string[]]$ArgsList, [switch]$AllowFail)
    $base = @()
    if ($Serial) { $base += @("-s", $Serial) }
    $out = & $adb @base @ArgsList 2>&1
    if (-not $AllowFail -and $LASTEXITCODE -ne 0) {
        throw "adb $($ArgsList -join ' ') 失败：$($out -join ' ')"
    }
    return @($out)
}

# Verify a real device is attached before producing anything.
$devicesOut = & $adb devices 2>&1
$online = @($devicesOut | Select-String -Pattern "`tdevice$" | ForEach-Object { ($_.Line -split "`t")[0] })
if ($online.Count -eq 0) {
    throw "没有在线的 Android 设备或模拟器（adb devices 为空），Android UI 取证未执行，不算验证通过。"
}
if (-not $Serial) { $Serial = $online[0] }

$meta = Get-Content (Join-Path $root "mygo.json") -Raw -Encoding UTF8 | ConvertFrom-Json
$pkg = $meta.identifier
if (-not $pkg) { $pkg = "com.example.fastdictionary" }

if (-not $ApkPath) {
    $apkObj = Get-ChildItem -Path (Join-Path $root "build") -Filter "*.apk" -Recurse -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime -Descending | Select-Object -First 1
    if ($apkObj) { $ApkPath = $apkObj.FullName }
}
if (-not $ApkPath -or -not (Test-Path $ApkPath)) {
    throw "找不到 APK（请先运行 .\scripts\build-android.ps1 或用 -ApkPath 指定）"
}
$ApkPath = (Resolve-Path $ApkPath).Path
$apkHash = (Get-FileHash -Algorithm SHA256 -Path $ApkPath).Hash
$commit = (& git rev-parse HEAD 2>&1 | Out-String).Trim()
$dirty = [bool]((& git status --porcelain 2>&1 | Out-String).Trim())

$model = ((Invoke-AdbShell "getprop ro.product.model") -join "").Trim()
$androidVer = ((Invoke-AdbShell "getprop ro.build.version.release") -join "").Trim()
$wmSize = ((Invoke-AdbShell "wm size") -join " ") -replace ".*:", "" | ForEach-Object { $_.Trim() }
$wmDensityRaw = ((Invoke-AdbShell "wm density") -join " ") -replace ".*:", "" | ForEach-Object { $_.Trim() }
$densityDpi = 160
if ($wmDensityRaw -match "\d+") { $densityDpi = [int]$Matches[0] }
$scale = $densityDpi / 160.0

if (-not $OutDir) {
    $OutDir = Join-Path $root ("build\android-ui-evidence\" + (Get-Date -Format "yyyyMMdd-HHmmss"))
}
New-Item -ItemType Directory -Force $OutDir | Out-Null
$OutDir = (Resolve-Path $OutDir).Path

Write-Host "设备: $model (Android $androidVer, $wmSize @ ${densityDpi}dpi), serial=$Serial" -ForegroundColor Cyan
Write-Host "APK : $ApkPath`nSHA : $apkHash" -ForegroundColor Cyan

# Wake screen and dismiss keyguard on emulators.
Invoke-AdbShell "input keyevent KEYCODE_WAKEUP" -AllowFail | Out-Null
Invoke-AdbShell "wm dismiss-keyguard" -AllowFail | Out-Null

if (-not $SkipInstall) {
    Invoke-AdbRaw @("install", "-r", $ApkPath) | Out-Null
}
# Grant overlay & notification permissions so scenarios can run unattended.
Invoke-AdbShell "appops set $pkg SYSTEM_ALERT_WINDOW allow" -AllowFail | Out-Null
Invoke-AdbShell "pm grant $pkg android.permission.POST_NOTIFICATIONS" -AllowFail | Out-Null
Invoke-AdbShell "appops set $pkg SYSTEM_ALERT_WINDOW allow" -AllowFail | Out-Null

function Read-TouchTargets {
    param([string]$XmlPath, [double]$Scale)
    $res = [ordered]@{
        nativeClickableNodes = 0
        under48dp = @()
        under44dpCount = 0
        note = ""
    }
    if (-not (Test-Path $XmlPath)) { return $res }
    try {
        [xml]$doc = Get-Content $XmlPath -Raw -Encoding UTF8
        $nodes = $doc.SelectNodes("//*[@clickable='true']")
        $res.nativeClickableNodes = $nodes.Count
        if ($nodes.Count -le 2) {
            $res.note = "原生可点击节点 <=2，主体大概率为 mygo 自绘单画布（尺寸以截图像素视觉核对）"
        }
        $under48 = New-Object System.Collections.ArrayList
        foreach ($n in $nodes) {
            $b = $n.GetAttribute('bounds')
            if ($b -match "\[(\d+),(\d+)\]\[(\d+),(\d+)\]") {
                $wPx = [double]$Matches[3] - [double]$Matches[1]
                $hPx = [double]$Matches[4] - [double]$Matches[2]
                $wDp = [Math]::Round($wPx / $Scale, 1)
                $hDp = [Math]::Round($hPx / $Scale, 1)
                if ($wDp -lt 44 -or $hDp -lt 44) {
                    $res.under44dpCount++
                    [void]$under48.Add("$($n.GetAttribute('class')) text='$($n.GetAttribute('text'))' ${wDp}x${hDp}dp")
                } elseif ($wDp -lt 48 -or $hDp -lt 48) {
                    [void]$under48.Add("$($n.GetAttribute('class')) text='$($n.GetAttribute('text'))' ${wDp}x${hDp}dp")
                }
            }
        }
        $res.under48dp = @($under48)
    } catch {
        $res.note = "XML 解析失败: $($_.Exception.Message)"
    }
    return $res
}

$script:sceneResults = @()

function Invoke-Scene {
    param(
        [string]$Name,
        [string]$Description,
        [scriptblock]$Body,
        [string[]]$Assertions = @()
    )
    $dir = Join-Path $OutDir $Name
    New-Item -ItemType Directory -Force $dir | Out-Null
    $steps = New-Object System.Collections.ArrayList
    $status = "ok"
    $errMsg = ""
    $actions = [scriptblock]::Create(@"
        param(`$s)
        `$steps = `$s
"@)
    try {
        & $Body $steps
    } catch {
        $status = "failed"
        $errMsg = $_.Exception.Message
    }

    # Capture via /sdcard staging for lossless PNG & intact UTF-8 XML.
    $remotePng = "/sdcard/fd_ui_evidence_shot.png"
    $remoteXml = "/sdcard/fd_ui_evidence_dump.xml"
    $localPng = Join-Path $dir "screenshot.png"
    $localXml = Join-Path $dir "window_dump.xml"
    $pngOk = $false
    $xmlOk = $false
    try {
        Invoke-AdbShell "screencap -p $remotePng" | Out-Null
        Invoke-AdbRaw @("pull", $remotePng, $localPng) | Out-Null
        Invoke-AdbShell "rm -f $remotePng" -AllowFail | Out-Null
        $pngOk = (Test-Path $localPng) -and ((Get-Item $localPng).Length -gt 1000)
    } catch {
        $status = "failed"
        $errMsg += " screenshot error: $($_.Exception.Message)"
    }
    try {
        Invoke-AdbShell "uiautomator dump $remoteXml" -AllowFail | Out-Null
        Invoke-AdbRaw @("pull", $remoteXml, $localXml) -AllowFail | Out-Null
        Invoke-AdbShell "rm -f $remoteXml" -AllowFail | Out-Null
        $xmlOk = (Test-Path $localXml) -and ((Get-Item $localXml).Length -gt 50)
    } catch {
        $errMsg += " uiautomator error: $($_.Exception.Message)"
    }

    $touch = Read-TouchTargets -XmlPath $localXml -Scale $scale
    $pngSha = if ($pngOk) { (Get-FileHash -Algorithm SHA256 -Path $localPng).Hash } else { "" }
    $m = [ordered]@{
        scene = $Name
        description = $Description
        status = $status
        error = $errMsg
        capturedAt = (Get-Date).ToString("o")
        commit = $commit
        apkSha256 = $apkHash
        package = $pkg
        device = [ordered]@{ model = $model; android = $androidVer; size = $wmSize; densityDpi = $densityDpi }
        screenshotSha256 = $pngSha
        screenshotPresent = $pngOk
        xmlPresent = $xmlOk
        actions = @($steps)
        touchTargets = $touch
        expectedChecks = $Assertions
    }
    ($m | ConvertTo-Json -Depth 6) | Set-Content -Encoding UTF8 -Path (Join-Path $dir "manifest.json")
    $script:sceneResults += [ordered]@{ scene = $Name; status = $status; dir = $dir }
    if ($status -eq "ok") {
        Write-Host "  [OK] $Name" -ForegroundColor Green
    } else {
        Write-Host "  [FAIL] $Name : $errMsg" -ForegroundColor Yellow
    }
}

function Esc-SingleQuoted([string]$s) {
    return ($s -replace "'", "'\''")
}

$allScenes = @(
    "app-home",
    "app-word-deeplink",
    "card-word",
    "card-sentence",
    "card-keyboard",
    "card-outside-dismiss",
    "overlay-ball"
)
if ($Scenes.Count -gt 0) {
    $allScenes = $allScenes | Where-Object { $Scenes -contains $_ }
}

foreach ($sc in $allScenes) {
    switch ($sc) {
        "app-home" {
            Invoke-Scene "app-home" "主 App 冷启动默认界面（mygo 手机主界面）" {
                param($s)
                $s.Add("am force-stop; am start dev.mygo.MyGoActivity; poll main nav nodes (max 18 polls) + 1.2s settle") | Out-Null
                Invoke-AdbShell "am force-stop $pkg" | Out-Null
                Invoke-AdbShell "am start -n $pkg/dev.mygo.MyGoActivity" | Out-Null
                $homeReady = $false
                Invoke-AdbShell "rm -f /sdcard/fd_home_ready.xml" -AllowFail | Out-Null
                for ($poll = 0; $poll -lt 18; $poll++) {
                    Start-Sleep -Milliseconds 900
                    Invoke-AdbShell "rm -f /sdcard/fd_home_ready.xml" -AllowFail | Out-Null
                    Invoke-AdbShell "uiautomator dump /sdcard/fd_home_ready.xml" -AllowFail | Out-Null
                    $existsOut = Invoke-AdbShell "if [ -s /sdcard/fd_home_ready.xml ]; then echo EXISTS; fi" -AllowFail
                    if (($existsOut -join '') -match 'EXISTS') {
                        $dumpLines = Invoke-AdbShell "cat /sdcard/fd_home_ready.xml" -AllowFail
                        $dumpText = ($dumpLines -join "`n")
                        if ($dumpText.Contains('<hierarchy') -and $dumpText.Contains('查词') -and $dumpText.Contains('翻译') -and $dumpText.Contains('设置')) {
                            $homeReady = $true
                            break
                        }
                    }
                }
                Invoke-AdbShell "rm -f /sdcard/fd_home_ready.xml" -AllowFail | Out-Null
                if (-not $homeReady) {
                    throw "app-home 多轮等待后仍未检测到主界面底部导航，拒绝截启动闪屏冒充首页"
                }
                Start-Sleep -Milliseconds 1200
            } @("单列布局、底部导航清晰、无暗色、中文正文 400、无三组 0 空态")
        }
        "app-word-deeplink" {
            Invoke-Scene "app-word-deeplink" "通过 fastdict://lookup 深链查单词 serendipity" {
                param($s)
                $s.Add("am start VIEW fastdict://lookup?text=serendipity; sleep 4s") | Out-Null
                $uri = "fastdict://lookup?text=serendipity"
                Invoke-AdbShell "am start -a android.intent.action.VIEW -d '$uri' $pkg" | Out-Null
                Start-Sleep -Seconds 4
            } @("进入查词结果或对应单词视图，词头衬线 >=26px，无伪造 CEFR")
        }
        "card-word" {
            Invoke-Scene "card-word" "通过 ACTION_PROCESS_TEXT 打开单词翻译卡片（OverlayCardView）" {
                param($s)
                Invoke-AdbShell "input keyevent KEYCODE_BACK" -AllowFail | Out-Null
                Start-Sleep -Milliseconds 500
                $cmd = "am start -a android.intent.action.PROCESS_TEXT -n $pkg/dev.mygo.ProcessTextActivity -t text/plain --es android.intent.extra.PROCESS_TEXT 'serendipity' --ez android.intent.extra.PROCESS_TEXT_READONLY true"
                Invoke-AdbShell $cmd | Out-Null
                Start-Sleep -Seconds 5
            } @("词头 24sp 衬线、音标 12sp、词性 12sp 非粗体等宽、底部固定动作栏 >=48dp 热区、不叠窗")
        }
        "card-sentence" {
            Invoke-Scene "card-sentence" "通过 ACTION_PROCESS_TEXT 打开整句翻译卡片并触发长文布局" {
                param($s)
                Invoke-AdbShell "input keyevent KEYCODE_BACK" -AllowFail | Out-Null
                Start-Sleep -Milliseconds 500
                $sentence = "The committee approved the proposal after a lengthy discussion about environmental policy and sustainable urban development in modern cities"
                $cmd = "am start -a android.intent.action.PROCESS_TEXT -n $pkg/dev.mygo.ProcessTextActivity -t text/plain --es android.intent.extra.PROCESS_TEXT '$sentence' --ez android.intent.extra.PROCESS_TEXT_READONLY true"
                Invoke-AdbShell $cmd | Out-Null
                Start-Sleep -Seconds 6
            } @("卡片最大高度 <=78% 屏幕、内容可滚动、底部按钮固定不挤出屏幕、失败有重试")
        }
        "card-keyboard" {
            Invoke-Scene "card-keyboard" "悬浮卡片输入框聚焦弹起 IME 键盘后的遮挡检查" {
                param($s)
                Invoke-AdbShell "input keyevent KEYCODE_BACK" -AllowFail | Out-Null
                Start-Sleep -Milliseconds 500
                # Launch empty PROCESS_TEXT card so EditText is visible for real IME keyboard verification.
                $cmd = "am start -a android.intent.action.PROCESS_TEXT -n $pkg/dev.mygo.ProcessTextActivity -t text/plain"
                Invoke-AdbShell $cmd | Out-Null
                Start-Sleep -Seconds 3
                # Tap near bottom input/edit area if an EditText is visible in uiautomator dump; fallback tap top input zone.
                $tmpXml = Join-Path $env:TEMP ("fd_ime_" + $PID + ".xml")
                Invoke-AdbShell "uiautomator dump /sdcard/fd_ime.xml" -AllowFail | Out-Null
                Invoke-AdbRaw @("pull", "/sdcard/fd_ime.xml", $tmpXml) -AllowFail | Out-Null
                Invoke-AdbShell "rm -f /sdcard/fd_ime.xml" -AllowFail | Out-Null
                $tapped = $false
                if (Test-Path $tmpXml) {
                    try {
                        [xml]$d = Get-Content $tmpXml -Raw -Encoding UTF8
                        $et = $d.SelectSingleNode("//*[contains(@class, 'EditText')]")
                        if ($et -and $et.bounds -match "\[(\d+),(\d+)\]\[(\d+),(\d+)\]") {
                            $cx = [int](([double]$Matches[1] + [double]$Matches[3]) / 2)
                            $cy = [int](([double]$Matches[2] + [double]$Matches[4]) / 2)
                            Invoke-AdbShell "input tap $cx $cy" | Out-Null
                            $tapped = $true
                        }
                    } catch {}
                    Remove-Item $tmpXml -Force -ErrorAction SilentlyContinue
                }
                if (-not $tapped) {
                    # Fallback tap inside card upper-middle area where input sits
                    $sizeParts = $wmSize -split "x"
                    $sw = [int]$sizeParts[0]; $sh = [int]$sizeParts[1]
                    Invoke-AdbShell ("input tap {0} {1}" -f [int]($sw / 2), [int]($sh * 0.35)) | Out-Null
                }
                Start-Sleep -Milliseconds 800
                Invoke-AdbShell "input text keyboard" -AllowFail | Out-Null
                Start-Sleep -Seconds 2
            } @("键盘弹起后输入框与底部动作栏均不被键盘遮挡")
        }
        "card-outside-dismiss" {
            Invoke-Scene "card-outside-dismiss" "卡片外部 scrim 点击关闭且不残留叠窗" {
                param($s)
                # Ensure a card is open first
                $cmd = "am start -a android.intent.action.PROCESS_TEXT -n $pkg/dev.mygo.ProcessTextActivity -t text/plain --es android.intent.extra.PROCESS_TEXT 'focus' --ez android.intent.extra.PROCESS_TEXT_READONLY true"
                Invoke-AdbShell $cmd | Out-Null
                Start-Sleep -Seconds 3
                # Tap far left edge (outside card, above bottom nav)
                $sizeParts = $wmSize -split "x"
                $sh = [int]$sizeParts[1]
                $tapY = [int]($sh * 0.25)
                Invoke-AdbShell "input tap 12 $tapY" | Out-Null
                Start-Sleep -Seconds 2
            } @("点击 scrim 外部后卡片关闭退回原界面，屏幕无残留第二个卡片 Window")
        }
        "overlay-ball" {
            Invoke-Scene "overlay-ball" "常驻悬浮球服务模式外观与贴边可见度（取证后自动停止服务清理）" {
                param($s)
                Invoke-AdbShell "input keyevent KEYCODE_HOME" | Out-Null
                Start-Sleep -Milliseconds 800
                Invoke-AdbShell "am start-foreground-service -n $pkg/dev.mygo.FloatingOverlayService -a dev.mygo.fastdict.OVERLAY_START" -AllowFail | Out-Null
                Start-Sleep -Seconds 3
                # Keep the scene for post-capture cleanup via registered action below
            } @("悬浮球贴边可见宽度 >=44dp，不透明度 >=0.72，带描边可辨识")
        }
    }

    if ($sc -eq "overlay-ball") {
        # Clean up the foreground service we started for evidence.
        Invoke-AdbShell "am startservice -n $pkg/dev.mygo.FloatingOverlayService -a dev.mygo.fastdict.OVERLAY_STOP" -AllowFail | Out-Null
        Invoke-AdbShell "am force-stop $pkg" -AllowFail | Out-Null
    }
}

$failed = @($script:sceneResults | Where-Object { $_.status -ne "ok" })
$summary = [ordered]@{
    generatedAt = (Get-Date).ToString("o")
    commit = $commit
    gitDirty = $dirty
    apkPath = $ApkPath
    apkSha256 = $apkHash
    package = $pkg
    serial = $Serial
    device = [ordered]@{ model = $model; android = $androidVer; size = $wmSize; densityDpi = $densityDpi }
    totalScenes = $script:sceneResults.Count
    failedScenes = $failed.Count
    scenes = $script:sceneResults
}
($summary | ConvertTo-Json -Depth 6) | Set-Content -Encoding UTF8 -Path (Join-Path $OutDir "manifest.json")

Write-Host "`n证据目录: $OutDir" -ForegroundColor Cyan
if ($failed.Count -gt 0) {
    Write-Host "有 $($failed.Count) 个场景采集失败（已如实写入 manifest.json，不计为通过）" -ForegroundColor Yellow
    exit 1
}
Write-Host "全部 $($script:sceneResults.Count) 个场景已带 manifest 采集完成。" -ForegroundColor Green
