# 接口压测报告
> 日期：2026-12-07
> 脚本：`test_cases/stress/remote_api.js`，运行：`bash test_cases/stress/run.sh`
> 环境：Apple M5，macOS 26.5.1，Go 1.27.2，k6 v2.3.0，服务与 k6 在同一台电脑，经 127.0.0.1 回环

## 本次更新（显示器与编码能力上报）
GetHostInfo 增加 displays、encoder 与 active_display_id，内容来自每秒轮询的缓存，请求路径不调用系统接口；本地接口新增 GetPeerHostInfo、WatchPeerHostInfo、SwitchPeerDisplay。新增场景 peer_host_info 压测 GetPeerHostInfo：压测服务的假节点没有对端，请求走"对端不存在"的错误路径（返回 unavailable）并混入空 device_id 的参数校验路径，测的是本地代理的校验、对端查找与错误映射成本，不含真实 tailnet 往返。WatchPeerHostInfo 与 SwitchPeerDisplay 依赖活动连接与对端流，只靠单元测试覆盖，不纳入压测。

## 结论
五个场景的全部阈值通过；检查项 153456 次全部成功。session_cycle 每轮增加 Heartbeat，并交替用 EndSession 与本地 EndActiveSession 结束会话。

## 结果
| 场景 | 请求数 | 失败率 | p95 | 阈值 | 结论 |
| --- | --- | --- | --- | --- | --- |
| host_info（200/s，响应含显示器与编码器） | 4001 | 0.00% | 2.09 ms | p95 < 50 ms | 通过 |
| session_cycle（1 用户循环，含 Heartbeat 与结束会话） | 82470 | 0.00% | 426 us | p95 < 50 ms | 通过 |
| local_status（50/s） | 1000 | 0.00% | 1.85 ms | p95 < 50 ms | 通过 |
| peer_host_info（50 轮每秒，每轮 2 个请求，期望 503 与 400） | 2002 | 按期望状态码计入成功 | 1.64 ms | p95 < 50 ms | 通过 |
| local_without_token（50/s，期望 401） | 约 1000 | 按期望 401 计入成功 | 1.85 ms | p95 < 50 ms | 通过 |

整体：90474 个请求，约 4523 请求每秒，平均耗时 222 us，最大 21.19 ms。

与 2026-12-04 的结果相比，host_info 的 p95 由 124 us 升到 2.09 ms：本次响应体增加了显示器与编码器，且并行场景由四个变为五个并共享同一台电脑的 CPU，没有单独定位各因素的占比；绝对值仍远低于 50 ms 阈值。

## 范围与局限
1. 压测对象是真实的路由、鉴权拦截器、会话管理与本地校验中间件，但 tailnet 身份用的是恒定返回同账号的假节点，没有经过真实 tsnet 的 WhoIs；真实 WhoIs 的耗时需要在两台设备组成的 tailnet 上实测，不在本次范围内。
2. 回环网络没有 tailnet 加密与中继开销，数值只说明服务端处理本身不是瓶颈，不能当作跨网络延迟。
3. 压测服务所在电脑的显示器查询用真实的 `display.List`，每秒轮询一次不在请求路径上；Sunshine 没有运行，encoder 为降级结果（仅 H.264，4K 60 fps），Sunshine 在线时 serverinfo 读取同样发生在 30 秒刷新里，不影响 GetHostInfo 耗时。
4. 当前接口都是轻量的内存操作；剪贴板、文件、配对等后续实现的接口需要在落地时补压测场景。
