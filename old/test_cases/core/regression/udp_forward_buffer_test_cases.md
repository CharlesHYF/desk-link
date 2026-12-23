# UDP 转发套接字缓冲回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 局域网串流间歇卡顿，调高码率更明显 | 被控端发送关键帧等突发视频包 | 转发器本机 UDP 套接字使用系统默认接收缓冲（Windows 64 KiB），突发包在转发协程读取前溢出被内核丢弃 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| UB-01 | 转发器为客户端打开上游 UDP 连接 | 上游连接收发缓冲各设置为 4 MiB | `packages/core/ports/forward_buffer_test.go` 的 `TestForwardUDPEnlargesUpstreamSocketBuffers` |
| UB-02 | 系统不允许 4 MiB | 降为 1 MiB | `TestConfigureUDPBuffersFallsBackWhenAboveSystemLimit` |
| UB-03 | 连接不支持调整缓冲（tsnet） | 跳过，不影响转发 | `TestConfigureUDPBuffersIgnoresConnWithoutBufferControl` |

## 复现测试先失败的记录
- UB-01 在修复前失败：旧实现不调用 `SetReadBuffer`，记录为空。
- UB-02、UB-03 在修复前编译失败：`configureUDPBuffers` 不存在。
- 丢包实验见 `docs/notes.md` 的"调查记录：UDP 转发突发丢包"：默认缓冲 3 轮收到 1282、2885、1304 / 3000 个，4 MiB 时 3 轮均为 3000 / 3000。

## 未验证
- Windows 与 macOS 实机串流中卡顿是否改善，需按实验清单 E1、E2 测量。
