# 界面连接未接入画质参数与会话登记回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 在桌面界面发起连接时，画质档位与显示器没有生效，Moonlight 按默认参数串流 | 在设备页保存高清档与 display-2 后点击连接，查看 ConnectDevice 请求与 Moonlight 启动参数 | `deskservice/connect.go` 的 `runConnect` 仍按原签名调用 `Connect`，没有传 `connector.WithQuality`，只有命令行 `cmd/desklink-connect` 传了 |
| R-02 | 界面会话中切换显示器不通知被控端，恢复原档位总是提示没有会话 | 界面连接成功后调用 `SwitchDisplay`、`RestorePreset` | 会话登记只在 `RelayMonitor.Watch` 内调用，界面连接流程没有启动 Watch，`SessionRegistry` 里没有界面会话，`SwitchDisplay` 判定没有会话而不调用 `SwitchPeerDisplay` |
| R-03 | 界面会话不监视链路，直连变中继时不降档 | 界面连接成功后链路改为中继 | 同 R-02，没有启动 Watch |

## 修复方式
- 在 `deskservice` 定义 `SessionQuality` 接口与 `ConnectQuality` 结构，由 `streaming.Service` 实现，`cmd/desklink/main.go` 经 `Options.Quality` 注入，避免 `deskservice` 反向 import `streaming` 造成循环依赖。
- `runConnect` 在 `Quality` 非空时先构建画质计划并传 `WithQuality`，连接成功后在后台启动 `WatchSession`，Moonlight 退出后先取消并等待它返回，再推送 `desk:session-ended`。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| W-01 | 假 SessionQuality 返回流畅档与 display-2，调用 `ConnectDevice` | 请求的 displayId 为 display-2、qualityPreset 为 SMOOTH，Moonlight 收到 `quality.BuildMoonlightArgs(selection)` 的参数 | `TestConnectDeviceAppliesQualityArgs`（`deskservice/connect_test.go`） |
| W-02 | 连接成功后 Moonlight 退出 | WatchSession 收到连接得到的 ActiveConnection 与 plan；退出后 watch ctx 已取消，且 session-ended 推送前 WatchSession 已返回 | `TestConnectDeviceStartsSessionWatch`（`deskservice/connect_test.go`） |
| W-03 | BuildConnectQuality 返回错误 | 连接仍成功，不传画质参数，WatchSession 仍以零值 plan 启动 | `TestConnectDeviceQualityBuildFailureStillConnects`（`deskservice/connect_test.go`） |
| W-04 | WatchSession 运行期间调用 `SwitchDisplay` | 调用 `SwitchPeerDisplay` 一次；ctx 取消后会话登记删除，再次切换不调用 `SwitchPeerDisplay` | `TestWatchSessionEnablesSwitchDisplayAndRemovesAfterCancel`（`streaming/service_test.go`） |
| W-05 | 保存自定义设置后构建连接画质 | Requested 为保存的自定义选择 | `TestBuildConnectQualityReturnsSavedCustomSelection`（`streaming/service_test.go`） |
| W-06 | 链路为 RELAY 时构建连接画质 | Selection.Preset 为 smooth、IsRelay 为 true、Requested 保留 hd | `TestBuildConnectQualityUsesRelaySmoothAndKeepsRequested`（`streaming/service_test.go`） |
| W-07 | 中继发起的会话登记后调用 `RestorePreset` | 能找到会话，返回 ErrStillRelay 而不是 ErrNoActiveSession | `TestWatchSessionMarksRelayDowngradeSoRestorePresetWorks`（`streaming/service_test.go`） |
| W-08 | `Options.Quality` 为空 | 既有连接用例断言不变且全部通过 | 既有 `deskservice/connect_test.go` 用例 |
| W-09 | 内存或已保存的显示器为 virtual-privacy 时构建连接画质 | plan.DisplayID 为空、IsPrivacyMode 为 true，连接请求不携带虚拟显示器编号 | `TestBuildConnectQualityConvertsVirtualDisplayToPrivacyMode`、`TestBuildConnectQualityConvertsSavedVirtualDisplayToPrivacyMode`（`streaming/service_test.go`） |

## 复现测试先失败的记录
- W-01 在修复前失败：请求 displayId 实际为空串、qualityPreset 实际为 0（未指定），`StreamWithArgs` 收到的参数为空，且走了无参数串流。
- W-02 在修复前超时：WatchSession 从未被调用，测试等待 watch 启动信号一直阻塞。
- W-03 在修复前同样超时：WatchSession 从未被调用。
- W-04 至 W-07 依赖新增的 `WatchSession` 与 `BuildConnectQuality`，修复前无法编译；既有 `TestSwitchDisplayOnlyRemembersWithoutSession` 证明没有登记会话时不会调用 `SwitchPeerDisplay`。
- W-09 在修复前失败：plan.DisplayID 实际为 virtual-privacy，被控端找不到该显示器会拒绝连接。
