# Windows 被控端 Sunshine 启动慢导致账号直连失败回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Mac 用账号直连 Windows 直接失败，Mac 侧只记录"被控端没有可用的显示器"，连接结果为对方不可用 | Windows x64（g2768142，Intel 核显）服务启动后，Mac 选中该设备直连 | Sunshine 完成编码器探测后才监听，这台机器探测耗时约 35 秒（02:22:37 启动，02:23:12 找到编码器）；健康检查上限 30 秒，02:23:14 超时后服务停止 Sunshine，且启动失败的实例被丢弃，之后不再重试，每次会话都报"本机没有运行 Sunshine" |

实机证据（诊断包 `desklink-diagnostics-20261210-023442.zip`）：`desk-link.log` 02:23:14 "启动 Sunshine 失败，被控端串流不可用 … 在 30s 内没有通过健康检查"；`sunshine.log` 02:23:12 "Found H.264 encoder: h264_qsv"，02:23:14 mDNS 注册后立即注销；`ports.json` 实际端口组全为 0。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 默认启动等待时间 | 不少于实测编码器探测耗时的两倍 | `packages/core/sunshine/manager_test.go` `TestDefaultStartTimeoutCoversSlowEncoderProbe` |
| C-02 | 首次启动失败后 tailnet 进入运行状态 | 重新启动 Sunshine 并开始转发 | `apps/host-service/internal/daemon/hoststream_test.go` `TestSunshineStartFailureRetriesOnNextReconcile` |
| C-03 | 启动一直失败 | 服务继续运行，配对返回 Unavailable，不转发 | `TestSunshineStartFailureKeepsServiceRunningAndPairingUnavailable` |

## 复现测试先失败的记录
- C-01 修复前失败：`defaultStartTimeout` 为 30 秒，小于 70 秒。
- C-02 修复前失败：`Condition never satisfied`，`Sunshine 首次启动失败后，下一次复核应重新启动并开始转发`。

## 未确认
- 修复后在该 Windows 电脑上实机连接，需要用户安装新包后确认。
