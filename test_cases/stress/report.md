# 接口压测报告

## 防窥模式开关（2026-12-12）

在 Apple M5、macOS 26.5.1（Go 1.27.2、k6 v2.3.0）执行 `bash test_cases/stress/run.sh remote_api`，退出码 0。新增 `privacy_mode_toggle` 场景：本地接口 SetPrivacyModeEnabled 每轮先开启再关闭（写操作），恒定 10 轮每秒，持续 20 秒；其余十三个场景与阈值没有改动，同一次运行全部通过。压测服务未配置 `RemoteSettingsPath`，设置只写内存，不含写文件耗时。

| 指标 | 实测 | 阈值 |
| --- | --- | --- |
| HTTP 请求数 | 402 | 10 轮每秒，每轮 2 次 |
| p95 | 10.2 ms | < 100 ms |
| HTTP 失败率 | 0.00%（0/402） | < 1% |
| 全部检查项 | 100.00%（28507/28507） | > 99% |

## 本机确认请求核验（2026-12-09）

在 macOS 26.5.1 arm64（Go 1.27.2、k6 2.3.0）执行 `env GOMAXPROCS=4 GOFLAGS=-p=4 bash test_cases/stress/verify_connect_request.sh`，退出码 0。测试进程在随机回环端口运行令牌保护的真实 LocalService 和连接码管理器。每轮核验一个有效待确认 ID 和一个未知 ID，持续 15 秒。

| 指标 | 实测 | 阈值 |
| --- | --- | --- |
| HTTP 请求数 | 3000（1500 轮） | 100 轮每秒 |
| p95 | 2.12 ms | < 50 ms |
| HTTP 失败率 | 0.00% | < 1% |
| 检查通过率 | 100.00%（3000/3000） | > 99% |
| 丢弃轮数 | 0 | 0 |

原始输出见调查目录 `implementation-evidence/confirm-event-delivery/authority/k6.txt`。

## 既有远程与本机接口
> 日期：2026-12-08
> 脚本：`test_cases/stress/remote_api.js`，运行：`bash test_cases/stress/run.sh`
> 环境：Apple M5，macOS 26.5.1，Go 1.27.2，k6 v2.3.0，服务与 k6 在同一台电脑，经 127.0.0.1 回环

## 本次更新（主机安全设置：新增四个本地接口）
新增 `records_list`（ListConnectionRecords）、`records_clear`（ClearConnectionRecords，写操作）、`lan_connect_toggle`（SetLANConnectAllowed，每轮关闭再开启，写操作）与 `diagnostics_export`（ExportDiagnostics）四个场景，脚本共十三个场景，原九个场景的阈值没有改动。下方数字全部取自合并本次改动后运行 `run.sh` 的同一次结果。
压测服务为这次改动设置了数据目录：`newServiceOptions` 在 `DESKLINK_STRESS_DIR` 存在时把 `ConnectionStatePath` 指向压测目录，使连接记录落盘，并写入固定的测试日志目录：2 个 `desk-link-stress-*.log`，每个约 1 MiB，每行含邮箱、tailnet IP、连接码与回环地址，导出时要全部读取并脱敏。ExportDiagnostics 的负载是这 2 MiB 日志加端口、tailnet、连接记录与 manifest，不含真实 Sunshine 日志。

## 结论
已验证：2026-12-08 运行 `bash test_cases/stress/run.sh`，十三个场景的全部阈值通过，k6 退出码 0；检查项 34390 次全部成功（100.00%，阈值 rate>0.99）。ExportDiagnostics 返回 200、文件名符合 `desklink-diagnostics-YYYYMMDD-HHMMSS.zip`、压缩包以 zip 文件头开头，三项检查全部通过。

关键输出（k6 THRESHOLDS 节）：

