#!/usr/bin/env bash
# 把签过名的 DeskLink.app 做成安装映像，打开后拖到 "应用程序" 完成安装
# 创建日期：2026-12-24
# 修改日期：2026-12-24
# 用法：make-dmg.sh <DeskLink.app> <输出的 .dmg>
set -euo pipefail
if [[ $# -ne 2 || ! -d "$1" ]]; then
    echo "用法：make-dmg.sh <DeskLink.app> <输出的 .dmg>" >&2
    exit 1
fi
here=$(cd "$(dirname "$0")" && pwd)
app=$1
image=$2
if [[ ! -f "$app/Contents/Resources/background.tiff" ]]; then
    echo "$app 里没有安装窗口的背景图，先用 make-app.sh 重新打包" >&2
    exit 1
fi
work=$(mktemp -d)
volume=''
cleanup() {
    if [[ -n "$volume" ]]; then hdiutil detach "$volume" -quiet || true; fi
    rm -rf -- "$work"
}
trap cleanup EXIT

mkdir "$work/image" "$work/volume"
ditto --norsrc --noextattr "$app" "$work/image/DeskLink.app"
ln -s /Applications "$work/image/应用程序"
cp "$here/dmg/DS_Store" "$work/image/.DS_Store"
# 窗口布局按卷名找背景图，卷名须与 dmg/layout.sh 一致。
hdiutil create -quiet -volname "安装 DeskLink" -srcfolder "$work/image" -format UDZO "$work/out.dmg"
hdiutil verify -quiet "$work/out.dmg"
hdiutil attach -quiet -readonly -nobrowse -noautoopen -mountpoint "$work/volume" "$work/out.dmg"
volume="$work/volume"
codesign --verify --deep --strict "$volume/DeskLink.app"
hdiutil detach "$volume" -quiet
volume=''
mv -f "$work/out.dmg" "$image"
echo "$image"
