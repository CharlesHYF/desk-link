#!/bin/bash
# 检查我们新增的 Rust 文件的排版和 clippy 警告，上游文件不检查
# 创建日期：2026-12-24
# 修改日期：2026-12-24
#
# 用法：tools/check_style.sh，没有问题时退出码为 0
set -euo pipefail

cd "$(dirname "$0")/.."
# 我们新增的文件在开头写有创建日期，上游的没有。
files=$(git grep -l '^ \* 创建日期：' -- '*.rs' ':!vendor')
failed=0

while IFS= read -r file; do
    # 从标准输入读取，避免 rustfmt 顺着 mod 声明检查上游文件。
    if ! rustfmt --config-path rustfmt.toml < "$file" | cmp -s - "$file"; then
        echo "[ERROR] 排版不一致：$file" >&2
        failed=1
    fi
done <<< "$files"

report=$(cargo clippy --locked -p remote-control -p rc-net --all-targets --message-format=short 2>&1) || {
    printf '%s\n' "$report" >&2
    exit 1
}
if printf '%s\n' "$report" | grep -F "$(sed 's/$/:/' <<< "$files")"; then
    echo "[ERROR] 新增文件有 clippy 警告" >&2
    failed=1
fi

exit "$failed"
