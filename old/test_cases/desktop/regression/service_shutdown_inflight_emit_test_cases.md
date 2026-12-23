# ServiceShutdown 返回后仍推送事件回归用例
> 创建日期：2026-12-13
> 修改日期：2026-12-13

## 问题
GitHub CI（main 运行 49094290843，ubuntu "测试" 作业）中 `apps/desktop/internal/deskservice` 的 `TestServiceShutdownDuringBackoffDoesNotEmit` 偶发失败：`ServiceShutdown` 返回时记录的事件数为 5，等待 50 毫秒后变成 6（`watch_test.go:227: expected: 5 actual: 6`）。

## 根因
产品代码的竞态，不只是测试问题。`emit` 先在 `service.mutex` 下读取 `isClosed`，解锁后才调用 `emitter.Emit`（`apps/desktop/internal/deskservice/service.go` 中的 `emit`）。后台任务读到 `isClosed=false` 后、调用 `Emit` 前，`beginShutdown` 可以把 `isClosed` 置为 true 并让 `ServiceShutdown` 返回（`watch.go` 中的 `beginShutdown`），这条事件随后仍会推送到界面，违反"`ServiceShutdown` 返回后不再推送任何事件"的约定。

该用例里节点状态流一直连不上，确认请求订阅循环每次失败后都会调用 `publishConnectRequests(nil)` 推送一次 `desk:connect-requests`（`connect_request_watch.go` 中的 `runConnectRequestWatch`），退避等待在测试里只有 1 毫秒，推送非常密集，最可能是这类事件落在检查与推送之间；CI 日志没有记录第 6 条事件的名称，无法确认。这个窗口与具体由哪个后台任务推送无关，节点状态、服务状态、剪贴板、传输进度等经由 `emit` 的事件都会受影响。

## 修复
`DeskService` 增加读写锁 `emitMutex`：`emit` 持读锁完成"检查 isClosed 加推送"，`beginShutdown` 持写锁把 `isClosed` 置为 true。关闭因此会等进行中的推送结束才返回，返回后的推送都会看到 `isClosed=true` 而跳过。Wails v3.1.0 的 `EventManager.Emit` 只把事件放进队列（`internal/mailbox` 的 `Send` 不阻塞），不需要主线程，`ServiceShutdown` 在主线程上等读锁释放不会死锁。

## 复现方法
- 稳定复现：`TestServiceShutdownWaitsForInFlightEmit` 用替身推送器在第一次推送节点状态时停住，此时调用 `ServiceShutdown`，再放行推送，比较 `ServiceShutdown` 返回时与推送结束后的事件数。
- 原用例统计复现：本机没有复现事件数断言（`watch_test.go:227`）的失败。修复前在 macOS 上加打印事件明细后跑 18000 次（`-count=1000 -cpu 1,2,4` 跑 6 轮，同时有其他测试占用 CPU），失败 13 次，全部是下一行重连次数断言（`expected: 4 actual: 5`），没有一次打印事件明细，见下方遗留问题。

修复前 `TestServiceShutdownWaitsForInFlightEmit` 的失败输出（`go test ./internal/deskservice/ -run TestServiceShutdownWaitsForInFlightEmit -count=20` 20 次全部失败）：

```text
--- FAIL: TestServiceShutdownWaitsForInFlightEmit (0.00s)
    watch_test.go:326:
        	Error:      	Not equal:
        	            	expected: 0
        	            	actual  : 1
        	Test:       	TestServiceShutdownWaitsForInFlightEmit
        	Messages:   	ServiceShutdown 返回后不再推送事件
```

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-SHUTDOWN-EMIT-001 | 节点状态事件推送进行中调用 `ServiceShutdown`，之后放行推送 | `ServiceShutdown` 立即返回，返回后多出 1 条事件，20 次全部失败 | `ServiceShutdown` 等推送结束才返回，返回后事件数不变，`-race -count=200` 全部通过 | TestServiceShutdownWaitsForInFlightEmit |
| RG-SHUTDOWN-EMIT-002 | 节点状态流持续失败、确认请求订阅密集推送时调用 `ServiceShutdown`，等待 50 毫秒后比较事件数 | CI 上偶发多出 1 条事件 | 修复后事件数断言没有再失败；重连次数断言仍偶发失败，见遗留问题 | TestServiceShutdownDuringBackoffDoesNotEmit |

## 遗留问题
`TestServiceShutdownDuringBackoffDoesNotEmit` 的第二条断言（重连次数不变）另有一个竞态，本次没有修复：`ServiceShutdown` 按设计不等待后台任务退出，监视循环在退避等待返回 true 之后、关闭取消 ctx 之前已决定重连，`ServiceShutdown` 返回后仍会用已取消的 ctx 调用一次 `WatchNodeState`，假客户端把这次调用计入次数。修复前后都能复现（修复后约每 3000 次 1 次）。真实客户端收到已取消的 ctx 会立即返回错误，不会建立连接。消除它需要让 `ServiceShutdown` 等待监视循环退出，或调整这条断言的取样时机，两者都超出本次范围，待负责人决定。

测试代码：`apps/desktop/internal/deskservice/watch_test.go`。
