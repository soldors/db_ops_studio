# DB & Ops Studio 2026 - Windows 静态编译脚本
# 目标: Windows 7 SP1 x86/x64 单文件零依赖运行
# 工具链: 必须使用 Go 1.20.x（Go 1.21+ 不支持 Windows 7）
$ErrorActionPreference = "Stop"

$goVersion = (go version)
if ($goVersion -notmatch 'go1\.20(?:\.|\s)') {
    throw "Win7 build requires Go 1.20.x; detected: $goVersion"
}
Write-Host "Using $goVersion"

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"

$env:GOARCH = "amd64"
go build -trimpath -ldflags "-H windowsgui -s -w -buildid=" -o bin\studio.exe .\cmd\studio
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$env:GOARCH = "386"
go build -trimpath -ldflags "-H windowsgui -s -w -buildid=" -o bin\studio-x86.exe .\cmd\studio
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "OK:"
Get-Item .\bin\studio.exe, .\bin\studio-x86.exe | Select-Object FullName, Length
