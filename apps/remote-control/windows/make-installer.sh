#!/bin/bash
# 生成 Windows 安装包，在 macOS、Linux 和 Windows 的 Git Bash 里都能运行
# 创建日期：2026-12-23
# 修改日期：2026-12-24
#
# 用法：make-installer.sh <desklink.exe> <tailnet-helper.exe> <版本号> <输出文件>
set -euo pipefail

if [ $# -ne 4 ]; then
    echo "[ERROR] 用法：$0 <desklink.exe> <tailnet-helper.exe> <版本号> <输出文件>" >&2
    exit 1
fi

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
program=$1
helper=$2
version=${3#v}
mkdir -p "$(dirname "$4")"
output="$(cd "$(dirname "$4")" && pwd)/$(basename "$4")"

# 版本资源只接受四段数字，预发布后缀只留在显示的版本号里。
file_version="${version%%-*}.0"
if [[ ! "$file_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.0$ ]]; then
    echo "[ERROR] 版本号要写成 1.2.3 或 1.2.3-beta.1，收到的是 $version" >&2
    exit 1
fi

source_dir=$(mktemp -d)
trap 'rm -rf -- "$source_dir"' EXIT
cp "$program" "$source_dir/desklink.exe"
cp "$helper" "$source_dir/tailnet-helper.exe"
cp "$root/apps/remote-control/assets/icon.ico" "$source_dir/icon.ico"
cp "$here/welcome.bmp" "$source_dir/welcome.bmp"
cp "$root/LICENSE" "$source_dir/LICENSE.txt"

to_native() {
    if command -v cygpath >/dev/null; then
        cygpath -w "$1"
    else
        printf '%s' "$1"
    fi
}

# 脚本里有中文，makensis 只在 UTF-8 的区域设置下能读。Git Bash 会改写参数里的路径，所以关掉。
LC_ALL=C.UTF-8 MSYS2_ARG_CONV_EXCL='*' makensis -V2 -INPUTCHARSET UTF8 \
    "-DVERSION=$version" \
    "-DFILE_VERSION=$file_version" \
    "-DSOURCE=$(to_native "$source_dir")" \
    "-DOUTPUT=$(to_native "$output")" \
    "$(to_native "$here/installer.nsi")"
echo "[OK] $output"
