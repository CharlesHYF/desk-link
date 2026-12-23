#!/usr/bin/env bash
# 启动接口压测服务并运行 k6 脚本（默认 remote_api 与 file_upload 两个场景），结束后清理
# 创建日期：2026-12-04
# 修改日期：2026-12-09

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
STRESS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/desklink-stress.XXXXXXXX")"
REMOTE_ADDR="127.0.0.1:${DESKLINK_STRESS_REMOTE_PORT:-47980}"
SCENARIO="${1:-all}"

case "${SCENARIO}" in
	remote_api | file_upload | all) ;;
	*)
		echo "用法: bash test_cases/stress/run.sh [remote_api|file_upload|all]"
		exit 2
		;;
esac

cleanup() {
	if [ -n "${SERVER_PID:-}" ]; then
		kill "${SERVER_PID}" 2> /dev/null || true
		wait "${SERVER_PID}" 2> /dev/null || true
	fi
	rm -rf "${STRESS_DIR}"
}
trap cleanup EXIT

cd "${REPO_ROOT}/apps/host-service"
go test -c -o "${STRESS_DIR}/stress.test" ./internal/daemon
DESKLINK_STRESS_DIR="${STRESS_DIR}" DESKLINK_STRESS_REMOTE_ADDR="${REMOTE_ADDR}" DESKLINK_STRESS_SECONDS=90 "${STRESS_DIR}/stress.test" -test.run TestStressServer -test.timeout 0 > "${STRESS_DIR}/server.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 100); do
	[ -f "${STRESS_DIR}/local-api.json" ] && break
	sleep 0.2
done

if [ ! -f "${STRESS_DIR}/local-api.json" ]; then
	echo "[NG] 压测服务没有启动，日志:"
	cat "${STRESS_DIR}/server.log"
	exit 1
fi

cd "${REPO_ROOT}"

if [ "${SCENARIO}" = "remote_api" ] || [ "${SCENARIO}" = "all" ]; then
	DISCOVERY_FILE="${STRESS_DIR}/local-api.json" REMOTE_ADDR="${REMOTE_ADDR}" k6 run test_cases/stress/remote_api.js
fi

if [ "${SCENARIO}" = "file_upload" ] || [ "${SCENARIO}" = "all" ]; then
	PROTO_DIR="${REPO_ROOT}/packages/proto" REMOTE_ADDR="${REMOTE_ADDR}" k6 run test_cases/stress/file_upload.js
fi
