# 会话中切换显示器后重新连上 Moonlight 回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 两块 1080p60 显示器之间会话中切换，画面中断后不恢复 | 会话中在画质面板切换到另一块同规格显示器 | `applyDisplayToSession` 只在新 Selection 与当前不同时才 `Restream`，被控端重启 Sunshine 后没有代码重新拉起 Moonlight |
| R-02 | 切换显示器时 Moonlight 退出，会话被结束 | 会话中切换到规格不同的显示器 | `SwitchPeerDisplay` 先于 `Restream` 执行，被控端重启期间 Moonlight 退出，`Wait` 判定会话结束并调用 `EndConnection`，之后的 `Restream` 返回 `ErrConnectionStopped` |
| R-03 | 被控端自动切回主屏后控制端画面不恢复 | 会话中拔掉被控端正在串流的显示器 | 被控端 `recoverMissingDisplay` 重启 Sunshine，控制端没有代码重新拉起 Moonlight |
| R-04 | 被控端自动切回主屏后控制端没有提示 | 会话中拔掉被控端正在串流的显示器 | 串流页 watch 只同步 `prototypeState.qualityMonitorId`；`checkSessionExit` 先把会话 `DisplayID` 改为主屏，之后 `quality:options` 按会话状态计算，不产生显示器已断开的 adjustment，只有用户主动切换的 `changeMonitor` 会提示 |
| R-05 | 默认会话或 virtual-privacy 会话在被控端主屏被拔掉后画面不恢复 | 未保存显示器（或保存 virtual-privacy）连接后拔掉被控端主屏，被控端重启 Sunshine 到新主屏 | `BuildConnectQuality` 在请求显示器为空时 `DisplayID` 返回空串（含义是让被控端选主屏），`WatchSession` 把空串登记为会话 `DisplayID`，`checkSessionExit` 遇到空 `DisplayID` 直接返回未变化，Moonlight 退出被当成会话结束 |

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
| DS-15 | 钩子读取被控端：显示器未变、读取失败、画质计划构建失败而会话未登记显示器 | 返回未变化，会话状态不改动 | `TestCheckSessionExitReportsUnchangedWhenDisplayStillActive`、`TestCheckSessionExitReportsUnchangedWhenHostInfoFails`、`TestCheckSessionExitSkipsSessionWhenQualityPlanBuildFailed` |
| DS-16 | 串流中 `quality:options` 推送使 `selectedDisplayId` 由 display-2 变为主屏 display-1 | `toast.info` 调用一次，文案为"被控端显示器已断开，已切换到 主显示器"，`qualityMonitorId` 为 display-1 | `apps/desktop/frontend/tests/views/stream.test.ts` 的"推送中 selectedDisplayId 由 A 变为主屏时提示被控端显示器已断开" |
| DS-17 | 串流页首次加载选项，`selectedDisplayId` 由默认显示器变为真实显示器 | 不提示 | 同文件的"首次加载选项时由默认显示器变为真实显示器不提示" |
| DS-18 | 用户经显示器面板切换显示器 | 只提示"已切换到 副显示器，画质选项已更新"一条，不提示被控端显示器已断开 | 同文件的"用户经 changeMonitor 切换显示器只提示已切换一条，不提示被控端显示器已断开" |
| DS-19 | 未保存显示器的默认会话：`BuildConnectQuality` 后以其计划登记，被控端只剩 display-2 且 `ActiveDisplayId` 为 display-2 | `plan.DisplayID` 为空、`plan.StreamDisplayID` 为 display-1；钩子返回 true，会话 `DisplayID` 变为 display-2 | `TestCheckSessionExitReconnectsDefaultSessionWhenPrimaryDisplayRemoved` |
| DS-20 | 保存显示器为 virtual-privacy 的会话，同上场景 | 同 DS-19，`plan.DisplayID` 仍为空 | `TestCheckSessionExitReconnectsVirtualPrivacySessionWhenPrimaryDisplayRemoved` |
| DS-21 | `WatchSession` 在 relay 为 nil 与非 nil 两条路径登记会话 | 会话 `DisplayID` 取 `plan.StreamDisplayID` | `TestWatchSessionRegistersStreamDisplayIDWithoutRelayMonitor`、`TestWatchSessionRegistersStreamDisplayIDWithRelayMonitor` |
| DS-22 | `StreamDisplayID` 为空（`BuildConnectQuality` 失败、plan 为零值）时登记 | 回退登记 `plan.DisplayID`，两条路径一致 | `TestWatchSessionFallsBackToDisplayIDWhenStreamDisplayIDEmpty` |

## 复现测试先失败的记录
- DS-01 在修复前失败：`"[]" should have 1 item(s), but has 0`，即选择不变时没有重新串流。
- DS-02 在修复前失败：`expected: 1, actual: 0`，即 `switchFn` 没有经会话执行。
- DS-03 至 DS-15 依赖新增方法 `RestreamWithSwitch`、`SetExitChecker`、`checkSessionExit`，修复前无法编译。
- DS-16 在修复前失败：`expected "spy" to be called 1 times, but got 0 times`，即自动切换显示器时没有任何提示。
- DS-19、DS-20 在修复前失败：`expected: "display-1", actual: ""`（`StreamDisplayID` 未设置）与 `Should be true`（钩子返回 false，会话被当成结束）。
- DS-21 在修复前失败：`expected: "display-1", actual: "display-2"`，即会话仍登记 `DisplayID`。
