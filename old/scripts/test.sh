#!/usr/bin/env bash
# 测试总入口，覆盖桌面前端、Go 工作区全部模块与 macOS 证据采集脚本
# 创建日期：2026-07-29
# 修改日期：2026-12-12
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${REPO_ROOT}"

FRONTEND_DIR="apps/desktop/frontend"

# 实际被执行的测试套件计数;全程为 0 视为"未真正跑测试",按交付红线判失败
RAN=0

echo "运行测试..."

# 前端先于 Go 执行：apps/desktop 用 go:embed 内嵌 frontend/dist,没有构建产物时 Go 编译失败
if [ -f "${FRONTEND_DIR}/package.json" ]; then
	echo "桌面前端 Lint、单元测试、类型检查与构建(${FRONTEND_DIR})..."

	bash scripts/sync-frontend-deps.sh "${FRONTEND_DIR}"

	(cd "${FRONTEND_DIR}" && npm run lint && npm test && npm run build)
	RAN=$((RAN + 1))
fi

if [ -f go.work ]; then
	HAS_GOLANGCI=0

	if command -v golangci-lint > /dev/null 2>&1; then
		HAS_GOLANGCI=1
	elif [ -n "${CI:-}" ]; then
		echo "[NG] CI 环境缺少 golangci-lint。"
		exit 1
	else
		echo "[SKIP] 本机未安装 golangci-lint，跳过 Go 静态检查(CI 会执行)。"
	fi

	while IFS= read -r module_dir; do
		echo "Go 检查与测试(${module_dir})..."
		(cd "${module_dir}" && go vet ./... && go test ./... -cover)

		if [ "${HAS_GOLANGCI}" = "1" ]; then
			(cd "${module_dir}" && golangci-lint run ./...)
		fi

		RAN=$((RAN + 1))
	done < <(go work edit -json | sed -n 's/.*"DiskPath": "\(.*\)".*/\1/p')
fi

# 证据采集脚本依赖 ditto、sw_vers 与 macOS 自带 awk，只在 macOS 上执行；Windows 脚本测试见 tools/diagnostics/tests 下的 ps1
if [ -f tools/diagnostics/tests/collect_evidence_macos_test.sh ]; then

	if [ "$(uname -s)" = "Darwin" ]; then
		echo "macOS 证据采集脚本测试(tools/diagnostics/tests)..."
		bash tools/diagnostics/tests/collect_evidence_macos_test.sh
		RAN=$((RAN + 1))
	else
		echo "[SKIP] 非 macOS 系统，跳过 macOS 证据采集脚本测试。"
	fi
fi

# 交付红线:至少跑过一种测试;确无测试的原型/脚本项目须显式 ALLOW_NO_TESTS=1
if [ "${RAN}" -eq 0 ]; then

	if [ "${ALLOW_NO_TESTS:-0}" = "1" ]; then
		echo "[WARN] 未执行任何测试,但 ALLOW_NO_TESTS=1 已显式放行。"
	else
		echo "[NG] 未执行任何测试(没有找到 ${FRONTEND_DIR}/package.json 或 go.work)。"
		exit 1
	fi
fi

echo "[OK] 测试执行完毕(实际执行 ${RAN} 类)。"
