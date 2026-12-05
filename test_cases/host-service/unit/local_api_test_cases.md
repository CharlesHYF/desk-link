# 本地接口单元测试用例
> 测试代码：`apps/host-service/internal/localservice/service_test.go`、`apps/host-service/internal/daemon/apiservers_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/... -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LA-001 | P0 | 获取本机状态 | 假节点 running，已有与无会话两种情况 | GetLocalStatus | 返回节点状态、tailnet IP、账号、被控开关；有会话时返回控制端名称 | 与预计一致 | Pass | TestGetLocalStatusReportsNodeSwitchAndActiveSession |
| LA-002 | P0 | 节点错误映射 | 节点返回 ErrNotStarted 与普通错误 | GetLocalStatus、Login、Logout | `Unavailable` 与 `Internal` | 与预计一致 | Pass | TestNodeErrorsMapToConnectCodes |
| LA-003 | P0 | 登录与登出 | 假节点 | Login、Logout | 节点各被调用一次 | 与预计一致 | Pass | TestLoginAndLogoutCallNode |
| LA-004 | P0 | 设置被控开关 | 开关为开 | SetRemoteControlAllowed(false) | 开关变为关 | 与预计一致 | Pass | TestSetRemoteControlAllowedUpdatesSwitch |
| LA-005 | P0 | 转发状态事件 | 节点预置 needs-login 与登录完成两个事件后关闭 | WatchNodeState | 依次收到两个事件，之后流正常结束 | 与预计一致 | Pass | TestWatchNodeStateForwardsEvents |
| LA-006 | P1 | 订阅时节点出错 | 节点 ErrNotStarted | WatchNodeState | 流以 `Unavailable` 结束 | 与预计一致 | Pass | TestWatchNodeStateReportsNodeError |
| LA-007 | P1 | 对端链路转换 | 链路源含中继 86 ms 与未知两条 | ListPeerLinks | 类型、区域名、毫秒延迟正确，未知类型为 UNSPECIFIED | 与预计一致 | Pass | TestListPeerLinksConvertsLinks |
| LA-008 | P1 | 没有链路监视器 | links 为 nil | ListPeerLinks | 返回空列表 | 与预计一致 | Pass | TestListPeerLinksIsEmptyWithoutMonitor |
| LA-009 | P2 | 状态与链路枚举转换 | - | 各取值 | 一一对应，未知值为 UNSPECIFIED | 与预计一致 | Pass | TestConvertLoginStateCoversAllStates、TestConvertLinkKindCoversAllKinds |
| LA-010 | P0 | 启动两个接口并端到端调用 | 假 ServiceNode，临时发现文件路径 | Run 后读取发现文件，本地客户端取状态、错误令牌取状态、tailnet 接口读设备信息、本地关闭被控再读 | 本地调用成功，错误令牌 `Unauthenticated`，tailnet 接口返回设备名且关闭后开关为关，取消后发现文件被删除、节点被停止 | 与预计一致 | Pass | TestRunStartsLocalAndRemoteAPIs |
| LA-011 | P1 | 地址为空时不启动接口 | 假 ServiceNode | 两个地址均为空 | 不监听，不写发现文件 | 与预计一致 | Pass | TestRunSkipsAPIsWhenAddressesAreEmpty |
| LA-012 | P0 | tailnet 监听失败 | Listen 返回错误 | Run | 返回"启动接口服务失败"并停止节点，不写发现文件 | 与预计一致 | Pass | TestRunReturnsErrorWhenTailnetListenFails |
| LA-013 | P0 | 启动后订阅失败不挂起 | 接口已启动，WatchState 返回错误 | Run（ctx 不取消） | 返回订阅错误，接口服务被停止，发现文件被删除 | 与预计一致 | Pass | TestRunStopsAPIsWhenWatchStateFails |
| LA-014 | P1 | 发现文件无法写入 | 发现文件父路径是普通文件 | Run | 返回"启动接口服务失败"并停止节点 | 与预计一致 | Pass | TestRunReturnsErrorWhenDiscoveryPathIsNotWritable |
| LA-015 | P1 | 默认配置含接口地址 | 设置 DESKLINK_DATA_DIR | DefaultOptions | 监听地址 `:47980`，发现文件在数据目录下 | 与预计一致 | Pass | options_test.go |
| LA-016 | P0 | 被控开关重启后保持 | 临时数据目录 | 第一次 Run 本地关闭被控并停止，第二次 Run 同一数据目录取状态 | 第二次开关仍为关闭 | 与预计一致 | Pass | TestRunKeepsRemoteSwitchOffAfterRestart、TestPersistentProviderKeepsSwitchAfterRestart |
| LA-017 | P0 | 开关文件损坏或保存失败 | 开关文件内容非 JSON；或目录不可写 | Run；SetRemoteControlAllowed(false) | 启动返回"加载被控开关失败"并停止节点；保存失败时开关保持原值，本地接口返回 `Internal` | 与预计一致 | Pass | TestRunReturnsErrorWhenSettingsFileIsCorrupt、TestPersistentProviderRejectsCorruptSettingsFile、TestPersistentProviderKeepsOldValueWhenSaveFails、TestSetRemoteControlAllowedReportsSaveFailure |
| LA-018 | P0 | 本机用户断开当前会话 | 已有 home-pc 会话 | EndActiveSession | 成功；会话令牌失效，无活动会话，其他设备可以申请新会话 | 与预计一致 | Pass | TestEndActiveSessionDisconnectsCurrentSession，对应 mobile-client 第 7 步 |
| LA-019 | P1 | 没有会话时断开 | 无会话 | EndActiveSession | `NotFound` | 与预计一致 | Pass | TestEndActiveSessionReportsNotFoundWithoutSession |
| LA-020 | P0 | 每次启动都设置发现文件权限与属组 | 非 Windows，权限 0640 与当前用户所在属组 | 同一路径连续两次 Run | 每次启动后文件权限都是 0640 | 与预计一致 | Pass | TestRunAppliesDiscoveryAccessOnEveryStart |
| LA-021 | P0 | macOS 系统数据目录开放给 admin 组 | 清空 DESKLINK_DATA_DIR；再设置为临时目录 | getLocalAPIAccess | macOS 为 admin 组 0640，其他系统为零值；覆盖数据目录时为零值 | 与预计一致 | Pass | TestGetLocalAPIAccessOpensFileToAdminGroupOnlyOnMacOSSystemDirectory、TestDefaultOptionsUsesEnvironmentOverrides |
| LA-022 | P0 | 本地接口可调用 ConnectionService | 假 ServiceNode，临时发现文件 | 带令牌调用 ConnectDevice（device_id 为空；设备不存在）；错误令牌调用 | 空 device_id 为 `InvalidArgument`，设备不存在为 `Unavailable`，错误令牌为 `Unauthenticated` | 与预计一致 | Pass | TestRunLocalAPIServesConnectionServiceWithSharedToken |
| LA-023 | P0 | ConnectionService 无令牌被拒绝 | 同上 | 不带 Authorization 头 POST ConnectDevice | HTTP 401 | 与预计一致 | Pass | TestRunLocalAPIRejectsConnectionServiceWithoutToken |
| LA-024 | P0 | 本机状态与对端链路返回 device_id | 节点状态 DeviceID 为 nodeself123；链路 DeviceID 为 nodehome456 与空 | GetLocalStatus、ListPeerLinks | node.device_id 与第一条链路 device_id 对应填充，空值保持为空 | 与预计一致 | Pass | TestGetLocalStatusReportsNodeSwitchAndActiveSession、TestListPeerLinksConvertsLinks |
