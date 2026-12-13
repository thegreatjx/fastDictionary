param(
    [string]$Platform = "android/arm64"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not (Test-Path (Join-Path $root "dict\ecdict.tsv.gz"))) {
    throw "缺少离线词典 dict\ecdict.tsv.gz，请先运行 .\scripts\fetch-dict.ps1"
}

$version = "1.8.0"
$verMatch = Select-String -Path (Join-Path $root 'update.go') -Pattern 'var\s+appVersion\s*=\s*"([^"]+)"'
if ($verMatch -and $verMatch.Matches.Groups.Count -gt 1) {
    $version = $verMatch.Matches.Groups[1].Value
}
$stamp = Get-Date -Format 'yyyy-MM-ddTHH:mm'
if (-not $env:MYGO_LDFLAGS) {
    $env:MYGO_LDFLAGS = "-X main.buildStamp=$stamp -X main.appVersion=$version"
}

if (-not $env:GRADLE_OPTS) {
    $proxy = $env:HTTPS_PROXY
    if (-not $proxy) { $proxy = $env:HTTP_PROXY }
    if ($proxy) {
        try {
            $u = [Uri]$proxy
            if ($u.Host -and $u.Port -gt 0) {
                $scheme = $u.Scheme.ToLowerInvariant()
                if ($scheme -eq "http" -or $scheme -eq "https") {
                    $env:GRADLE_OPTS = "-Dhttp.proxyHost=$($u.Host) -Dhttp.proxyPort=$($u.Port) -Dhttps.proxyHost=$($u.Host) -Dhttps.proxyPort=$($u.Port)"
                } elseif ($scheme -like "socks*") {
                    $env:GRADLE_OPTS = "-DsocksProxyHost=$($u.Host) -DsocksProxyPort=$($u.Port)"
                }
            }
        } catch {}
    }
}

$gradleDir = Join-Path $root ".mygo\android"
$gradlewBat = Join-Path $gradleDir "gradlew.bat"
if (-not (Test-Path $gradlewBat)) {
    New-Item -ItemType Directory -Force -Path $gradleDir | Out-Null
    @'
@if "%DEBUG%"=="" @echo off
if "%OS%"=="Windows_NT" setlocal
set DIRNAME=%~dp0
if "%DIRNAME%"=="" set DIRNAME=.
set APP_BASE_NAME=%~n0
set APP_HOME=%DIRNAME%
for %%i in ("%APP_HOME%") do set APP_HOME=%%~fi
set DEFAULT_JVM_OPTS="-Xmx64m" "-Xms64m"
if defined JAVA_HOME goto findJavaFromJavaHome
set JAVA_EXE=java.exe
%JAVA_EXE% -version >NUL 2>&1
if %ERRORLEVEL% equ 0 goto execute
echo ERROR: JAVA_HOME is not set and java was not found in PATH. 1>&2
exit /b 1
:findJavaFromJavaHome
set JAVA_HOME=%JAVA_HOME:"=%
set JAVA_EXE=%JAVA_HOME%/bin/java.exe
:execute
set CLASSPATH=%APP_HOME%\gradle\wrapper\gradle-wrapper.jar
"%JAVA_EXE%" %DEFAULT_JVM_OPTS% %JAVA_OPTS% %GRADLE_OPTS% "-Dorg.gradle.appname=%APP_BASE_NAME%" -classpath "%CLASSPATH%" org.gradle.wrapper.GradleWrapperMain %*
if "%OS%"=="Windows_NT" endlocal
'@ | Set-Content -Encoding ASCII -Path $gradlewBat
}

go tool mygo build -platform $Platform
