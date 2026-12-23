# desk-link Windows 服务运行方式单元测试用例
> 测试代码：`apps/host-service/internal/winservice/winservice_windows_test.go`
> 执行命令：在 Windows 上 `cd apps/host-service && go test ./internal/winservice -v`；其他平台的编译检查：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...`
> 说明：测试文件只在 Windows 上编译，用模拟的 ChangeRequest 通道驱动服务处理器，不需要真实 SCM。macOS 上没有实跑，实际结果列写明未验证。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WSV-001 | P0 | 收到 Stop 或 Shutdown 后取消 ctx 并报告 stopped | Windows | 先后发送 Stop 与 Shutdown 请求 | 依次上报 start-pending、running(接受 Stop 与 Shutdown)、stop-pending(等待提示 30 秒)、stopped；run 看到 ctx 已取消并在 stopped 之前返回；Execute 退出码为 0 | 未验证（未在 Windows 实跑） | 未验证 | TestExecuteCancelsContextAndReportsStoppedOnStop |
| WSV-002 | P0 | 等待 run 返回后才报告 stopped | Windows | run 在 ctx 取消后阻塞，发送 Stop | stop-pending 之后 100 ms 内没有新状态，run 放行后才上报 stopped | 未验证（未在 Windows 实跑） | 未验证 | 对应"再报告 stopped" |
| WSV-003 | P1 | Interrogate 回报当前状态 | Windows | 发送带 CurrentStatus 的 Interrogate | 上报与 CurrentStatus 相同的状态 | 未验证（未在 Windows 实跑） | 未验证 | - |
| WSV-004 | P1 | run 返回错误时以失败退出码退出 | Windows | run 立即返回错误 | Execute 返回退出码 1，不上报 stopped | 未验证（未在 Windows 实跑） | 未验证 | 异常 |
| WSV-005 | P0 | 非服务方式启动时前台执行 | Windows，测试进程不是服务 | 调用 Run | 直接调用 run，ctx 未取消，返回 run 的错误 | 未验证（未在 Windows 实跑） | 未验证 | 前台运行行为不变 |
