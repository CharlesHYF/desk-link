# 剪贴板已发送内容再次复制被丢弃回归用例
> 创建日期：2026-12-09

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 本端发送过的内容再次复制永远不发送，会话结束重连后再复制同一内容也不发送 | 复制 X 发送，会话 false 再 true，再次复制 X，对端收不到 | `apps/desktop/internal/clipboard/agent.go` 的 `buildRequestLocked` 用同一个 `hasSynced`、`lastSyncedHash` 记录发送与写入的内容，发送时也写入该记录，且会话、断流、开关变化都不清除，与 `docs/prd.md` 3.8 双向同步不符 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| RC-01 | 复制 X 发送，会话 false 再 true，再次复制 X | 共发送 2 次 | `apps/desktop/internal/clipboard/agent_test.go` 的 `TestPollResendsSameContentAfterSessionRestart` |
| RC-02 | 同一会话内连续两次复制 X | 共发送 2 次 | 同文件 `TestPollResendsSameContentInSameSession` |
| RC-03 | 收到对端 Y，会话 false 再 true，复制 Y | 直接发送 1 次 | 同文件 `TestPollSendsRemoteWrittenContentAfterSessionRestart` |
| RC-04 | 收到对端 Y，立即复制 Y，再次复制 Y | 第一次不发送，第二次发送 1 次，回环只抑制一次 | 同文件 `TestPollSuppressesRemoteLoopbackOnlyOnce` |
| RC-05 | 本地流断开并重连后再次复制已发送的 X | 新流收到 1 次 | 同文件 `TestPollResendsSentContentAfterLocalStreamReconnect` |
| RC-06 | 收到对端 Y，本地流断开重连，复制 Y | 新流收到 1 次 | 同文件 `TestPollClearsRemoteLoopbackWhenStreamReleased` |
| RC-07 | 收到对端 Y，开关关闭再开启，复制 Y | 发送 1 次 | 同文件 `TestPollSendsRemoteWrittenContentAfterSwitchToggle` |
| RC-08 | 收到对端 Y，复制 local，再复制 Y | 共发送 2 次，读取到不同内容后回环记录已清除 | 同文件 `TestPollClearsRemoteLoopbackWhenDifferentContentRead` |
| RC-09 | same、same、other、same 依次复制 | 共发送 4 次 | 同文件 `TestPollResendsRecopiedContent`，对应 `test_cases/desktop/unit/clipboard_test_cases.md` 的 CB-007 |
| RC-10 | 既有回环、对端覆盖、发送失败重发场景 | 断言保持不变并通过 | 同文件 `TestPollDoesNotSendRemoteContentBack`、`TestPollAllowsSendingAfterRemoteContentReplacesSentContent`、`TestSendFailureAllowsResendingSameContent` |
| RC-11 | 收到对端 Y，复制超限文本，再复制 Y | 发送 1 次，读取到超限内容后回环记录已清除 | 同文件 `TestPollClearsRemoteLoopbackWhenOversizeContentRead` |
| RC-12 | 收到对端 Y，复制空内容，再复制 Y | 发送 1 次，读取到空内容后回环记录已清除 | 同文件 `TestPollClearsRemoteLoopbackWhenEmptyContentRead` |

## 复现测试先失败的记录
- RC-01 在修复前失败：发送 1 次，期望 2 次。
- RC-02、RC-09 在修复前失败：相同内容第二次被丢弃。
- RC-03、RC-05、RC-06、RC-07 在修复前失败：会话、断流、开关变化后哈希记录仍在，复制被丢弃。
- RC-04 在修复前失败：回环记录不会被清除，第二次复制 Y 仍被丢弃。
- RC-11、RC-12 在修复前失败：超限与空内容读取路径不清除回环记录，随后复制 Y 被丢弃。
- RC-08 在修复前即通过，作为回环记录清除后行为不退化的保护用例。
