#!/usr/bin/env bash
# 核验 Makefile 中 build-macos-app 与 run-desktop 传入应用包构建的版本默认值
# 创建日期：2026-12-07
# 修改日期：2026-12-07
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${REPO_ROOT}"

DEV_VERSION="0.0.0-dev"
GIT_VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo "${DEV_VERSION}")"
FAILED=0
CASE_COUNT=0

# 以干净环境执行 make -n，输出将要执行的命令；UNAME_SYSTEM 固定为 Darwin，使 run-desktop 在任意系统都依赖 build-macos-app
dry_run_make() {
	env -u VERSION -u SUNSHINE_APP -u MOONLIGHT_APP make -n UNAME_SYSTEM=Darwin "$@"
}

# 断言 make -n 的输出包含指定片段，缺失时记录失败
assert_output_contains() {
	local case_name="$1"
	local output="$2"
	local expected="$3"

	CASE_COUNT=$((CASE_COUNT + 1))

	if [[ "${output}" == *"${expected}"* ]]; then
		echo "[OK] ${case_name}"
		return 0
	fi

	echo "[NG] ${case_name}：输出缺少 ${expected}"
	echo "${output}"
	FAILED=1
}

# 断言 build-macos-app 与 run-desktop 的输出都携带期望版本
assert_version_for_targets() {
	local case_name="$1"
	local expected_version="$2"
	shift 2

	local target
	for target in build-macos-app run-desktop; do
		local output
		output="$(dry_run_make "$@" "${target}")"
		assert_output_contains "${case_name}(${target})" "${output}" "VERSION=\"${expected_version}\""
		assert_output_contains "${case_name}(${target})" "${output}" "version.Version=${expected_version}\""
	done
}

assert_version_for_targets "不带参数使用开发版本" "${DEV_VERSION}"
assert_version_for_targets "内置 Sunshine 使用 git describe 版本" "${GIT_VERSION}" SUNSHINE_APP=/tmp/fake/Sunshine.app
assert_version_for_targets "命令行传入 VERSION 优先" "v9.9.9" VERSION=v9.9.9
assert_version_for_targets "内置 Sunshine 且传入 VERSION 以传入值为准" "v9.9.9" VERSION=v9.9.9 SUNSHINE_APP=/tmp/fake/Sunshine.app

# 环境变量传入 VERSION 同样视为显式版本
ENV_OUTPUT="$(env -u SUNSHINE_APP VERSION=v8.8.8 make -n UNAME_SYSTEM=Darwin build-macos-app)"
assert_output_contains "环境变量传入 VERSION 优先" "${ENV_OUTPUT}" "VERSION=\"v8.8.8\""

if [ "${FAILED}" -ne 0 ]; then
	echo "[NG] Makefile 版本默认值检查失败。"
	exit 1
fi

echo "[OK] Makefile 版本默认值检查通过(${CASE_COUNT} 项)。"
