# 剪贴板转发单元测试用例
> 测试代码：`apps/host-service/internal/clipboardsync/hub_test.go`、`controller_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/clipboardsync -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CS-001 | P0 | 本地内容送达两个远端 | 本地端、被控角色远端、控制角色远端都已接入 | 本地端发送文本 from-local | 两个远端各收到一次相同内容 | 与预计一致 | Pass | TestHubForwardsLocalContentToHostAndControllerRemotes |
| CS-002 | P0 | 远端内容送达本地端 | 本地端与两个远端已接入 | 被控角色与控制角色远端各发送一条文本 | 本地端依次收到两条内容 | 与预计一致 | Pass | TestHubForwardsRemoteContentToLocal |
| CS-003 | P0 | 无远端时本地内容直接丢弃 | 只有本地端 | 本地端连发 20 条，之后远端接入 | 发送不阻塞；远端接入后收不到先前的内容 | 与预计一致 | Pass | TestHubDropsContentWhenPeerIsAbsent |
| CS-004 | P1 | 无本地端时远端内容直接丢弃 | 只有被控角色远端 | 远端发送内容，之后本地端接入 | 本地端只收到会话状态 true，没有内容 | 与预计一致 | Pass | TestHubDropsRemoteContentWhenLocalIsAbsent |
| CS-005 | P0 | 远端集合空与非空切换时推送会话状态 | 本地端已接入 | 依次接入被控角色远端、控制角色远端，再依次断开 | 第一个远端接入推送 true，第二个接入与第一个断开不推送，最后一个断开推送 false | 与预计一致 | Pass | TestHubPushesSessionStateOnRemoteSetChange |
| CS-006 | P0 | 本地端接入时立即收到当前状态 | 已有一个远端 | 本地端接入 | 立即收到 is_session_active=true；没有远端时收到 false | 与预计一致 | Pass | TestHubPushesCurrentStateWhenLocalAttaches、TestHubForwardsLocalContentToHostAndControllerRemotes |
| CS-007 | P0 | 新本地端替换旧本地端 | 旧本地端已接入 | 新本地端接入 | 旧流返回 Aborted，新本地端收到状态与后续对端内容 | 与预计一致 | Pass | TestHubReplacesLocalAndAbortsOldStream |
| CS-008 | P1 | 同角色新远端替换旧远端 | 被控角色远端已接入 | 同角色再接入一个远端 | 旧远端返回 Aborted，本地端不收到状态变化，内容只送达新远端 | 与预计一致 | Pass | TestHubReplacesSameRoleRemoteWithoutStateChange |
| CS-009 | P0 | 超限与未指定类型的内容被丢弃 | 本地端与远端已接入 | 两个方向各发送超过 1 MiB 的文本，本地端再发送类型为空的内容 | 超限与类型为空的内容丢弃，随后的合法内容正常送达 | 与预计一致 | Pass | TestHubDropsOversizedAndUntypedContent |
| CS-010 | P1 | ctx 取消后立即返回 | 本地端流阻塞在读取 | 取消 ctx | ServeLocal 返回 context.Canceled | 与预计一致 | Pass | TestHubServeLocalReturnsWhenContextCanceled |
| CS-011 | P0 | 会话建立后带令牌打开 Sync 并双向转发 | 假被控端 ClipboardService（明文 HTTP/2） | 发送 SessionEstablished，本地端发送内容，被控端发送内容 | 被控端收到会话令牌请求头与本地内容，本地端收到对端内容，状态变为 true | 与预计一致 | Pass | TestControllerOpensSyncWithTokenAndForwardsBothWays |
| CS-012 | P0 | 会话释放后关闭流并摘除远端 | 会话已建立且流已打开 | 发送 SessionReleased | 被控端流结束，本地端收到状态 false，不再重连 | 与预计一致 | Pass | TestControllerClosesStreamWhenSessionReleased |
| CS-013 | P0 | 打开失败按退避重试 | 被控端前两次返回 Unavailable | 发送 SessionEstablished | 第三次打开成功，之后内容正常送达 | 与预计一致 | Pass | TestControllerRetriesAfterFailure |
| CS-014 | P0 | 对端未实现时停止重试 | 被控端返回 Unimplemented | 发送 SessionEstablished，等待 20 个退避周期 | 只请求一次，不再重试 | 与预计一致 | Pass | TestControllerStopsRetryWhenPeerIsUnimplemented |
| CS-015 | P0 | 对端发来超限内容被丢弃 | 会话已建立 | 被控端发送超过 1 MiB 的文本，再发送合法文本 | 本地端只收到合法文本 | 与预计一致 | Pass | TestControllerDropsOversizedPeerContent |
| CS-016 | P0 | Stop 关闭全部流并返回 | 会话已建立 | 调用 Stop | Stop 返回，被控端流结束 | 与预计一致 | Pass | TestControllerStopClosesStreamAndReturns |
