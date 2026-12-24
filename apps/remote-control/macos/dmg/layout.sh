#!/usr/bin/env bash
# 通过访达重新生成安装映像的窗口布局，只在修改背景或图标位置后手动执行
# 创建日期：2026-12-24
# 修改日期：2026-12-24
# 打包时直接用已提交的 DS_Store 和 background.tiff，不需要控制访达的权限。
set -euo pipefail
cd "$(dirname "$0")"
name="安装 DeskLink"
# 访达按卷名查找，已经挂载了同名映像时会写错位置。
if [[ -e "/Volumes/$name" ]]; then
    echo "请先推出已挂载的 $name" >&2
    exit 1
fi
work=$(mktemp -d)
volume=''
cleanup() {
    if [[ -n "$volume" ]]; then hdiutil detach "$volume" -quiet || true; fi
    rm -rf -- "$work"
}
trap cleanup EXIT

# 背景放在应用包内，访达显示隐藏文件时窗口里仍然只有两个图标。
mkdir -p "$work/image/DeskLink.app/Contents/Resources"
cp background.tiff "$work/image/DeskLink.app/Contents/Resources/"
ln -s /Applications "$work/image/应用程序"
hdiutil create -quiet -volname "$name" -srcfolder "$work/image" -format UDRW -size 20m "$work/layout.dmg"
volume=$(hdiutil attach -readwrite -noautoopen "$work/layout.dmg" | sed -n 's/^.*\(\/Volumes\/.*\)$/\1/p')
[[ -d "$volume" ]] || exit 1
osascript - "$volume" >/dev/null <<'SCRIPT'
on run argv
	set target_path to POSIX file (item 1 of argv) as alias
	set picture_path to POSIX file (item 1 of argv & "/DeskLink.app/Contents/Resources/background.tiff") as alias
	tell application "Finder"
		open target_path
		set view_window to container window of target_path
		set current view of view_window to icon view
		set toolbar visible of view_window to false
		set statusbar visible of view_window to false
		set pathbar visible of view_window to false
		set bounds of view_window to {200, 160, 860, 608}
		set settings to icon view options of view_window
		set arrangement of settings to not arranged
		set icon size of settings to 112
		set text size of settings to 13
		set background picture of settings to picture_path
		set position of item "DeskLink.app" of target_path to {174, 214}
		set position of item "应用程序" of target_path to {486, 214}
		update target_path without registering applications
		delay 1
		close view_window
	end tell
end run
SCRIPT
for _ in {1..20}; do
    [[ -s "$volume/.DS_Store" ]] && break
    sleep 0.5
done
sync
cp "$volume/.DS_Store" DS_Store
