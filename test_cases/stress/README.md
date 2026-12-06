# 压测说明
> 覆盖对象：desk-link 的 tailnet 接口（HostInfoService、SessionService）与本地接口（LocalService）。其余应用与模块没有对外接口，不适用压测。

## 脚本与运行
| 文件 | 说明 |
| --- | --- |
| `remote_api.js` | k6 脚本，八个并行场景，阈值写在脚本的 `options.thresholds`，由 k6 自动判定 |
| `run.sh` | 编译并启动压测服务（`apps/host-service/internal/daemon/stress_server_test.go`，走真实的 `startAPIServers` 接线），读取发现文件后运行 k6，结束清理 |

运行：`bash test_cases/stress/run.sh`，需要本机安装 k6。压测服务把 tailnet 接口监听在 `127.0.0.1:47980`，本地接口监听随机端口并写发现文件。

## 场景与阈值
| 场景 | 负载 | 阈值 |
| --- | --- | --- |
| host_info | GetHostInfo，恒定 200 请求每秒，20 秒 | p95 < 50 ms，失败率 < 1% |
| session_cycle | 1 个虚拟用户循环 RequestSession 加 EndSession（同一时刻只允许一个会话，不并发） | p95 < 50 ms，失败率 < 1% |
| local_status | 本地接口 GetLocalStatus（带令牌），恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| local_without_token | 本地接口不带令牌，期望全部 401，恒定 50 请求每秒 | p95 < 50 ms |
| connect_code_info | 本地接口 GetConnectCodeInfo，恒定 100 请求每秒 | p95 < 50 ms，失败率 < 1% |
| connect_code_refresh | 本地接口 RefreshConnectCode（写操作），恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| fixed_password_cycle | 本地接口 SetFixedPassword 加 ClearFixedPassword（含 argon2id 哈希），恒定 2 次循环每秒 | p95 < 500 ms，失败率 < 1% |
| code_wrong_attempts | tailnet 接口 RequestSession 用错误临时码，恒定 20 请求每秒，期望 401 或 429 | p95 < 50 ms |
| 全局 | 全部检查项 | 通过率 > 99% |

报告见 `report.md`。

端口转发（`packages/core/ports`）是 tailnet 与本机之间的 TCP 与 UDP 透明转发，不是 HTTP 或 RPC 接口，也没有写操作与批量导入导出，压测：不适用。附加延迟由 `forward_latency_test.go` 的中位数对比测试与 `BenchmarkForwardTCPRoundTrip` 覆盖。

ConnectionService（本地接口）只在本机回环上供本机界面调用，每次连接都依赖真实的被控端与 tailnet；SubmitPairingPin（tailnet 接口）按设计串行，每次配对需要真实 Sunshine 与 Moonlight 握手，压测不能代表真实负载，压测：不适用。会话结束后关闭 Sunshine 串流只由 EndSession、租约过期与本机断开触发，没有额外对外接口。
