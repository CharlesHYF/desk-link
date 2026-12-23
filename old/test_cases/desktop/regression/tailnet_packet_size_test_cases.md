# 视频分包不超过 tailnet MTU 回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 串流卡顿，经中继或无线网络时更明显，丢包后画面模糊 | 任意经 tailnet 的串流 | Moonlight 连接 `[::1]` 时按本地网络使用 1392 字节分包，Sunshine 的视频 UDP 包超过 tailnet MTU 1280，在 netstack 中被分片 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| PS-01 | 生成 Moonlight 串流参数 | 含 `--packet-size 1024`，1024 加最大开销 96 不超过 1280 | `apps/desktop/internal/quality/selection_test.go` 的 `TestBuildMoonlightArgsKeepsVideoPacketsWithinTailnetMTU` |
| PS-02 | 各档画质参数 | 参数末尾带 `--packet-size 1024` | `TestBuildMoonlightArgs` |

## 复现测试先失败的记录
- PS-01、PS-02 在修复前失败：旧实现不传 `--packet-size`。

## 未验证
- 实机串流中分片是否消失、卡顿是否改善，需按实验清单 E1、E4 测量。
