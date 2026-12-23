#!/usr/bin/env bash
# 在隔离回环端口运行 Sunshine 权限接口压测
# 创建日期：2026-12-09
# 修改日期：2026-12-09

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
STRESS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sunshine-permission-stress.XXXXXXXX")"
DISCOVERY_FILE="${STRESS_DIR}/local-api.json"
SERVER_PID=""

cleanup() {
	if [ -n "${SERVER_PID}" ]; then
		kill "${SERVER_PID}" 2>/dev/null || true
		wait "${SERVER_PID}" 2>/dev/null || true
	fi

	rm -rf "${STRESS_DIR}"
}
trap cleanup EXIT

cd "${REPO_ROOT}"
go test -c -o "${STRESS_DIR}/local-service.test" ./apps/host-service/internal/localservice
DESKLINK_PERMISSION_STRESS_FILE="${DISCOVERY_FILE}" "${STRESS_DIR}/local-service.test" -test.run '^TestSunshinePermissionStressServer$' >"${STRESS_DIR}/server.log" 2>&1 &
SERVER_PID="$!"

for _ in $(seq 1 50); do
	if [ -f "${DISCOVERY_FILE}" ]; then
		break
	fi

	sleep 0.2
done

if [ ! -f "${DISCOVERY_FILE}" ]; then
	cat "${STRESS_DIR}/server.log" >&2
	exit 1
fi

DESKLINK_PERMISSION_STRESS_FILE="${DISCOVERY_FILE}" k6 run test_cases/stress/sunshine_permissions.js
