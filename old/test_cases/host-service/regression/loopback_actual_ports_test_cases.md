# 控制端回环端口与被控端 Sunshine 实际端口一致回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 连接码连接时 Moonlight 提示"计算机 DeskLink 尚未配对"，Moonlight 日志第 5 步 `https://127.0.0.1:41984/pair?...phrase=pairchallenge` 报 `SslHandshakeFailedError` | 两端都开着允许被远程控制（Sunshine 都选中 41989 端口组），Mac 用连接码连接 Windows | 控制端在 `127.0.0.1` 的 44989 端口组监听，被控端 Sunshine 在 `/serverinfo` 的 `HttpsPort` 上报实际端口 41984，Moonlight 连到控制端本机自己的 Sunshine |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 组装回环路由 | 监听 `[::1]` 上的对端实际端口，转发到对端标准端口 | `packages/core/ports/loopback_forward_test.go` `TestBuildLoopbackRoutesListensOnRemoteActualPortsAtIPv6Loopback` |
| C-02 | 真实开启转发 | TCP 与 UDP 都能经 `[::1]` 实际端口到达对端，Moonlight 地址为 `[::1]:<实际基准端口>` | `TestLoopbackManagerOpenListensOnRemoteActualPortsAndReachesRemote` |
| C-03 | 本机 Sunshine 占用 `127.0.0.1` 同号端口 | 回环转发照常开启 | `TestLoopbackManagerOpenDoesNotConflictWithLocalIPv4Sunshine` |
| C-04 | `::1` 上端口已被占用、第二台设备实际端口相同 | 返回 `ErrLoopbackPortsInUse`，不留下转发 | `TestLoopbackManagerOpenFailsWhenRemoteActualPortsInUse`、`TestLoopbackManagerRejectsSecondDeviceWithSameActualPorts` |
| C-05 | 被控端会话响应 | 返回 Sunshine 实际基准端口，Sunshine 没有运行时为 0 | `apps/host-service/internal/remoteapi/session_service_test.go` |
| C-06 | 控制端连接 | 按对端实际端口开启转发，返回 `[::1]` 地址；对端未返回端口或端口被占用时返回 `FailedPrecondition` 并结束对端会话 | `apps/host-service/internal/connection/service_test.go`、`direct_test.go` |
| C-07 | 旧版 `connection.json` 含 `loopback_base` | 读取时忽略，配对状态保留 | `store_test.go` `TestStoreIgnoresLegacyLoopbackBase` |

## 复现测试先失败的记录
- C-01 至 C-04 在修复前编译失败：`forward.MoonlightAddress undefined`、`undefined: ErrLoopbackPortsInUse`、`undefined: LoopbackForwardHost`。

## 实机验证
- 待两端安装修复版本后，用连接码与同账号直连各连接一次，确认不再出现 PIN 页错误、出现首帧。
