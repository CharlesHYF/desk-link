# UDP 转发流量汇总漏计刚写回的数据报回归用例
> 创建日期：2026-12-13
> 修改日期：2026-12-13

## 问题
GitHub CI（PR #88 运行 49103228837，ubuntu "测试" 作业）中 `packages/core/ports` 的 `TestForwarderTrafficSummaryReportsDeltaSinceLastSummary` 偶发失败：第一次汇总的 `packetsFromTarget` 期望 2 实际 1，第二次期望 1 实际 2。

## 根因
`relayUDPReplies` 先把回包写回客户端再计数（`packages/core/ports/forward.go`），客户端收到第 2 个回包后立即触发汇总时，转发协程可能还没计入这一包，这一包被算进下一次汇总。对端方向同样先写后计。TCP 方向的 `copyCounting` 已是先计数再写出。

## 修复
UDP 两个方向都改为读到数据报后先计数再写出，与 TCP 一致。汇总只统计"已从某一方读到"的数据，写出失败另由 `writeErrors` 计数。

## 用例
| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 经 UDP 转发交换 2 个数据报后汇总，再交换 1 个后关闭 | 两次汇总的 `packetsFromTarget` 依次为 2、1 | `packages/core/ports/forward_log_test.go` `TestForwarderTrafficSummaryReportsDeltaSinceLastSummary` |

## 复现记录
修复前在本机执行 `go test ./packages/core/ports/ -run TestForwarderTrafficSummaryReportsDeltaSinceLastSummary -count=3000 -cpu 1,2,4`，9000 次中失败 23 次，错误与 CI 一致；修复后同一命令 0 次失败，`go test ./packages/core/ports/ -race -count=1` 通过。
