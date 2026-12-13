# 待验证假设：串流失败出在转发链路而不是 Sunshine
> 状态：未确认。本文把此前"证据指向转发链路而不是 Sunshine"的结论改写为待验证假设，按原始日志逐条列出支持与反驳的事实。
> 实验：2026-12-11 15:43:40 至 15:46:40，Mac(控制端与被控端)与 Windows(控制端与被控端)双向连接。
> 版本：两端 DeskLink 提交 f4d70e5；Windows Sunshine 2026.914.233613 提交 63d35f7；Mac Sunshine 分支维护提交 89be477e；Moonlight 6.2.0。

## 证据来源与引用写法
| 简称 | 来源 | 说明 |
| --- | --- | --- |
| W | `DeskLink-Windows-evidence-20261211-154340-154640.zip` 解压后的 `raw-full/` | Windows 设备主人导出的旧版证据包，`raw-full` 为未脱敏原文，只读分析，本文不摘录敏感值 |
| WM | 同一 zip 的 `Moonlight-desklink-1796975090130.sanitized.log` | Windows 控制 Mac 时的 Moonlight 日志，进程起点 15:44:50.130 |
| M | `desklink-investigation-20261211-bidirectional/` | Mac 侧调查目录；Moonlight 日志在 `mac-moonlight-redacted/`，文件名为进程起点秒数 |
| 上游 | Sunshine 63d35f7 与 moonlight-qt v6.2.0 源码 | 行号按对应标签或提交 |

Moonlight 日志行首是进程启动后的相对时间。两端时钟偏差未测量，下文跨端比较只使用与偏差无关的推理；偏差相关的推算单独标为未确认。tailnet 地址末段写作 x。

## 转发链路回顾
- 控制端在 `[::1]` 上监听远端 Sunshine 的实际端口，转发到远端 tailnet 地址的标准端口(`packages/core/ports/loopback_forward.go:74-97`)。
- 被控端把 tailnet 标准端口转发到 `127.0.0.1` 上的 Sunshine 实际端口(`packages/core/ports/host_forward.go:40-70`)。
- 转发器对单个连接不写日志：拨号失败直接返回(`packages/core/ports/forward.go:289-292`)，复制错误被丢弃(`packages/core/ports/forward.go:315`)。所以"转发日志没有报错"不能作为证据。
- DeskLink 自己只用 HTTP 访问 serverinfo(`packages/core/sunshine/client.go:222-232`)，不覆盖 HTTPS 端口。

## 支持假设的事实(5 条)
1. **Mac 控制 Windows 第一次：HTTPS 请求超时而同一主机 HTTP 在线。** Moonlight 进程 1796975047 在 +2 秒判定主机在线(M `mac-moonlight-redacted/Moonlight-1796975047.log:20`，HTTP 41989)，+7 秒 `https://[::1]:41984/applist` 超时被取消(同文件 `:21-22`)。applist 走 HTTPS 41984，超时上限 5 秒(moonlight-qt `app/backend/nvhttp.cpp:16` REQUEST_TIMEOUT_MS)。HTTP 通、HTTPS 不通，与 41984 那一路转发或其回程异常相符。
2. **Mac 控制 Windows 第二次：请求到达 Windows Sunshine，Mac 仍判定离线。** Moonlight 进程 1796975146 在 +2 秒判定离线(M `Moonlight-1796975146.log:20`)，+30 秒连接失败(同文件 `:21`，对应 moonlight-qt `app/cli/startstream.cpp:9` COMPUTER_SEEK_TIMEOUT 30000)；同一时段 Windows Sunshine 三次处理 HTTPS serverinfo(W `sunshine.log:357-359`，15:45:52.674、15:46:01.520、15:46:07.993)。请求能到达，客户端却没有在 2 秒快速失败时限(moonlight-qt `nvhttp.cpp:15`)内拿到可用响应，与回程丢失或延迟相符。
3. **Windows Sunshine 没有拒绝 TLS 客户端。** W `sunshine.log` 全文(1-359 行)没有 `unknown -- denied`、`SSL Verification error`、`Client is disabled -- denied`；这三类日志在 Sunshine 63d35f7 `src/nvhttp.cpp:1639`、`:1656`、`:1665` 以 info 或 warning 级别输出，默认日志级别 info(`src/config.cpp:877`)能看到。可以排除 Sunshine 因证书未知、校验出错或客户端被禁用而拒绝 Mac。
4. **Windows Sunshine 进程在失败时段仍在正常工作。** 启动后完成编码器探测与 mDNS 注册(W `sunshine.log:349-355`)，之后只有四条 serverinfo 警告(`:356-359`)，没有崩溃、重启或错误行。
5. **DeskLink 的连接检查不覆盖 HTTPS 端口。** DeskLink 只经 HTTP 读取 serverinfo(`packages/core/sunshine/client.go:222-232`)，HTTPS 41984 那一路转发出问题时 DeskLink 自己发现不了，与"连接记录成功而 Moonlight 失败"相符(M `mac-live/connection-records.json` 中两条出站记录 result=1)。

