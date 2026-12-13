# tailnet 节点单元测试用例
> 被测代码：`packages/core/tailnet/`，测试代码：同目录 `*_test.go`
> 执行命令：`cd packages/core && go test -race ./tailnet -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| TN-001 | P0 | 配置校验 | - | 设备名为空、只有空白，状态目录为空，后端为 nil | 返回 ErrInvalidConfig | 与预计一致 | Pass | TestNewNodeValidatesConfig |
| TN-002 | P0 | 启动与停止 | 假后端 | Start、重复 Start、Stop、重复 Stop | 后端只启动与关闭一次，重复 Start 返回 ErrAlreadyStarted | 与预计一致 | Pass | TestStartAndStopLifecycle |
| TN-003 | P1 | 启动失败 | 后端 Start 返回错误 | Start | 返回包装错误，节点保持未启动，Stop 不关闭后端 | 与预计一致 | Pass | TestStartFailureKeepsNodeStopped |
| TN-004 | P2 | 停止失败 | 后端 Close 返回错误 | Stop | 返回包装错误 | 与预计一致 | Pass | TestStopReturnsCloseError |
| TN-005 | P0 | 未启动时拒绝操作 | 节点未 Start | Login、Logout、WatchState、GetStatus、VerifySameAccount、Refresh | 全部返回 ErrNotStarted | 与预计一致 | Pass | TestOperationsRequireStartedNode |
| TN-006 | P0 | 登录与登出委托后端 | 已启动 | Login、Logout | 后端各被调用一次 | 与预计一致 | Pass | TestLoginAndLogoutDelegateToBackend |
| TN-007 | P1 | 登录登出失败 | 后端返回错误 | Login、Logout | 返回包装错误 | 与预计一致 | Pass | TestLoginAndLogoutWrapBackendErrors |
| TN-008 | P0 | 未登录状态 | 后端状态 NeedsLogin 且带 AuthURL | GetStatus | State 为 needs-login，AuthURL 原样返回，账号与设备名为空 | 与预计一致 | Pass | TestGetStatusWhenNeedsLogin |
| TN-009 | P0 | 运行中状态 | 后端状态 Running 且有 Self、用户资料、tailnet 名 | GetStatus | 返回设备名、去掉末尾点的 DNS 名、账号登录名、tailnet 名与 IP | 与预计一致 | Pass | TestGetStatusWhenRunning |
| TN-010 | P1 | 读取状态失败 | 后端返回错误 | GetStatus | 返回包装错误 | 与预计一致 | Pass | TestGetStatusReturnsBackendError |
| TN-011 | P0 | 状态事件按序转发 | 已启动 | 依次推送 needs-login、AuthURL、登录完成、running | 订阅方按相同顺序收到 | 与预计一致 | Pass | TestWatchStateForwardsEventsInOrder |
| TN-012 | P1 | 后端事件流结束 | 已订阅 | 关闭后端事件流 | 输出 channel 关闭 | 与预计一致 | Pass | TestWatchStateClosesChannelWhenStreamEnds |
| TN-013 | P1 | 取消 ctx | 已订阅 | cancel ctx | 输出 channel 关闭 | 与预计一致 | Pass | TestWatchStateClosesChannelWhenContextCanceled |
| TN-014 | P0 | ipn 状态转换 | - | NoState、NeedsLogin、NeedsMachineAuth、Stopped、Starting、Running、未知值 | 转换为对应 LoginState，未知值为空 | 与预计一致 | Pass | TestParseBackendState、TestParseBackendStateText |
| TN-015 | P0 | ipn 通知转换 | - | 同时带 State、BrowseToURL、LoginFinished、ErrMessage | 四项都进入 StateEvent | 与预计一致 | Pass | TestParseNotifyCarriesRelevantFields |
| TN-016 | P1 | 无关通知被跳过 | - | 只带版本号与空 URL 的通知 | hasContent 为 false | 与预计一致 | Pass | TestParseNotifySkipsIrrelevantNotify |
| TN-017 | P0 | 同账号放行 | 本机用户 7，WhoIs 返回用户 7 | VerifySameAccount | 返回 PeerIdentity，并以传入的 remoteAddr 调用 WhoIs | 与预计一致 | Pass | TestVerifySameAccountAcceptsSameUser |
| TN-018 | P0 | 不同账号拒绝 | 本机用户 7，WhoIs 返回用户 8 | VerifySameAccount | ErrNotSameAccount | 与预计一致 | Pass | TestVerifySameAccountRejectsDifferentUser |
| TN-019 | P0 | 带标签对端拒绝 | 对端带 tag | VerifySameAccount | ErrNotSameAccount | 与预计一致 | Pass | TestVerifySameAccountRejectsTaggedPeer |
| TN-020 | P0 | 他人共享的对端拒绝 | 对端 Sharer 为 9 且不等于 User | VerifySameAccount | ErrNotSameAccount | 与预计一致 | Pass | TestVerifySameAccountRejectsSharedInPeer |
| TN-021 | P0 | WhoIs 响应不完整 | 响应为空、缺节点、缺用户资料 | VerifySameAccount | ErrNotSameAccount，失败即拒绝 | 与预计一致 | Pass | TestVerifySameAccountRejectsIncompleteResponse |
| TN-022 | P0 | 本机带标签 | 本机 Self 带 tag | VerifySameAccount | ErrNotSameAccount，且不调用 WhoIs | 与预计一致 | Pass | TestVerifySameAccountRejectsTaggedLocalNode |
| TN-023 | P0 | 本机未登录 | 没有 Self 或用户 ID 为 0 | VerifySameAccount | ErrNotLoggedIn，且不调用 WhoIs | 与预计一致 | Pass | TestVerifySameAccountRequiresLogin |
| TN-024 | P1 | 来源不在 tailnet | WhoIs 返回 ErrPeerNotFound | VerifySameAccount | 返回 ErrPeerNotFound，不是 ErrNotSameAccount | 与预计一致 | Pass | TestVerifySameAccountPropagatesPeerNotFound |
| TN-025 | P1 | 读取本机状态失败 | 后端状态读取失败 | VerifySameAccount | 返回包装错误 | 与预计一致 | Pass | TestVerifySameAccountReturnsStatusError |
| TN-026 | P0 | 按状态判定链路 | 无 ping 结果 | 离线、CurAddr 非空、仅 Relay 且有发包记录、仅 Relay 无发包记录、PeerRelay、无路径、未收录区域 | 依次为 offline、direct、relay、unknown、peer-relay、unknown、relay 且区域名为大写代码 | 与预计一致 | Pass | TestClassifyLinkFromPeerStatus，依据见模块文档 |
| TN-027 | P0 | ping 优先于状态 | 带 ping 结果 | 状态中继但 ping 直连、状态直连但 ping 中继、ping 对端中继、ping 带错误、ping 无路径、对端离线 | 以成功 ping 为准；ping 失败或无路径回到状态；离线始终 offline | 与预计一致 | Pass | TestClassifyLinkPrefersSuccessfulPing |
| TN-028 | P1 | 区域名 | - | hkg、TOK、abc、空 | 香港、东京、ABC、空 | 与预计一致 | Pass | TestGetRegionName |
| TN-029 | P0 | 延迟中位数 | - | 0、1、2、3、4、含离群值共六组样本 | 0、本身、平均、中位数、只用最近 3 次、离群值不影响 | 与预计一致 | Pass | TestLatencyTrackerMedian |
| TN-030 | P1 | 对端隔离与清理 | 两个对端 | Record 后 Retain 其一 | 各自独立，未保留的对端记录被清除 | 与预计一致 | Pass | TestLatencyTrackerKeepsPeersSeparateAndRetains |
| TN-031 | P0 | 链路快照 | 三个对端：直连、中继、离线 | Refresh | 按设备名排序；直连 12 ms、中继·东京 86 ms、离线延迟 0 且无地址 | 与预计一致 | Pass | TestRefreshBuildsLinksSortedByName |
| TN-059 | P0 | 解析 netstack UDP 计数 | ExpVar 集合含 5 个计数键与无关键 | parseNetstackUDPStats | 5 个字段取对应值，无关键忽略 | 与预计一致 | Pass | TestParseNetstackUDPStatsReadsCounters |
| TN-060 | P1 | netstack 计数缺失或类型不符 | 缺键、值为字符串、变量不是集合 | parseNetstackUDPStats | 均返回 ErrNetstackStatsUnavailable | 与预计一致 | Pass | TestParseNetstackUDPStatsRejectsMissingOrInvalidCounter，异常 |
| TN-061 | P1 | 计数增量 | 结束值与开始值 | Subtract | 逐字段相减 | 与预计一致 | Pass | TestNetstackUDPStatsSubtract |
| TN-062 | P0 | 节点读取 netstack 计数 | 未启动节点；不支持计数的假后端；返回固定计数的假后端 | GetNetstackUDPStats | 依次返回 ErrNotStarted、ErrNetstackStatsUnavailable、固定计数 | 与预计一致 | Pass | TestNodeGetNetstackUDPStats |
| TN-032 | P1 | 离线对端不 ping | 同上 | Refresh | 离线对端 ping 次数为 0 | 与预计一致 | Pass | TestRefreshDoesNotPingOfflinePeers |
| TN-033 | P0 | 最近 3 次中位数 | 同一对端连续 4 次 ping 100、10、20、30 ms | 连续 Refresh 4 次 | 依次为 100、55、20、20 ms | 与预计一致 | Pass | TestRefreshReportsMedianOfLastThreePings |
| TN-034 | P1 | ping 失败降级 | 后端 ping 全部失败 | Refresh | 按状态判定，延迟为 0 | 与预计一致 | Pass | TestRefreshFallsBackToStatusWhenPingFails |
| TN-035 | P1 | 读取状态失败保留快照 | 先成功刷新一次 | 状态读取改为失败后 Refresh | 返回错误，GetLinks 仍是上次快照 | 与预计一致 | Pass | TestRefreshKeepsPreviousLinksWhenStatusFails |
| TN-036 | P2 | 快照是副本 | 已刷新 | 修改 GetLinks 返回值 | 内部快照不变 | 与预计一致 | Pass | TestGetLinksReturnsCopy |
| TN-037 | P2 | 默认间隔 | - | interval 为 0、负数、2 秒 | 前两者为 5 秒，后者为 2 秒 | 与预计一致 | Pass | TestNewLinkMonitorUsesDefaultInterval |
| TN-038 | P1 | 周期刷新与退出 | 间隔 10 毫秒 | Run 后收到两次更新再 cancel | 每次更新含 3 个对端，cancel 后 Run 退出 | 与预计一致 | Pass | TestRunRefreshesPeriodicallyUntilCanceled |
| TN-039 | P1 | 刷新失败后继续运行 | 状态读取先失败后恢复 | Run | 恢复后收到更新，不退出 | 与预计一致 | Pass | TestRunKeepsRunningAfterRefreshFailure |
| TN-040 | P0 | tsnet 配置构造 | - | 设备名、状态目录、控制服务器地址 | Server 字段一致，非临时节点，无登录密钥，使用默认文件存储 | 与预计一致 | Pass | TestNewTSNetServerUsesConfig |
| TN-041 | P1 | 真实节点创建不联网 | - | 缺设备名、配置完整 | 前者 ErrInvalidConfig，后者创建成功 | 与预计一致 | Pass | TestNewTSNetNodeValidatesConfigWithoutNetwork |
| TN-042 | P0 | 关闭日志上传设置环境变量 | TS_NO_LOGS_NO_SUPPORT 为空 | DisableLogUpload | envknob 与环境变量均为 true | 与预计一致 | Pass | TestDisableLogUploadSetsNoLogsEnvironment |
| TN-043 | P0 | 关闭日志上传后不缓冲不上传 | 已调用 DisableLogUpload | 向 logtail 日志器写 2 条日志后 Shutdown | 缓冲区写入 0 次，日志服务器收到 0 个请求；去掉 Disable 时缓冲区写入 3 次 | 与预计一致 | Pass | TestDisableLogUploadStopsLogtailBuffering，已做对照验证 |
| TN-044 | P0 | tsnet 用户日志过滤登录链接 | 已创建 slog 日志器 | 调用 newUserLogf 返回的函数，分别传入含链接与不含链接的消息 | 含链接的行被丢弃，普通行写入调试日志；日志器为 nil 不 panic | 与预计一致 | Pass | TestNewUserLogfDropsLinesWithURL、TestNewUserLogfAcceptsNilLogger、TestNewTSNetServerSetsUserLogf |
| TN-045 | P0 | 真实后端不把登录链接写入日志 | testcontrol 要求登录，真实 NewTSNetNode 已启动 | 等到 AuthURL 出现后再等 6 秒覆盖一次重复打印，检查标准日志与 slog | 两处日志都不含 AuthURL；去掉 UserLogf 时标准日志含该链接 | 与预计一致 | Pass | TestTSNetBackendKeepsAuthURLOutOfLogs，已做对照验证 |
| TN-046 | P0 | 未启动时拒绝拨号与监听 UDP | 节点未 Start | Dial、ListenPacket、FindPeer | 全部返回 ErrNotStarted | 与预计一致 | Pass | TestDialAndListenPacketRequireStartedNode、TestOperationsRequireStartedNode |
| TN-047 | P0 | 后端不支持拨号 | 假后端未实现 Dial | Dial | ErrDialUnsupported | 与预计一致 | Pass | TestDialRejectsBackendWithoutDialSupport |
| TN-048 | P1 | 后端不支持监听 UDP | 假后端未实现 ListenPacket | ListenPacket | ErrListenUnsupported | 与预计一致 | Pass | TestListenPacketRejectsBackendWithoutSupport |
| TN-049 | P0 | 拨号与监听转调后端 | 支持传输的假后端 | Dial("tcp", "100.64.0.2:47989")、ListenPacket("udp", ":47998") | 后端收到相同的网络名与地址，返回其连接与 PacketConn | 与预计一致 | Pass | TestDialPassesArgumentsToBackend、TestListenPacketReturnsBackendPacketConn |
| TN-050 | P1 | 拨号与监听 UDP 的后端错误 | 后端返回错误 | Dial、ListenPacket | 返回包装错误，errors.Is 命中原错误 | 与预计一致 | Pass | TestDialWrapsBackendError、TestListenPacketWrapsBackendError |
| TN-051 | P0 | *Node 满足 ports.Transport | - | 编译期断言 `var _ ports.Transport = (*Node)(nil)`，真实后端实现 dialBackend 与 listenPacketBackend | 编译通过 | 与预计一致 | Pass | transport_test.go 顶部断言 |
| TN-052 | P0 | FindPeer 命中在线对端 | 假后端含三台对端 | FindPeer("nOffice1CNTRL") | 返回设备 ID、短名、去点的 DNS 名、IPv4 地址、IsOnline 为 true | 与预计一致 | Pass | TestFindPeerReturnsOnlinePeer |
| TN-053 | P0 | FindPeer 标记离线 | 同上 | FindPeer("nPhone1CNTRL") | 正常返回，IsOnline 为 false | 与预计一致 | Pass | TestFindPeerMarksOfflinePeer |
| TN-054 | P0 | FindPeer 未命中 | 同上 | FindPeer("nMissingCNTRL")，以及本机自己的 ID | ErrPeerNotFound | 与预计一致 | Pass | TestFindPeerReturnsNotFoundForUnknownID、TestFindPeerDoesNotMatchSelf |
| TN-055 | P0 | FindPeer 空 ID | 节点已启动 | FindPeer("")、FindPeer("   ") | ErrInvalidDeviceID | 与预计一致 | Pass | TestFindPeerRejectsEmptyID |
| TN-056 | P0 | FindPeer 只取 IPv4 | 对端地址依次为 IPv6、两个 IPv4；另一对端只有 IPv6 | FindPeer | 前者取第一个 IPv4，后者 Address 为零值 | 与预计一致 | Pass | TestFindPeerPicksFirstIPv4Address |
| TN-057 | P1 | FindPeer 读取状态失败 | 后端状态读取失败 | FindPeer | 返回包装错误 | 与预计一致 | Pass | TestFindPeerWrapsStatusError |
| TN-058 | P0 | 设备 ID 填充 | Self 与对端带 StableNodeID | GetStatus、Refresh；未登录时 GetStatus | NodeStatus.DeviceID 为本机 ID，未登录为空；PeerLink.DeviceID 为各对端 ID | 与预计一致 | Pass | TestGetStatusWhenRunning、TestGetStatusWhenNeedsLogin、TestRefreshBuildsLinksSortedByName |

## 未覆盖
- 真实 tsnet 后端的登录、WhoIs、ping 需要 Tailscale 账号与网络，单元测试不覆盖，实机验证见 docs/notes.md 待实测项。