```
checks                                         'rate>0.99'   rate=100.00%
http_req_duration{scenario:code_wrong_attempts}    'p(95)<50'    p(95)=12.42ms
http_req_duration{scenario:connect_code_info}      'p(95)<50'    p(95)=1.53ms
http_req_duration{scenario:connect_code_refresh}   'p(95)<50'    p(95)=1.21ms
http_req_duration{scenario:diagnostics_export}     'p(95)<1500'  p(95)=512.26ms
http_req_duration{scenario:fixed_password_cycle}   'p(95)<500'   p(95)=37.69ms
http_req_duration{scenario:host_info}              'p(95)<50'    p(95)=1.25ms
http_req_duration{scenario:lan_connect_toggle}     'p(95)<100'   p(95)=2.53ms
http_req_duration{scenario:local_status}           'p(95)<50'    p(95)=1.2ms
http_req_duration{scenario:local_without_token}    'p(95)<50'    p(95)=1.23ms
http_req_duration{scenario:peer_host_info}         'p(95)<50'    p(95)=893.84us
http_req_duration{scenario:records_clear}          'p(95)<100'   p(95)=10.11ms
http_req_duration{scenario:records_list}           'p(95)<50'    p(95)=7.55ms
http_req_duration{scenario:session_cycle}          'p(95)<50'    p(95)=7.92ms
http_req_failed 各场景                             'rate<0.01'   rate=0.00%
```

## 结果
| 场景 | 请求数 | 失败率 | p95 | 阈值 | 结论 |
| --- | --- | --- | --- | --- | --- |
| host_info（200/s） | 4000 | 0.00% | 1.25 ms | p95 < 50 ms | 通过 |
| session_cycle（1 用户循环，含 Heartbeat 与结束会话） | 6108 | 0.00% | 7.92 ms | p95 < 50 ms | 通过 |
| local_status（50/s） | 1001 | 0.00% | 1.2 ms | p95 < 50 ms | 通过 |
| peer_host_info（50 轮每秒，每轮 2 个请求） | 2000 | 0.00% | 893.84 us | p95 < 50 ms | 通过 |
| local_without_token（50/s，期望 401） | 约 1000 | 按期望 401 计入成功 | 1.23 ms | p95 < 50 ms | 通过 |
| connect_code_info（100/s） | 2000 | 0.00% | 1.53 ms | p95 < 50 ms | 通过 |
| connect_code_refresh（50/s，写操作） | 1000 | 0.00% | 1.21 ms | p95 < 50 ms | 通过 |
| fixed_password_cycle（2/s，含 argon2id） | 82 | 0.00% | 37.69 ms | p95 < 500 ms | 通过 |
| code_wrong_attempts（20/s，期望 401 或 429） | 约 400 | 按期望 401 与 429 计入成功 | 12.42 ms | p95 < 50 ms | 通过 |
| records_list（50/s，ListConnectionRecords） | 1001 | 0.00% | 7.55 ms | p95 < 50 ms | 通过 |
| records_clear（10/s，ClearConnectionRecords，写操作） | 200 | 0.00% | 10.11 ms | p95 < 100 ms | 通过 |
| lan_connect_toggle（10 轮每秒，每轮关闭加开启，写操作） | 402 | 0.00% | 2.53 ms | p95 < 100 ms | 通过 |
| diagnostics_export（2/s，ExportDiagnostics，2 MiB 测试日志） | 41 | 0.00% | 512.26 ms | p95 < 1500 ms | 通过 |

整体：19236 个请求，约 950 请求每秒，平均耗时 2.39 ms，p95 6.93 ms，最大 566.76 ms。local_without_token 与 code_wrong_attempts 没有设置失败率阈值，请求数为总请求数减去其余场景后的约数。

与上一次报告（九个场景）相比，原有场景的 p95 普遍从几百微秒升到 1 至 2 毫秒，session_cycle 的请求数从 218355 降到 6108，原因有两个，数字不能直接对比：一是 diagnostics_export 每次读取并脱敏 2 MiB 日志，约 0.3 秒的 CPU 与其他场景同时竞争；二是压测服务这次让连接记录落盘，session_cycle 每轮会话都要整文件原子写一次记录，而上一次记录只在内存。原阈值依然通过，没有放宽。

