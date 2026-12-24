#!/bin/bash
# 编译内置 Tailscale 的后台程序
# 创建日期：2026-12-23
# 修改日期：2026-12-23
#
# 用法：apps/tailnet-helper/build.sh <windows|darwin> <amd64|arm64> <输出文件>
set -euo pipefail

if [ $# -ne 3 ]; then
    echo "[ERROR] 用法：$0 <windows|darwin> <amd64|arm64> <输出文件>" >&2
    exit 1
fi

target_os=$1
target_arch=$2
mkdir -p "$(dirname "$3")"
output="$(cd "$(dirname "$3")" && pwd)/$(basename "$3")"
link_flags="-s -w"
if [ "$target_os" = windows ]; then
    # 不带控制台窗口，否则每次启动都会在桌面上闪一下。
    link_flags="$link_flags -H=windowsgui"
fi

cd "$(dirname "$0")"
CGO_ENABLED=0 GOOS=$target_os GOARCH=$target_arch GOFLAGS=-mod=readonly \
    go build -trimpath -ldflags "$link_flags" -o "$output" .
echo "[OK] $output"
