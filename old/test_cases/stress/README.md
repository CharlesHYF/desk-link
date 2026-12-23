# 压测说明
> 覆盖对象：desk-link 的 tailnet 接口（HostInfoService、SessionService、FileService 上传）与本地接口（LocalService 含连接记录、局域网连接开关、防窥模式开关与诊断导出，ConnectionService.GetPeerHostInfo）。其余应用与模块没有对外接口，不适用压测。

## 脚本与运行
| 文件 | 说明 |
| --- | --- |
| `remote_api.js` | k6 脚本，十六个并行场景，阈值写在脚本的 `options.thresholds`，由 k6 自动判定 |
| `remote_api.js` | k6 脚本，十四个并行场景，阈值写在脚本的 `options.thresholds`，由 k6 自动判定 |
| `file_upload.js` | k6 脚本，经 gRPC 协议明文 HTTP/2 调用 FileService 的 PrepareUpload 与 Upload，两个并行场景，阈值写在脚本里 |
| `run.sh` | 编译并启动压测服务（`apps/host-service/internal/daemon/stress_server_test.go`，走真实的 `startAPIServers` 接线），读取发现文件后运行 k6，结束清理 |

运行：`bash test_cases/stress/run.sh [remote_api|file_upload|all]`，默认 all，需要本机安装 k6。压测服务在设置了 `DESKLINK_STRESS_DIR` 时让连接记录落盘，并在其 `logs` 子目录写入固定大小的测试日志，供 ExportDiagnostics 场景导出。压测服务把 tailnet 接口监听在 `127.0.0.1:47980`，本地接口监听随机端口并写发现文件。

## 场景与阈值
| 场景 | 负载 | 阈值 |
| --- | --- | --- |
| host_info | GetHostInfo，恒定 200 请求每秒，20 秒 | p95 < 50 ms，失败率 < 1% |
| session_cycle | 1 个虚拟用户循环 RequestSession 加 EndSession（同一时刻只允许一个会话，不并发） | p95 < 50 ms，失败率 < 1% |
| local_status | 本地接口 GetLocalStatus（带令牌），恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| peer_host_info | 本地接口 ConnectionService.GetPeerHostInfo，每轮一次对端不存在（期望 unavailable）与一次空 device_id（期望 invalid_argument），恒定 50 轮每秒 | p95 < 50 ms，失败率 < 1% |
| local_without_token | 本地接口不带令牌，期望全部 401，恒定 50 请求每秒 | p95 < 50 ms |
| connect_code_info | 本地接口 GetConnectCodeInfo，恒定 100 请求每秒，校验 8 位验证码与 9 位设备 ID | p95 < 50 ms，失败率 < 1% |
| connect_code_refresh | 本地接口 RefreshConnectCode（写操作），恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| fixed_password_cycle | 本地接口 SetFixedPassword 加 ClearFixedPassword（含 argon2id 哈希），恒定 2 次循环每秒 | p95 < 500 ms，失败率 < 1% |
| code_wrong_attempts | tailnet 接口每轮先 CreateAuthChallenge（期望 200 或 429），再用错误校验值 RequestSession，恒定 20 轮每秒，期望 401 或 429 | p95 < 50 ms |
| legacy_plaintext | tailnet 接口 RequestSession 用旧版明文临时码，恒定 20 请求每秒，期望 403 版本不兼容 | p95 < 50 ms |
| device_identity | tailnet 接口 GetDeviceIdentity，恒定 100 请求每秒，校验 9 位设备 ID | p95 < 50 ms，失败率 < 1% |
| verification_mode_set | 本地接口 SetVerificationMode 设为仅使用临时验证码（写操作），恒定 10 请求每秒 | p95 < 100 ms，失败率 < 1% |
| records_list | 本地接口 ListConnectionRecords，恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| records_clear | 本地接口 ClearConnectionRecords（写操作，整文件原子替换），恒定 10 请求每秒 | p95 < 100 ms，失败率 < 1% |
| lan_connect_toggle | 本地接口 SetLANConnectAllowed 每轮先关闭再开启（写操作），恒定 10 轮每秒 | p95 < 100 ms，失败率 < 1% |
| privacy_mode_toggle | 本地接口 SetPrivacyModeEnabled 每轮先开启再关闭（写操作），恒定 10 轮每秒 | p95 < 100 ms，失败率 < 1% |
| diagnostics_export | 本地接口 ExportDiagnostics，固定 2 个约 1 MiB 的测试日志，恒定 2 请求每秒，校验文件名格式与 zip 文件头 | p95 < 1500 ms，失败率 < 1% |
| file_upload.upload | 4 个虚拟用户各上传 25 个 4 MiB 文件（先 PrepareUpload 再 Upload，共享一个会话） | PrepareUpload p95 < 100 ms，单文件上传 p95 < 3000 ms，单流吞吐 p5 > 2 MiB/s，失败率 < 1% |
| file_upload.heartbeat | 1 个虚拟用户每 5 秒 Heartbeat 保持会话租约 | 检查项通过率 > 99% |
| 全局 | 全部检查项 | 通过率 > 99% |