## 范围与局限
1. 压测对象是真实的路由、鉴权拦截器、会话管理与本地校验中间件，但 tailnet 身份用的是恒定返回同账号的假节点，没有经过真实 tsnet 的 WhoIs；真实 WhoIs 的耗时需要在两台设备组成的 tailnet 上实测，不在本次范围内。
2. 回环网络没有 tailnet 加密与中继开销，数值只说明服务端处理本身不是瓶颈，不能当作跨网络延迟。
3. 压测服务所在电脑的显示器查询用真实的 `display.List`，每秒轮询一次不在请求路径上；Sunshine 没有运行，encoder 为降级结果（仅 H.264，4K 60 fps），Sunshine 在线时 serverinfo 读取同样发生在 30 秒刷新里，不影响 GetHostInfo 耗时。
4. 错误连接码场景只来自同一个来源 IP，会很快进入 5 分钟锁定并返回 429，没有覆盖全局 20 次暂停；该规则由单元测试覆盖。固定密码连接的 argon2id 校验耗时只在 SetFixedPassword 中测到哈希成本，连接路径的校验成本相同量级，约 20 ms，由输错锁定规则限制频率。
5. ExportDiagnostics 的耗时随日志大小线性增长（脱敏约 80 ms 每 MiB），真实导出每个文件最多读取末尾 10 MiB、日志目录与 Sunshine 目录最多各 8 个文件，最坏约 160 MiB 文本的脱敏耗时约十几秒，本压测只测固定 2 MiB 的规模，最坏规模由单元测试验证截取行为、没有压测。除 ExportDiagnostics 外的接口都是轻量的内存或小文件操作；剪贴板、文件、配对等后续实现的接口需要在落地时补压测场景。
6. 局域网接口监听与 `ConnectDevice` 直连参数复用 tailnet 处理器，压测服务未开启局域网监听，本次复跑没有覆盖局域网入口；需要实测局域网监听时给压测服务设置 `LANRemoteAPIAddress` 后复跑 `run.sh`。

## 文件上传（FileService）
> 日期：2026-12-08
> 脚本：`test_cases/stress/file_upload.js`，运行：`bash test_cases/stress/run.sh file_upload`（不带参数时与 remote_api 依次运行）
> 环境：Apple M5，macOS 26.5.1，k6 v2.3.0，服务与 k6 在同一台电脑，经 127.0.0.1 回环，gRPC 协议明文 HTTP/2

### 结论
upload 场景全部阈值通过，检查项全部成功，100 个文件共 400 MiB 全部上传成功且无失败。

### 结果
| 指标 | 结果 | 阈值 | 结论 |
| --- | --- | --- | --- |
| PrepareUpload 耗时 p95 | 12.7 ms | < 100 ms | 通过 |
| 单文件（4 MiB，16 个分块）上传耗时 p95 | 405 ms | < 3000 ms | 通过 |
| 单流吞吐 p5（95% 的流不低于该值） | 9.87 MiB/s | > 2 MiB/s | 通过 |
| 上传失败率 | 0.00% | < 1% | 通过 |
| 检查项通过率 | 100.00% | > 99% | 通过 |

负载为 4 个虚拟用户各上传 25 个文件，共享同一个会话；另有 1 个虚拟用户每 5 秒发送一次 Heartbeat 保持租约。单流吞吐平均约 19.7 MiB/s，最大 40.8 MiB/s。

### 范围与局限
1. 压测对象是真实的路由、鉴权拦截器、`filerecv.Receiver` 与磁盘写入（临时目录），tailnet 身份用恒定返回同账号的假节点。
2. 每次上传需要先 PrepareUpload 并带着 transfer_id，同一会话同一时刻只允许一个会话，所以 4 个虚拟用户共享会话令牌。
3. 吞吐受 k6 的 gRPC 客户端（JavaScript 组装分块与 base64 编码）限制，数值只说明服务端写盘不是瓶颈；跨网络的真实吞吐取决于 tailnet 链路，需要在两台设备上实测。
4. 吞吐在不同次运行间波动明显（同机两次运行的 p5 为 5.8 与 9.9 MiB/s），阈值取 2 MiB/s 以避开机器负载抖动。

