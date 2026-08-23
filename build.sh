#!/usr/bin/env bash
# Linux/macOS 交叉编译脚本：产出 Windows 7 SP1 x86/x64 单文件 exe。
# 必须使用 Go 1.20.x：Go 1.21+ 不支持 Windows 7。
set -euo pipefail

go_version="$(go version)"
if ! printf '%s\n' "$go_version" | grep -Eq 'go1\.20([.]|[[:space:]])'; then
  echo "Win7 build requires Go 1.20.x; detected: $go_version" >&2
  exit 1
fi
echo "Using $go_version"

export CGO_ENABLED=0 GOOS=windows
mkdir -p bin

GOARCH=amd64 go build -trimpath -ldflags '-H windowsgui -s -w' -o bin/studio.exe ./cmd/studio
GOARCH=386 go build -trimpath -ldflags '-H windowsgui -s -w' -o bin/studio-x86.exe ./cmd/studio

echo "OK: $(pwd)/bin/studio.exe ($(du -h bin/studio.exe | cut -f1))"
echo "OK: $(pwd)/bin/studio-x86.exe ($(du -h bin/studio-x86.exe | cut -f1))"
