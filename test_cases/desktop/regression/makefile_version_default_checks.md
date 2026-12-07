# Makefile 应用包版本默认值自动化检查用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 说明
对应 `macos_app_dev_version.md` 的回归，检查脚本为 `tests/makefile_version_default.sh`，由 `scripts/test.sh` 调用，随 `make verify` 执行。脚本用 `make -n UNAME_SYSTEM=Darwin` 干跑，只比对将要执行的命令中的 `VERSION` 与 `LDFLAGS`，不构建应用包。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MKV-001 | P0 | 不带参数使用开发版本 | 环境无 VERSION、SUNSHINE_APP | `make -n build-macos-app` 与 `make -n run-desktop` | 命令含 `VERSION="0.0.0-dev"` 与 `version.Version=0.0.0-dev"` | 与预计一致 | Pass | |
| MKV-002 | P0 | 内置 Sunshine 使用 git describe 版本 | 环境无 VERSION | 追加 `SUNSHINE_APP=/tmp/fake/Sunshine.app` | 版本等于 `git describe --tags --always --dirty` | 与预计一致 | Pass | |
| MKV-003 | P0 | 命令行传入 VERSION 优先 | 无 | 追加 `VERSION=v9.9.9` | 版本为 `v9.9.9` | 与预计一致 | Pass | |
| MKV-004 | P1 | 内置 Sunshine 且传入 VERSION | 无 | 同时传入 `SUNSHINE_APP` 与 `VERSION=v9.9.9` | 版本为 `v9.9.9` | 与预计一致 | Pass | |
| MKV-005 | P1 | 环境变量传入 VERSION | 环境 `VERSION=v8.8.8` | `make -n build-macos-app` | 版本为 `v8.8.8` | 与预计一致 | Pass | |
| MKV-006 | P0 | 旧 Makefile 复现 | 使用 8eb28df 之前的 Makefile | 运行脚本 | 5 项 `[NG]`，退出码 1 | 与预计一致 | Pass | 已手工替换 Makefile 验证 |