## Sunshine 权限本地接口（2026-12-09）

环境为 macOS 26.5.1 arm64，代码基线为签名提交 `56aaf42` 上的权限修复。执行 `bash test_cases/stress/sunshine_permissions.sh`。脚本启动临时回环端口上的真实 ConnectRPC 处理器与令牌中间件，权限和进程控制用固定测试实现。执行过程中没有启动实际 Sunshine、修改文件权限设置或发起真实系统授权。

| 场景 | 负载 | 阈值 | 结果 | 判定 |
| --- | --- | --- | --- | --- |
| 权限状态 | 20 次请求每秒，12 秒 | p95 < 100 ms，失败率 < 1% | 241 次，p95 3.77 ms，失败率 0% | Pass |
| 开始检查、申请、取消 | 5 轮每秒，每轮 3 次请求，12 秒 | p95 < 250 ms，失败率 < 1% | 183 次，p95 2.52 ms，失败率 0% | Pass |
| 无令牌权限申请 | 5 次请求每秒，12 秒 | 全部返回 401，p95 < 100 ms | 60 次均返回 401，p95 3.39 ms | Pass |
| 全部 | 362 轮，484 次响应检查 | 通过率 > 99%，丢失迭代 0 | 484/484 通过，丢失迭代 0 | Pass |

本场景验证新接口的认证、分发和响应。实际 Sunshine 启停时间及系统授权不属于此次压测结果。

复核审查修复后重跑同一脚本，482/482 项检查通过，未丢失迭代。权限查询 p95 为 9.91 ms，开始检查、权限申请、取消 p95 为 15.72 ms，无令牌拒绝 p95 为 11.05 ms，各场景均达到原阈值。


## macOS 用户会话日志导出对照（2026-12-09）

在同一 macOS 26.5.1 arm64 主机、同一本地验证锁中顺序运行原 `remote_api.js` 的 13 个场景。两组均使用两个约 1 MiB 的合成日志和原有阈值。修复版将一个服务日志移到 Sunshine 用户会话的固定日志路径。诊断导出保持每秒 2 次请求，共 20 秒，阈值为 p95 < 1.5 秒与失败率 < 1%。

| 版本 | 诊断导出 p95 | 全部响应检查 | 所有场景丢失迭代 | 判定 |
| --- | --- | --- | --- | --- |
| 修复前 `3df3dd3` | 3.81 秒 | 27,999 / 27,999 | 138 | k6 退出 99 |
| 修复后 | 10.50 秒 | 23,227 / 23,227 | 972 | k6 退出 99 |

两组诊断导出分别完成 35 次和 28 次请求，失败率均为 0%，时延均未达标。运行期间主机的 1 分钟平均负载依次为 11.39、14.07 和 27.53。修复版运行时其他 12 个场景同时超过时延阈值，本次全场景结果无法归因到单项文件读取的变化。

使用两版预先编译的压测服务，保持日志内容不变，各顺序导出两次并采集 Go CPU 样本。四次请求均返回 HTTP 200。旧版两次耗时为 0.823 和 0.654 秒，修复版为 0.870 和 0.810 秒。旧版累计 CPU 样本 1.24 秒，其中脱敏 1.06 秒（85.5%）。修复版累计 CPU 样本 1.38 秒，其中脱敏 1.20 秒（87.0%），读取日志末尾累计 10 毫秒，固定目录打开未被采样。本次采样定位主要耗时为既有脱敏处理，时延阈值仍待在稳定负载下复测。

## 诊断日志脱敏复用性能回归（2026-12-09）

