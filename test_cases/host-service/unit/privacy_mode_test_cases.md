# 被控端防窥模式单元测试用例
> 测试代码：`apps/host-service/internal/hostinfo/provider_test.go`、`internal/localservice/privacy_mode_test.go`、`internal/session/manager_test.go`、`internal/daemon/privacy_mode_test.go`、`packages/core/sunshine/privacy_test.go`、`apps/desktop/internal/deskservice/service_test.go`、`client_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/hostinfo/ ./internal/localservice/ ./internal/session/ ./internal/daemon/ -run 'Privacy|OpenHandler' -v`；`cd packages/core && go test ./sunshine/ -run PrivacyMode -v`；`cd apps/desktop && go test ./internal/deskservice/ -run 'PrivacyMode|LocalStatusJSON' -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PM-001 | P0 | 默认关闭 | 新建 Provider | 读取 IsPrivacyModeEnabled | false | 与预计一致 | Pass | TestPrivacyModeIsOffByDefault |
| PM-002 | P0 | 重启后保留 | 持久化 Provider | 开启后用同一文件新建 Provider | 读到 true | 与预计一致 | Pass | TestPersistentProviderKeepsPrivacyModeAfterRestart |
| PM-003 | P0 | 旧文件兼容 | 文件只有 is_remote_control_allowed | 新建 Provider | 防窥关闭，被控开关保持原值 | 与预计一致 | Pass | TestPersistentProviderReadsOldSettingsFileWithPrivacyOff，边界 |
| PM-004 | P0 | 保存失败保留原值 | 设置文件所在目录不可写 | SetPrivacyModeEnabled(true) | 返回错误，内存值仍为 false | 与预计一致 | Pass | TestPersistentProviderKeepsOldPrivacyModeWhenSaveFails，异常 |
| PM-005 | P0 | 本地接口读写 | LocalService 接入 Provider | SetPrivacyModeEnabled(true) 后 GetLocalStatus | is_privacy_mode_enabled 为 true，重启后仍为 true | 与预计一致 | Pass | TestPrivacyModeDefaultsOffAndIsSavedAcrossRestart |
| PM-006 | P1 | 本地接口保存失败 | 设置保存返回错误 | SetPrivacyModeEnabled(true) | 返回 Internal | 与预计一致 | Pass | TestSetPrivacyModeEnabledReportsSaveFailure，异常 |
| PM-007 | P1 | 未接入设置 | LocalService 未调用 WithPrivacyMode | SetPrivacyModeEnabled | 返回 Unimplemented | 与预计一致 | Pass | TestSetPrivacyModeEnabledIsUnimplementedWithoutPrivacySwitch |
| PM-008 | P0 | open 处理顺序 | 会话 A 已过期 | 设备 B 申请会话 | 依次收到 open A、end A、open B | 与预计一致 | Pass | TestOpenHandlerRunsAfterEndHandlerForExpiredSession |
| PM-009 | P1 | 被拒绝的申请不触发 open | 已有其他设备的会话 | 第二台设备申请 | 不调用 open 处理；同设备替换时调用 | 与预计一致 | Pass | TestOpenHandlerRunsForReplacementButNotForRejectedOpen，并发 |
| PM-010 | P0 | Sunshine 启动后清除残留 | 假 Sunshine | Run 启动 | 防窥调用序列为 [false] | 与预计一致 | Pass | TestSunshineStartClearsLeftoverPrivacy |
| PM-011 | P0 | 默认关闭时会话不开启 | 防窥关闭 | 申请会话 | 调用序列 [false, false] | 与预计一致 | Pass | TestSessionWithPrivacyOffKeepsSunshinePrivacyOff |
| PM-012 | P0 | 开启后会话开始与结束 | 经本地接口开启防窥 | 申请会话后本机断开 | 调用序列 [false, true, false]，关闭防窥先于 CloseApp | 与预计一致 | Pass | TestSessionWithPrivacyOnEnablesAndEndClearsBeforeClosingStream |
| PM-013 | P0 | 异常结束恢复 | 防窥开启 | HandleSessionOpen 后 HandleSessionEnd（租约过期路径） | 结束时关闭防窥 | 与预计一致 | Pass | TestExpiredSessionClearsPrivacy，异常 |
| PM-014 | P0 | Sunshine 拒绝不阻断会话 | 假 Sunshine 设置防窥返回错误 | 申请会话 | 会话建立成功，日志含"设置 Sunshine 防窥开关失败" | 与预计一致 | Pass | TestPrivacyFailureDoesNotBlockSession，异常 |
| PM-015 | P1 | Sunshine 未启动 | 未调用 Start | HandleSessionOpen | 不调用 Sunshine，记录日志 | 与预计一致 | Pass | TestHandleSessionOpenWithoutRunningSunshineOnlyLogs，异常 |
| PM-016 | P1 | 切换显示器后恢复 | 防窥开启，切换显示器重启 Sunshine | 无会话时切换一次，有会话时再切换一次 | 无会话不设置，有会话时设置为 true | 与预计一致 | Pass | TestSwitchOutputRestoresPrivacyForActiveSession，边界 |
| PM-017 | P0 | 客户端请求格式 | 假 Sunshine 管理接口 | SetPrivacyMode(true/false) | POST /api/desklink/privacy-mode，正文 {"enabled":x} | 与预计一致 | Pass | TestSetPrivacyModeSendsEnabledFlag |
| PM-018 | P1 | 旧版 Sunshine | 接口返回 404 | SetPrivacyMode(true) | 返回 ErrPrivacyAPIUnsupported | 与预计一致 | Pass | TestSetPrivacyModeReportsUnsupportedSunshine，异常 |
| PM-019 | P1 | 回复与请求不符 | 接口返回 enabled 与请求相反 | SetPrivacyMode(true) | 返回 ErrUnexpectedResponse | 与预计一致 | Pass | TestSetPrivacyModeRejectsUnconfirmedReply，异常 |
| PM-020 | P1 | Sunshine 拒绝 | 接口返回 400 | SetPrivacyMode(true) | 返回错误 | 与预计一致 | Pass | TestSetPrivacyModeReportsRejection，异常 |
| PM-021 | P0 | 桌面绑定转交 | 假 LocalService | DeskService.SetPrivacyModeEnabled(true/false) | 依次转交 true、false；失败时返回错误 | 与预计一致 | Pass | TestSetPrivacyModeEnabledForwardsValue、TestSetPrivacyModeEnabledReturnsError |
| PM-022 | P0 | 桌面状态字段 | GetLocalStatus 返回 is_privacy_mode_enabled | DeskService.GetLocalStatus | isPrivacyModeEnabled 为 true，JSON 键名为 isPrivacyModeEnabled | 与预计一致 | Pass | TestGetLocalStatusReportsPrivacyMode、TestLocalStatusJSONFieldNames |
