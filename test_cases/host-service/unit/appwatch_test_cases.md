# 应用包删除监视单元测试用例
> 被测代码：`apps/host-service/internal/appwatch/*.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/appwatch -race -v`
> 替身说明：时间用手动推进的假时钟，文件事件用假信号源，副本查找用假查找器；文件系统一律是临时目录，不触碰真实系统路径；kqueue 用例只在 macOS 上执行，其他平台自动跳过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| APW-001 | P0 | 移入废纸篓 60 秒内放回 | waiting 状态 | AppPresent | 输出 CancelWait，回到 watching，不删除 | 与预计一致 | Pass | TestJudgePutBackWithinWaitCancelsWaitWithoutDelete |
| APW-002 | P0 | 等待期满找到废纸篓外副本 | waiting 状态 | WaitExpired，三个副本 | 输出 Rewatch，路径为排序后的第一个，不修改入参，不删除 | 与预计一致 | Pass | TestJudgeWaitExpiredWithCopyRewatchesFirstSortedCopy |
| APW-003 | P0 | 等待期满无副本 | waiting 状态 | WaitExpired，副本为空 | 输出 ConfirmDelete | 与预计一致 | Pass | TestJudgeWaitExpiredWithoutCopyConfirmsDelete |
| APW-004 | P0 | 等待期内出现暂停标记 | waiting 状态 | PauseOn | 输出 CancelWait，进入 paused | 与预计一致 | Pass | TestJudgePauseOnWhileWaitingCancelsWait |
| APW-005 | P0 | 暂停解除立即重新检查 | paused 状态 | PauseOff | 输出 Recheck，回到 watching | 与预计一致 | Pass | TestJudgePauseOffRequestsImmediateRecheck |
| APW-006 | P1 | 初始状态与无关事件被忽略 | 新建状态机 | watching 收到 AppPresent、PauseOff、WaitExpired | 无动作，仍为 watching | 与预计一致 | Pass | TestJudgeInitialStateIsWatching、TestJudgeWatchingIgnoresPresentAndStaleEvents |
| APW-007 | P1 | 重复 AppMissing 与 watching 下 PauseOn | waiting；watching | AppMissing；PauseOn | 不重复 StartWait；PauseOn 无动作进入 paused | 与预计一致 | Pass | TestJudgeMissingStartsWaitOnce、TestJudgePauseOnWhileWatchingEntersPausedWithoutAction |
| APW-008 | P1 | paused 忽略其余事件 | paused 状态 | AppMissing、AppPresent、WaitExpired、PauseOn | 无动作，仍为 paused | 与预计一致 | Pass | TestJudgePausedIgnoresAppEventsAndExpiry |
| APW-009 | P1 | 暂停后应用仍缺失 | waiting 后经历暂停与解除 | AppMissing | 重新 StartWait | 与预计一致 | Pass | TestJudgeMissingAfterPauseOffStartsFreshWait |
| APW-010 | P1 | 放回后迟到的到期事件 | 放回后 | WaitExpired | 被忽略，不删除 | 与预计一致 | Pass | TestJudgeStaleWaitExpiredAfterPutBackIsIgnored |
| APW-011 | P0 | 查找副本只含有效副本 | 临时目录含 Applications/DeskLink.app、Users/a/Applications/Tools/DeskLink.app、Users/a/.Trash/DeskLink.app、标识不同的 Other.app | FindCopies | 只返回前两个，已排序 | 与预计一致 | Pass | TestFindCopiesReturnsOnlyValidCopiesOutsideTrash |
| APW-012 | P0 | mdfind 失败仍返回目录扫描结果 | Runner 返回错误 | FindCopies | 返回目录扫描结果，无错误，命令为 mdfind 加标识谓词 | 与预计一致 | Pass | TestFindCopiesStillScansDirectoriesWhenSpotlightFails |
| APW-013 | P0 | 合并 Spotlight 结果并去重 | mdfind 返回已扫描副本、外置盘副本、.Trashes 副本、标识不同副本、不存在路径与空行 | FindCopies | 只含扫描副本与外置盘副本，各一次 | 与预计一致 | Pass | TestFindCopiesMergesSpotlightResultsAndDeduplicates |
| APW-014 | P1 | 跳过 Shared、隐藏用户，限制扫描深度，不进入 .app | 3 层、4 层、Shared、.hidden、.app 内部各一个副本 | FindCopies | 只返回 3 层副本 | 与预计一致 | Pass | TestFindCopiesSkipsSharedHiddenUsersAndRespectsDepthLimit |
| APW-015 | P1 | 自定义 UsersRoot 与空目录 | UsersRoot 指向另一临时目录；无任何目录 | FindCopies | 返回该用户副本；空目录返回空且无错误 | 与预计一致 | Pass | TestFindCopiesHonorsExplicitUsersRoot、TestFindCopiesWithoutAnyDirectoriesReturnsEmpty |
| APW-016 | P1 | 无法解析的 Info.plist | 扫描与 Spotlight 各一个二进制格式副本 | FindCopies | 扫描得到的被拒绝，Spotlight 得到的被接受 | 与预计一致 | Pass | TestFindCopiesRejectsUnparsablePlistFromScanButAcceptsFromSpotlight |
| APW-017 | P1 | ctx 已取消 | ctx 取消 | FindCopies | 返回 context.Canceled | 与预计一致 | Pass | TestFindCopiesReturnsErrorWhenContextCancelled |
| APW-018 | P0 | 读取应用标识与废纸篓路径判断 | 正常 plist、缺失文件、缺少标识的 plist | ReadBundleIdentifier、hasTrashSegment | 返回标识；缺失为 ErrNotExist；缺少标识为 ErrPlistUnsupported；.Trash 与 .Trashes 路径为 true | 与预计一致 | Pass | TestReadBundleIdentifier、TestHasTrashSegment |
| APW-019 | P0 | 59 秒不触发、60 秒触发（启动时应用已缺失） | 记录指向不存在的应用包，假时钟 | 推进 59 秒，再推进 1 秒 | 59 秒时回调与副本查找都未发生；60 秒时查找一次并调用 OnConfirmDelete，Run 返回 nil | 与预计一致 | Pass | 模拟关机期间被删除，TestWatcherDeletesOnlyAfterFullWaitWhenAppAlreadyMissingAtStartup |
| APW-020 | P0 | 运行中应用包被删除 | 应用包在位，信号源发出信号 | 删除应用包 | 立即进入等待期，60 秒后触发清理 | 与预计一致 | Pass | TestWatcherEnterWaitWhenAppRemovedWhileRunning |
| APW-021 | P0 | 等待期内放回 | 启动时缺失 | 30 秒后恢复应用包并发信号，再推进 1 小时 | 等待期被取消，不查找副本、不删除 | 与预计一致 | Pass | TestWatcherPutBackWithinWaitDoesNotDelete |
| APW-022 | P0 | 找到副本后更新安装记录 | 记录指向旧路径，查找器返回新路径 | 推进 60 秒 | install.json 的 appBundlePath 变为新路径，版本与安装时间保持，监视路径切换，不删除 | 与预计一致 | Pass | TestWatcherRewatchesCopyAndUpdatesInstallRecord |
| APW-023 | P0 | 记录缺失且无副本 | 无 install.json | 推进 60 秒 | 触发 OnConfirmDelete | 与预计一致 | Pass | TestWatcherMissingRecordWithoutCopyDeletesAfterWait |
| APW-024 | P0 | 记录缺失但有副本 | 无 install.json，查找器返回副本 | 推进 60 秒 | 写回记录（路径为副本，安装时间取当前时刻），不删除 | 与预计一致 | Pass | TestWatcherMissingRecordWithCopyRewritesRecord |
| APW-025 | P1 | 记录损坏、记录指向废纸篓、路径上是其他应用 | 三种前置 | 推进 60 秒 | 均按应用包已消失处理并触发清理 | 与预计一致 | Pass | TestWatcherCorruptRecordIsTreatedAsMissing、TestWatcherRecordPointingIntoTrashIsTreatedAsMissing、TestWatcherPresentPathWithOtherBundleIDCountsAsMissing |
| APW-026 | P0 | 暂停标记取消等待并在解除后立即检查 | 应用包在位 | 写暂停标记并删除应用包，推进 1 分钟，再删除标记并发信号 | 暂停期间不启动等待期；解除后立刻启动 60 秒等待，期满触发清理 | 与预计一致 | Pass | TestWatcherPauseMarkerCancelsWaitAndResumeRechecksImmediately |
| APW-027 | P0 | 等待期内出现暂停标记 | 已进入等待期 | 写暂停标记并发信号 | 等待期定时器被取消，推进 60 秒不查找、不删除 | 与预计一致 | Pass | TestWatcherPauseMarkerAppearingDuringWaitCancelsIt |
| APW-028 | P0 | 副本查找失败不删除 | 查找器返回错误 | 推进 60 秒；改为返回空后再推进 60 秒 | 第一次不删除并重新等待；第二次触发清理，查找共 2 次 | 与预计一致 | Pass | TestWatcherFinderFailureDoesNotDeleteAndRestartsWait |
| APW-029 | P1 | 回调失败与 ctx 取消 | 回调返回错误；运行中取消 ctx | 到期；取消 | Run 返回包装后的回调错误；取消时返回 nil，等待期定时器被停止，信号源被关闭 | 与预计一致 | Pass | TestWatcherConfirmDeleteErrorIsReturned、TestWatcherContextCancelReturnsNilWithoutDelete |
| APW-030 | P1 | 无事件时靠轮询发现 | 信号源不发信号 | 删除应用包，推进 10 秒 | 轮询触发检查并进入等待期 | 与预计一致 | Pass | TestWatcherPollingFindsRemovalWithoutEvents |
| APW-031 | P1 | 构造参数校验 | 缺 Layout、Finder 或回调 | NewWatcher | 均返回错误；完整参数成功 | 与预计一致 | Pass | TestNewWatcherValidatesOptions |
| APW-032 | P0 | kqueue 监视应用包与父目录 | macOS，临时目录 | 删除应用包；在父目录创建应用包 | 3 秒内收到信号；路径不存在与空路径不报错 | 与预计一致 | Pass | 非 macOS 跳过；TestKqueueSourceSignalsWhenAppDirectoryIsRemoved、TestKqueueSourceSignalsWhenAppIsCreatedInWatchedParent |
| APW-033 | P2 | 纯轮询信号源 | - | Signals、Watch、Close | 通道为 nil，其余不报错 | 与预计一致 | Pass | TestPollOnlySourceNeverSignals |
| APW-034 | P0 | 等待期满时已进入暂停监视 | 应用包缺失，等待期内写入暂停标记且不发信号 | 推进 60 秒 | 不查找副本、不触发清理，状态机取消等待并回到轮询 | 与预计一致 | Pass | TestWatcherPauseMarkerAtWaitExpiryCancelsWithoutFindingCopies |
| APW-035 | P0 | 等待期满时应用包已放回且无事件 | 应用包缺失，等待期内重建应用包且不发信号 | 推进 60 秒 | 到期复查发现在位，不查找副本、不触发清理 | 与预计一致 | Pass | TestWatcherAppPutBackAtWaitExpiryWithoutEventDoesNotDelete |
| APW-036 | P1 | Info.plist 为二进制格式 | 记录指向的应用包 Info.plist 无法按 XML 解析 | 启动 | 无法确认标识时按在位处理，不启动等待期、不触发清理 | 与预计一致 | Pass | TestWatcherBinaryInfoPlistIsTreatedAsPresent |
| APW-037 | P1 | 暂停标记内容损坏 | 暂停标记文件为非法 JSON，应用包缺失 | 启动并推进 60 秒 | 按未暂停处理，等待期满触发清理 | 与预计一致 | Pass | TestWatcherCorruptPauseMarkerIsTreatedAsNotPaused |