同一 Apple M5、macOS 26.5.1 arm64 主机使用 `DESKLINK_STRESS_SUNSHINE_RUNTIME_LOG=1`、`GOFLAGS=-p=4` 和独立回环端口运行 `bash test_cases/stress/run.sh remote_api`。`remote_api.js` 的 13 个场景、时长、并发和阈值保持原样。诊断导出每秒 2 次、持续 20 秒，读取服务日志与 Sunshine 固定路径日志各约 1 MiB。基线 `e50c37b` 与其后 `46721e3` 只差 Sunshine 权限接口的两句错误文案，本轮远程接口负载未调用这些接口。

| 指标 | 原阈值 | 基线 `e50c37b` | 修复版首轮 |
| --- | --- | --- | --- |
| `diagnostics_export` p95 | < 1,500 ms | 3.97 秒，失败 | 465.98 ms，通过 |
| `diagnostics_export` 失败数 | 失败率 < 1% | 0 / 35 | 0 / 41 |
| `code_wrong_attempts` p95 | < 50 ms | 102.66 ms，失败 | 74.50 ms，失败 |
| `records_list` p95 | < 50 ms | 85.54 ms，失败 | 52.40 ms，失败 |
| `fixed_password_cycle` p95 | < 500 ms | 566.83 ms，失败 | 426.35 ms，通过 |
| 全部响应检查 | 通过率 > 99% | 27,906 / 27,906 | 28,699 / 28,699 |
| 丢失迭代数 | 记录实测 | 40 | 102 |
| 主机 1 分钟平均负载（开始 / 结束） | 记录实测 | 20.95 / 24.34 | 20.56 / 20.50 |
| k6 退出码 | 0 | 99，四个场景超时延阈值 | 99，两个场景超时延阈值 |

同样两份约 1 MiB 日志执行 `GOMAXPROCS=4 GOFLAGS=-p=4 go test -run=^$ -bench=^BenchmarkExportUnchangedLogs$ -benchtime=8x ./apps/host-service/internal/diagnostics`。每版在计时外先导出一次，计时包含重新读取、脱敏结果获取和实际 ZIP 写入。单位数据来自八次重复导出，适用于日志内容未变化的重复请求。

| 版本 | ms/op | B/op | allocs/op |
| --- | --- | --- | --- |
| 基线 `e50c37b` | 1,467.53 | 52,450,819 | 115,019 |
| 修复版 | 5.78 | 6,556,037 | 254 |

首轮诊断导出达到原阈值，整轮仍因 `code_wrong_attempts` 与 `records_list` 退出 99。两场在基线同样超阈值。主干 CI 48258400769 的 Windows VM 构建与整轮 CI 已通过，待独立核验在该构建结束后用相同原负载复测一次。

## 本机后台启停（2026-12-09）

执行 `env GOMAXPROCS=4 GOFLAGS=-p=4 bash test_cases/stress/runtime_lifecycle.sh`。同机 macOS 26.5.1 arm64，Go 1.27.2，k6 2.3.0，随机回环地址与临时目录。真实认证和受理处理器正常运行，只有 k6 专用测试进程，不停止系统服务。

每秒 100 轮，持续 12 秒，每轮校验状态、同一编号重复停止及无令牌拒绝。预先分配 10 个虚拟用户时，首次有 6 个丢弃轮次，其他阈值通过。预先分配 40 个虚拟用户后，保持同一负载与阈值重跑通过。

| 指标 | 结果 | 阈值 |
| --- | --- | --- |
| HTTP 请求 | 3605 | 100 轮每秒 |
| p95 | 4.8 ms | < 50 ms |
| 失败率 | 0.00% | < 1% |
| 校验通过率 | 100.00%（3603/3603） | > 99% |
| 丢弃轮次 | 0 | 0 |

原始输出见调查目录 `implementation-evidence/owned-process-exit/runtime-k6-first.log` 与 `runtime-k6.log`。

