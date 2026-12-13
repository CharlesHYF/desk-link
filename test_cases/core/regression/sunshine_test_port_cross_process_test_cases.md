# 并行测试进程选中同一候选端口回归用例
> 创建日期：2026-12-12
> 修改日期：2026-12-12

## 问题
多个工作树同时运行 `go test` 时，`packages/core/sunshine` 的 `TestIsReusedLastBaseReflectsPreviousSavedBase`、`TestStartListensOnlyOnLoopback`、`TestStartSpawnsInBinaryDirectory`、`TestSetOutputNameRestartsEvenWhenCallerContextIsCanceled` 偶发失败，输出 `进程已退出: listen tcp 127.0.0.1:41989: bind: address already in use`；`TestServiceModeHealthTimeoutStopsServiceAndExplainsLogs` 期望启动超时却得到 nil。

## 根因
`pickFreeBase` 只探测端口是否空闲，并按固定顺序返回第一个空闲候选，所有测试进程都会选中同一组（通常是 41989）。探测通过到替身 Sunshine 子进程监听之间，另一个测试进程的替身可能已经监听这组端口：本进程替身监听失败，或健康检查连到另一个进程的替身。

单进程内不会发生：`Manager.Stop` 等到子进程被回收才返回，子进程退出时监听端口已经关闭。

健康检查连到别的进程的替身时，`TestStartTimesOutAndKillsProcess` 等用例的 `Start` 意外成功，断言失败后没有停止替身，测试进程退出后替身成为孤儿进程继续运行。

## 修复
只改测试辅助函数，不改产品代码。`pickFreeBase` 先对候选基准端口在系统临时目录下的锁文件加排他锁（Unix 用 `flock`，Windows 用 `LockFileEx`），锁定成功且整组端口空闲才使用，测试结束时释放锁；已被其他测试进程锁定的候选直接跳过。进程退出时操作系统自动释放锁，不会残留。`newFakeManager` 在用例结束时停止替身进程，断言失败提前返回也不会残留替身。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-PORT-XPROC-001 | 子进程先选定一个基准端口且不监听，本进程再调用 `pickFreeBase` | 两个进程选中同一基准端口（`Should not be: 42189`） | 本进程跳过子进程已锁定的基准端口 | TestPickFreeBaseSkipsBaseReservedByAnotherProcess |
| RG-PORT-XPROC-002 | macOS 上 4 个测试进程同时运行 `TestIsReusedLastBaseReflectsPreviousSavedBase` 与 `TestStartListensOnlyOnLoopback` 各 50 次 | 400 次中 115 次失败，均为 `bind: address already in use` | 400 次全部通过 | TestIsReusedLastBaseReflectsPreviousSavedBase、TestStartListensOnlyOnLoopback |
| RG-PORT-XPROC-003 | Windows 11 ARM64 上 4 个测试进程同时运行上述两个用例各 30 次 | 240 次中 119 次失败，均为 `bind: Only one usage of each socket address` | 240 次全部通过 | TestIsReusedLastBaseReflectsPreviousSavedBase、TestStartListensOnlyOnLoopback |
| RG-PORT-XPROC-004 | 单进程运行上述用例（含 `-race`、`GOMAXPROCS=1`） | 没有其他测试进程时 Windows 200 次全部通过，macOS 失败只出现在其他工作树同时跑测试期间 | 全部通过 | TestIsReusedLastBaseReflectsPreviousSavedBase、TestStartListensOnlyOnLoopback |
| RG-PORT-XPROC-005 | 子测试启动替身后不调用停止，子测试结束后检查替身进程 | 替身进程仍在运行（`Should be true`） | 替身进程已退出 | TestNewFakeManagerStopsProcessAfterTestEnds |

测试代码：`packages/core/sunshine/testutil_test.go`、`packages/core/sunshine/testlock_unix_test.go`、`packages/core/sunshine/testlock_windows_test.go`。
