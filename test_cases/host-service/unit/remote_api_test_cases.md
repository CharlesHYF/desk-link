# tailnet 接口单元测试用例
> 测试代码：`apps/host-service/internal/remoteapi/*_test.go`、`session/manager_test.go`、`hostinfo/provider_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/... -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| RA-001 | P0 | 每个对外方法都登记了访问策略 | proto 描述符 | 遍历 host_info、session、clipboard、file、wake 的全部方法 | 没有一个方法落在"拒绝"策略 | 与预计一致 | Pass | TestEveryRemoteMethodHasAccessPolicy |
| RA-002 | P0 | 本地接口不经 tailnet 暴露 | 策略表 | 查 LocalService 方法 | 未登记 | 与预计一致 | Pass | TestLocalServiceIsNotRegisteredInRemotePolicies |
| RA-003 | P0 | 未登记接口被拒绝 | 策略表 | 未知接口名 | `PermissionDenied` | 与预计一致 | Pass | TestUnregisteredProcedureIsDenied |
| RA-004 | P0 | 非同账号只凭令牌读设备信息 | 来源非同账号，已有会话 | 不带令牌、错误令牌、正确令牌调用 GetHostInfo | 前两者 `Unauthenticated`，后者成功 | 与预计一致 | Pass | TestHostInfoRequiresSameAccountOrToken |
| RA-005 | P0 | 同账号不带令牌读设备信息 | 来源同账号 | GetHostInfo | 成功，被控开关为开 | 与预计一致 | Pass | TestHostInfoAllowsSameAccountWithoutToken |
| RA-006 | P0 | 匿名调用 WatchHostInfo | 来源非同账号 | WatchHostInfo | 流以 `Unauthenticated` 结束 | 与预计一致 | Pass | TestWatchHostInfoRejectsAnonymousCaller |
| RA-007 | P0 | 会话内操作都要令牌 | 同账号已开会话 | 不带令牌调用 EndSession、Heartbeat、SwitchDisplay、SetPrivacyMode、SubmitPairingPin | 全部 `Unauthenticated` | 与预计一致 | Pass | TestSessionOperationsRequireToken |
| RA-008 | P0 | WakePeer 只接受同账号 | 切换来源身份 | 同账号与非同账号各调用一次 | 同账号通过鉴权后 `Unimplemented`，非同账号 `PermissionDenied` | 与预计一致 | Pass | TestWakePeerRequiresSameAccount |
| RA-009 | P1 | 剪贴板与文件先鉴权再返回未实现 | 已有会话 | 无令牌与有令牌调用 Download、Sync | 无令牌 `Unauthenticated`，有令牌 `Unimplemented` | 与预计一致 | Pass | TestClipboardAndFileRequireTokenThenReportUnimplemented，Sync 经明文 HTTP/2 |
| RA-010 | P1 | 缺少必填依赖 | 空 Dependencies | NewHandler | 返回 `ErrInvalidDependencies` | 与预计一致 | Pass | TestNewHandlerRejectsMissingDependencies |
| RA-011 | P0 | 同账号申请会话 | 来源同账号 | RequestSession(SAME_ACCOUNT) | 返回 64 字符令牌、会话编号与 47989，会话进入活动状态 | 与预计一致 | Pass | TestRequestSessionSameAccountReturnsTokenAndPort |
| RA-012 | P0 | 非同账号用同账号方式申请 | 来源非同账号 | RequestSession(SAME_ACCOUNT) | `PermissionDenied`，没有创建会话 | 与预计一致 | Pass | TestRequestSessionSameAccountRejectsOtherAccount |
| RA-013 | P1 | 申请参数校验 | - | client_name 为空白、auth_method 未指定 | `InvalidArgument` | 与预计一致 | Pass | TestRequestSessionValidatesArguments |
| RA-014 | P0 | 被控开关关闭 | 开关关闭 | RequestSession | `FailedPrecondition` | 与预计一致 | Pass | TestRequestSessionRejectsWhenRemoteControlDisabled |
| RA-015 | P0 | 其他设备在已有会话时申请 | 已有 home-pc（client-1）会话 | 另一 client_id 调用 RequestSession | `Aborted`，文案含 home-pc | 与预计一致 | Pass | TestRequestSessionRejectsSecondSessionWithActiveClientName |
| RA-016 | P0 | 凭据校验结果映射 | 非同账号，凭据校验器返回锁定、拒绝、其他错误、通过 | RequestSession(TEMPORARY_CODE 与 FIXED_PASSWORD) | 分别为 `ResourceExhausted`、`Unauthenticated`、`Internal`、成功，校验器收到认证方式与凭据 | 与预计一致 | Pass | TestRequestSessionCredentialMethodsMapVerifierResults |
| RA-017 | P1 | 未接入凭据校验器 | 无校验器 | RequestSession(TEMPORARY_CODE) | `Unimplemented` | 与预计一致 | Pass | TestRequestSessionCredentialMethodsAreUnimplementedWithoutVerifier |
| RA-018 | P0 | 配对 PIN 校验与转交 | 已有会话，提交器可用 | 错误会话编号；空、3 位、5 位、含字母、全角数字 PIN；空客户端名；合法 PIN；提交失败 | `PermissionDenied`；`InvalidArgument`；`InvalidArgument`；成功并转交 PIN 与客户端名；`Unavailable` | 与预计一致 | Pass | TestSubmitPairingPinValidatesAndForwards |
| RA-019 | P1 | 未接入配对提交器 | 无提交器 | SubmitPairingPin | `Unimplemented` | 与预计一致 | Pass | TestSubmitPairingPinIsUnimplementedWithoutSubmitter |
| RA-020 | P1 | 切换显示器与防窥转交 | 已有会话，操作器可用 | 空 display_id；合法调用；操作器返回错误 | `InvalidArgument`；成功并转交；`Unavailable` | 与预计一致 | Pass | TestSwitchDisplayAndPrivacyModeForwardToOperator |
| RA-021 | P1 | 未接入会话操作器 | 无操作器 | SwitchDisplay、SetPrivacyMode | `Unimplemented` | 与预计一致 | Pass | TestSessionOperationsAreUnimplementedWithoutOperator |
| RA-022 | P0 | 结束会话使令牌失效 | 已有会话 | 错误会话编号；正确结束；再次用旧令牌结束；重新申请 | `PermissionDenied`；成功；`Unauthenticated`；新令牌与旧令牌不同 | 与预计一致 | Pass | TestEndSessionInvalidatesTokenAndAllowsNextSession |
| RA-023 | P0 | WatchHostInfo 先推当前再推更新 | 同账号 | 订阅后把被控开关改为关闭 | 先收到开关为开的快照，再收到为关的快照 | 与预计一致 | Pass | TestWatchHostInfoSendsCurrentThenUpdates |
| RA-024 | P1 | 客户端取消结束流 | 已订阅 | 取消 ctx | 流结束，服务端不泄漏订阅 | 与预计一致 | Pass | TestWatchHostInfoEndsWhenClientCancels |
| RA-025 | P0 | 服务循环应答并随 ctx 停止 | 真实监听器 | 调用 GetHostInfo 后取消 ctx | 应答正确，5 秒内 Serve 返回 nil | 与预计一致 | Pass | TestServeAnswersRequestsAndStopsOnCancel |
| RA-026 | P2 | 监听器已关闭 | 监听器已关闭 | Serve | 返回错误 | 与预计一致 | Pass | TestServeReturnsErrorWhenListenerFails |
| RA-027 | P0 | 会话只允许一个 | 已有会话 | 再次 Open | `ErrSessionActive` | 与预计一致 | Pass | session：TestOpenRejectsSecondSessionWhileActive |
| RA-028 | P0 | 令牌随机且长度足够 | - | 连续两次 Open（中间结束） | 令牌 64 字符，两次不同，编号不同 | 与预计一致 | Pass | session：TestOpenCreatesSessionWithUniqueToken |
| RA-029 | P0 | 令牌校验 | 已有会话 | 正确、错误、空令牌；无会话时校验 | 只有正确令牌通过 | 与预计一致 | Pass | session：TestValidateTokenAcceptsOnlyCurrentToken、TestValidateTokenRejectsWithoutSession |
| RA-030 | P1 | 结束会话 | 已有会话 | 正确编号与错误编号 | 正确编号令牌失效；错误编号 `ErrSessionNotFound` 且会话保留 | 与预计一致 | Pass | session：TestEndInvalidatesToken、TestEndRejectsUnknownSession |
| RA-031 | P1 | 设备信息快照 | - | GetHostInfo | 设备名、系统、被控开关正确 | 与预计一致 | Pass | hostinfo：TestGetHostInfoReportsNameSystemAndSwitch、TestParseOperatingSystemCoversKnownAndUnknown |
| RA-032 | P1 | 开关变化才通知，通知合并 | 已订阅 | 设为相同值；设为不同值；连续三次 NotifyChanged | 相同值不通知；不同值通知一次；三次合并为一次 | 与预计一致 | Pass | hostinfo：TestSetRemoteControlAllowedNotifiesOnlyOnChange、TestNotifyChangedCoalescesPendingNotifications |
| RA-033 | P1 | 取消订阅关闭通道 | 已订阅 | 取消 ctx 后再通知 | 通道被关闭，不 panic | 与预计一致 | Pass | hostinfo：TestWatchChangesClosesChannelWhenContextCanceled |
| RA-034 | P0 | 同一设备重连替换已放弃的会话 | 已有 client-1 会话，控制端未调用 EndSession | 同 client_id、同来源主机再次 RequestSession；用旧令牌调用 EndSession | 返回新会话编号与新令牌，活动会话为新会话；旧令牌 `Unauthenticated` | 与预计一致 | Pass | TestRequestSessionSameDeviceReconnectReplacesAbandonedSession，对应 3.11 异常断开 |
| RA-035 | P0 | 租约到期后其他设备可以申请 | 已有会话，没有任何续约 | 其他设备申请（`Aborted`）；时钟推进 31 秒后再申请 | 先 `Aborted`，后成功 | 与预计一致 | Pass | TestRequestSessionSucceedsAfterLeaseExpires |
| RA-036 | P0 | Heartbeat 续约并返回租约 | 已有会话 | 每隔 20 秒调用 Heartbeat，共三次 | 每次成功且 lease_seconds 为 30，会话始终有效 | 与预计一致 | Pass | TestHeartbeatRenewsLeaseAndReturnsLeaseSeconds |
| RA-037 | P0 | Heartbeat 鉴权与过期 | 已有会话 | 无令牌；错误 session_id；租约到期后 | `Unauthenticated`；`PermissionDenied`；`Unauthenticated` | 与预计一致 | Pass | TestHeartbeatRejectsMissingTokenWrongSessionAndExpiredSession |
| RA-038 | P1 | 解析来源主机 | - | 带端口的 IPv4、IPv6、无端口地址 | 去掉端口，无端口原样返回 | 与预计一致 | Pass | TestParsePeerHostStripsPort |
| RA-039 | P0 | 会话租约到期回收 | 租约 30 秒的假时钟 | 推进 31 秒后 GetActive、ValidateToken、Open、End | 无活动会话、令牌无效、其他设备可 Open、End 返回 `ErrSessionNotFound` | 与预计一致 | Pass | session：TestSessionExpiresAfterLeaseWithoutActivity、TestEndRejectsExpiredSession |
| RA-040 | P0 | 令牌校验续约，只读查询不续约 | 已有会话 | 每 20 秒校验令牌四次；另一场景每 20 秒只调 GetActive | 前者始终有效；后者第二次起无会话 | 与预计一致 | Pass | session：TestValidateTokenRenewsLease、TestGetActiveDoesNotRenewLease |
| RA-041 | P0 | 同设备重连的判定 | 已有 client-1、100.64.0.1 的会话 | 同 client_id 同主机；同 client_id 不同主机；不同 client_id 同主机；空 client_id | 第一种替换且旧令牌失效；其余 `ErrSessionActive` | 与预计一致 | Pass | session：TestSameDeviceReconnectReplacesSession、TestReconnectRequiresSameClientIDAndPeerHost |
| RA-042 | P2 | 默认租约 | - | NewManager().GetLeaseDuration() | 等于 DefaultLeaseDuration（30 秒） | 与预计一致 | Pass | session：TestGetLeaseDurationReturnsConfiguredValue |
| RA-043 | P0 | 会话结束后带令牌的设备信息流被取消 | 非同账号，带令牌已订阅并收到首个快照 | 分别经 EndSession、本机 End、推进 31 秒租约到期、同设备重新申请使会话结束 | 四种情况流都以 `Unauthenticated` 结束，不再收到快照 | 与预计一致 | Pass | TestWatchHostInfoEndsAfterEndSession、TestWatchHostInfoEndsAfterLocalEnd、TestWatchHostInfoEndsAfterLeaseExpires、TestWatchHostInfoEndsAfterSameDeviceReplacesSession |
| RA-044 | P1 | 同账号不带令牌的设备信息流不受会话结束影响 | 同账号已订阅 | 另开会话并 EndSession，再改被控开关 | 流继续收到更新的快照 | 与预计一致 | Pass | TestWatchHostInfoStaysOpenForSameAccountWithoutToken |
| RA-045 | P0 | 会话结束通道 | 已有会话 | 会话 End、租约到期、同设备替换；查询不存在的会话 | 对应通道关闭，新会话通道保持打开；未知会话返回已关闭通道 | 与预计一致 | Pass | session：TestWatchEndClosesWhenSessionEnds、TestWatchEndClosesWhenLeaseExpires、TestWatchEndClosesWhenSameDeviceReplacesSession、TestWatchEndReturnsClosedForUnknownSession |
| RA-046 | P0 | Aborted 附带 SessionBusyDetail | 已有 home-pc 会话 | 其他设备 RequestSession | `Aborted`，错误详情里有一个 SessionBusyDetail，active_client_name 为 home-pc | 与预计一致 | Pass | TestRequestSessionRejectsSecondSessionWithActiveClientName |
| RA-047 | P0 | 申请会话返回证书指纹 | 证书来源返回指纹 | RequestSession | certificate_fingerprint 等于证书来源返回值 | 与预计一致 | Pass | TestRequestSessionFillsCertificateFingerprint |
| RA-048 | P0 | 证书来源缺失或出错时指纹为空 | 无证书来源；证书来源返回错误 | RequestSession | 申请成功，指纹为空 | 与预计一致 | Pass | TestRequestSessionLeavesFingerprintEmptyWithoutSourceOrOnError |
| RA-049 | P0 | 配对错误映射 | 提交器分别返回 ErrPairingTimeout、ErrInvalidPairingRequest、ErrSunshineUnavailable、普通错误 | SubmitPairingPin | `DeadlineExceeded`、`InvalidArgument`、`Unavailable`、`Unavailable` | 与预计一致 | Pass | TestSubmitPairingPinMapsPairingErrors |
| RA-050 | P0 | 会话结束处理函数各触发一次 | 注册处理函数，假时钟 | End；租约过期后 GetActive、ValidateToken、Open；同设备重连替换 | 前两种各一次且会话编号正确，重复 End 不再触发，替换不触发；传 nil 取消 | 与预计一致 | Pass | session：TestEndHandlerCalledOnceWhenSessionEnds、TestEndHandlerCalledOnceWhenLeaseExpires、TestEndHandlerNotCalledWhenSameDeviceReplacesSession、TestEndHandlerCanBeCleared |
| RA-051 | P0 | 结束处理函数在锁外执行 | 处理函数内再调用 GetActive | End | 不死锁，处理函数收到调用 | 与预计一致 | Pass | session：TestEndHandlerRunsOutsideLock |
| RA-052 | P0 | 定时回收过期会话 | 假时钟，RunExpiryCheck 间隔 5 毫秒 | 推进 31 秒 | 无人访问也被回收，结束通道关闭，处理函数一次，ctx 取消后函数返回；间隔为 0 立即返回 | 与预计一致 | Pass | session：TestRunExpiryCheckReclaimsExpiredSession、TestRunExpiryCheckReturnsImmediatelyForNonPositiveInterval |
| RA-053 | P0 | RequestSession 记录已有待配对请求 | 已接入配对提交器 | 同账号 RequestSession | 返回响应前调用一次 RecordExistingPairings，sessionID 等于返回的 session_id | 与预计一致 | Pass | TestRequestSessionRecordsExistingPairingsBeforeResponse |
| RA-054 | P1 | 申请被拒绝时不记录基线 | 已接入配对提交器，来源不是同账号 | RequestSession | 返回 `PermissionDenied`，没有调用 RecordExistingPairings | 与预计一致 | Pass | TestRequestSessionSkipsRecordWhenRejected |
| RA-055 | P0 | 未接入配对提交器时仍可申请会话 | 没有配对提交器 | RequestSession | 申请成功并返回会话编号，不 panic | 与预计一致 | Pass | TestRequestSessionSucceedsWithoutPairingSubmitter |
| RA-056 | P0 | SubmitPairingPin 传递会话编号 | 已有会话 | 带令牌与匹配 session_id 调用 SubmitPairingPin | 提交器收到的 sessionID 等于请求中的 session_id | 与预计一致 | Pass | TestSubmitPairingPinForwardsSessionID |
| RA-057 | P0 | SwitchDisplay 显示器不存在 | 已有会话，操作器返回 ErrDisplayNotFound | SwitchDisplay | NotFound | 与预计一致 | Pass | TestSwitchDisplayMapsDisplayNotFoundToNotFound，异常 |
| RA-058 | P1 | SetPrivacyMode 未实现映射 | 操作器返回 ErrPrivacyModeUnimplemented | SetPrivacyMode | Unimplemented | 与预计一致 | Pass | TestSetPrivacyModeMapsUnimplementedErrorToUnimplemented，异常 |
| RA-059 | P0 | 申请会话时应用显示器 | 已接入操作器 | RequestSession 带 display_id | 建立会话前调用 SwitchDisplay，申请成功 | 与预计一致 | Pass | TestRequestSessionAppliesDisplayBeforeOpeningSession |
| RA-060 | P0 | 申请会话的显示器不存在 | 操作器返回 ErrDisplayNotFound | RequestSession 带 display_id | InvalidArgument，没有建立会话 | 与预计一致 | Pass | TestRequestSessionRejectsUnknownDisplayWithInvalidArgument，异常 |
| RA-061 | P0 | 被占用时不切换显示器 | 已有其他控制端会话 | 另一个 client_id 申请并带 display_id | Aborted，操作器没有被调用 | 与预计一致 | Pass | TestRequestSessionDoesNotSwitchDisplayWhenBusy，异常 |
| RA-062 | P1 | display_id 为空时切回主屏 | 操作器实现 SwitchToPrimaryDisplay | RequestSession 不带 display_id | 调用一次 SwitchToPrimaryDisplay，不调用 SwitchDisplay | 与预计一致 | Pass | TestRequestSessionSwitchesToPrimaryWhenDisplayEmpty |
| RA-063 | P0 | Windows 申请非主屏会话 | 真实 Switcher 按 windows 格式，副屏 ID 为 GDI 名称并带 DeviceID | RequestSession 带副屏 display_id | 建立会话，Sunshine 输出名写入副屏 DeviceID | 与预计一致 | Pass | TestRequestSessionOnWindowsAppliesNonPrimaryDisplayByDeviceID |
| RA-064 | P0 | PrepareUpload 会话编号不符 | 已有会话，接入接收器 | 带令牌但 session_id 为其他会话 | `PermissionDenied`，接收器没有被调用 | 与预计一致 | Pass | TestPrepareUploadRejectsMismatchedSessionID |
| RA-065 | P0 | PrepareUpload 转交接收器 | 已有会话，接入接收器 | session_id、file_count 3、total_bytes 4096 | 返回接收器给的 transfer_id，接收器收到的会话编号、数量、字节一致 | 与预计一致 | Pass | TestPrepareUploadForwardsToReceiver |
| RA-066 | P0 | PrepareUpload 错误映射 | 接收器分别返回 ErrUploadInvalid、ErrInsufficientSpace、ErrReceiveDirectoryNotSet、ErrTransferNotFound、普通错误 | PrepareUpload | `InvalidArgument`、`ResourceExhausted`、`FailedPrecondition`、`NotFound`、`Internal` | 与预计一致 | Pass | TestPrepareUploadMapsReceiverErrors |
| RA-067 | P1 | 未设置接收目录的文案固定 | 接收器返回包装了内部细节的 ErrReceiveDirectoryNotSet | PrepareUpload | `FailedPrecondition`，文案含"被控端尚未设置文件接收目录"，不含内部细节 | 与预计一致 | Pass | TestPrepareUploadReportsFixedMessageWhenDirectoryNotSet |
| RA-068 | P0 | Upload 接收文件并返回保存路径 | 已有会话，接入接收器 | file_info（含 transfer_id）后跟两个分块 | 接收器收到完整内容、文件信息与令牌对应的会话编号，响应 saved_path 为接收器返回值 | 与预计一致 | Pass | TestUploadReceivesFileAndReturnsSavedPath |
| RA-069 | P1 | Upload 空文件 | 已有会话 | 只发 file_info 不发分块 | 成功 | 与预计一致 | Pass | TestUploadAcceptsEmptyFileWithoutChunks |
| RA-070 | P0 | Upload 首条消息不是 file_info | 已有会话 | 首条为分块 | `InvalidArgument`，接收器没有被调用 | 与预计一致 | Pass | TestUploadRejectsFirstMessageThatIsNotFileInfo |
| RA-071 | P0 | Upload transfer_id 为空 | 已有会话 | file_info 的 transfer_id 为空 | `InvalidArgument`，接收器没有被调用 | 与预计一致 | Pass | TestUploadRejectsEmptyTransferID |
| RA-072 | P1 | Upload 空流 | 已有会话 | 不发任何消息直接结束 | `InvalidArgument` | 与预计一致 | Pass | TestUploadRejectsEmptyStream |
| RA-073 | P0 | Upload 后续消息不是分块 | 已有会话 | file_info 之后再发 file_info | `InvalidArgument` | 与预计一致 | Pass | TestUploadRejectsFileInfoAfterFirstMessage |
| RA-074 | P0 | Upload 错误映射 | 接收器分别返回五类错误 | Upload | `InvalidArgument`、`ResourceExhausted`、`FailedPrecondition`、`NotFound`、`Internal` | 与预计一致 | Pass | TestUploadMapsReceiverErrors |
| RA-075 | P0 | Upload 没有令牌 | 接入接收器 | 不带令牌 Upload | `Unauthenticated`，接收器没有被调用 | 与预计一致 | Pass | TestUploadRequiresToken |
| RA-076 | P0 | 未接入接收器时仍是 Unimplemented | Files 为 nil，已有会话 | PrepareUpload、Upload | 均 `Unimplemented` | 与预计一致 | Pass | TestFileServiceIsUnimplementedWithoutReceiver |
| RA-077 | P0 | Download 保持未实现 | 接入接收器 | Download | `Unimplemented` | 与预计一致 | Pass | TestDownloadStaysUnimplementedWithReceiver |
| RA-078 | P1 | 接收器错误转换细节 | - | 已是 Connect 错误的包装；包装的 context.Canceled；包装的 DeadlineExceeded | 原错误码；`Canceled`；`DeadlineExceeded` | 与预计一致 | Pass | TestConvertFileErrorKeepsConnectErrorsAndMapsContext |
| RA-079 | P0 | Sync 转交合法消息 | 已有会话，接入转发器 | 发送文本与 PNG 各一条 | 转发器按顺序收到两条 | 与预计一致 | Pass | TestSyncForwardsValidMessagesToRelay |
| RA-080 | P0 | Sync 丢弃超限文本且不断流 | 已有会话，接入转发器 | 先发 1 MiB+1 的文本，再发合法文本 | 转发器只收到合法文本，流保持打开 | 与预计一致 | Pass | TestSyncDropsOversizedTextAndKeepsStreamOpen |
| RA-081 | P1 | Sync 接受恰好 1 MiB 的文本 | 已有会话 | 1 MiB 文本 | 转发器收到完整内容 | 与预计一致 | Pass | TestSyncAcceptsTextAtLimit |
| RA-082 | P0 | Sync 丢弃超限图片与未指定类型 | 已有会话 | 16 MiB+1 的 PNG、类型未指定的消息、合法文本 | 转发器只收到合法文本 | 与预计一致 | Pass | TestSyncDropsOversizedImageAndUnsupportedType |
| RA-083 | P0 | 读取上限允许最大 PNG | 已有会话 | 恰好 16 MiB 的 PNG | 转发器收到完整内容，不被 Connect 读取上限拒绝 | 与预计一致 | Pass | TestClipboardReadLimitAllowsLargestPNG |
| RA-084 | P1 | Sync 向控制端发送转发器的内容 | 转发器启动时预置一条响应 | 发起 Sync | 客户端收到该响应 | 与预计一致 | Pass | TestSyncSendsRelayResponsesToClient |
| RA-085 | P1 | 控制端关闭发送端时流正常结束 | 已有会话 | 发送一条后关闭发送端 | 转发器收到消息，客户端读到 io.EOF | 与预计一致 | Pass | TestSyncEndsCleanlyWhenClientClosesStream |
| RA-086 | P1 | 转发器出错映射为 Internal | 转发器返回错误 | Sync | `Internal` | 与预计一致 | Pass | TestSyncMapsRelayFailureToInternal |
| RA-087 | P0 | 会话结束后 Sync 流以 Unauthenticated 结束 | Sync 已建立并转发过消息 | EndSession | 3 秒内流以 `Unauthenticated` 结束 | 与预计一致 | Pass | TestSyncEndsUnauthenticatedWhenSessionEnds |
| RA-088 | P0 | 租约到期后 Sync 流以 Unauthenticated 结束 | Sync 已建立 | 时钟推进 31 秒 | 流以 `Unauthenticated` 结束 | 与预计一致 | Pass | TestSyncEndsUnauthenticatedWhenLeaseExpires |
| RA-089 | P0 | Sync 没有令牌 | 接入转发器 | 不带令牌 Sync | `Unauthenticated`，转发器没有收到消息 | 与预计一致 | Pass | TestSyncRequiresToken |
