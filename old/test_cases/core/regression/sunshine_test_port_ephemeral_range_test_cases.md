# 测试端口组落入 Linux 临时端口段回归用例
> 创建日期：2026-12-13
> 修改日期：2026-12-13

## 问题
GitHub CI（PR 运行 49092656605 第 1 次尝试，ubuntu "测试" 作业）中 `packages/core/sunshine` 的 `TestStartFailsWhenProcessExitsEarly` 偶发失败，`Start` 没有走到启动替身，而是在选端口时失败：

```text
--- FAIL: TestStartFailsWhenProcessExitsEarly (0.00s)
    manager_test.go:380:
        	Error:      	Target error should be in err chain:
        	            	expected: "进程已退出"
        	            	in chain: "选择端口组失败: 找不到全部空闲的端口组"
```

## 根因
`newFakeManager` 把 `IsPortSetFree` 限定为只接受 `pickFreeBase` 选中的那一个基准端口（`portSet.Base == freeBase && IsPortSetFree(portSet)`），`Start` 会再次探测这组端口。`pickFreeBase` 的跨进程文件锁只在 sunshine 包的测试进程之间协调，候选来自产品的 `ports.CandidateBases()`（41989 到 43889，端口组覆盖 41984 到 43910），全部落在 Linux 默认临时端口段 32768 到 60999 内。`pickFreeBase` 探测空闲之后、`Start` 再次探测之前，任何进程（同时运行的其他测试包、本进程的健康检查与探测连接）的出站 TCP 连接或 UDP 套接字都可能被内核分到这组里的某个端口，唯一允许的端口组随即不空闲，`Start` 返回 `ErrNoFreePortSet`。

生产环境只在 macOS 与 Windows 运行，两者的临时端口段从 49152 开始，候选端口组全部低于 49152（见 `packages/core/ports/candidate_range_test.go`），出站连接不会随机占用候选端口，不受这一机制影响。生产代码探测与 Sunshine 监听之间仍有其他程序主动绑定同一端口的可能，但生产候选有 20 组，且监听失败会以 `ErrProcessExited` 报告，这与本问题无关。

## 修复
`sunshine.Options` 增加 `CandidateBases`，为空时使用 `ports.CandidateBases()`，`Start` 改用 `ports.SelectPortSetFrom`，生产行为不变。测试改用 `testCandidateBases()`：起点 21989，间隔与数量同产品候选，整组端口在 21984 到 23910，低于 Linux、macOS 与 Windows 的默认临时端口段，其他进程的出站连接不会被分到这些端口；`pickFreeBase` 的跨进程文件锁继续负责 sunshine 测试进程之间的协调。不靠重试，也不改超时。

## 复现方法
- 稳定复现：`TestPickFreeBaseStaysBelowEphemeralPortRange` 断言 `pickFreeBase` 选出的端口组最大端口（P+21）低于 Linux 临时端口段起点 32768。修复前输出：

```text
--- FAIL: TestPickFreeBaseStaysBelowEphemeralPortRange (0.00s)
    testutil_test.go:216:
        	Error:      	"42010" is not less than "32768"
        	Messages:   	测试端口组落入临时端口段时，其他进程的出站连接会占用其中端口
```

- 机制复现（macOS，人为制造临时端口负载）：本机没有 Linux 环境，改在 macOS 上把候选移入 macOS 临时端口段模拟 Linux 的情况。在 origin/main 的临时检出里把 `ports.FirstCandidateBase` 改为 50989（端口组落入 49152 到 65535），另起进程持有 12000 个绑定 `127.0.0.1:0` 的 UDP 套接字并由 4 个协程不断关闭重开，同时运行 `TestStartFailsWhenProcessExitsEarly` 300 次：失败 3 次，错误同 CI（`选择端口组失败: 找不到全部空闲的端口组`）。同样负载下运行修复后的测试二进制 300 次全部通过。该临时改动只用于复现，没有提交。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-PORT-EPHEMERAL-001 | 调用 `pickFreeBase` 并推导端口组 | P+21 为 42010，落入 Linux 临时端口段 | P+21 低于 32768 | TestPickFreeBaseStaysBelowEphemeralPortRange |
| RG-PORT-EPHEMERAL-002 | 候选落在临时端口段内并持续占用临时端口时，运行 300 次 | 3 次 `选择端口组失败: 找不到全部空闲的端口组` | 300 次全部通过 | TestStartFailsWhenProcessExitsEarly |
| RG-PORT-EPHEMERAL-003 | 不传 `CandidateBases` 创建 Manager | 不适用 | 默认使用 `ports.CandidateBases()`，生产候选不变 | TestNewManagerValidatesBinaryAndConfigDir |

测试代码：`packages/core/sunshine/testutil_test.go`、`packages/core/sunshine/manager_test.go`。
