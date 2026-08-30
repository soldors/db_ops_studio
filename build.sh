#!/usr/bin/env bash
# Linux/macOS 交叉编译脚本：产出 Windows 7 SP1 x86/x64 单文件 exe。
# 必须使用 Go 1.20.x：Go 1.21+ 不支持 Windows 7。
set -euo pipefail

script_dir="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$script_dir"

go_version="$(go version)"
if ! printf '%s\n' "$go_version" | grep -Eq 'go1\.20([.]|[[:space:]])'; then
  echo "Win7 build requires Go 1.20.x; detected: $go_version" >&2
  exit 1
fi
echo "Using $go_version"

export CGO_ENABLED=0 GOOS=windows
output_dir="bin"
mkdir -p "$output_dir"
ldflags='-H windowsgui -s -w -buildid='
# 清理旧版名称，避免交付目录同时存在两套程序。
rm -f "$output_dir/studio.exe" "$output_dir/studio-x86.exe"

GOARCH=amd64 go build -trimpath -ldflags "$ldflags" -o "$output_dir/DbOpsStudio.exe" ./cmd/studio
GOARCH=386 go build -trimpath -ldflags "$ldflags" -o "$output_dir/DbOpsStudio-x86.exe" ./cmd/studio

echo "OK: $(pwd)/$output_dir/DbOpsStudio.exe ($(du -h "$output_dir/DbOpsStudio.exe" | cut -f1))"
echo "OK: $(pwd)/$output_dir/DbOpsStudio-x86.exe ($(du -h "$output_dir/DbOpsStudio-x86.exe" | cut -f1))"
