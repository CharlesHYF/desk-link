# 控制端连接服务单元测试用例
> 测试代码：`apps/host-service/internal/connection/active_session_test.go`、`apps/host-service/internal/connection/` 下的 `service_test.go`、`heartbeat_test.go`、`store_test.go`、`pin_test.go`、`remote_client_test.go`、`peer_hostinfo_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/connection/... -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CN-001 | P0 | 缺少依赖时创建失败 | 无 | Options 缺 Peers 或 Loopback | 返回 ErrInvalidOptions | 与预计一致 | Pass | TestNewServiceRejectsMissingDependencies |
| CN-002 | P0 | device_id 为空 | 假依赖 | ConnectDevice("  ") | InvalidArgument，不调用远端 | 与预计一致 | Pass | TestConnectDeviceRejectsEmptyDeviceID |
| CN-003 | P0 | 连接成功返回回环地址与 PIN | 假依赖，无设备记录 | ConnectDevice | 地址为 127.0.0.1:基准端口，未配对且返回 4 位 PIN，指纹透传；远端收到本机 ID、主机名、SAME_ACCOUNT、画质；状态文件写入端口且 is_paired 为 false | 与预计一致 | Pass | TestConnectDeviceReturnsLoopbackAddressAndPin |
| CN-004 | P0 | 对端不可达 | 找不到对端、对端离线、无 IPv4 地址、拨号失败四种 | ConnectDevice | Unavailable 加 PEER_OFFLINE，不申请会话不开回环 | 与预计一致 | Pass | TestConnectDeviceReportsPeerOffline |
| CN-005 | P1 | 探测拨号目标 | 假依赖 | ConnectDevice | 拨号 tcp 对端地址:RemoteAPIPort | 与预计一致 | Pass | TestConnectDeviceProbesRemoteApiPort |
| CN-006 | P1 | 本机节点异常 | 本机 DeviceID 为空，或 GetStatus 返回错误 | ConnectDevice | 分别返回 FailedPrecondition 与 Unavailable，均无 ConnectFailure | 与预计一致 | Pass | TestConnectDeviceRejectsLocalNodeWithoutIdentity |
| CN-007 | P0 | 远端错误映射 | 远端分别返回 FailedPrecondition、PermissionDenied、Aborted 带详情、Unavailable | ConnectDevice | 分别为 REMOTE_CONTROL_DISABLED、ACCOUNT_MISMATCH、PEER_BUSY 且带出对方设备名、PEER_OFFLINE，错误码一一对应，不开回环 | 与预计一致 | Pass | TestConnectDeviceMapsRemoteErrors |
| CN-008 | P0 | 远端其余错误 | 远端返回 NotFound | ConnectDevice | Internal，不附 ConnectFailure | 与预计一致 | Pass | TestConnectDeviceMapsUnexpectedRemoteErrorToInternal |
| CN-009 | P0 | 远端网络不通 | 假被控端服务器已关闭 | ConnectDevice | Unavailable 加 PEER_OFFLINE | 与预计一致 | Pass | TestConnectDeviceReportsPeerOfflineWhenRemoteUnreachable |
| CN-010 | P0 | 回环失败回收远端会话 | Loopback.Open 返回错误 | ConnectDevice | Internal，远端收到带令牌头的 EndSession，内存无连接 | 与预计一致 | Pass | TestConnectDeviceEndsRemoteSessionWhenLoopbackFails |
| CN-011 | P0 | 已配对不返回 PIN | 记录 is_paired 为 true、基准端口 49989 | ConnectDevice | is_paired 为 true，PIN 为空，Open 的 previousBase 为 49989 | 与预计一致 | Pass | TestConnectDeviceDoesNotReturnPinWhenPaired |
| CN-012 | P0 | 回环端口变化不重新配对 | 记录已配对，Open 返回新基准 50089 | ConnectDevice | 仍为已配对且无 PIN，状态文件端口更新为 50089 且 is_paired 保持 true | 与预计一致 | Pass | TestConnectDeviceKeepsPairedWhenLoopbackPortChanges |
| CN-013 | P0 | 同设备重连先清理旧连接 | 已有连接 | 再次 ConnectDevice | 顺序为远端 EndSession、Loopback.Close、新的 RequestSession，新连接会话为 session-2 | 与预计一致 | Pass | TestConnectDeviceReplacesExistingConnectionAfterCleaningOldOne |
| CN-014 | P0 | PairDevice 需要连接 | 无连接 | PairDevice，device_id 为空 | FailedPrecondition；空 ID 为 InvalidArgument | 与预计一致 | Pass | TestPairDeviceRequiresConnection |
| CN-015 | P0 | 配对成功写入状态 | 已连接且未配对 | PairDevice 两次，再次 ConnectDevice | 远端收到会话 ID、同一 PIN、客户端名与令牌头；状态文件 is_paired 为 true；第二次不再调用远端；重连后已配对且无 PIN；内存 PIN 被清除 | 与预计一致 | Pass | TestPairDeviceSubmitsPinAndSavesPairedState |
| CN-016 | P0 | 已配对直接成功 | 记录已配对且已连接 | PairDevice | 成功，不调用远端 | 与预计一致 | Pass | TestPairDeviceReturnsSuccessWithoutRemoteCallWhenPaired |
| CN-017 | P0 | 配对超时 | 远端返回 DeadlineExceeded，或阻塞到本地 100 毫秒超时 | PairDevice | DeadlineExceeded 加 PAIRING_TIMEOUT，is_paired 仍为 false，PIN 保留 | 与预计一致 | Pass | TestPairDeviceReportsPairingTimeout |
| CN-018 | P1 | 配对其它远端错误 | 远端返回 Unavailable、InvalidArgument | PairDevice | 分别为 Unavailable 与 Internal | 与预计一致 | Pass | TestPairDeviceMapsOtherRemoteErrors |
| CN-019 | P1 | 等待配对时结束连接 | 远端阻塞配对 | 并发 PairDevice 后 EndConnection | PairDevice 立即返回 FailedPrecondition | 与预计一致 | Pass | TestPairDeviceStopsWaitingWhenConnectionEnds |
| CN-020 | P0 | EndConnection 幂等并释放资源 | 未知设备与已连接设备 | EndConnection 多次，空 ID | 未知设备成功且不调用远端；已连接时远端只收到一次带令牌头的 EndSession，回环只关闭一次，心跳停止；空 ID 为 InvalidArgument | 与预计一致 | Pass | TestEndConnectionIsIdempotentAndReleasesResources |
| CN-021 | P1 | 远端结束失败不影响清理 | 远端 EndSession 返回 Unavailable | EndConnection | 成功，回环已关闭，内存无连接 | 与预计一致 | Pass | TestEndConnectionClosesLoopbackWhenRemoteEndFails |
| CN-022 | P0 | 忘记配对保留端口 | 记录已配对 | ForgetPairing，再 ConnectDevice | is_paired 为 false 且 loopback_base 不变；重连返回新 PIN；空 ID 为 InvalidArgument；未知设备成功 | 与预计一致 | Pass | TestForgetPairingClearsPairedFlagAndKeepsLoopbackBase |
| CN-023 | P0 | Close 结束全部连接 | 两台设备已连接 | Close，再 ConnectDevice | 两个远端会话被结束，回环各关闭一次；之后连接返回 Unavailable | 与预计一致 | Pass | TestCloseEndsAllConnectionsAndRejectsNewOnes |
| CN-024 | P1 | 默认客户端经 Dial 访问远端 | NewSessionClient 为空，Dial 重定向到假被控端 | ConnectDevice | 申请成功，Dial 目标为对端地址:RemoteAPIPort，且探测与 RPC 各拨号一次 | 与预计一致 | Pass | TestConnectDeviceUsesTailnetDialWhenNoSessionClientGiven |
| CN-025 | P1 | 并发安全 | 多设备并发连接、配对、忘记、结束 | go test -race | 无竞态 | 与预计一致 | Pass | TestConcurrentConnectionsAcrossDevicesAreRaceFree |
| CN-026 | P0 | 心跳间隔 | 租约 30、60、1、0 秒 | getHeartbeatInterval | 租约三分之一，租约为 0 沿用上次间隔 | 与预计一致 | Pass | TestGetHeartbeatIntervalUsesOneThirdOfLease |
| CN-027 | P1 | 默认参数 | 不设 PairingTimeout 与心跳 | NewService | 首次心跳间隔 10 秒，配对上限 70 秒 | 与预计一致 | Pass | TestNewServiceUsesTenSecondInitialHeartbeatInterval |
| CN-028 | P0 | 心跳携带会话信息 | 已连接 | 等待心跳 | 请求带 session_id 与令牌头，持续发送 | 与预计一致 | Pass | TestHeartbeatCarriesSessionIDAndToken |
| CN-029 | P0 | 连续失败自动清理 | 远端心跳持续返回 Unavailable | ConnectDevice 后等待 | 第 3 次失败后连接移除、回环关闭、不再通知远端，PairDevice 返回 FailedPrecondition | 与预计一致 | Pass | TestHeartbeatCleansConnectionAfterConsecutiveFailures |
| CN-030 | P0 | 远端拒绝会话自动清理 | 远端心跳返回 PermissionDenied | ConnectDevice 后等待 | 第 1 次心跳后立即清理连接并关闭回环 | 与预计一致 | Pass | TestHeartbeatCleansConnectionWhenRemoteDeniesSession |
| CN-031 | P1 | 非连续失败不清理 | 每三次心跳成功一次 | 等待 9 次心跳 | 连接保留，回环未关闭 | 与预计一致 | Pass | TestHeartbeatKeepsConnectionWhenFailuresAreNotConsecutive |
| CN-032 | P1 | 旧连接清理不误关新转发 | 重连后对旧连接执行心跳清理 | releaseConnection(旧连接, 心跳) | 不调用 Loopback.Close，新连接仍在 | 与预计一致 | Pass | TestHeartbeatCleanupKeepsReplacementConnectionLoopback |
| CN-033 | P0 | PIN 恒为 4 位数字 | 无 | 生成 5000 个 PIN | 全部匹配 ^[0-9]{4}$，且不是固定值 | 与预计一致 | Pass | TestGeneratePinAlwaysReturnsFourDigits |
| CN-034 | P0 | 文件不存在视为空 | 无状态文件 | getRecord | 返回零值 | 与预计一致 | Pass | TestStoreTreatsMissingFileAsEmpty |
| CN-035 | P0 | 存储格式与权限 | 无 | updateRecord | JSON 为 devices 下 loopback_base 与 is_paired，权限 0600，Windows 不校验 Unix 权限位 | 与预计一致 | Pass | TestStoreWritesDocumentedJsonWithOwnerOnlyPermission |
| CN-036 | P1 | 重新加载 | 已写入记录 | 新建存储读取 | 记录一致 | 与预计一致 | Pass | TestStoreReloadsRecordsFromFile |
| CN-037 | P0 | 原子写不留临时文件 | 连续写 5 次 | updateRecord | 目录里只有目标文件 | 与预计一致 | Pass | TestStoreLeavesNoTempFilesAfterRepeatedWrites |
| CN-038 | P0 | 替换失败不留临时文件 | 目标路径是目录 | updateRecord | 返回错误，目录里没有临时文件 | 与预计一致 | Pass | TestStoreKeepsOldFileWhenReplaceFails |
| CN-039 | P0 | 损坏文件按空处理 | 文件内容不是合法 JSON | getRecord，再 updateRecord | 返回零值并记录"已损坏"日志；写入后文件恢复为合法 JSON | 与预计一致 | Pass | TestStoreTreatsCorruptFileAsEmptyAndRecovers |
| CN-040 | P1 | 更新一台不影响其他 | 两台设备 | 分别更新 | 两台记录互不覆盖 | 与预计一致 | Pass | TestStoreKeepsOtherDevicesWhenUpdatingOne |
| CN-041 | P2 | 无路径只存内存 | StatePath 为空 | updateRecord | 不报错，内存可读回 | 与预计一致 | Pass | TestStoreWithoutPathOnlyKeepsRecordsInMemory |
| CN-042 | P1 | 存储并发安全 | 20 个 goroutine 并发更新 | go test -race | 无竞态，重新加载后记录完整 | 与预计一致 | Pass | TestStoreConcurrentUpdatesAreRaceFree |
| CN-043 | P0 | 远端错误映射表 | 七类错误输入 | mapRequestSessionError | 错误码与 ConnectFailure 原因一一对应，其余错误码为 Internal 无详情 | 与预计一致 | Pass | TestMapRequestSessionErrorCoversEveryReason |
| CN-044 | P0 | 提取对方设备名 | Aborted 带 SessionBusyDetail | mapRequestSessionError | busy_client_name 为 office-pc | 与预计一致 | Pass | TestMapRequestSessionErrorExtractsBusyClientName |
| CN-045 | P1 | 配对超时判定 | 远端 DeadlineExceeded、本地 context 超时、其它错误 | isPairingTimeoutError | 前两者为 true，其余为 false | 与预计一致 | Pass | TestIsPairingTimeoutError |
| CN-046 | P0 | 读取对端设备信息 | 假对端 HostInfoService，没有连接 | GetPeerHostInfo | 返回对端快照，请求不带会话令牌 | 与预计一致 | Pass | TestGetPeerHostInfoReturnsPeerSnapshotWithoutTokenWhenNotConnected（peer_hostinfo_test.go） |
| CN-047 | P0 | 有连接时附带令牌 | 已 ConnectDevice | GetPeerHostInfo | 对端收到会话令牌 | 与预计一致 | Pass | TestGetPeerHostInfoAttachesSessionTokenWhenConnected |
| CN-048 | P0 | device_id 为空 | 假对端 | GetPeerHostInfo、WatchPeerHostInfo、SwitchPeerDisplay 传空 device_id | 均返回 InvalidArgument | 与预计一致 | Pass | TestPeerHostInfoRejectsEmptyDeviceID，异常 |
| CN-049 | P0 | 对端离线 | 对端 IsOnline 为 false | GetPeerHostInfo、WatchPeerHostInfo | Unavailable 加 PEER_OFFLINE | 与预计一致 | Pass | TestPeerHostInfoReportsPeerOfflineWhenPeerUnreachable，异常 |
| CN-050 | P0 | 对端错误码透传 | 对端 GetHostInfo 返回 PermissionDenied | GetPeerHostInfo | 返回 PermissionDenied | 与预计一致 | Pass | TestGetPeerHostInfoPassesThroughPeerErrorCode |
| CN-051 | P0 | 订阅转发快照与更新 | 假对端先推快照再推更新 | WatchPeerHostInfo | 先后收到快照与更新的 active_display_id | 与预计一致 | Pass | TestWatchPeerHostInfoForwardsSnapshotAndUpdates |
| CN-052 | P0 | 调用方取消 | 已收到快照 | 取消调用方 ctx | 流结束，Receive 返回 false | 与预计一致 | Pass | TestWatchPeerHostInfoEndsWhenCallerCancels |
| CN-053 | P0 | 对端流结束 | 已收到快照 | 关闭对端更新通道 | 本地流正常结束，无错误 | 与预计一致 | Pass | TestWatchPeerHostInfoEndsWhenPeerStreamEnds |
| CN-054 | P0 | 没有活动连接时切换显示器 | 未连接 | SwitchPeerDisplay | FailedPrecondition，不调用对端 | 与预计一致 | Pass | TestSwitchPeerDisplayRequiresActiveConnection，异常 |
| CN-055 | P0 | 切换显示器转发会话 | 已连接 | SwitchPeerDisplay | 对端收到 session_id、display_id 与会话令牌 | 与预计一致 | Pass | TestSwitchPeerDisplayForwardsSessionAndToken |
| CN-056 | P1 | 切换显示器错误码透传 | 对端返回 NotFound | SwitchPeerDisplay | 返回 NotFound | 与预计一致 | Pass | TestSwitchPeerDisplayPassesThroughPeerErrorCode |
| CN-057 | P0 | ConnectDevice 透传 display_id | 假对端记录申请 | ConnectDevice 带 display_id | RequestSession 收到相同 display_id | 与预计一致 | Pass | TestConnectDeviceForwardsDisplayID |
| CN-058 | P1 | 对端拒绝显示器 | 对端 RequestSession 返回 InvalidArgument | ConnectDevice | 返回 InvalidArgument | 与预计一致 | Pass | TestConnectDeviceReportsInvalidArgumentWhenPeerRejectsDisplay，异常 |
| CN-059 | P0 | 会话建立后返回活动会话，释放后返回 false | 假被控端 | ConnectDevice 后 GetActiveSession，再 EndConnection 后 GetActiveSession | 建立后含 sessionID、会话令牌与对端地址，释放后返回 false | 与预计一致 | Pass | TestGetActiveSessionReturnsTokenAfterConnectAndFalseAfterRelease |
| CN-060 | P0 | 会话建立与释放发出事件 | 已订阅 WatchSessions | ConnectDevice，再 EndConnection | 依次收到 SessionEstablished 与 SessionReleased，事件携带活动会话 | 与预计一致 | Pass | TestWatchSessionsEmitsEstablishedAndReleasedEvents |
| CN-061 | P1 | 心跳发现会话结束也发出释放事件 | 假被控端心跳返回 PermissionDenied | ConnectDevice | 收到 SessionEstablished 与 SessionReleased | 与预计一致 | Pass | TestWatchSessionsEmitsReleasedWhenHeartbeatEndsSession |
| CN-062 | P1 | 多个订阅者按顺序收到事件 | 两个订阅者 | ConnectDevice，再 EndConnection | 每个订阅者都按建立、释放的顺序收到 | 与预计一致 | Pass | TestWatchSessionsDeliversToEveryWatcherInOrder |
| CN-063 | P1 | ctx 取消后关闭通道并摘除订阅 | 已订阅 | 取消 ctx | 通道关闭，订阅者登记被清除 | 与预计一致 | Pass | TestWatchSessionsClosesChannelWhenContextCanceled |
| CN-064 | P1 | 注入的剪贴板与文件客户端工厂生效 | Options 注入两个工厂 | NewClipboardClient 与 NewFileClient 传入带对端地址与指纹的会话 | 返回非空客户端，工厂收到对端地址与指纹 | 与预计一致 | Pass | TestNewClipboardAndFileClientsUseInjectedFactories |
| CN-065 | P0 | 默认客户端经 Dial 以明文 HTTP/2 访问对端 | 假对端目录，拨号返回已关闭连接 | 经默认客户端调用 PrepareUpload 与 Sync | 两次调用都返回错误，拨号记录为 tcp 100.64.0.2:47980 | 与预计一致 | Pass | TestDefaultStreamClientsDialPeerOverPlainHTTP2 |
| CN-066 | P0 | 直连会话的剪贴板与文件经指纹固定的 TLS 到达被控端 | 回环 TLS 被控端挂 ClipboardService 与 FileService，会话为非 tailnet 回环地址并带正确指纹 | NewClipboardClient 的 Sync 与 NewFileClient 的 PrepareUpload | 两次调用都到达被控端且请求头带会话令牌，没有经 Peers.Dial 拨号 | 与预计一致 | Pass | TestDirectSessionClipboardAndFileReachPeerOverPinnedTLS |
| CN-067 | P0 | 指纹为空或不一致时拒绝直连且被控端收不到请求 | 同 CN-066，指纹分别为空与随机错误值 | Sync 与 PrepareUpload | 错误可用 errors.As 解析为 *DirectCertificateError，原因分别为未核对与不一致并带对端实际指纹，被控端请求数为 0 | 与预计一致 | Pass | TestDirectSessionClipboardAndFileRejectEmptyOrMismatchedFingerprint，异常 |
| CN-068 | P1 | 直连客户端按对端与规范化指纹缓存复用 | 直连客户端池 | 同一对端分别传大写与小写等价指纹，再换指纹、换对端 | 等价指纹复用同一客户端，指纹或对端不同则不复用 | 与预计一致 | Pass | TestDirectClientPoolReusesClientByPeerAndNormalizedFingerprint |
| CN-069 | P1 | closeIdle 释放直连传输层的空闲连接 | 回环 TLS 被控端，已完成一次 PrepareUpload | closeIdle | 被控端上的连接数由 1 降为 0 | 与预计一致 | Pass | TestDefaultStreamClientsCloseIdleReleasesDirectConnections |
| CN-070 | P0 | tailnet 地址不论指纹仍经 Peers.Dial 走明文 | 假对端目录，拨号返回已关闭连接 | tailnet 地址加指纹与空指纹分别调用 PrepareUpload 与 Sync | 两次拨号记录均为 tcp 100.64.0.2:47980 | 与预计一致 | Pass | TestDefaultStreamClientsKeepTailnetAddressOnPlainDial |
| CN-071 | P0 | 活动会话携带已核对指纹，tailnet 会话为空 | 直连回环 TLS 被控端与 tailnet 假被控端 | 带小写指纹直连后 GetActiveSession，再 tailnet ConnectDevice 后 GetActiveSession | 直连会话的 PeerFingerprint 为大写规范化指纹，tailnet 会话为空 | 与预计一致 | Pass | TestGetActiveSessionCarriesVerifiedFingerprintOnlyForDirectSession |
| CN-072 | P0 | 端点地址族与范围判定 | 无 | 192.168.1.41、10.0.0.5:41641、172.16.3.4:41641、203.0.113.7:41641、100.70.1.2:41641、127.0.0.1、169.254.10.1:41641、::ffff:192.168.1.5、[2001:db8::1]:41641、[fd12:3456::1]:41641、[fe80::1]:41641、::1、非法文本、空串 | 依次为 ipv4 private、private、private、public、shared、loopback、link-local、ipv4 private、ipv6 public、ipv6 private、ipv6 link-local、ipv6 loopback；非法与空串族为空、范围 unknown | 与预计一致 | Pass | TestClassifyEndpoint |
| CN-073 | P0 | 连接码按局域网 IP 连接记录局域网通道 | 直连回环转发，连接码 654321 | connectByCode 192.168.1.41 后 EndConnection | 路径两条，最新为 released；connected 一条 channel=lan、endpoint=192.168.1.41、ipv4、private、无 tailnet_link；两行 INFO 日志；日志不含连接码 | 与预计一致 | Pass | TestConnectByCodeRecordsLANPathOnConnectAndRelease |
| CN-074 | P0 | 同账号连接记录 tailnet 直连端点 | 链路快照为 direct，端点 [2001:db8::7]:41641 | ConnectDevice | channel=tailnet、tailnet_link=direct、endpoint 为该端点、ipv6、public，日志字段一致 | 与预计一致 | Pass | TestConnectDeviceRecordsTailnetDirectPath |
| CN-075 | P0 | 同账号连接记录 DERP 中继 | 链路快照为 relay，区域东京 | ConnectDevice | tailnet_link=relay、relay_region=东京，endpoint 与范围为空 | 与预计一致 | Pass | TestConnectDeviceRecordsTailnetRelayPath |
| CN-076 | P1 | 没有链路快照时记为 unknown | 快照为空 | ConnectDevice | channel=tailnet、tailnet_link=unknown | 与预计一致 | Pass | TestConnectDeviceRecordsUnknownLinkWithoutSnapshot |
| CN-077 | P0 | 发起失败记录 failed 路径 | FindPeer 返回错误 | ConnectDevice | 路径一条 stage=failed、peer_address 为空；日志 WARN 且含 error | 与预计一致 | Pass | TestConnectDeviceFailureRecordsFailedPathAtWarn，异常 |
| CN-078 | P1 | 参数校验失败不记录路径 | 无 | device_id 为空 | 路径列表为空 | 与预计一致 | Pass | TestConnectDeviceInvalidArgumentRecordsNoPath，边界 |
| CN-079 | P0 | 连接码填写 tailnet 地址时仍走 tailnet | 链路快照为 direct，端点 192.168.1.41:41641 | connectByCode 100.64.0.2 | channel=tailnet、tailnet_link=direct、endpoint_scope=private | 与预计一致 | Pass | TestConnectByCodeWithTailnetAddressUsesTailnetPath |
| CN-080 | P1 | 路径历史只保留最近 20 条 | 无 | 追加 25 条 | 列表 20 条，最新在前，最早 5 条被丢弃 | 与预计一致 | Pass | TestPathHistoryKeepsLatestEntries，边界 |
| CN-081 | P0 | 链路变化判定 | 基准为公网直连端点 | isLinkChanged 对比同一端点、同范围换端口、换局域网端点、换 IPv6、换 DERP、换对端中继、DERP 换区域 | 前两种为 false，其余为 true | 与预计一致 | Pass | TestIsLinkChanged |
| CN-082 | P0 | 会话期间 DERP 切到直连只记一条 | 链路快照为 DERP 东京，监视间隔 10ms | 连接后快照换成公网直连，再只换端口，再清空快照，最后结束连接 | 依次记录 connected（relay 东京）、changed（direct 公网端点）、released，端口变化与快照缺失不记 | 与预计一致 | Pass | TestConnectDeviceRecordsLinkChangesDuringSession |
| CN-083 | P1 | 局域网通道不监视链路 | 连接码局域网地址，监视间隔 10ms | 连接后快照里出现该地址的 DERP 链路 | 不记录 changed | 与预计一致 | Pass | TestConnectByCodeOnLANDoesNotWatchLinkChanges |
| CN-084 | P0 | 结束时记录会话 tsnet UDP 统计 | 对端目录提供 netstack 计数，开始时 received=1000、receive_buffer_errors=5 | 连接后计数增长，结束连接 | 一行 WARN `记录会话 tsnet UDP 统计`，udp_packets_received=60000、udp_receive_buffer_errors=840、udp_packets_sent=3000、dropped_packets=2 | 与预计一致 | Pass | TestReleaseLogsNetstackUDPDeltaOfSession |
| CN-085 | P1 | 对端目录不支持计数时不记录 | 默认假对端目录 | 连接并结束 | 没有 `记录会话 tsnet UDP 统计` 日志 | 与预计一致 | Pass | TestReleaseSkipsNetstackStatsWithoutSource |
