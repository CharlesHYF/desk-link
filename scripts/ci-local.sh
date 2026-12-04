#!/usr/bin/env bash
# 推送前在本机复现 GitHub CI 的全部检查
# 创建日期：2026-12-04
# 修改日期：2026-12-04

set -uo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "${REPO_ROOT}" || exit 1

BIN_DIR="$(mktemp -d)"
trap 'rm -rf "${BIN_DIR}"' EXIT

run_step() {
	local title="$1"
	shift
	echo "=== ${title} ==="
	if ! "$@"; then
		echo "[NG] ${title} 未通过，请修复后再推送。"
		exit 1
	fi
}

# 对应 CI 的规范校验、测试与 Protobuf 生成检查
run_step "规范校验" bash scripts/check.sh --changed
run_step "测试" bash scripts/test.sh
run_step "Protobuf 生成检查" make proto-check

# 对应 CI 的 macOS 构建：本机原生编译全部应用
run_step "本机构建" go build -o "${BIN_DIR}/native/" ./apps/desktop/cmd/desklink ./apps/host-service/cmd/desk-link ./apps/installer/cmd/desklink-setup

# 对应 CI 的 Windows 构建：本机无法运行 Windows runner，用交叉编译与 go vet 覆盖编译期错误
run_step "Windows 交叉编译" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o "${BIN_DIR}/windows/" ./apps/desktop/cmd/desklink ./apps/host-service/cmd/desk-link ./apps/installer/cmd/desklink-setup

while read -r module_dir; do
	[ -n "${module_dir}" ] || continue
	run_step "Windows go vet ${module_dir}" bash -c "cd '${module_dir}' && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./..."
done < <(go work edit -json | sed -n 's/.*"DiskPath": "\(.*\)".*/\1/p')

echo "[OK] 本地 CI 全部通过，可以推送。"
