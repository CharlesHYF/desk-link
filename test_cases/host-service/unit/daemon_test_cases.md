# desk-link 后台服务单元测试用例
> 测试代码：`apps/host-service/internal/daemon/daemon_test.go`
> 执行命令：`cd apps/host-service && go test ./... -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| HS-001 | P0 | 取消 ctx 后服务退出 | - | 启动 Run 后取消 ctx | 2 秒内返回 nil，日志含"desk-link 服务已启动"与"desk-link 服务已停止" | 与预计一致 | Pass | - |
