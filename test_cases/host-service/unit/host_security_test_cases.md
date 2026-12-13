# 被控端安全与连接记录采集单元测试用例
> 测试代码：`apps/host-service/internal/remoteapi/session_service_test.go`、`internal/connection/service_test.go`、`direct_test.go`、`heartbeat_test.go`、`internal/localservice/service_test.go`、`connect_code_test.go`、`diagnostics_test.go`、`internal/connectcode/manager_test.go`、`internal/daemon/hoststream_policy_test.go`、`lanapi_test.go`、`apiservers_test.go`、`options_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| HS-001 | P0 | 被控侧六种情形各记一条 CONTROLLED 记录 | 假凭据校验器 | 临时码错误、本机拒绝、确认超时、输错过多被锁定、被控开关关闭、成功（表驱动） | 结果分别为 WRONG_PASSWORD、REJECTED、TIMEOUT、LOCKED、PEER_UNAVAILABLE、SUCCESS，成功的为进行中，记录 JSON 不含临时码 | 与预计一致 | Pass | TestRequestSessionRecordsControlledRecordPerOutcome |
| HS-002 | P0 | 固定密码不出现在记录里 | 假凭据校验器 | 固定密码申请成功 | 方式为 FIXED_PASSWORD，记录 JSON 不含密码 | 与预计一致 | Pass | TestRequestSessionRecordDoesNotContainFixedPassword |
| HS-003 | P1 | 同账号核验失败记为被拒绝 | 来源非同账号 | SAME_ACCOUNT 申请 | 结果 REJECTED | 与预计一致 | Pass | TestRequestSessionRecordsSameAccountMismatchAsRejected |
| HS-004 | P1 | 被占用记为对方不可用 | 已有其他设备会话 | 第二个设备申请 | 结果 PEER_UNAVAILABLE，对端名为第二个设备名 | 与预计一致 | Pass | TestRequestSessionRecordsBusyAsPeerUnavailable |
| HS-005 | P1 | 参数无效的申请不记录 | 无 | client_name 为空、auth_method 缺失 | 均为 InvalidArgument，没有记录 | 与预计一致 | Pass | TestRequestSessionDoesNotRecordInvalidArguments |
| HS-006 | P1 | tailnet 入口按链路快照记录链路 | 快照含直连与中继 | 申请会话 | 链路 DIRECT、RELAY 加区域名，没有快照时 UNSPECIFIED | 与预计一致 | Pass | TestRequestSessionRecordsLinkFromPeerLinks |
| HS-007 | P0 | 局域网入口记录 LAN 链路 | IsLANEntry 为 true | 申请会话 | 链路 LAN | 与预计一致 | Pass | TestRequestSessionRecordsLANLinkForLANEntry |
| HS-008 | P0 | 远端 EndSession 补全为控制端断开 | 会话进行中 | EndSession | 记录不再进行中，原因 CONTROLLER_ENDED | 与预计一致 | Pass | TestEndSessionFinishesRecordAsControllerEnded |
| HS-009 | P0 | 租约过期补全为网络中断 | 会话进行中 | 推进 31 秒后访问 | 原因 NETWORK_LOST | 与预计一致 | Pass | TestLeaseExpiryFinishesRecordAsNetworkLost |
| HS-010 | P1 | 同设备重连旧记录补全 | 会话进行中 | 同设备再次申请 | 旧记录原因 CONTROLLER_ENDED，新记录进行中 | 与预计一致 | Pass | TestSameDeviceReconnectFinishesOldRecordAsControllerEnded |
| HS-011 | P0 | ConnectDevice 成功记 CONTROL 记录，EndConnection 后补全 | 假对端，链路快照为中继 | ConnectDevice，推进 90 秒，EndConnection | 记录进行中；结束后 duration_ms 为 90000，原因 CONTROLLER_ENDED，链路 RELAY 加区域 | 与预计一致 | Pass | TestConnectDeviceSuccessRecordsControlRecordAndEndConnectionFinishesIt |
| HS-012 | P0 | ConnectDevice 失败记一条并映射结果 | 对端离线、开关关闭、账号不一致、被占用 | ConnectDevice（表驱动） | 结果分别为 PEER_UNAVAILABLE、PEER_UNAVAILABLE、REJECTED、PEER_UNAVAILABLE | 与预计一致 | Pass | TestConnectDeviceFailureRecordsControlRecordWithMappedResult |
| HS-013 | P1 | 参数校验失败不记录 | 无 | device_id 为空 | InvalidArgument，没有记录 | 与预计一致 | Pass | TestConnectDeviceInvalidArgumentIsNotRecorded |
| HS-014 | P1 | 服务关闭结束进行中记录 | 连接进行中 | Close | 原因 CONTROLLER_ENDED | 与预计一致 | Pass | TestCloseFinishesInProgressRecordAsControllerEnded |
| HS-015 | P0 | ConnectFailure 原因映射为记录结果 | 十种错误 | convertConnectResult（表驱动） | 账号不一致 REJECTED、配对超时 TIMEOUT、凭据按错误码四种、其余 PEER_UNAVAILABLE | 与预计一致 | Pass | TestConvertConnectResultMapsEveryFailureReason |
| HS-016 | P0 | 直连成功记 LAN 记录且不含凭据 | 直连 IP | 连接码直连，推进 1 分钟，结束 | 对端名为 IP，链路 LAN，JSON 不含凭据，时长 60000 | 与预计一致 | Pass | TestConnectByCodeRecordsLANControlRecordWithoutCredential |
| HS-017 | P0 | 直连失败按错误码映射 | 被控端返回五种错误码 | 固定密码直连（表驱动） | WRONG_PASSWORD、LOCKED、REJECTED、TIMEOUT、PEER_UNAVAILABLE | 与预计一致 | Pass | TestConnectByCodeFailureRecordsMappedResult |
| HS-018 | P1 | 直连参数无效不记录 | 无 | 凭据为空、IP 无效 | InvalidArgument，没有记录 | 与预计一致 | Pass | TestConnectByCodeInvalidArgumentsAreNotRecorded |
| HS-019 | P0 | 心跳连续失败记网络中断 | 心跳持续 Unavailable | 等待清理 | 原因 NETWORK_LOST | 与预计一致 | Pass | TestHeartbeatFailureFinishesRecordAsNetworkLost |
| HS-020 | P0 | 心跳得知会话不存在记本地断开 | 心跳返回 PermissionDenied 或 Unauthenticated | 等待清理 | 只发一次心跳即清理，原因 HOST_LOCAL_ENDED | 与预计一致 | Pass | TestHeartbeatSessionGoneFinishesRecordAsHostLocalEnded、TestHeartbeatUnauthenticatedMeansSessionGoneAndFinishesRecordAsHostLocalEnded |
| HS-021 | P0 | 关闭被控开关 1 秒内结束会话并停止 Sunshine | 会话进行中，假 Sunshine | SetRemoteControlAllowed(false)，再开启 | 会话在 1 秒内结束，令牌失效，Sunshine 先收到 CloseApp 再收到 Stop，记录原因 REMOTE_CONTROL_DISABLED；重新开启后收到 Start，可再次建立会话 | 与预计一致 | Pass | TestDisablingRemoteControlEndsSessionWithinOneSecondAndStopsSunshine |
| HS-022 | P1 | 启动时开关关闭不启动 Sunshine | 开关文件为关闭 | 启动，再开启 | 关闭时没有 Start，开启后 Start 一次 | 与预计一致 | Pass | TestRemoteControlDisabledAtStartupDoesNotStartSunshineUntilEnabled |
| HS-023 | P1 | 没有会话时关闭开关也停止 Sunshine | 无会话 | SetRemoteControlAllowed(false) | Stop 一次，不调用 CloseApp | 与预计一致 | Pass | TestDisablingRemoteControlWithoutSessionStillStopsSunshine |
| HS-024 | P0 | 本机断开后由会话结束处理统一刷新验证码 | 真实验证码管理器，会话进行中 | EndActiveSession | EndActiveSession 本身不刷新验证码，验证码在会话结束处理中刷新一次，避免重复刷新（2026-12-12 起，原先在 EndActiveSession 中直接刷新） | 与预计一致 | Pass | TestEndActiveSessionLeavesCodeRefreshToSessionEndHandler |
| HS-025 | P0 | 没有会话返回 NotFound 且不刷新 | 无会话 | EndActiveSession | NotFound，临时码不变 | 与预计一致 | Pass | TestEndActiveSessionWithoutSessionKeepsTemporaryCode |
| HS-026 | P1 | 本机断开原因 | 会话进行中 | EndActiveSession | 结束处理函数收到 EndReasonHostLocalEnded | 与预计一致 | Pass | TestEndActiveSessionPassesHostLocalEndedReason |
| HS-027 | P0 | 局域网开关持久化并停止监听 | 已登录 tailnet，局域网接口监听中 | SetLANConnectAllowed(false)，停止后重启 | 立即停止监听与局域网转发；重启后 is_lan_connect_allowed 为 false 且不监听、不转发；重新允许后恢复 | 与预计一致 | Pass | TestLANConnectSettingPersistsAndStopsLANAPIAfterRestart |
| HS-028 | P0 | 连接码管理器局域网开关默认与持久化 | 新建与旧文件 | 默认值、保存、重启、旧文件缺字段、保存失败 | 默认允许；保存后重启保持且固定密码不丢；旧文件按允许；保存失败保持原值 | 与预计一致 | Pass | TestLANConnectIsAllowedByDefault、TestLANConnectSettingPersistsAcrossRestart、TestLegacySettingsFileWithoutLANFieldAllowsLANConnect、TestLANConnectSaveFailureKeepsPreviousValue |
| HS-029 | P1 | 本地接口局域网开关 | 真实管理器 | GetConnectCodeInfo，SetLANConnectAllowed(false) | 默认 true，设置后 false，变化回调触发一次；未接入管理器返回 Unimplemented | 与预计一致 | Pass | TestSetLANConnectAllowedUpdatesInfoAndNotifiesHandler、TestSetLANConnectAllowedIsUnimplementedWithoutManager |
| HS-030 | P0 | WatchActiveSession 首条为当前状态，开始与结束各推送一次 | 无会话 | 订阅，Open，End | 依次收到无会话、有会话（含名称与编号）、无会话 | 与预计一致 | Pass | TestWatchActiveSessionPushesCurrentStateThenStartAndEnd |
| HS-031 | P1 | WatchActiveSession 已有会话与替换 | 会话进行中 | 订阅，同设备重连 | 首条为现有会话，替换后推送新会话编号 | 与预计一致 | Pass | TestWatchActiveSessionFirstMessageReflectsExistingSession、TestWatchActiveSessionPushesReplacedSession |
| HS-032 | P0 | 未注入导出器返回未实现 | 未注入 | ExportDiagnostics | `Unimplemented`；经 daemon 同样 | 与预计一致 | Pass | TestExportDiagnosticsIsUnimplementedWithoutExporter、TestRunExportDiagnosticsIsUnimplementedUntilExporterIsInjected |
| HS-033 | P1 | 导出器成功与失败 | 假导出器 | ExportDiagnostics | 返回压缩包与建议文件名；导出器出错映射 Internal | 与预计一致 | Pass | TestExportDiagnosticsReturnsArchiveAndFileName、TestExportDiagnosticsMapsExporterErrorToInternal |
| HS-034 | P0 | 局域网入口记录不含连接码 | 局域网接口监听中 | 错误临时码与正确临时码各申请一次，服务退出 | 两条 CONTROLLED 记录，链路 LAN，结果 WRONG_PASSWORD 与 SUCCESS，记录文件不含两个连接码，退出后无进行中记录 | 与预计一致 | Pass | TestLANRequestSessionRecordsLANControlledRecordsWithoutSecrets |
| HS-035 | P1 | 清空记录持久化 | 已有记录 | ClearConnectionRecords，退出后重新加载 | 列表与文件均为空 | 与预计一致 | Pass | TestClearConnectionRecordsThroughLocalAPIPersistsEmptyList |
| HS-036 | P1 | 记录文件不可读时服务仍启动 | 记录路径是目录 | 启动，查询记录 | 服务启动成功，返回空列表 | 与预计一致 | Pass | TestRunFallsBackToMemoryRecordsWhenRecordsFileIsUnreadable |
| HS-037 | P1 | 默认配置含记录路径 | 无 | DefaultOptions | getConnectionRecordsPath 为数据目录下 connection-records.json | 与预计一致 | Pass | TestDefaultOptionsUsesEnvironmentOverrides |