## 反驳假设的事实(5 条)
1. **HTTPS 转发在同一时段送达过请求。** W `sunshine.log:356` 15:44:16.747 出现 `Unable to find MAC address for 127.0.0.1`。Sunshine 只在 HTTPS 请求时查询 MAC 填入 serverinfo(Sunshine 63d35f7 `src/nvhttp.cpp:1236-1240`，日志出自 `src/platform/windows/misc.cpp:215`)，来源地址 127.0.0.1 说明请求由被控端转发器送入；DeskLink 不发 HTTPS 请求(事实 5 引用的 `client.go:222-232`)，所以这是 Mac 的 Moonlight 经整条转发链路送到的 HTTPS 请求。HTTPS 转发至少能建立连接并送达请求，不是整路不通。
2. **HTTP 配对四步都经转发完成并得到响应。** Mac 进程 1796975029 依次发出 getservercert、clientchallenge、serverchallengeresp、clientpairingsecret(M `Moonlight-1796975029.log:24-27`)，后一步只在前一步响应校验通过后发出(moonlight-qt `app/backend/nvpairingmanager.cpp:345-371`)；Windows 服务记录配对 PIN 被 Sunshine 接受(W `service-desk-link.log:19`)。
3. **Windows 控制 Mac 方向的失败在 Sunshine 一侧。** Windows Moonlight 的 HTTP 配对请求经 Mac 转发得到响应，直到 serverchallengeresp 后报 `Incorrect PIN`(WM `:22-25`)，这是挑战摘要比较不相等的分支(moonlight-qt `nvpairingmanager.cpp:336`)，网络层已经通了。同一会话 a973...79f2 在 Mac 上 `/api/pin` 等待 13.7 秒后被取消(M `mac-host-service.log:18`、`:20`)，期间读取 Sunshine 权限状态失败(`:19`)，随后关闭被控准入(`:21`)并停止转发(`:22-24`)；Windows 侧同一会话结束失败(W `service-desk-link.log:21`)。此前调查已用隔离原型确认 Mac Sunshine 管理接口单线程等待的问题(M `双向连接调查结论.md:87-93`、`management-handler-isolation-probe-result.json`)。这一方向的证据指向 Sunshine 管理接口，不指向转发。
4. **Sunshine HTTPS 服务单线程，另一个请求慢就会让 applist 排队。** Sunshine 63d35f7 `src/nvhttp.cpp:201` 注明 HTTPS 服务单线程。若 serverinfo 的 MAC 查询或其他请求占住处理线程超过 5 秒，applist 同样会超时；支持事实 1、2 都可以由此解释，不需要转发出错。
5. **被控端转发目标与 Sunshine 监听一致。** Windows Sunshine 只监听 IPv4 回环(W `sunshine.log:6-7` bind_address 127.0.0.1、address_family ipv4，`:13` port 41989)，被控端转发目标正是 `127.0.0.1` 上的实际端口(`packages/core/ports/host_forward.go:14-15`、`:59`)，不存在地址族或端口不一致。

## 无法用现有证据验证的事项
1. **未确认：转发器单个连接的结果。** 转发器不记连接日志(`packages/core/ports/forward.go:289-292`、`:315`)。确认方法：复现时在 Mac 每秒执行 `lsof -nP -iTCP:41984`，在 Windows 每秒执行 `Get-NetTCPConnection -LocalPort 41984,47984`，看连接是否建立、停在哪个状态；或另立任务给转发器加连接级调试日志。
2. **未确认：Windows Sunshine 是否发出了 applist 响应。** applist 在 info 级别不写日志(Sunshine 63d35f7 `src/nvhttp.cpp:1296`)，请求明细只在 debug 级别输出(`:911-927`)。确认方法：由设备主人决定是否在一次复现中把 Sunshine 日志级别临时调为 debug，复现后改回。
3. **未确认：两端时钟偏差。** 此前按配对 PIN 接受时间与出站记录时间推算 Windows 比 Mac 快约 4.6 至 5.15 秒，推算依赖 `/api/pin` 何时返回的假设。确认方法：新采集脚本在 `system/clock.txt` 写入相对网络时间服务器的偏差，两端同时采集即可换算。
4. **未确认：Mac 第一次配对的 HTTPS pairchallenge 是否成功。** 发出后 5 秒进程收到 SIGTERM(M `Moonlight-1796975029.log:28-29`)，日志没有最终结果。确认方法：复现时保留 Moonlight 进程到配对结束，或在 DeskLink 增加配对完成后的 HTTPS 核验事件。

## 结论
- Windows 控制 Mac：反驳事实 3 表明失败在 Mac Sunshine 管理接口与配对，不支持转发假设。
- Mac 控制 Windows：支持事实 1、2 说明 HTTPS 响应没有按时回到 Moonlight，但反驳事实 1、4 说明转发能送达请求，且 Sunshine 单线程排队同样能解释超时。现有日志区分不了"转发回程丢失"与"Sunshine 响应慢"，假设维持未确认。
- 下一步按 `docs/guides/real-device-test.md` 复现，失败时两端用 `tools/diagnostics` 的采集脚本按同一时间窗口导出证据包，再补上面四项。
