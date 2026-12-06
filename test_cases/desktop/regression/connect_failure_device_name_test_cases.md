# 连接失败文案使用设备名回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 连接对端离线、关闭被控、账号不一致、正被控、缺权限的设备时，界面显示 `nXXXXCNTRL 已离线` 而不是 `{设备名} 已离线` | 在设备列表点击连接一台离线的真实设备 | `connector.Connect` 在 `ConnectDevice` 失败时调用 `abort(ctx, deviceID, deviceID, ...)`，把 Tailscale StableNodeID 当作设备名传给 `BuildFailureMessage`；`DeskService` 创建启动器失败与未知错误两处也传 `deviceID` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | `ConnectDevice(testDeviceID, "家里 NUC")`，服务端返回 PEER_OFFLINE | 事件 message 为 `家里 NUC 已离线`，deviceName 为 `家里 NUC` | `TestConnectDevicePeerOfflineMessageText`（`deskservice/connect_test.go`） |
| C-02 | 同上，覆盖五种第一步失败原因与配对超时、未指定原因 | message 等于 `BuildFailureMessage(reason, 设备名, busyClient)`，不含设备 ID，事件带 deviceName | `TestConnectDeviceMapsConnectErrors`（`deskservice/connect_test.go`） |
| C-03 | 连接过程中出现未知错误 | message 以设备名开头 | `TestConnectDeviceUnexpectedErrorUsesUnknownReason`（`deskservice/connect_test.go`） |
| C-04 | 创建 Moonlight 启动器失败 | message 与 deviceName 使用传入的设备名 | `TestConnectDeviceRunnerCreationFailureEmitsLaunchFailed`（`deskservice/connect_test.go`） |
| C-05 | `ConnectDevice(testDeviceID, "")` | 失败文案退回设备 ID，如 `node-b 已离线` | `TestConnectDeviceEmptyDeviceNameFallsBackToDeviceID`（`deskservice/connect_test.go`） |
| C-06 | `Connect` 传入设备名，`ConnectDevice` 失败 | `ConnectError.Message` 使用该设备名，清理会话仍用设备 ID | `TestConnectFailureMessageUsesRequestedDeviceName`（`connector/connector_test.go`） |
| C-07 | `Connect` 传入空设备名，`ConnectDevice` 失败 | `ConnectError.Message` 使用设备 ID | `TestConnectFailureMessageFallsBackToDeviceIDWhenNameEmpty`（`connector/connector_test.go`） |
| C-08 | 成功响应带 DeviceName | `ActiveConnection.DeviceName()` 取响应值 | `TestConnectActiveConnectionPrefersResponseDeviceName`（`connector/connector_test.go`） |
| C-09 | 成功响应不带 DeviceName | `ActiveConnection.DeviceName()` 取传入的设备名 | `TestConnectActiveConnectionFallsBackToRequestedDeviceName`（`connector/connector_test.go`） |
| C-10 | 数据源 `connectDevice({deviceId, deviceName})` | 以 `ConnectDevice`、deviceId、deviceName 三个位置参数调用后台方法 | `tests/services/desk.test.ts` |
| C-11 | store `connectDevice("office-pc")`，设备列表含该设备 | 传给数据源的请求含列表中的设备名；列表中没有时 deviceName 为设备 ID | `tests/store/desk.test.ts` |

## 复现测试先失败的记录
- C-01 在修复前失败：实际 message 为 `node-b 已离线`，期望 `家里 NUC 已离线`；C-02 七个子用例全部失败，message 以设备 ID 开头且 deviceName 为空。
- C-06 在修复前失败：实际 `node-b 已离线`，期望 `家里 NUC 已离线`；C-09 在修复前失败：实际 `node-b`，期望 `家里 NUC`。
- C-10、C-11 在修复前失败：`expected "spy" to be called with arguments`，请求不含 deviceName。
- C-05、C-07、C-08 在修复前已通过，作为防回退用例保留。
