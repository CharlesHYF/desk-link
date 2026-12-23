#!/usr/bin/env bash
# 按 package-lock.json 的 SHA-256 摘要判断并重新安装前端依赖
# 创建日期：2026-12-06
# 修改日期：2026-12-06
set -euo pipefail

FRONTEND_DIR="${1:?用法: sync-frontend-deps.sh <前端目录>}"
LOCK_HASH="$(shasum -a 256 "${FRONTEND_DIR}/package-lock.json" | cut -d' ' -f1)"
LOCK_STAMP="${FRONTEND_DIR}/node_modules/.desklink-lock-sha256"

# 锁文件变化后已安装依赖会过期，摘要与上次安装不一致时才重新安装
if [ -d "${FRONTEND_DIR}/node_modules" ] && [ "$(cat "${LOCK_STAMP}" 2>/dev/null)" = "${LOCK_HASH}" ]; then
	echo "前端依赖与锁文件一致，跳过安装。"
	exit 0
fi

echo "前端依赖缺失或锁文件已变化，执行 npm ci..."
(cd "${FRONTEND_DIR}" && npm ci --no-audit --no-fund)
mkdir -p "${FRONTEND_DIR}/node_modules"
echo "${LOCK_HASH}" > "${LOCK_STAMP}"
