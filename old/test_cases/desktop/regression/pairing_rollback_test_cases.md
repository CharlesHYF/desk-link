# 配对失败回滚 is_paired 回归用例
> 创建日期：2026-12-05

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | PairDevice 成功，Moonlight Pair 返回 `ErrPairFailed` | `ForgetPairing` 调用 1 次且 deviceID 为 node-b，`EndConnection` 调用 1 次，不启动串流 |
| R-02 | 配对阶段调用方取消 ctx | `ForgetPairing` 仍调用 1 次且收到的 ctx 未取消，`EndConnection` 调用 1 次，返回包装了 `context.Canceled` 的错误 |
| R-03 | Moonlight 配对失败且 `ForgetPairing` 返回错误 | `Connect` 返回的 `ConnectError` 仍为 `StagePairing` 与 `ReasonPairingFailed`，错误文案不含回滚错误 |
| R-04 | 服务端返回 `is_paired=true`，跳过配对 | `ForgetPairing` 调用 0 次 |
| R-05 | 配对成功后 `Stream` 失败 | `ForgetPairing` 调用 0 次，`EndConnection` 调用 1 次 |
| R-06 | PairDevice 成功后 Moonlight Pair 失败的既有用例 | 保留，并增加 `ForgetPairing` 调用 1 次的断言 |

测试代码：`apps/desktop/internal/connector/connector_test.go`，对应 `TestConnectForgetsPairingWhenPairDeviceSucceedsButMoonlightPairFails`、`TestConnectForgetsPairingWhenContextCanceledDuringPairing`、`TestConnectKeepsPairingErrorWhenForgetPairingFails`、`TestConnectSkipsPairingWhenAlreadyPaired`、`TestConnectEndsConnectionWithoutRepairingWhenStreamFailsAfterPairing`、`TestConnectEndsConnectionWhenPairDeviceSucceedsButMoonlightPairFails`。
