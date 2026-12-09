# 临时码确认请求送达回归用例
> 创建日期：2026-12-09

## 根因与复现

Wails 3.1.0 Windows WebView AssetServer 在 `responsewriter_windows.go` 的 `Write` 中缓存内容，直到 `Finish` 才提交响应。`WatchConnectRequests` 保持打开时，前端 `fetch` 读不到后台已经发出的确认请求。调查目录 `source-research.md` 记录了同一实现的实跑结果，`TestStreamDeliversPendingBeforeFinish` 失败并输出 `delivered=""`。

在 `902a0afe` 上加入桌面 Go 回归用例并执行 `go test -count=1 ./apps/desktop/internal/deskservice -run '^TestWatchConnectRequestsDeliversBeforeStreamEnds$' -v`，退出码 1，输出 `等待事件 desk:connect-requests 出现 1 条`。该用例通过带访问令牌的真实回环 ConnectRPC 服务验证持续流送达，原始日志见调查目录 `implementation-evidence/confirm-event-delivery/before-go.txt`。

在 `99b7723` 上移入独立验证发现的两条用例并执行 `npx vitest run tests/store/connectCode.test.ts`，退出码 1。答复失败后与首次注册失败后的用例均读取到 `undefined`，原有 10 条用例通过。原始日志见调查目录 `implementation-evidence/confirm-event-delivery/recovery/before.txt`。

在 `486102d` 上新增主机已收到答复但桌面快照尚未更新的用例，再跑 `npx vitest run tests/store/connectCode.test.ts`，退出码 1。主机只接受 1 次决定，界面却重显同一请求并提交 2 次。其余 15 条用例通过。原始日志见调查目录 `implementation-evidence/confirm-event-delivery/authority/frontend-before.txt`。

## 回归用例

| 编号 | 场景 | 期望与证据 |
| --- | --- | --- |
| CE-01 | 后台创建确认请求后保持流打开 | 桌面及时发出 Wails 事件，缓存与事件包含同一请求。`TestWatchConnectRequestsDeliversBeforeStreamEnds` |
| CE-02 | 流空闲时退出 | 退出取消空闲接收，后台确认流随之结束。退出后没有新增事件。`TestWatchConnectRequestsDeliversBeforeStreamEnds` |
| CE-03 | 断线期间有新的待确认请求 | 断线时清除旧请求，重连后采纳后台补发的新请求。退避最长 10 秒，收到消息后重置为 1 秒。`TestWatchConnectRequestsReconnectsAndRestoresPending`、`TestWatchConnectRequestsBackoffIsBoundedAndResetsAfterDelivery` |
| CE-04 | 重复请求、无关结束事件 | 同一请求只更新一次窗口提示，其他请求的结束不清除当前请求。`TestConnectRequestsDeduplicateAndIgnoreUnrelatedResolution` |
| CE-05 | 窗口加载或恢复焦点，旧响应晚到 | 先注册 Wails 监听，再读取当前请求。前台恢复补读，旧快照不覆盖新状态，取消监听后丢弃更新。`frontend/tests/store/connectCode.test.ts`、`frontend/tests/services/desk.test.ts` |
| CE-06 | 允许、拒绝、超时或重放已处理的请求 | 提交期间和成功后均不重复提交，过期后关闭弹窗且不提交。`frontend/tests/store/connectCode.test.ts` |
| CE-07 | 托盘隐藏时收到请求，或请求到达与退出并发 | 只安排异步窗口更新，执行时读取有效请求，已退出或已解决时不显示窗口。`TestConnectRequestSchedulesWindowAttentionAndClearsOnResolution`、`TestConnectRequestQueuedWhileQuitDoesNotShowWindow`、`TestConnectRequestResolvedBeforeQueuedUpdateDoesNotShowWindow` |
| CE-08 | 答复未送达或答复结果丢失 | 使用主机只读接口核验同 ID 仍待答复才恢复弹窗，由用户决定是否再次提交。点击重试时再次核验。主机已接收答复时，即使结束事件晚到，旧快照也不会重显或再次提交。验证用例位于 `frontend/tests/store/connectCode.test.ts`，真实主机接口由 `TestVerifyConnectRequestConfirmsHostStateBeforeStreamIsConsumed` 覆盖。 |
| CE-09 | Wails 首次注册失败、持续失败或注册未完成就卸载 | 启动和前台仍能读取快照。注册按有界退避重试，失败回调不能更新界面，卸载后立即取消迟到的成功注册。`frontend/tests/store/connectCode.test.ts` |
| CE-10 | 明确退出时确认流保持打开，或原生退出前已有排队更新 | 取消并等待本机长流结束，推送一次序号递增的空快照关闭旧提示，已结束请求的旧更新也会被丢弃。排队请求、Dock 和托盘入口不重新显示窗口。`TestPrepareQuitCancelsConfirmationStreamAndClearsPending`、`TestPrepareQuitPublishesOneTerminalConfirmationStateAfterResolution`、`TestNativeQuitBlocksQueuedRequestAndWindowReopen` |

## 原生窗口待验收

在 macOS 和 Windows 分别从前台、最小化、关闭到托盘三种状态接收临时码请求。核对窗口可见、来源与时间正确、允许及拒绝分别只提交一次。Windows 焦点受限时检查任务栏闪烁及中文窗口标题，切换后可操作。后台超时、退出并发、同账号和固定密码按已登记的确认策略验收。
