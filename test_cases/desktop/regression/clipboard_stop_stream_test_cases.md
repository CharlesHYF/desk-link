# 剪贴板本地流阻塞桌面退出回归用例
> 创建日期：2026-12-09

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | macOS 与 Windows 明确退出时桌面卡死，窗口无响应、进程残留 | 会话空闲、剪贴板本地流停在 `Receive`，执行菜单、托盘或窗口关闭退出 | `apps/desktop/internal/clipboard/agent.go` 的 `serveStream` 阻塞在 `stream.Receive()`，请求端与响应端只在返回后的 defer `releaseStream` 里关闭；ConnectRPC 请求体是 `io.Pipe`，仅取消 ctx 不会唤醒 HTTP/2 响应读取，`Agent.Run` 的 `group.Wait` 与 `DeskService.ServiceShutdown` 的 `tasks.Wait` 永远等不到 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| RS-01 | 真实 H2C 流已收到会话状态，`Receive` 空闲，取消 ctx | `Run` 在 2 秒内返回，会话状态复位，不再持有流 | `apps/desktop/internal/clipboard/agent_stop_test.go` 的 `TestRunStopsWhenReceiveIsIdleOnRealStream` |
| RS-02 | 服务端不推送任何内容（初始状态之前），取消 ctx | `Run` 在 2 秒内返回 | 同文件 `TestRunStopsBeforeInitialStateOnRealStream` |
| RS-03 | 发送 1 MiB 文本，服务端不读取，发送卡在流控窗口，取消 ctx | `Run` 在 2 秒内返回 | 同文件 `TestRunStopsWhileSendingOnRealStream` |
| RS-04 | 第一条流被服务端结束，重连到第二条流后取消 ctx | `Run` 在 2 秒内返回，不再建立第三条流 | 同文件 `TestRunStopsAfterReconnectOnRealStream` |
| RS-05 | 服务端关闭后会话状态复位，再取消 ctx | `Run` 在 2 秒内返回 | 同文件 `TestRunStopsWhenServiceDisconnectsOnRealStream` |
| RS-06 | 连续两次取消，再对已取消的 ctx 调用 `Run` | 第一次 `Run` 返回；第二次 `Run` 立即返回且不建立新流 | 同文件 `TestRunStopsRepeatedlyOnRealStream` |
| RS-07 | 忽略 ctx 的假流，`Receive` 只在被关闭后返回，取消 ctx | `Run` 返回，请求端与响应端各只关闭一次（取消监听与退出清理并发） | 同文件 `TestRunClosesStreamEndsOnceWhenReceiveIgnoresContext` |
| RS-08 | 旧流因对端关闭正常退出后重连新流，再取消 ctx | 用实现 AfterFunc 方法的计数 Context 统计待触发监听数，新流在线时与单流在线时相同，Run 退出后为 0，没有遗留监听任务；去掉 `defer stopWatching()` 的变异会使待触发数多 1 而失败 | 同文件 `TestRunLeavesNoCancelWatcherAfterNormalExit` |
| RS-09 | Agent 已持有新流时旧流 `releaseStream` | 旧流被关闭，新流引用、会话状态与回环记录保持 | 同文件 `TestReleaseStreamKeepsNewerStream` |
| RS-10 | DeskService 启动后剪贴板流空闲，调用 `ServiceShutdown` | 2 秒内返回 | `apps/desktop/internal/deskservice/clipboard_shutdown_test.go` 的 `TestServiceShutdownReturnsWhileClipboardReceiveIsIdle` |

RS-01 至 RS-06、RS-10 使用 `localapi.NewH2CHTTPClient`、`localapi.NewTransferClient`、生成的 ConnectRPC `LocalTransferService` 与真实明文 HTTP/2 服务，Agent 为实际 `Agent.Run`，不使用忽略 ctx 的假流证明。

## 复现测试先失败的记录
修复前在 `apps/desktop` 执行 `go test -race -count=1 -run OnRealStream ./internal/clipboard/`，失败输出：

```text
--- FAIL: TestRunStopsWhenReceiveIsIdleOnRealStream (2.01s)
    agent_stop_test.go:236: 取消 2s 后 Agent.Run 仍未返回，Receive 或发送被真实 HTTP/2 流阻塞
--- FAIL: TestRunStopsWhileSendingOnRealStream (2.91s)
    agent_stop_test.go:278: 取消 2s 后 Agent.Run 仍未返回，Receive 或发送被真实 HTTP/2 流阻塞
--- FAIL: TestRunStopsAfterReconnectOnRealStream (3.01s)
    agent_stop_test.go:292: 取消 2s 后 Agent.Run 仍未返回，Receive 或发送被真实 HTTP/2 流阻塞
--- FAIL: TestRunStopsRepeatedlyOnRealStream (2.01s)
    agent_stop_test.go:321: 取消 2s 后 Agent.Run 仍未返回，Receive 或发送被真实 HTTP/2 流阻塞
FAIL	github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard	10.584s
```

- RS-02、RS-05 在修复前即通过：流尚未收到响应头或连接已断开时，取消 ctx 本身能使请求结束，作为不退化的保护用例。
- RS-10 在修复前 `ServiceShutdown` 阻塞，测试 2 秒超时后其清理又卡在 `httptest.Server blocked in Close ... in state active`，说明流始终未关闭。
- RS-07 至 RS-09 针对新增的关闭幂等与旧流保护，修复前没有对应实现。
