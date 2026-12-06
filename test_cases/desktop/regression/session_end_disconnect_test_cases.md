# 串流页断开与会话结束回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Moonlight 退出、会话结束后串流页提示"已重新连接"并继续显示模拟统计 | 在串流页收到 `desk:session-ended` | `handleSessionEnded` 只让 `prototypeState.connectionLostNonce` 加 1，串流页对它的处理是原型遗留的模拟重连，2.6 秒后 `toast.success('已重新连接')` |
| R-02 | 点击"断开"后再次连接提示"已有连接正在进行" | 在串流页点击"断开"或"放弃并断开"，立即重新连接同一设备 | `disconnect()` 只弹提示并跳转，没有调用 `endConnection`，Moonlight 会话继续运行，连接占用要等 `runConnect` 中 `active.Wait()` 返回才释放 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| S-01 | 串流页收到当前设备的会话结束，原因为空，推进假定时器超过原重连时间 | 不出现任何 `toast.success`，`toast.info('与 Peer 的连接已断开')` 一次，路由为 `/devices` | `tests/views/stream.test.ts` |
| S-02 | 同上，原因为"对端退出了 Moonlight" | `toast.error('与 Peer 的连接已断开：对端退出了 Moonlight')` 一次，不出现 `toast.success`，路由为 `/devices` | `tests/views/stream.test.ts` |
| S-03 | 收到其他设备的会话结束 | 不提示，路由留在串流页 | `tests/views/stream.test.ts` |
| S-04 | 点击"断开" | 数据源 `endConnection` 调用一次，关闭防窥，`toast.info('已断开与 Peer 的连接')` 一次，路由为 `/devices` | `tests/views/stream.test.ts` |
| S-05 | `endConnection` 执行期间收到会话结束 | 只出现一次断开提示，没有"连接已断开"提示 | `tests/views/stream.test.ts` |
| S-06 | 点击"放弃并断开"（重连覆盖层） | 与 S-04 相同 | `tests/views/stream.test.ts` |
| S-07 | `endConnection` 抛错 | `toast.error` 含失败原因，没有断开提示，防窥保持，路由留在串流页 | `tests/views/stream.test.ts` |
| S-08 | 断开失败后又收到会话结束 | 仍提示"与 Peer 的连接已断开"并跳转 `/devices` | `tests/views/stream.test.ts` |
| S-09 | store 收到 `session-ended` | `connect.status` 为 `idle`，`sessionEnded` 的 `nonce` 加 1 并记录设备编号与原因，`prototypeState` 不再有 `connectionLostNonce` | `tests/store/desk.test.ts` |
| S-10 | store 连续收到两次 `session-ended` | `sessionEnded.nonce` 加 2，原因取最后一次 | `tests/store/desk.test.ts` |

## 与既有用例的关系
- S-09 取代 `test_cases/desktop/unit/desk_data_test_cases.md` 的 DD-032："connectionLostNonce 加 1"的预期作废，对应测试已改为断言 `sessionEnded`。

## 复现测试先失败的记录
- S-01、S-02 在修复前失败：`expected "spy" to not be called with arguments: [ '已重新连接' ]`，`toast.success` calls 为 `[["已重新连接"]]`。
- S-04、S-06、S-07 在修复前失败：`expected "spy" to be called 1 times, but got 0 times`，`endConnection` 从未被界面调用。
- S-08 在修复前失败：`expected "spy" to be called with arguments: [ '与 Peer 的连接已断开' ]`。
- S-09、S-10 在修复前失败：`deskStatus.sessionEnded` 不存在。
- S-03、S-05 在修复前已通过，作为防回退用例保留。
