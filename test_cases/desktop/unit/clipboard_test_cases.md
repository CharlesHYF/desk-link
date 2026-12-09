# 桌面端剪贴板同步单元测试用例
> 测试代码：`apps/desktop/internal/clipboard/agent_test.go`、`apps/desktop/internal/deskservice/clipboard_test.go`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/clipboard/ ./internal/deskservice/`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CB-001 | P0 | 连续变化只发送一次 | 会话进行中、假时钟 | 三次变化间隔 100 ms，最后一次变化后 299 ms 再 300 ms | 299 ms 时不发送，满 300 ms 只发送最后一次内容并回调 outgoing | 与预计一致 | Pass | TestPollDebouncesConsecutiveChanges（`agent_test.go`） |
| CB-002 | P0 | 变化后 300 ms 无新变化则发送 | 会话进行中 | 复制 hello 后推进 300 ms | 发送一次，之后无新变化不重复发送 | 与预计一致 | Pass | TestPollSendsAfterDebounceWithoutNewChange（`agent_test.go`） |
| CB-003 | P1 | 优先发送图片 | 剪贴板同时有 PNG 与文本 | 复制后等待去抖 | 发送 IMAGE_PNG，contentType 为 image | 与预计一致 | Pass | TestPollPrefersImageOverText（`agent_test.go`） |
| CB-004 | P0 | 超限内容不发送 | 会话进行中 | 1 MiB+1 文本；16 MiB+1 PNG | 不发送，回调 skipped，文案 剪贴板内容过大，未同步，sizeBytes 为实际大小 | 与预计一致 | Pass | TestPollSkipsOversizeContent（`agent_test.go`） |
| CB-005 | P1 | 恰好等于上限与空内容 | 会话进行中 | 恰好 1 MiB 文本；空文本 | 前者发送且无 skipped；后者不发送 | 与预计一致 | Pass | TestPollSendsContentAtExactLimit、TestPollIgnoresEmptyClipboard（`agent_test.go`） |
| CB-006 | P0 | 写入远端内容后不回传 | 会话进行中 | 收到远端文本 from-remote，随后本地复制相同文本，再复制不同文本 | 写入本地并回调 incoming；相同内容不回传；不同内容发送 | 与预计一致 | Pass | TestPollDoesNotSendRemoteContentBack（`agent_test.go`） |
| CB-007 | P1 | 本端已发送的内容再次复制仍发送 | 会话进行中 | same、same、other、same | 四次都发送，共四次 | 与预计一致 | Pass | TestPollResendsRecopiedContent（`agent_test.go`） |
| CB-008 | P1 | 远端内容覆盖后仍可发送自己的旧内容 | 已发送 mine，收到远端 theirs | 再次复制 mine | 发送，共两次 | 与预计一致 | Pass | TestPollAllowsSendingAfterRemoteContentReplacesSentContent（`agent_test.go`） |
| CB-009 | P0 | 没有会话时不读取不发送 | 服务推送 is_session_active=false | 复制文本，之后会话变为 true | 全程不读取、不发送，会话开始前复制的内容不补发 | 与预计一致 | Pass | TestPollSkipsReadingWithoutActiveSession（`agent_test.go`） |
| CB-010 | P0 | 开关关闭时不发送也不写入 | 调用 SetEnabled(false) | 收到远端内容、本地复制、重新开启 | 不写入、不读取、不发送；重新开启后不补发，之后的新复制正常发送 | 与预计一致 | Pass | TestDisabledAgentNeitherSendsNorWrites（`agent_test.go`） |
| CB-011 | P1 | 远端图片与无效内容 | 开关开启 | 远端 PNG；类型未指定；文本超 1 MiB | PNG 写入并回调 image；其余丢弃 | 与预计一致 | Pass | TestWriteRemoteContentHandlesImagesAndInvalidInput（`agent_test.go`） |
| CB-012 | P2 | 写入或发送失败 | 假剪贴板写入失败；流发送失败 | 收到远端内容；复制后发送失败再复制相同内容 | 写入失败不回调；发送失败后相同内容可重新发送 | 与预计一致 | Pass | TestWriteRemoteContentIgnoresWriteFailure、TestSendFailureAllowsResendingSameContent（`agent_test.go`） |
| CB-013 | P1 | 状态回调与不支持 | 开关与会话状态变化；Access 为空 | SetEnabled、会话推送、Run | 每次变化回调一次，重复设置不回调；不支持时 Run 返回 ErrUnsupported，IsSupported 为 false | 与预计一致 | Pass | TestSetEnabledAndSessionNotifyState、TestRunReturnsUnsupportedWithoutAccess（`agent_test.go`） |
| CB-014 | P0 | 本地流断开后重连 | 第一次建流失败，第二次流立即结束，第三次成功 | Run | 等待 1 秒、2 秒后重连，推送会话状态；取消后 Run 退出、流关闭、会话状态复位；建流后先发送空消息发出请求头 | 与预计一致 | Pass | TestRunReconnectsWithBackoffAfterStreamBreaks（`agent_test.go`） |
| CB-015 | P1 | 收到消息后退避重置 | 第二次建流收到消息后断开 | Run | 两次等待都是 1 秒 | 与预计一致 | Pass | TestRunResetsBackoffAfterReceivingMessage（`agent_test.go`） |
| CB-016 | P1 | PNG 与 CF_DIB 互转 | 5 x 3 带透明度的 PNG | ConvertPNGToDIB 后 ConvertDIBToPNG | 头部为 40 字节、32 位，像素逐点一致 | 与预计一致 | Pass | TestConvertPNGToDIBRoundTrip（`agent_test.go`） |
| CB-017 | P1 | 24 位与自上而下位图 | 手工构造 24 位位图，高度为正与为负 | ConvertDIBToPNG | 行序按位图方向还原，颜色为 BGR 转 RGB，不透明 | 与预计一致 | Pass | TestConvertDIBToPNGHandlesOpaque24BitAndTopDown（`agent_test.go`） |
| CB-018 | P2 | 不支持的位图与非法 PNG | 过短数据；8 位位图；非 PNG 字节 | ConvertDIBToPNG、ConvertPNGToDIB | 返回错误 | 与预计一致 | Pass | TestConvertDIBToPNGRejectsUnsupportedInput（`agent_test.go`） |
| CB-019 | P0 | DeskService 状态与开关事件 | 注入假剪贴板，服务推送会话状态 | GetClipboardState、SetClipboardSyncEnabled(false) | 初始 isEnabled=true、isSessionActive=false、isSupported=true；每次变化推送 desk:clipboard-state；不支持时全 false 且设置返回错误 | 与预计一致 | Pass | TestClipboardStateWhenUnsupported、TestClipboardStateAndSwitchEmitEvents（`deskservice/clipboard_test.go`） |
| CB-020 | P0 | DeskService 同步事件 | 会话进行中 | 本地复制 hello；远端推送 from-peer；复制 1 MiB+1 文本 | 推送 outgoing text 5 字节；写入并推送 incoming text 9 字节；推送 desk:clipboard-skipped 且不发送 | 与预计一致 | Pass | TestClipboardSyncsLocalChangeAndEmitsOutgoingEvent、TestClipboardWritesRemoteContentAndEmitsIncomingEvent、TestClipboardEmitsSkippedEventForOversizeContent（`deskservice/clipboard_test.go`） |
| CB-021 | P1 | 真机系统剪贴板读写 | macOS 与 Windows 真机，会话进行中 | 在两端复制文本、截图、富文本、Excel 单元格 | 文本与图片同步，富文本只同步纯文本，无回环 | 未执行 | 未验证 | 需真机，见 `test_cases/desktop/manual` 后续补充 |
| CB-022 | P0 | 默认客户端经真实双向流同步剪贴板 | httptest 明文 HTTP/2 服务，服务端先推送会话状态再接收内容 | ServiceStartup 后本机复制 over-the-wire | 收到 isSessionActive=true 的 desk:clipboard-state；服务端收到 TEXT 内容 | 与预计一致 | Pass | TestDefaultTransferClientSyncsClipboardOverBidiStream（`deskservice/client_test.go`） |
| CB-023 | P0 | 取消 ctx 时主动关闭本地流两端 | 真实明文 HTTP/2 双向流，Receive 空闲、发送中、重连后、服务断开、重复停止 | 取消 Run 的 ctx | Run 与 DeskService.ServiceShutdown 在限定时间内返回，流两端只关闭一次，旧流退出不清除新流 | 与预计一致 | Pass | `agent_stop_test.go`、`deskservice/clipboard_shutdown_test.go`，用例见 `test_cases/desktop/regression/clipboard_stop_stream_test_cases.md` |
