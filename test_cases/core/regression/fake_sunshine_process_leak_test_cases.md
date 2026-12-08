# 停止超时用例残留替身进程回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
`TestServiceModeStopHonorsStopTimeout` 结束后，替身 Sunshine 进程（测试二进制自身）一直运行。macOS 上残留进程占用候选端口，后续用例因没有空闲端口被跳过；Windows 上进程占用 `sunshine.test.exe`，`go test` 删除测试二进制时报 `unlinkat ... sunshine.test.exe: Access is denied`，构建失败。

## 根因
`fakeServiceControl.Stop` 先把 `child` 置空再按 `isStopBlocking` 阻塞到超时返回，被丢弃的进程没有被结束；测试清理时再调 `Stop` 已拿不到这个进程。

## 修复
模拟停止卡住时把替身进程放回 `child`，测试清理时的 `Stop` 会结束并回收它。只改测试替身，不改产品代码。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-FAKE-LEAK-001 | 服务模式启动替身后让 Stop 卡住直到超时，子测试结束执行清理 | 替身进程未退出 | 清理后替身进程已退出，不再持有 | TestServiceModeStopTimeoutLeavesNoFakeProcessAfterCleanup |
| RG-FAKE-LEAK-002 | Windows 上运行停止相关用例后删除测试二进制 | 删除被拒绝 | 没有残留进程，删除成功 | TestServiceModeStopHonorsStopTimeout |

测试代码：`packages/core/sunshine/manager_test.go`。