报告见 `report.md`。

端口转发（`packages/core/ports`）是 tailnet 与本机之间的 TCP 与 UDP 透明转发，不是 HTTP 或 RPC 接口，也没有写操作与批量导入导出，压测：不适用。附加延迟由 `forward_latency_test.go` 的中位数对比测试与 `BenchmarkForwardTCPRoundTrip` 覆盖。

macOS 部署（`packages/core/macdeploy`）只生成 plist、读写本机小文件并调用 launchctl，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。

macOS 应用包签名与本地化是本机构建步骤，没有对外接口、业务写操作或批量导入导出，压测：不适用。

macOS 部署与权限服务（`apps/desktop/internal/setup`）是桌面进程内的 Wails 本机绑定，调用 osascript、open 与系统权限接口，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。
应用包删除监视（`apps/host-service/internal/appwatch`）与卸载清理执行器（`apps/host-service/internal/cleanup`）是后台服务内部的文件监视与一次性清理流程，不是 HTTP 或 RPC 接口，也没有批量导入导出，压测：不适用。

部署子命令（`apps/host-service/internal/deploy` 的 install、pause-watch、resume-watch）与后台服务内的应用包删除监视接入，是本机管理员命令与进程内监视，不是对外接口，也没有批量导入导出，压测：不适用。

ClipboardService.Sync（tailnet 接口）是会话期间单会话单流的双向流，内容经 300 ms 去抖后才发送，不存在并发吞吐场景；LocalTransferService（本地接口）只在本机回环上供桌面端调用，转发依赖真实的对端会话与 tailnet，压测不能代表真实负载；DeskService 的剪贴板与文件方法只经 Wails 绑定给同进程的界面调用。以上三项压测：不适用，转发与限额的正确性由 `test_cases/host-service/unit/clipboard_sync_test_cases.md` 与 `local_transfer_test_cases.md` 覆盖。

ConnectionService（本地接口）只在本机回环上供本机界面调用，每次连接都依赖真实的被控端与 tailnet；SubmitPairingPin（tailnet 接口）按设计串行，每次配对需要真实 Sunshine 与 Moonlight 握手，压测不能代表真实负载，压测：不适用。会话结束后关闭 Sunshine 串流只由 EndSession、租约过期与本机断开触发，没有额外对外接口。
ConnectionService（本地接口）中的 GetPeerHostInfo 只压测本地代理的校验与错误路径（见 peer_host_info 项），WatchPeerHostInfo 与 SwitchPeerDisplay 依赖活动连接与对端流，由单元测试覆盖；ConnectDevice 等其余方法只在本机回环上供本机界面调用，每次连接都依赖真实的被控端与 tailnet；SubmitPairingPin（tailnet 接口）按设计串行，每次配对需要真实 Sunshine 与 Moonlight 握手，压测不能代表真实负载，压测：不适用。会话结束后关闭 Sunshine 串流只由 EndSession、租约过期与本机断开触发，没有额外对外接口。

## Windows 安装器

压测：不适用。安装器是本地一次性执行的安装与卸载流程，没有对外 HTTP 或 RPC 接口，也没有批量导入导出；`InstallerService` 只经 Wails 绑定给同进程的界面调用，同一时刻只允许一个任务，重复调用直接返回 `ErrBusy`，不存在并发吞吐场景。安装与卸载的正确性由 `test_cases/installer/unit/` 的单元用例覆盖。

## DeskService（桌面应用 Go 侧）

压测：不适用。`DeskService` 只经 Wails 绑定供同进程的界面调用，没有对外 HTTP 或 RPC 接口，也没有批量导入导出；它转交的本地接口调用由 host-service 的压测覆盖（见 local_status 项）。同一时刻只允许一个连接，重复调用直接返回 `已有连接正在进行`，不存在并发吞吐场景，正确性由 `test_cases/desktop/unit/desk_service_test_cases.md` 覆盖。
## 自动更新

