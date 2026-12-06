# 压测说明
压测：不适用。本次只建立工程结构与交付闸门：desk-link 服务还没有对外接口、写操作或批量导入导出，ConnectRPC 只有接口定义没有实现。后续实现 HostInfoService 等对外接口时，按 charles-coding 测试规范在本目录补 k6 脚本与 `report.md`。

端口转发（`packages/core/ports`）是 tailnet 与本机之间的 TCP 与 UDP 透明转发，不是 HTTP 或 RPC 接口，也没有写操作与批量导入导出，压测：不适用。附加延迟由 `forward_latency_test.go` 的中位数对比测试与 `BenchmarkForwardTCPRoundTrip` 覆盖。

macOS 部署（`packages/core/macdeploy`）只生成 plist、读写本机小文件并调用 launchctl，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。

macOS 部署与权限服务（`apps/desktop/internal/setup`）是桌面进程内的 Wails 本机绑定，调用 osascript、open 与系统权限接口，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。
应用包删除监视（`apps/host-service/internal/appwatch`）与卸载清理执行器（`apps/host-service/internal/cleanup`）是后台服务内部的文件监视与一次性清理流程，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。

部署子命令（`apps/host-service/internal/deploy` 的 install、pause-watch、resume-watch）与后台服务内的应用包删除监视接入，是本机管理员命令与进程内监视，不是对外接口，也没有批量导入导出，压测：不适用。
