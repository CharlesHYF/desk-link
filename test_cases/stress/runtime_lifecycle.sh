#!/usr/bin/env bash
# 启动隔离的生命周期接口并执行 k6 检查
# 创建日期：2026-12-09
# 修改日期：2026-12-09

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
export DESKLINK_RUNTIME_STRESS_DIR
DESKLINK_RUNTIME_STRESS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/desklink-runtime-stress.XXXXXX")"

SCENARIO="${1:-runtime_lifecycle}"
case "${SCENARIO}" in
	runtime_lifecycle)
		TEST_PACKAGE="./apps/host-service/internal/daemon"
		TEST_NAME="TestRuntimeLifecycleStressFixture"
		;;
	connection_quit)
		TEST_PACKAGE="./apps/host-service/internal/connection"
		TEST_NAME="TestConnectionQuitStressFixture"
		;;
	*)
		echo "用法: bash test_cases/stress/runtime_lifecycle.sh [runtime_lifecycle|connection_quit]"
		exit 2
		;;
esac

cleanup() {
	if [ -n "${FIXTURE_PID:-}" ]; then
		kill "${FIXTURE_PID}" 2>/dev/null || true
		wait "${FIXTURE_PID}" 2>/dev/null || true
	fi
	rm -rf "${DESKLINK_RUNTIME_STRESS_DIR}"
}
trap cleanup EXIT

cd "${REPO_ROOT}"
go test -c -o "${DESKLINK_RUNTIME_STRESS_DIR}/daemon.test" "${TEST_PACKAGE}"
"${DESKLINK_RUNTIME_STRESS_DIR}/daemon.test" -test.run "^${TEST_NAME}$" \
	> "${DESKLINK_RUNTIME_STRESS_DIR}/daemon.log" 2>&1 &
FIXTURE_PID=$!

for _ in $(seq 1 50); do
	if [ -f "${DESKLINK_RUNTIME_STRESS_DIR}/local-api.json" ]; then
		k6 run "test_cases/stress/${SCENARIO}.js"
		exit 0
	fi
	sleep 0.2
done

cat "${DESKLINK_RUNTIME_STRESS_DIR}/daemon.log" >&2
exit 1