集成 Windows 激活与同次系统运行停止重试后，以 `GOFLAGS=-p=4 bash test_cases/stress/runtime_lifecycle.sh` 复跑。1200 轮共 3602 个 HTTP 请求，校验 3600/3600，p95 8.19 ms，失败率 0%，丢弃 0 轮，全部阈值通过。原始输出为 `runtime-integrated-k6.log`。

启动和停止阶段改为沿用实际控制监听器后，以同一负载和阈值复测。第一轮 3605 个 HTTP 请求全部通过，p95 5.55 ms，最慢请求 19.65 秒。连接较多的虚拟用户保留了空闲连接。控制监听关闭长连接复用后重跑，3605 个请求的 p95 为 1.93 ms，最慢 28.91 ms，校验 3603/3603，零失败、零丢弃。实际控制监听器保留 8 个并发连接上限。原始输出为 `review-revision/k6-control.log` 与 `review-revision/k6-final.log`。

## 结束会话的编号核验（2026-12-09）

执行 `GOMAXPROCS=4 GOFLAGS=-p=4 bash test_cases/stress/runtime_lifecycle.sh connection_quit`。在隔离测试进程使用真实 ConnectionService、回环令牌和替身对端。同一设备先结束原会话，再建立替代会话。每秒 100 轮持续 12 秒，核验带旧编号的结束请求返回成功，替代会话始终有效。结束时按替代会话自己的编号关闭并复核。

| 指标 | 结果 | 阈值 |
| --- | --- | --- |
| HTTP 请求 | 2405 | 100 轮每秒 |
| p95 | 6.26 ms | < 50 ms |
| 失败率 | 0.00% | < 1% |
| 校验通过率 | 100.00%（2404/2404） | > 99% |
| 丢弃轮次 | 0 | 0 |

原始输出和共享锁执行记录见调查目录 `review-83f/connection-k6.log`、`review-83f/connection-k6-result.json`。

## 设备 ID 与验证码（2026-12-12）

在 macOS 26.5.1 arm64（Go 1.27.2、k6 2.3.0）执行 `DESKLINK_STRESS_REMOTE_PORT=47991 bash test_cases/stress/run.sh remote_api`，退出码 0。端口改为 47991 只为避开本机可能运行的 DeskLink，脚本与阈值不受影响。

本次改动：`code_wrong_attempts` 改为先 CreateAuthChallenge 再提交错误校验值；新增 `legacy_plaintext`（旧版明文凭据，期望 403）、`device_identity`（GetDeviceIdentity）与 `verification_mode_set`（SetVerificationMode，写操作）三个场景，共十六个场景；`connect_code_info` 与 `connect_code_refresh` 的检查改为 8 位验证码与 9 位设备 ID。原有场景阈值没有改动。

| 场景 | p95 实测 | 阈值 | 失败率 |
| --- | --- | --- | --- |
| code_wrong_attempts | 0.63 ms | < 50 ms | 期望 401 或 429，检查全部通过 |
| legacy_plaintext | 14.18 ms | < 50 ms | 期望 403，检查全部通过 |
| device_identity | 0.44 ms | < 50 ms | 0.00% |
| verification_mode_set | 0.53 ms | < 100 ms | 0.00% |
| connect_code_info | 0.59 ms | < 50 ms | 0.00% |
| connect_code_refresh | 0.54 ms | < 50 ms | 0.00% |
| fixed_password_cycle | 50 ms | < 500 ms | 0.00% |

全部十六个场景的阈值通过，检查项 39958 次全部成功（100.00%），HTTP 请求 21217 次。

范围与局限：服务与 k6 在同一台电脑经回环通信，不含局域网 TLS 与 tailnet 加密开销；错误校验值场景很快触发锁定，之后的请求走锁定分支，测得的是拒绝路径的开销，不代表固定密码 argon2id 派生的耗时（该耗时在控制端，由 `fixed_password_cycle` 的服务端哈希间接反映）。局域网 UDP 发现只在本机网段广播，单次查询等待 1.5 秒，不属于吞吐场景，压测：不适用，正确性由 `apps/host-service/internal/discovery/discovery_test.go` 覆盖。