压测：不适用。更新器（`packages/core/updater`）与桌面更新服务（`apps/desktop/internal/update`）是桌面进程内的后台任务：每 24 小时请求一次 GitHub Releases，同一时刻只允许一个检查、下载或安装流程，重复调用直接返回 `ErrBusy`；不是对外 HTTP 或 RPC 接口，也没有批量导入导出，不存在并发吞吐场景。安装器 `--silent` 模式是一次性命令行流程，同样不适用。正确性由 `test_cases/core/unit/updater_test_cases.md`、`test_cases/desktop/unit/update_test_cases.md` 与 `test_cases/installer/unit/app_test_cases.md` 覆盖。

## 局域网接口
局域网接口（`LANRemoteAPIAddress`）与 tailnet 接口共用同一个处理器，`session_cycle` 与 `host_info` 场景覆盖的代码路径相同，监听地址不同；新增的 `ConnectDevice` 直连参数只在控制端本机回环接口上使用，不开放给其他设备。本次没有重新运行 k6，见 `report.md` 的未验证说明。

## Sunshine 待配对响应解析

压测：不适用。本次只修正 `packages/core/sunshine` 客户端解析 `GET /api/pin` 响应的字段名，并让提交器保留真实查询错误，没有新增或改动对外接口、写操作与批量导入导出；SubmitPairingPin 仍按设计串行，每次配对需要真实 Sunshine 与 Moonlight 握手，正确性由 `test_cases/core/regression/sunshine_pending_id_field.md` 与 `test_cases/host-service/regression/sunshine_pending_id_field_test_cases.md` 覆盖。

## 首页证书指纹默认收起（桌面前端）
仅调整本机卡片与连接码页的前端展示，不新增或改动接口、写操作与批量导入导出，压测：不适用。
## 设备页刷新按钮（桌面前端）
只在设备页增加手动刷新按钮，复用已有的 `refreshDevices` 读取设备列表，不新增或改动接口、写操作与批量导入导出，刷新期间禁止重复点击，压测：不适用。
## 桌面临时码连接确认

`bash test_cases/stress/verify_connect_request.sh` 独立执行本机 `VerifyConnectRequest` 压测。测试进程在随机回环端口启动由现有令牌校验保护的真实 LocalService，创建一条等待确认的请求。k6 以每秒 100 轮读取待处理 ID 和未知 ID，持续 15 秒。阈值为 p95 < 50 毫秒、HTTP 失败率 < 1%、检查通过率 > 99%、丢弃轮数为零，见 `report.md`。桌面进程内转发事件、断线重连与退出取消由 `test_cases/desktop/regression/connect_request_event_delivery_test_cases.md` 覆盖。
## macOS Sunshine 权限接口

运行 `bash test_cases/stress/sunshine_permissions.sh`。测试以独立回环服务运行真实本机 API 和令牌校验，分为已认证权限查询、开始检查/申请/取消以及无令牌拒绝三个场景。不发起实际系统授权。k6 阈值定义在 `sunshine_permissions.js`，结果见 `report.md`。

macOS 用户会话日志导出使用 `DESKLINK_STRESS_SUNSHINE_RUNTIME_LOG=1 bash test_cases/stress/run.sh remote_api` 验证。诊断包读取两个约 1 MiB 的合成日志，其中一个来自 Sunshine 用户会话的固定文件。场景复用原导出频率和阈值。默认回环端口已被占用时，可以用 `DESKLINK_STRESS_REMOTE_PORT` 指定其他空闲端口。

## 本机后台启停

`bash test_cases/stress/runtime_lifecycle.sh` 使用随机回环地址和临时目录运行实际的生命周期认证、状态及停止受理。每轮核对当前操作、幂等重传、无令牌拒绝，阈值由 k6 判断。进程停止及系统恢复由实际安装态验收。

`bash test_cases/stress/runtime_lifecycle.sh connection_quit` 使用隔离的本机会话接口及替身对端。压测带原编号的停止重传和替代会话校验，阈值见 `connection_quit.js`。

实机证据采集脚本(`tools/diagnostics/`)是在单台设备上一次性运行的只读命令行脚本，没有对外接口、写操作或批量导入导出，压测：不适用。
