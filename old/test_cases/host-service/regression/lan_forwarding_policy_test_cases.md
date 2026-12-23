# 局域网转发条件与会话结束取消配对回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
Sunshine 一启动就在 0.0.0.0 上转发标准端口，不看被控开关与 tailnet 登录状态，开关切换时也不关闭转发；会话结束后 Sunshine 里的配对保留，连过一次的控制端可以不经 RequestSession 直接用 Moonlight 连接。

## 根因
`hostStream.Start` 无条件调用局域网转发，只判断 `IsLANForwardingEnabled`；转发只启动不关闭；`HandleSessionEnd` 只关闭串流，没有调用 Sunshine 的取消配对接口；局域网接口监听在服务启动时无条件开启。

## 修复
转发的启停统一由 `reconcileForwarding` 按被控开关与 tailnet 登录状态判定，开关变化时重新判定；局域网接口的监听与局域网转发共用同一判定；连接码与固定密码会话结束后取消该控制端的配对，同账号会话保留配对，控制端每次连接码直连前清除已配对标记；Sunshine 启动不取消已有配对。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-LAN-001 | 开关开启并启动服务，再通过本地接口关闭、重新开启被控开关 | 局域网转发始终不关闭 | 关闭时停止局域网转发，重新开启后恢复 | TestLANForwardingFollowsRemoteControlSwitch |
| RG-LAN-002 | 被控开关文件为关闭，服务启动且 tailnet 为 Running 并有 IPv4 | 局域网转发已启动 | 局域网与 tailnet 转发都不启动 | TestForwardingIsNotStartedWhenRemoteControlIsDisabledAtStartup |
| RG-LAN-003 | tailnet 转发已启动后关闭被控开关 | tailnet 转发不关闭 | tailnet 转发关闭 | TestTailnetForwardingStopsWhenRemoteControlIsDisabled |
| RG-LAN-004 | `IsLANForwardingEnabled` 为 false，tailnet 要求登录 | 不启动局域网转发 | 启动局域网转发 | TestLANForwardingStartsWithoutLoginEvenWhenLANSettingIsOff |
| RG-LAN-005 | 同上设置，随后 tailnet 登录进入 Running | 无 | 关闭局域网转发 | TestLANForwardingStopsAfterLoginWhenLANSettingIsOff |
| RG-LAN-006 | Sunshine 里有其他已配对客户端，连接码会话提交 PIN 新增配对后经 EndSession 结束 | 不取消任何配对 | 只取消本次新增的配对 | TestCodeSessionEndUnpairsOnlyPairingCreatedBySession |
| RG-LAN-007 | 提交 PIN 前查询已配对客户端失败，会话结束 | 无 | 记录告警，串流仍已关闭，不取消配对 | TestCodeSessionEndKeepsRunningWhenListingPairedClientsFails |
| RG-LAN-008 | 服务启动 Sunshine，同账号设备已配对 | 启动时取消全部配对，控制端仍报告已配对并跳过 PIN，之后每次连接被拒 | 不取消任何配对 | TestSunshineStartKeepsExistingPairings |
| RG-LAN-009 | 同账号会话经 EndSession 结束 | 取消配对，控制端仍报告已配对并跳过 PIN，第二次连接失败 | 保留配对，只关闭串流 | TestSameAccountSessionEndKeepsPairing |
| RG-LAN-010 | 控制端连接码直连、配对、结束连接后再次连接码直连 | 第二次返回 is_paired=true 且无 PIN | 返回 is_paired=false 并带 PIN，重新配对 | TestConnectByCodeRequiresPairingAgainAfterPreviousSession |
| RG-LAN-011 | 标记会话为结束取消配对，会话结束或标记未知会话 | 无此标记 | 结束处理收到标记；未知会话返回 false | TestMarkPairingRevocableIsPassedToEndHandler、TestMarkPairingRevocableRejectsUnknownSession |
| RG-LAN-012 | 通过本地接口关闭、重新开启被控开关 | 局域网接口始终监听 | 关闭时停止监听，开启后恢复 | TestLANAPIFollowsRemoteControlSwitch |
| RG-LAN-013 | 被控开关文件为关闭时启动服务 | 局域网接口已监听 | 不监听 | TestLANAPIIsNotListeningWhenRemoteControlIsDisabledAtStartup |
| RG-LAN-014 | 已登录且 `IsLANForwardingEnabled` 为 false | 局域网接口已监听 | 不监听 | TestLANAPIIsNotListeningAfterLoginWhenLANSettingIsOff |
| RG-LAN-015 | 未登录且设置关闭，随后登录 | 始终监听 | 未登录时监听，登录后停止 | TestLANAPIListensWithoutLoginAndStopsAfterLoginWhenLANSettingIsOff |
| RG-LAN-016 | 临时码或固定密码会话里 SubmitPairingPin 带与会话不同的 client_name | 以请求里的名称配对，会话结束按会话名找不到该配对，配对残留 | 配对名强制为会话 ClientName，会话结束可取消 | TestSubmitPairingPinForcesSessionClientNameForCredentialSession |
| RG-LAN-017 | 同账号会话里 SubmitPairingPin 带不同 client_name | 以请求名称配对 | 保持请求名称，行为不变 | TestSubmitPairingPinKeepsRequestedClientNameForSameAccountSession |
| RG-LAN-018 | Sunshine 里已有同账号设备 Office Mac，连接码会话以 ClientName=Office Mac 提交 PIN 新增配对后结束 | 按名称取消，同账号设备的配对一并被取消，该设备下次连接被 Sunshine 拒绝 | 只取消本次新增的 UUID，同账号设备保持配对 | TestCodeSessionEndKeepsSameNameDevicePairedBefore |
| RG-LAN-019 | 同上但会话没有提交过 PIN 就结束 | 同名的同账号设备被取消配对 | 不取消任何配对 | TestCodeSessionEndWithoutSubmittedPinKeepsSameNameDevicePaired |
| RG-LAN-020 | 连接码直连时被控端不可达，ConnectDevice 返回 Unavailable 加 PEER_OFFLINE | 文案为 192.168.1.41 已离线，不符合 PRD 3.5 | 文案为连接不到 192.168.1.41。请确认对方电脑已打开 DeskLink，并且两台电脑在同一局域网；同账号设备连接的离线文案不变 | TestConnectByCodeUsesPRDMessageWhenPeerUnreachable、TestConnectByCodeKeepsOtherFailureMessages、TestConnectDeviceKeepsOfflineMessageForSameAccountDevice、TestConnectByCodePeerUnreachableEmitsPRDMessage（作废，2026-12-12：桌面端改为按设备 ID 连接，按 IP 不可达文案随之删除；查不到设备与离线分别提示，见 TestConnectByDeviceCodeMapsResolveFailures、TestConnectByDeviceCodeEmitsDistinctResolveReasons） |
| RG-LAN-021 | 连接码会话 A 提交 PIN 新增配对后，同一设备重连替换为会话 B，B 结束 | 替换不触发结束处理，A 新增的配对永久留在 Sunshine，控制端可绕过 RequestSession 直连 | A 新增的配对并入 B，B 结束时取消，同名的已有配对保留 | TestReplacedCodeSessionPairingIsRevokedWhenReplacementEnds、TestReplacedCodeSessionPairingIsRevokedTogetherWithReplacementPairing、TestReplacedCodeSessionWithoutPinLeavesNoPairingToRevoke、TestReplaceHandlerReceivesReplacedAndOpenedSession、TestReplaceHandlerNotCalledWhenOpenIsRejected |
| RG-LAN-022 | 连接码会话提交 PIN 新增配对后服务停止或崩溃，再次启动 | 配对只在内存记录，永久留在 Sunshine | 新增 UUID 写入 revocable-pairings.json；正常停止时结束会话并取消；取消失败的记录在下次启动取消；同账号配对与同名已有配对不受影响；同账号会话的配对不写入记录 | TestCodeSessionPairingIsRecordedAfterPinSubmission、TestSameAccountSessionPairingIsNotRecorded、TestStopServiceDuringCodeSessionRevokesItsPairing、TestRestartRevokesPairingLeftByFailedRevocation、TestStartRevokesRecordedPairingsBeforeServing、TestStartKeepsRecordWhenRevocationFails |
| RG-LAN-023 | revocable-pairings.json 损坏 | 无此记录 | 记录错误日志并备份为 .corrupt，不取消任何配对，从空记录继续；记录读写原子、权限 0600 | TestStartWithCorruptRecordKeepsAllPairings、TestRevocablePairingStoreBacksUpCorruptFile、TestRevocablePairingStorePersistsAcrossReload、TestRevocablePairingStoreWithoutPathKeepsMemoryOnly |

测试代码：`apps/host-service/internal/daemon/hoststream_policy_test.go`、`apps/host-service/internal/session/manager_test.go`、`apps/host-service/internal/daemon/hoststream_test.go`、`apps/host-service/internal/daemon/revocable_pairings_test.go`、`apps/host-service/internal/connection/direct_test.go`、`apps/host-service/internal/session/manager_test.go`、`apps/host-service/internal/remoteapi/session_service_test.go`、`apps/desktop/internal/connector/connector_test.go`、`apps/desktop/internal/deskservice/connect_test.go`。
