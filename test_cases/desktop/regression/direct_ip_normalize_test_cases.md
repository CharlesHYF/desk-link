# IP 直连地址规范化回归用例
> 创建日期：2026-12-07

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 输入 `2001:DB8::1`、`2001:db8:0:0:0:0:0:1`、`::ffff:192.168.1.41`、带首尾空白的地址 | ConnectDevice 的 `device_id` 与 `peer_address`、PairDevice、`active.DeviceID()` 都是规范形式(小写、IPv6 压缩、IPv4 映射还原) |
| R-02 | IPv6 输入后配对失败 | PairDevice、EndConnection、ForgetPairing 收到的 deviceID 都是规范形式，服务端能结束远端会话并关闭回环转发 |
| R-03 | 输入无法解析为 IP | 原样发送，服务端返回参数错误，EndConnection 使用原输入 |
| R-04 | 界面事件的 deviceId | 仍为用户输入的原文，前端按输入匹配进度事件 |

测试代码：`apps/desktop/internal/connector/connector_test.go`，对应 `TestConnectByCodeNormalizesAddressForAllLaterCalls`、`TestConnectByCodeAbortUsesNormalizedAddressWhenPairingFails`、`TestConnectByCodeKeepsTypedAddressWhenNotParsable`。（作废，2026-12-12：桌面端不再按 IP 直连，改为按设备 ID 连接，规范化改为去掉设备 ID 中的空格，对应 `TestConnectByDeviceCodeSendsNormalizedDeviceCodeAndCredential`、`TestConnectByDeviceCodeAbortUsesNormalizedDeviceCodeWhenPairingFails`，见 docs/modules/host-service/connect-code.md）
