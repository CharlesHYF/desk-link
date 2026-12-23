# 共享文档与 Sunshine 启动模式及部署载荷代码保持一致回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
sunshine.md 仍写已部署 macOS 的条件是 `SunshineBinary()` 存在，overview.md 错误表仍写应用包缺少 sunshine 目录，与代码不符。可执行文件名不是 sunshine 时，代码进入服务模式，文档读者会得出相反结论。

## 根因
daemon 的已部署规则改为调用与部署共用的 `macdeploy.ResolveSunshineExecutable` 后，共享文档没有同步。

## 修复
只改文档，不改 Go 代码与测试。

| 文档位置 | 对应代码 | 修复后的描述 |
| --- | --- | --- |
| docs/modules/core/sunshine.md 服务模式选择段落 | `apps/host-service/internal/daemon/options.go` 的 `resolveSunshineLaunch` 已部署 macOS 分支 | 当前程序等于 `HelperBinary()` 且 `ResolveSunshineExecutable` 能从 `layout.SunshineAppBundle()` 解析出可执行文件，先取约定名 `sunshine`，不存在时读 `CFBundleExecutable` |
| docs/modules/core/sunshine.md 同一段落 | 同函数应用包内分支 | 应用包内按 `Contents/Resources/Sunshine.app` 解析，与 overview.md 规则表一致 |
| docs/modules/host-service/overview.md 错误表 `ErrSunshinePayloadMissing` | `apps/host-service/internal/deploy/install.go` 的 `checkSunshinePayload` | 触发条件为缺少 `Contents/Resources/Sunshine.app`（不存在或不是目录）且未允许跳过 |

## 核验命令
| 编号 | 命令 | 期望 |
| --- | --- | --- |
| REG-001 | `grep -n 'SunshineBinary()` 存在' docs/modules/core/sunshine.md` | 无输出 |
| REG-002 | `grep -n 'sunshine 目录' docs/modules/host-service/overview.md` | 无输出 |
| REG-003 | `grep -n 'ErrSunshinePayloadMissing' docs/modules/host-service/overview.md` | 错误表所在行包含 `Contents/Resources/Sunshine.app` |
| REG-004 | `grep -n 'ResolveSunshineExecutable' docs/modules/core/sunshine.md` | 服务模式选择段落命中，且该行同时含 `CFBundleExecutable` |
| REG-005 | `go test ./apps/host-service/internal/daemon/... ./apps/host-service/internal/deploy/...` | 通过，证明未改代码行为 |
