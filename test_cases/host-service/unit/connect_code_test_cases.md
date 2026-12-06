# 连接码与固定密码单元测试用例
> 测试代码：`apps/host-service/internal/connectcode/`、`internal/localservice/connect_code_test.go`、`apps/desktop/internal/localproxy/proxy_test.go`、`apps/desktop/frontend/tests/`
> 执行命令：`cd apps/host-service && go test -race ./internal/connectcode/... ./internal/localservice/...`；`cd apps/desktop && go test ./internal/localproxy/...`；`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CC-001 | P0 | 临时码为 6 位数字且可刷新 | 新建管理器 | RefreshCode 多次 | 每次为 6 位数字，GetInfo 与返回值一致，至少出现一次变化 | 与预计一致 | Pass | TestTemporaryCodeIsSixDigitsAndRefreshes |
| CC-002 | P0 | 临时码连接成功后刷新 | 关闭本机确认 | 用当前临时码连接 | 校验通过，临时码已更换 | 与预计一致 | Pass | TestTemporaryCodeRefreshesAfterSuccessfulConnect |
| CC-003 | P0 | 输错提示剩余次数后锁定 | 同一来源 | 连续输错 5 次，再输对 | 前 4 次提示还可以再试 4 到 1 次，第 5 次返回"请 5 分钟后再试"，锁定期内输对也被拒绝 | 与预计一致 | Pass | TestWrongCodeReportsRemainingAttemptsThenLocks |
| CC-004 | P0 | 锁定 5 分钟后解除 | 来源已锁定 | 推进 4 分 30 秒、再推进 31 秒 | 前者仍锁定并提示 1 分钟，后者可以连接 | 与预计一致 | Pass | TestSourceLockExpiresAfterFiveMinutes |
| CC-005 | P0 | 锁定按来源统计，输对清零 | 两个来源 | 输错 4 次后输对，再输错；另一来源连接 | 输对后重新计数为 4；锁定一个来源不影响另一来源 | 与预计一致 | Pass | TestLockIsPerSourceAndSuccessResetsCount |
| CC-006 | P0 | 全局 20 次暂停并刷新临时码 | 5 个来源各输错 4 次 | 继续连接 | 暂停，临时码已更换，暂停期间输对也被拒绝；Resume 后恢复 | 与预计一致 | Pass | TestGlobalFailuresSuspendAndResume |
| CC-007 | P1 | 超出 1 小时窗口的输错不计入全局 | 每 30 分钟各输错 4 次 | 共 3 轮 | 未暂停 | 与预计一致 | Pass | TestGlobalFailuresOutsideWindowAreNotCounted |
| CC-008 | P0 | 固定密码格式校验 | 无 | 空、过短、只有字母、只有数字、超过 64 位 | 均返回 ErrInvalidPassword，未设置 | 与预计一致 | Pass | TestFixedPasswordValidation |
| CC-009 | P0 | 固定密码连接不弹确认且不刷新临时码 | 已设置固定密码，确认超时 50 毫秒 | 密码连接；错误密码连接 | 密码连接直接通过，临时码不变；错误密码被拒绝 | 与预计一致 | Pass | TestFixedPasswordConnectSkipsConfirmAndKeepsCode |
| CC-010 | P0 | 未设置或已清除的固定密码被拒绝 | 无密码 / 设置后清除 | 密码连接 | 返回凭据错误 | 与预计一致 | Pass | TestFixedPasswordRejectedWhenNotSetOrCleared |
| CC-011 | P1 | 未知认证方式被拒绝 | 无 | SAME_ACCOUNT 方式 | 返回凭据错误 | 与预计一致 | Pass | TestUnknownMethodIsRejected |
| CC-012 | P0 | 本机允许后校验通过，临时码在会话建立后才更换 | 开启确认 | 临时码连接，本机允许 | 校验通过，临时码仍未变化，CompleteConnection 后才更换 | 与预计一致 | Pass | TestConfirmAllowedConnectsAndKeepsCodeUntilCompleted、TestTemporaryCodeRefreshesOnlyAfterConnectionCompletes |
| CC-013 | P0 | 本机拒绝 | 开启确认 | 临时码连接，本机拒绝 | 返回"对方拒绝了连接请求"，临时码不变 | 与预计一致 | Pass | TestConfirmDeniedKeepsCodeAndReportsDenied |
| CC-014 | P0 | 确认超时按拒绝处理 | 确认超时 50 毫秒 | 临时码连接，无人响应 | 返回超时错误，文案含点击'允许'，临时码不变 | 与预计一致 | Pass | TestConfirmTimeoutIsTreatedAsDenied |
| CC-015 | P0 | 默认确认超时为 30 秒 | 默认参数 | 读取超时 | 30 秒 | 与预计一致 | Pass | TestDefaultConfirmTimeoutIsThirtySeconds |
| CC-016 | P0 | 关闭本机确认 | SetConfirmRequired(false) | 临时码连接 | 不等待确认直接通过 | 与预计一致 | Pass | TestConfirmCanBeDisabled |
| CC-017 | P1 | 等待确认时请求取消 | ctx 已取消 | 临时码连接 | 返回 context.Canceled | 与预计一致 | Pass | TestConfirmContextCancelReturnsContextError |
| CC-018 | P0 | 确认事件包含请求与结束，后订阅者收到等待中的请求 | 开启确认 | 订阅后连接、再次订阅、响应允许 | 先收到请求（含来源与到期时间），后订阅者收到同一请求，最后收到结束事件 | 与预计一致 | Pass | TestConfirmEventsAnnounceRequestAndResolution |
| CC-019 | P1 | 同时只处理一个确认 | 第一个请求等待中 | 另一来源再连接 | 返回拒绝，第一个请求不受影响 | 与预计一致 | Pass | TestSecondConfirmWhilePendingIsDenied |
| CC-020 | P1 | 响应不存在的请求 | 无 | RespondRequest("missing") | 返回 ErrUnknownRequest | 与预计一致 | Pass | TestRespondUnknownRequestFails |
| CC-021 | P0 | 设置重启后保留且不含明文 | 指定设置文件 | 设置密码与关闭确认，重启 | 文件权限 0600，内容含 $argon2id$ 不含明文；重启后密码可用、确认保持关闭 | 与预计一致 | Pass | TestSettingsPersistAcrossRestart |
| CC-022 | P0 | 设置文件损坏 | 文件内容非 JSON | NewManager | 返回错误 | 与预计一致 | Pass | TestCorruptSettingsFileReturnsError |
| CC-023 | P1 | 保存失败时保持原值 | 设置文件路径是目录 | 设置密码、修改确认 | 均返回错误，状态不变 | 与预计一致 | Pass | TestSaveFailureKeepsPreviousSettings |
| CC-024 | P0 | 密码哈希为 argon2id 且加盐 | 无 | 对同一密码哈希两次 | 前缀 $argon2id$v=19$，两次结果不同，核验正确密码通过、错误密码与非法哈希串失败 | 与预计一致 | Pass | TestPasswordHashIsArgon2idAndSalted |
| CC-025 | P0 | 临时码连接经本机确认后代为配对 | 假配对提交器 | RequestSession 临时码，本机允许，再用令牌 SubmitPairingPin | 返回会话令牌，临时码已更换，配对提交器收到会话编号、PIN 与客户端名 | 与预计一致 | Pass | TestTemporaryCodeConnectWithLocalConfirmThenPairOnBehalf |
| CC-026 | P0 | 凭据错误映射到 Connect 错误码 | tailnet 接口 | 错误码、确认超时、本机拒绝、连续 5 次错误码 | 依次为 Unauthenticated、DeadlineExceeded、PermissionDenied、ResourceExhausted，文案与产品文档一致 | 与预计一致 | Pass | TestRequestSessionMapsCredentialErrorsToConnectCodes |
| CC-027 | P0 | 固定密码经 RequestSession 连接 | 已设置固定密码 | RequestSession 固定密码 | 直接签发会话 | 与预计一致 | Pass | TestFixedPasswordConnectSkipsConfirm |
| CC-028 | P0 | 本地接口读写连接码设置 | 真实管理器 | GetConnectCodeInfo、RefreshConnectCode、SetFixedPassword、SetConnectConfirmRequired、ClearFixedPassword、ResumeConnectCode | 状态随操作变化，lan_ips 不含回环地址 | 与预计一致 | Pass | TestConnectCodeInfoRefreshAndSettings |
| CC-029 | P0 | 弱密码被拒绝 | 真实管理器 | SetFixedPassword("short") | InvalidArgument | 与预计一致 | Pass | TestSetFixedPasswordRejectsWeakPassword |
| CC-030 | P0 | 未接入管理器返回未实现 | 未调用 WithConnectCodes | 全部连接码方法 | Unimplemented | 与预计一致 | Pass | TestConnectCodeRpcsReturnUnimplementedWithoutManager |
| CC-031 | P0 | 订阅并响应本机确认 | 真实管理器 | 触发确认，WatchConnectRequests，RespondConnectRequest | 收到请求与结束事件，连接通过 | 与预计一致 | Pass | TestWatchConnectRequestsAndRespond |
| CC-032 | P1 | 响应不存在的确认请求 | 无 | RespondConnectRequest("none") | NotFound | 与预计一致 | Pass | TestRespondUnknownConnectRequestReturnsNotFound |
| CC-033 | P1 | 局域网 IP 过滤 | 无 | 回环、链路本地、100.64.0.0/10、fd7a:115c:a1e0::/48、私网地址、普通 ULA | 前四类被排除，私网与普通 ULA 保留 | 与预计一致 | Pass | TestIsExcludedLanIP |
| CC-049 | P0 | 双栈网络局域网 IP 排序 | 无 | 多个全局 IPv6、ULA、Tailscale IPv6、Tailscale IPv4、回环、链路本地、192.168 IPv4 | 第一个是私网 IPv4，Tailscale 与回环等被排除，其后为 ULA 再到全局 IPv6 | 与预计一致 | Pass | TestSortLanIPsPutsPrivateIPv4FirstOnDualStack |
| CC-050 | P1 | IPv4 网段排序与去重 | 无 | 公网 IPv4、172.16、10、重复的 192.168 | 顺序为 192.168、10、172.16、其他 IPv4，重复地址只保留一个 | 与预计一致 | Pass | TestSortLanIPsOrdersIPv4ByRange |
| CC-051 | P2 | 全部地址被排除 | 无 | 仅回环、链路本地、Tailscale 地址 | 返回空列表 | 与预计一致 | Pass | TestSortLanIPsReturnsEmptyWhenAllExcluded |
| CC-052 | P0 | 前端本机卡片取第一个局域网 IP | 接口返回多个地址 | 读取连接码状态 | lanIp 为列表第一个地址 | 与预计一致 | Pass | tests/store/connectCode.test.ts 与 tests/store/desk.test.ts：读取连接码状态后同步局域网 IP |
| CC-034 | P0 | 代理附加令牌并去掉 Origin | 假本机服务带 Guard | POST /api/local/desklink.v1.LocalService/GetConnectCodeInfo，带 Origin 与伪造令牌 | 转发到去掉前缀的路径，Guard 放行，返回响应体 | 与预计一致 | Pass | TestForwardsLocalServiceRequestWithTokenAndWithoutOrigin |
| CC-035 | P0 | 代理只转发 LocalService | 无 | ConnectionService 路径、其他路径、含 .. 的路径 | 403 | 与预计一致 | Pass | TestRejectsServicesOtherThanLocalService 等三个用例 |
| CC-036 | P1 | 代理异常与回落 | 无发现文件 / 服务已停 / 静态路径 | 请求 | 分别为 503、502，静态路径交给静态资源处理器 | 与预计一致 | Pass | TestReturnsUnavailableWhenServiceNotRunning 等 |
| CC-037 | P0 | 前端客户端调用与字段转换 | 假 fetch | 读取状态、刷新、设置、清除、确认开关、恢复、响应请求 | 路径、请求体、协议头正确，字段转换正确，失败时抛出服务文案 | 与预计一致 | Pass | tests/services/local.test.ts |
| CC-038 | P0 | 前端解析确认请求流 | 假流式响应 | 跨块的数据帧与结束帧 | 解析出两个事件，忽略结束帧，int64 时间转为数字 | 与预计一致 | Pass | tests/services/local.test.ts |
| CC-039 | P0 | 前端状态同步与弹窗 | 假数据源 | 读取状态、刷新、设置、清除、请求事件、响应 | 界面状态同步，请求事件打开弹窗，结束事件关闭，响应后提交并关闭 | 与预计一致 | Pass | tests/store/connectCode.test.ts |
| CC-040 | P0 | 预检在凭据匹配后、本机确认前执行 | 开启确认 | 错码连接、对码连接且预检失败 | 错码不调用预检；预检失败返回其错误，不弹确认，临时码不变 | 与预计一致 | Pass | TestCheckConnectableRunsAfterMatchAndBeforeConfirm |
| CC-041 | P0 | 未开启被控时不弹确认也不换码 | 被控开关关闭 | 临时码连接 | FailedPrecondition，无确认事件，临时码不变 | 与预计一致 | Pass | TestRemoteControlOffDoesNotConfirmOrConsumeCode |
| CC-042 | P0 | 会话被其他设备占用时不弹确认也不换码 | 已有其他设备会话 | 临时码连接 | Aborted，无确认事件，临时码不变 | 与预计一致 | Pass | TestBusySessionDoesNotConfirmOrConsumeCode |
| CC-043 | P0 | 同一来源并发输错也最多核验 5 次 | 已设固定密码 | 15 个并发错误密码连接 | 返回凭据错误不超过 4 次，其余均为锁定，之后正确密码也被锁定，不触发全局暂停 | 与预计一致 | Pass | TestConcurrentWrongAttemptsFromOneSourceAreCappedAtLimit |
| CC-044 | P0 | 临时码更换、暂停、恢复时通知界面 | 关闭确认，订阅事件 | 连接并 CompleteConnection、触发全局暂停、Resume | 每步收到 IsStateChanged 事件 | 与预计一致 | Pass | TestStateChangedEventsAnnounceCodeRefreshSuspendAndResume |
| CC-045 | P0 | 关闭确认的临时码连接成功后通知界面 | 关闭确认，订阅事件 | RequestSession 临时码 | 临时码已更换，收到 IsStateChanged 事件 | 与预计一致 | Pass | TestConnectWithoutConfirmNotifiesStateChanged |
| CC-046 | P0 | 前端收到状态变化事件后重读状态 | 假数据源 | 先打开确认弹窗，再收到状态变化事件 | 临时码与暂停状态更新，当前弹窗保留 | 与预计一致 | Pass | tests/store/connectCode.test.ts |
| CC-047 | P1 | 预检未通过时 remoteapi 不换码 | 假凭据校验器 | 关闭被控或会话被占用时用临时码申请 | FailedPrecondition 或 Aborted，CompleteConnection 不被调用 | 与预计一致 | Pass | TestRequestSessionCredentialRemoteControlOffFailsBeforeCompleting 等 |
| CC-048 | P1 | 会话预检与 Open 一致 | 无 | CheckOpenable 与 Open | 同设备重连通过，其他设备返回 ErrSessionActive，不创建会话 | 与预计一致 | Pass | TestCheckOpenableMatchesOpenWithoutCreatingSession |
