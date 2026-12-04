# 压测说明
> 覆盖对象：desk-link 的 tailnet 接口（HostInfoService、SessionService）与本地接口（LocalService）。其余应用与模块没有对外接口，不适用压测。

## 脚本与运行
| 文件 | 说明 |
| --- | --- |
| `remote_api.js` | k6 脚本，四个并行场景，阈值写在脚本的 `options.thresholds`，由 k6 自动判定 |
| `run.sh` | 编译并启动压测服务（`apps/host-service/internal/daemon/stress_server_test.go`，走真实的 `startAPIServers` 接线），读取发现文件后运行 k6，结束清理 |

运行：`bash test_cases/stress/run.sh`，需要本机安装 k6。压测服务把 tailnet 接口监听在 `127.0.0.1:47980`，本地接口监听随机端口并写发现文件。

## 场景与阈值
| 场景 | 负载 | 阈值 |
| --- | --- | --- |
| host_info | GetHostInfo，恒定 200 请求每秒，20 秒 | p95 < 50 ms，失败率 < 1% |
| session_cycle | 1 个虚拟用户循环 RequestSession 加 EndSession（同一时刻只允许一个会话，不并发） | p95 < 50 ms，失败率 < 1% |
| local_status | 本地接口 GetLocalStatus（带令牌），恒定 50 请求每秒 | p95 < 50 ms，失败率 < 1% |
| local_without_token | 本地接口不带令牌，期望全部 401，恒定 50 请求每秒 | p95 < 50 ms |
| 全局 | 全部检查项 | 通过率 > 99% |

报告见 `report.md`。
