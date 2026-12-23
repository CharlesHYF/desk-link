#!/usr/bin/env bash
# 启动隔离的本机确认请求接口并执行 k6 压测
# 创建日期：2026-12-09
# 修改日期：2026-12-09

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
export DESKLINK_CONFIRM_VERIFY_STRESS_DIR
DESKLINK_CONFIRM_VERIFY_STRESS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/desklink-connect-request-stress.XXXXXX")"

cleanup() {
	if [ -n "${SERVER_PID:-}" ]; then
		kill "${SERVER_PID}" 2>/dev/null || true
		wait "${SERVER_PID}" 2>/dev/null || true
	fi
	rm -rf "${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}"
}
trap cleanup EXIT

cd "${REPO_ROOT}"
go test -c -o "${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/localservice.test" ./apps/host-service/internal/localservice
"${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/localservice.test" -test.run '^TestConnectRequestVerificationStressServer$' \
	> "${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/server.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 50); do
	if [ -f "${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/local-api.json" ]; then
		k6 run test_cases/stress/verify_connect_request.js
		exit 0
	fi
	sleep 0.2
done

cat "${DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/server.log" >&2
printf '%s\n' '等待确认请求压测接口启动超时' >&2
exit 1
