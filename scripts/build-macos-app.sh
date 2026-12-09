#!/usr/bin/env bash
# 组装 bin/DeskLink.app，可选内置完整 Sunshine.app 与 Moonlight.app
# 创建日期：2026-12-07
# 修改日期：2026-12-09

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${BIN_DIR:-${REPO_ROOT}/bin}"
OUTPUT_APP_DIR="${BIN_DIR}/DeskLink.app"
APP_BUNDLE_ID="com.desklink.app"
HELPER_ID="com.desklink.core"
ICON_SOURCE="${REPO_ROOT}/apps/desktop/frontend/src/assets/brand/export/desklink.icns"
VERSION="${VERSION:-0.0.0-dev}"
LDFLAGS="${LDFLAGS:-}"
SUNSHINE_APP="${SUNSHINE_APP:-}"
MOONLIGHT_APP="${MOONLIGHT_APP:-}"
MACOS_SIGN_IDENTITY="${MACOS_SIGN_IDENTITY:--}"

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
	local target_path="${RESOURCES_DIR}/${target_name}"

	if [ -z "${app_path}" ]; then
		echo "跳过：未指定 ${label}，应用包内不含 ${target_name}。"
		return 0
	fi

	ditto "${app_path}" "${target_path}"

	# 资源目录下的应用包需要单独核验内部代码签名
	if ! codesign --verify --deep --strict "${target_path}"; then
		fail "${label} 应用包签名校验失败: ${app_path}"
	fi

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
	<string>${APP_BUNDLE_ID}</string>
	<key>CFBundleDevelopmentRegion</key>
	<string>zh-Hans</string>
	<key>CFBundleLocalizations</key>
	<array>
		<string>zh-Hans</string>
	</array>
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

sign_app_bundle() {
	local helper_path="${RESOURCES_DIR}/desk-link"
	local signing_options=(--options 0 --timestamp=none)

	# 临时签名没有 Team ID，使用发布签名时才启用 Hardened Runtime
	if [ "${MACOS_SIGN_IDENTITY}" != "-" ]; then
		signing_options=(--options runtime --timestamp)
	fi

	codesign --force --sign "${MACOS_SIGN_IDENTITY}" "${signing_options[@]}" --identifier "${HELPER_ID}" "${helper_path}"
	codesign --verify --strict -R "=identifier \"${HELPER_ID}\"" "${helper_path}"
	codesign --force --sign "${MACOS_SIGN_IDENTITY}" "${signing_options[@]}" "${APP_DIR}"
	codesign --verify --deep --strict --verbose=2 -R "=identifier \"${APP_BUNDLE_ID}\"" "${APP_DIR}"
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

mkdir -p "${BIN_DIR}"
BUILD_DIR="$(mktemp -d "${BIN_DIR}/.desklink-macos.XXXXXXXX")"
trap 'rm -rf "${BUILD_DIR}"' EXIT
APP_DIR="${BUILD_DIR}/DeskLink.app"
CONTENTS_DIR="${APP_DIR}/Contents"
RESOURCES_DIR="${CONTENTS_DIR}/Resources"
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

sign_app_bundle

rm -rf "${OUTPUT_APP_DIR}"
mv "${APP_DIR}" "${BIN_DIR}/"
echo "已生成 ${OUTPUT_APP_DIR}"
