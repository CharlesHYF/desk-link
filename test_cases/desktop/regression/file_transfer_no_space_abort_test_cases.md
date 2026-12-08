# 桌面端上传遇到对方磁盘不足未中止剩余文件回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 被控端写盘时磁盘已满，控制端仍继续上传剩余文件，该文件文案为 `发送失败: ...`，整批文案为 `N 个文件发送失败` | 发送三个文件，第一个文件上传时被控端返回 `ResourceExhausted` | `apps/desktop/internal/transfer/sender.go` 的 `finishWithError` 只把 `FailedPrecondition`、`NotFound`、`Unauthenticated` 当作中止批次的错误，`ResourceExhausted` 落入默认分支，与 `docs/decisions.md` 约定的中止规则不符 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| NS-01 | 三个文件，第一个文件关闭流时返回 `ResourceExhausted` | 只建立 1 个上传流，第一个文件状态为 running 后 failed，第二、三个文件为 cancelled | `apps/desktop/internal/transfer/sender_test.go` 的 `TestSenderAbortsRemainingFilesWhenPeerDiskFull` |
| NS-02 | 同上 | finished 为 `{TransferID: transfer-1, Status: failed, Message: 对方磁盘剩余空间不足，已取消发送, FileCount: 3, FailedCount: 1}` | `apps/desktop/internal/transfer/sender_test.go` 的 `TestSenderAbortsRemainingFilesWhenPeerDiskFull` |
| NS-03 | 会话类错误与预检阶段磁盘不足的既有行为 | 断言保持不变且仍通过 | `TestSenderAbortsRemainingFilesOnSessionErrors`、`TestSenderRejectsBatchWhenPeerHasNoSpace` |

## 复现测试先失败的记录
- NS-01、NS-02 在修复前失败：上传了 3 个文件而不是 1 个，第二、三个文件状态为 running、done 而不是 cancelled，整批文案为 1 个文件发送失败。
