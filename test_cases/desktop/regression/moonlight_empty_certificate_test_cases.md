# Moonlight 空证书模板误判已配对回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-13

**作废说明**：C-04、C-05 作废（2026-12-13，决定 81）：`Pair` 不再启动 Moonlight，不存在 Moonlight 写入空 PEM 的过程，对应测试已删除；被控端第 1 阶段不出示证书改由 `unit/moonlight_test_cases.md` 的 MO-053 覆盖。C-01 至 C-03 继续有效。

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | Windows 控制端连接 macOS 被控端停在配对阶段，最终提示"自动配对超时，请重试"，桌面日志为"等待配对超时: 30s 内没有出现待配对请求" | Windows 控制端点击 macOS 设备的连接 | Moonlight 发出 `getservercert` 后在 Moonlight.ini 写入 `@ByteArray(-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n)`。旧实现只排除空字符串与 `@ByteArray()`，把空 PEM 模板判为已配对，配对轮询提前结束 Moonlight，被控端收不到待配对请求 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 空 PEM 模板（含带引号写法）、无效 DER、错误 PEM 类型、截断 PEM、无效 Qt 转义 | 不判为已配对 | `apps/desktop/internal/moonlight/pairing_certificate_test.go` `TestHostEntryRejectsInvalidServerCertificates` |
| C-02 | 有效证书（含带引号写法） | 判为已配对 | `TestHostEntryAcceptsValidServerCertificate` |
| C-03 | Windows CRLF 配置中同一主机为空 PEM | 核对与配对轮询都返回未配对 | `TestReconcileHostRejectsEmptyCertificateInWindowsSettings` |
| C-04 | Moonlight 写入空 PEM 后继续等待 | 不提前结束 Moonlight，到调用方期限返回超时 | `TestPairKeepsWaitingWhenMoonlightSavesEmptyCertificate` |
| C-05 | Moonlight 写入空 PEM 后以 0 退出 | 返回配对失败 | `TestPairReportsFailureWhenMoonlightExitsAfterSavingEmptyCertificate`（2026-12-12 补充，见 `moonlight_pair_stage_failure_test_cases.md`） |

## 复现测试先失败的记录
- C-01、C-03、C-04 修复前失败；C-04 得到 nil，期望 `context.DeadlineExceeded`。

## 来源
- 用户在 Windows 控制端的排查记录（2026-12-11），对应版本 `0.1.0-dev.20261211.g6ba0dff`。
- 修复后 Windows 到 macOS 的实机配对与串流未验证。
