#!/usr/bin/env bash
# 推送前在本机复现 GitHub CI 的全部检查
# 创建日期：2026-12-04
# 修改日期：2026-12-09

set -uo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "${REPO_ROOT}" || exit 1

MAIN_REF="refs/remotes/origin/main"
if ! git show-ref --verify --quiet "${MAIN_REF}"; then
	MAIN_REF="refs/heads/main"
fi

if ! WINDOWS_LINT_BASE="$(git merge-base HEAD "${MAIN_REF}")"; then
	echo "[NG] 无法确定 Windows 增量静态检查的 main 基线。"
	exit 1
fi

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

# 交叉编译并核验 Windows 条件构建下的 Go 源码
run_step "Windows 交叉编译" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o "${BIN_DIR}/windows/" ./apps/desktop/cmd/desklink ./apps/host-service/cmd/desk-link ./apps/installer/cmd/desklink-setup

echo "Windows 增量静态检查基线：${WINDOWS_LINT_BASE}"
while read -r module_dir; do
	[ -n "${module_dir}" ] || continue
	run_step "Windows go vet ${module_dir}" bash -c "cd '${module_dir}' && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./..."
	# 指定 Git 工作树根目录，确保推送钩子在子模块内按正确路径筛选改动。
	run_step "Windows 增量 Go 静态检查 ${module_dir}" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
		GIT_WORK_TREE="${REPO_ROOT}" bash -c \
		'cd "$1" && golangci-lint run --new-from-rev "$2" ./...' bash "${module_dir}" "${WINDOWS_LINT_BASE}"
done < <(go work edit -json | sed -n 's/.*"DiskPath": "\(.*\)".*/\1/p')

run_step "Windows 桌面入口 Go 静态检查" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./apps/desktop/cmd/desklink

echo "[OK] 本地 CI 全部通过，可以推送。"
