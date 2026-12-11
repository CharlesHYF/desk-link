# 高延迟链路 RTSP 握手失败回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-11

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 控制端连接后 Moonlight 弹出"启动 RTSP handshake 失败: 错误 -1，检查防火墙和端口转发规则"，关闭防火墙也一样 | macOS 控制端连接 Windows 被控端，链路延迟约 440 ms | Sunshine 收到 `/launch` 后只保留启动会话 `ping_timeout`（默认 10 秒），RTSP 握手没有在此期间完成时丢弃会话。经 tailnet 回环转发，RTSP 每个请求新建一条连接，每个请求耗时 1 到 6 秒，握手在开始约 11 秒后失败，失败步骤每次不同（ANNOUNCE、SETUP audio、SETUP video、PLAY）。Moonlight 的端口测试同时报告 TCP 48010、UDP 48000、UDP 48010 可达 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 渲染 DeskLink 自有实例的 sunshine.conf | 写入 `ping_timeout = 30000` | `packages/core/sunshine/layout_test.go` `TestRenderConfig` |

## 复现测试先失败的记录
- C-01 修复前失败：配置内容不含 `ping_timeout = 30000`。

## 实机证据
- Windows 被控端 Sunshine 日志 11:11:37 收到启动，11:11:47 记录 "New streaming session started"，11:11:57 记录 "Initial Ping Timeout"；同一次 macOS 控制端 Moonlight 日志从握手开始到 "RTSP PLAY request failed: -1" 用了 11 秒。
- Sunshine 分支 `src/rtsp.cpp` `session_raise` 用 `config::stream.ping_timeout` 设置启动会话过期定时器，`src/config.cpp` 默认值 10 秒，`ping_timeout` 配置单位为毫秒。
