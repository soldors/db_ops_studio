# DbOpsStudio - Windows 静态编译脚本
# 目标: Windows 7 SP1 x86/x64 单文件零依赖运行
# 工具链: 必须使用 Go 1.20.x（Go 1.21+ 不支持 Windows 7）
$ErrorActionPreference = "Stop"

# 允许从任意当前目录调用脚本，始终在项目根目录解析 go.mod。
Set-Location -LiteralPath $PSScriptRoot

$goVersion = (go version)
if ($goVersion -notmatch 'go1\.20(?:\.|\s)') {
    throw "Win7 build requires Go 1.20.x; detected: $goVersion"
}
Write-Host "Using $goVersion"

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$sourceDir = Join-Path $PSScriptRoot "cmd\studio"
$outputDir = Join-Path $PSScriptRoot "bin"
$ldflags = "-H windowsgui -s -w -buildid="
New-Item -ItemType Directory -Force -Path $outputDir | Out-Null
$legacyOutputs = @(
    (Join-Path $outputDir "studio.exe"),
    (Join-Path $outputDir "studio-x86.exe")
)
foreach ($legacyOutput in $legacyOutputs) {
    if (Test-Path -LiteralPath $legacyOutput) {
        Remove-Item -LiteralPath $legacyOutput -Force
    }
}

$env:GOARCH = "amd64"
go build -trimpath -ldflags $ldflags -o (Join-Path $outputDir "DbOpsStudio.exe") $sourceDir
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$env:GOARCH = "386"
go build -trimpath -ldflags $ldflags -o (Join-Path $outputDir "DbOpsStudio-x86.exe") $sourceDir
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "OK:"
Get-Item (Join-Path $outputDir "DbOpsStudio.exe"), (Join-Path $outputDir "DbOpsStudio-x86.exe") | Select-Object FullName, Length
