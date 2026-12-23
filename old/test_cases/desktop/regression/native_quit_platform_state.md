# 原生退出状态的平台回归

本次修复将 macOS AppleEvent 等待标记保留在各自的 macOS 退出实例中。`make ci-local` 在原 Windows 交叉构建和全模块 `go vet` 检查后，用现有规则检查 Windows amd64 的完整桌面入口包。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| QUIT-PLATFORM-01 | P0 | Windows 目标静态检查 | 已构建对应提交的桌面前端资源 | 用 Windows amd64 执行 `golangci-lint run ./apps/desktop/cmd/desklink`，并以 ARM64 复验同一包 | 作业通过，AppleEvent 标记不进入 Windows 构建 | 两个架构在旧提交均报告同一字段 `unused`；修复后目标目录检查通过 | Pass | `GOOS=windows`、`CGO_ENABLED=0` |
| QUIT-PLATFORM-02 | P0 | macOS 原生退出回归 | 当前主机为 macOS ARM64 | 执行桌面入口静态检查及 `go test -count=1 ./cmd/desklink ./internal/presence` | 原生退出和桌面协调用例通过 | 静态检查零问题，两个 Go 包测试通过 | Pass | 保留现有 Wails 绑定、关闭保留和重试断言 |
| QUIT-PLATFORM-03 | P1 | Windows 注销回归的交叉编译 | 已构建对应提交的桌面前端资源 | `GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go test -c ./cmd/desklink` | Windows 注销取消的现有测试可以编译 | Windows 测试二进制生成成功 | Pass | 交叉编译检查 |
