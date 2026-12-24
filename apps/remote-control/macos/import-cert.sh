#!/bin/bash
# 在自动构建里放好 Mac 签名钥匙串，位置与 dev-cert.sh 创建的一致，make-app.sh 会用到
# 创建日期：2026-12-23
# 修改日期：2026-12-24
#
# KEYCHAIN 是 desklink-signing.keychain-db 文件的 base64，KEYCHAIN_PASSWORD 是 desklink-signing.password 的内容
set -euo pipefail

if [ -z "${KEYCHAIN:-}" ] || [ -z "${KEYCHAIN_PASSWORD:-}" ]; then
    echo "[ERROR] 仓库没有设置 MAC_SIGNING_KEYCHAIN 和 MAC_SIGNING_KEYCHAIN_PASSWORD" >&2
    exit 1
fi

# 从文件粘贴过来的密码可能带着末尾的换行。
KEYCHAIN_PASSWORD=$(printf '%s' "$KEYCHAIN_PASSWORD")

base="$HOME/Library/Keychains/desklink-signing"
if [ -e "$base.keychain-db" ]; then
    echo "[ERROR] 已经有 $base.keychain-db，不覆盖" >&2
    exit 1
fi

umask 077
mkdir -p "$(dirname "$base")"
printf '%s' "$KEYCHAIN" | base64 --decode > "$base.keychain-db"
printf '%s' "$KEYCHAIN_PASSWORD" > "$base.password"
security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$base.keychain-db"
security find-identity -p codesigning "$base.keychain-db" | grep -q "DeskLink Signing"
echo "[OK] 签名钥匙串已放好"
