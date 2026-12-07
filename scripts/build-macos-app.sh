#!/usr/bin/env bash
# 组装 bin/DeskLink.app，可选内置完整 Sunshine.app 与 Moonlight.app
# 创建日期：2026-12-07
# 修改日期：2026-12-07

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${BIN_DIR:-${REPO_ROOT}/bin}"
APP_DIR="${BIN_DIR}/DeskLink.app"
CONTENTS_DIR="${APP_DIR}/Contents"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"
ICON_SOURCE="${REPO_ROOT}/apps/desktop/frontend/src/assets/brand/export/desklink.icns"
VERSION="${VERSION:-0.0.0-dev}"
LDFLAGS="${LDFLAGS:-}"
SUNSHINE_APP="${SUNSHINE_APP:-}"
MOONLIGHT_APP="${MOONLIGHT_APP:-}"

fail() {
	echo "[NG] $1" >&2
	exit 1
}

# 校验内置应用路径：必须以 .app 结尾且是已存在的目录，参数为变量名与路径
validate_app_path() {
	local label="$1"
	local app_path="${2%/}"

	case "${app_path}" in
		*.app) ;;
		*)
			fail "${label} 必须以 .app 结尾: ${app_path}"
			;;
	esac

	if [ ! -d "${app_path}" ]; then
		fail "${label} 路径不存在或不是目录: ${app_path}"
	fi
}

# 把完整 .app 复制到 Contents/Resources 下，参数为变量名、来源路径与目标名；来源为空时跳过
bundle_app() {
	local label="$1"
	local app_path="${2%/}"
	local target_name="$3"

	if [ -z "${app_path}" ]; then
		echo "跳过：未指定 ${label}，应用包内不含 ${target_name}。"
		return 0
	fi

	ditto "${app_path}" "${RESOURCES_DIR}/${target_name}"
	echo "已内置 ${target_name}: ${app_path}"
}

# 去掉版本号开头的 v 与 CFBundleVersion 不允许的字符，结果为空时用 0.0.0
sanitize_version() {
	local cleaned="${1#v}"

	cleaned="$(printf '%s' "${cleaned}" | tr -cd '0-9A-Za-z.-')"

	if [ -z "${cleaned}" ]; then
		cleaned="0.0.0"
	fi

	printf '%s' "${cleaned}"
}

# 写入 Info.plist，参数为已清理的版本号
write_info_plist() {
	local bundle_version="$1"

	cat > "${CONTENTS_DIR}/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>com.desklink.app</string>
	<key>CFBundleName</key>
	<string>DeskLink</string>
	<key>CFBundleDisplayName</key>
	<string>DeskLink</string>
	<key>CFBundleExecutable</key>
	<string>desklink</string>
	<key>CFBundleIconFile</key>
	<string>desklink.icns</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>${bundle_version}</string>
	<key>CFBundleVersion</key>
	<string>${bundle_version}</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
PLIST
}

if [ "$(uname -s)" != "Darwin" ]; then
	fail "build-macos-app 只能在 macOS 上执行"
fi

if [ -n "${SUNSHINE_APP}" ]; then
	validate_app_path "SUNSHINE_APP" "${SUNSHINE_APP}"
fi

if [ -n "${MOONLIGHT_APP}" ]; then
	validate_app_path "MOONLIGHT_APP" "${MOONLIGHT_APP}"
fi

rm -rf "${APP_DIR}"
mkdir -p "${CONTENTS_DIR}/MacOS" "${RESOURCES_DIR}"

cd "${REPO_ROOT}"
go build -ldflags "${LDFLAGS}" -o "${CONTENTS_DIR}/MacOS/desklink" ./apps/desktop/cmd/desklink
go build -ldflags "${LDFLAGS}" -o "${RESOURCES_DIR}/desk-link" ./apps/host-service/cmd/desk-link

if [ -f "${ICON_SOURCE}" ]; then
	cp "${ICON_SOURCE}" "${RESOURCES_DIR}/desklink.icns"
fi

bundle_app "SUNSHINE_APP" "${SUNSHINE_APP}" "Sunshine.app"
bundle_app "MOONLIGHT_APP" "${MOONLIGHT_APP}" "Moonlight.app"

write_info_plist "$(sanitize_version "${VERSION}")"

if ! plutil -lint "${CONTENTS_DIR}/Info.plist"; then
	fail "Info.plist 校验失败"
fi

echo "已生成 ${APP_DIR}"
