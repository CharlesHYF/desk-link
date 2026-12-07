# 会话中切换显示器后重新连上 Moonlight 回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 两块 1080p60 显示器之间会话中切换，画面中断后不恢复 | 会话中在画质面板切换到另一块同规格显示器 | `applyDisplayToSession` 只在新 Selection 与当前不同时才 `Restream`，被控端重启 Sunshine 后没有代码重新拉起 Moonlight |
| R-02 | 切换显示器时 Moonlight 退出，会话被结束 | 会话中切换到规格不同的显示器 | `SwitchPeerDisplay` 先于 `Restream` 执行，被控端重启期间 Moonlight 退出，`Wait` 判定会话结束并调用 `EndConnection`，之后的 `Restream` 返回 `ErrConnectionStopped` |
| R-03 | 被控端自动切回主屏后控制端画面不恢复 | 会话中拔掉被控端正在串流的显示器 | 被控端 `recoverMissingDisplay` 重启 Sunshine，控制端没有代码重新拉起 Moonlight |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| DS-01 | 两块 1920x1080@60 显示器之间会话中切换 | 会话的 `RestreamWithSwitch` 调用 1 次，`switchFn` 执行，会话 `DisplayID` 为新显示器 | `internal/streaming/service_test.go` 的 `TestSwitchDisplay_SameSelection_Restreams` |
| DS-02 | 会话中切换时 `SwitchPeerDisplay` 失败 | 返回"切换显示器失败"错误，会话 `DisplayID` 与 `Selection` 保持旧值，`quality.json` 的显示器不变 | `TestSwitchDisplayWhenSwitchFnFailsKeepsSessionAndStore` |
| DS-03 | `switchFn` 执行期间旧 Moonlight 进程退出 | `Wait` 不返回、不调用 `EndConnection`；`switchFn` 完成后用新 selection 启动新进程，连接未结束 | `internal/connector/connector_test.go` 的 `TestRestreamWithSwitchKeepsWaitBlockedAndStartsNewSelection` |
| DS-04 | `switchFn` 失败 | 用原 selection 重新启动 Moonlight，返回 `switchFn` 的错误，会话未结束 | `TestRestreamWithSwitchFailureRestartsWithOriginalSelection` |
| DS-05 | `switchFn` 成功但新 Moonlight 启动失败 | 返回错误，`Wait` 结束会话并调用 `EndConnection` 一次 | `TestRestreamWithSwitchEndsConnectionWhenRestartFails` |
| DS-06 | 连接已结束后调用 `RestreamWithSwitch` | 返回 `ErrConnectionStopped`，不执行 `switchFn` | `TestRestreamWithSwitchAfterStopReturnsErrorWithoutSwitching` |
| DS-07 | Moonlight 退出，钩子报告被控端显示器已变 | `Wait` 不调用 `EndConnection`，用钩子返回的 selection 启动新进程 | `TestWaitReconnectsWithCheckerSelectionWhenHostSwitchedDisplay` |
| DS-08 | Moonlight 退出，钩子报告显示器未变（用户关闭窗口） | `Wait` 立即调用 `EndConnection` 并返回，不重新启动 | `TestWaitEndsImmediatelyWhenCheckerReportsDisplayUnchanged` |
| DS-09 | 重连期限内新 Moonlight 一直启动失败 | `Wait` 结束会话并调用 `EndConnection` 一次，期限内至少重试一次 | `TestWaitEndsConnectionWhenReconnectFailsUntilDeadline` |
| DS-10 | Sunshine 仍在启动，前两次启动失败 | 期限内重试，第三次成功后 `Wait` 继续等待新进程 | `TestWaitRetriesReconnectWithinDeadlineUntilSunshineIsReady` |
| DS-11 | 退出检查期间调用 `Stop` | `Stop` 不等待重连期限，`Wait` 返回，`EndConnection` 一次 | `TestStopDuringExitCheckDoesNotWaitForReconnectDeadline` |
| DS-12 | 未注入钩子 | Moonlight 退出后 `Wait` 立即结束会话 | `TestWaitWithoutExitCheckerEndsImmediatelyAfterMoonlightExit` |
| DS-13 | 钩子读取被控端：串流显示器变为 display-2 | 返回按新显示器重算的 selection，会话 `DisplayID` 与 `Selection` 更新 | `TestCheckSessionExitReturnsNewSelectionWhenHostSwitchedDisplay` |
| DS-14 | 钩子读取被控端：原显示器已不在列表 | 判定为被控端切换，会话 `DisplayID` 改为 `ActiveDisplayId` | `TestCheckSessionExitTreatsMissingDisplayAsSwitched` |
| DS-15 | 钩子读取被控端：显示器未变、读取失败、会话没有记录显示器 | 返回未变化，会话状态不改动 | `TestCheckSessionExitReportsUnchangedWhenDisplayStillActive`、`TestCheckSessionExitReportsUnchangedWhenHostInfoFails`、`TestCheckSessionExitSkipsSessionWithoutDisplayID` |

## 复现测试先失败的记录
- DS-01 在修复前失败：`"[]" should have 1 item(s), but has 0`，即选择不变时没有重新串流。
- DS-02 在修复前失败：`expected: 1, actual: 0`，即 `switchFn` 没有经会话执行。
- DS-03 至 DS-15 依赖新增方法 `RestreamWithSwitch`、`SetExitChecker`、`checkSessionExit`，修复前无法编译。
