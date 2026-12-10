# 主动断开后不再自动重连回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 被控端结束会话后控制端又重新启动 Moonlight | 控制端串流非主屏，被控端点击"断开" | 被控端结束会话后 `GetHostInfo` 改报主屏，`streaming.Service.checkSessionExit` 只对比显示器编号，没有核验会话仍有效，误判为被控端切换显示器并触发重连 |
| R-02 | 控制端点击断开时，正在进行的退出检查迟到返回"已切换"，仍可能启动新的 Moonlight | 退出检查进行中调用 `Stop` | `Stop` 只取消生命周期 ctx，`isEnded` 要等 `stopProcess` 才置位；`reconnectAfterExit` 与 `beginRestream` 只检查 `isEnded`，`moonlight.Launcher.Stream` 在 ctx 已取消时仍先启动进程 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| SR-01 | 被控端已结束会话且改报主屏，会话登记的是另一块显示器 | `checkSessionExit` 返回不切换，Moonlight 不重启 | `apps/desktop/internal/streaming/service_test.go` 的 `TestCheckSessionExitDoesNotReconnectAfterHostEndedSession` |
| SR-02 | `GetPeerHostInfo` 带 `require_active_session`，设备没有连接 | 返回 `FailedPrecondition` | `apps/host-service/internal/connection/peer_hostinfo_test.go` 的 `TestGetPeerHostInfoRequiringSessionFailsWithoutConnection` |
| SR-03 | 带 `require_active_session`，心跳返回 `Unauthenticated` | 返回 `FailedPrecondition` 并释放连接 | `TestGetPeerHostInfoRequiringSessionReportsHostEndedSession` |
| SR-04 | 带 `require_active_session`，会话仍有效 | 正常返回快照 | `TestGetPeerHostInfoRequiringSessionReturnsSnapshotWhileSessionAlive` |
| SR-05 | 退出检查进行中 `Stop`，检查随后返回"已切换显示器" | 不再启动 Moonlight，`EndConnection` 只调用 1 次 | `apps/desktop/internal/connector/connector_test.go` 的 `TestLateExitCheckResultAfterStopStartsNoMoonlight` |
| SR-06 | 生命周期 ctx 已取消后切换画质 | 返回 `ErrConnectionStopped`，不启动 Moonlight | `TestRestreamAfterStopRequestedStartsNoMoonlight` |
| SR-07 | `Launcher.Stream` 收到已取消的 ctx | 返回 `context.Canceled`，不启动进程 | `apps/desktop/internal/moonlight/process_test.go` 的 `TestStreamDoesNotLaunchWhenContextAlreadyCanceled` |

## 复现测试先失败的记录
- SR-01 在修复前失败：退出检查返回已切换。
- SR-02、SR-03 在修复前失败：代理不认识核验字段，直接返回快照。
- SR-05、SR-06 在修复前失败：`StreamWithArgs` 被调用 2 次。
- SR-07 在修复前通过：旧实现启动进程后在观察期内因 ctx 已取消而关闭进程，测试只能证明修复后不启动；该用例作为防回退保护。

## 未验证
- 双端实机：被控端点击断开、控制端点击断开、被控端拔主屏三种场景需由负责人在 macOS 与 Windows 上实测。
