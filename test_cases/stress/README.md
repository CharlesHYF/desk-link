# 压测说明
压测：不适用。本次只建立工程结构与交付闸门：desk-link 服务还没有对外接口、写操作或批量导入导出，ConnectRPC 只有接口定义没有实现。后续实现 HostInfoService 等对外接口时，按 charles-coding 测试规范在本目录补 k6 脚本与 `report.md`。

## Windows 安装器
压测：不适用。安装器是本地一次性执行的安装与卸载流程，没有对外 HTTP 或 RPC 接口，也没有批量导入导出；`InstallerService` 只经 Wails 绑定给同进程的界面调用，同一时刻只允许一个任务，重复调用直接返回 `ErrBusy`，不存在并发吞吐场景。安装与卸载的正确性由 `test_cases/installer/unit/` 的单元用例覆盖。
