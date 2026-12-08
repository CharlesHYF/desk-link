# 接口压测报告
> 日期：2026-12-08
> 脚本：`test_cases/stress/remote_api.js`，运行：`bash test_cases/stress/run.sh`
> 环境：Apple M5，macOS 26.5.1，Go 1.27.2，k6 v2.3.0，服务与 k6 在同一台电脑，经 127.0.0.1 回环

## 本次更新（合并后全量复跑）
合并 origin/main 后，`remote_api.js` 同时含画质分支的 peer_host_info 与 main 的连接码、固定密码、错误连接码共九个场景，被控端 RequestSession 流程变为 checkConnectable、applyRequestedDisplay、Open。此前两侧报告的数字都来自合并前的单侧代码，不能代表合并后的接口，本次在合并后的代码上运行 `run.sh` 全部九个场景一次，下方数字全部取自这一次运行，旧数字已删除。
阈值与合并前两侧完全一致，没有放宽，场景没有删减；脚本本次没有改动。
GetHostInfo 增加 displays、encoder 与 active_display_id，内容来自每秒轮询的缓存，请求路径不调用系统接口；本地接口新增 GetPeerHostInfo、WatchPeerHostInfo、SwitchPeerDisplay。peer_host_info 压测 GetPeerHostInfo：压测服务的假节点没有对端，请求走"对端不存在"的错误路径（返回 unavailable）并混入空 device_id 的参数校验路径，测的是本地代理的校验、对端查找与错误映射成本，不含真实 tailnet 往返。WatchPeerHostInfo 与 SwitchPeerDisplay 依赖活动连接与对端流，只靠单元测试覆盖，不纳入压测。

## 结论
已验证：2026-12-08 在合并后的代码上运行 `bash test_cases/stress/run.sh`，九个场景的全部阈值通过，k6 退出码 0；检查项 386409 次全部成功（100.00%，阈值 rate>0.99）。session_cycle 每轮含 RequestSession、Heartbeat，并交替用 EndSession 与本地 EndActiveSession 结束会话，请求不带 display_id，applyRequestedDisplay 走切到主屏分支；压测服务的会话操作器是否在该电脑上实际触发显示器切换，本次没有单独核实。

关键输出（k6 THRESHOLDS 节）：

```
checks                                         'rate>0.99'   rate=100.00%
http_req_duration{scenario:code_wrong_attempts}    'p(95)<50'   p(95)=340µs
http_req_duration{scenario:connect_code_info}      'p(95)<50'   p(95)=299.14µs
http_req_duration{scenario:connect_code_refresh}   'p(95)<50'   p(95)=261.09µs
http_req_duration{scenario:fixed_password_cycle}   'p(95)<500'  p(95)=35.84ms
http_req_duration{scenario:host_info}              'p(95)<50'   p(95)=205µs
http_req_duration{scenario:local_status}           'p(95)<50'   p(95)=257.29µs
http_req_duration{scenario:local_without_token}    'p(95)<50'   p(95)=238µs
http_req_duration{scenario:peer_host_info}         'p(95)<50'   p(95)=253.04µs
http_req_duration{scenario:session_cycle}          'p(95)<50'   p(95)=111µs
http_req_failed 各场景                             'rate<0.01'  rate=0.00%
```

## 结果
| 场景 | 请求数 | 失败率 | p95 | 阈值 | 结论 |
| --- | --- | --- | --- | --- | --- |
| host_info（200/s，响应含显示器与编码器） | 4001 | 0.00% | 205 us | p95 < 50 ms | 通过 |
| session_cycle（1 用户循环，含 Heartbeat 与结束会话） | 218355 | 0.00% | 111 us | p95 < 50 ms | 通过 |
| local_status（50/s） | 1000 | 0.00% | 257.29 us | p95 < 50 ms | 通过 |
| peer_host_info（50 轮每秒，每轮 2 个请求，期望 503 与 400） | 2000 | 0.00% | 253.04 us | p95 < 50 ms | 通过 |
| local_without_token（50/s，期望 401） | 约 1000 | 按期望 401 计入成功 | 238 us | p95 < 50 ms | 通过 |
| connect_code_info（100/s，GetConnectCodeInfo） | 2000 | 0.00% | 299.14 us | p95 < 50 ms | 通过 |
| connect_code_refresh（50/s，RefreshConnectCode 写操作） | 1000 | 0.00% | 261.09 us | p95 < 50 ms | 通过 |
| fixed_password_cycle（2/s，SetFixedPassword 加 ClearFixedPassword，含 argon2id） | 80 | 0.00% | 35.84 ms | p95 < 500 ms | 通过 |
| code_wrong_attempts（20/s，错误连接码，期望 401 或 429） | 约 400 | 按期望 401 与 429 计入成功 | 340 us | p95 < 50 ms | 通过 |

整体：229837 个请求，约 11491 请求每秒，平均耗时 75.8 us，p95 120 us，最大 42.17 ms；迭代 83227 次。local_without_token 与 code_wrong_attempts 没有设置失败率阈值，请求数为总请求数减去其余场景后的约数。

## 范围与局限
1. 压测对象是真实的路由、鉴权拦截器、会话管理与本地校验中间件，但 tailnet 身份用的是恒定返回同账号的假节点，没有经过真实 tsnet 的 WhoIs；真实 WhoIs 的耗时需要在两台设备组成的 tailnet 上实测，不在本次范围内。
2. 回环网络没有 tailnet 加密与中继开销，数值只说明服务端处理本身不是瓶颈，不能当作跨网络延迟。
3. 压测服务所在电脑的显示器查询用真实的 `display.List`，每秒轮询一次不在请求路径上；Sunshine 没有运行，encoder 为降级结果（仅 H.264，4K 60 fps），Sunshine 在线时 serverinfo 读取同样发生在 30 秒刷新里，不影响 GetHostInfo 耗时。
4. 错误连接码场景只来自同一个来源 IP，会很快进入 5 分钟锁定并返回 429，没有覆盖全局 20 次暂停；该规则由单元测试覆盖。固定密码连接的 argon2id 校验耗时只在 SetFixedPassword 中测到哈希成本，连接路径的校验成本相同量级，约 20 ms，由输错锁定规则限制频率。
5. 局域网接口监听与 `ConnectDevice` 直连参数复用 tailnet 处理器，压测服务未开启局域网监听，本次复跑没有覆盖局域网入口；需要实测局域网监听时给压测服务设置 `LANRemoteAPIAddress` 后复跑 `run.sh`。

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
