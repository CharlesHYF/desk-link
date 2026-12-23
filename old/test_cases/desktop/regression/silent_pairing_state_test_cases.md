# 配对无需点击与配对状态以被控端为准回归用例
> 创建日期：2026-12-10
> 修改日期：2026-12-13

**作废说明**：SP-01 至 SP-03 作废（2026-12-13，决定 81）：`Pair` 不再启动 Moonlight，没有需要点击的提示，对应测试已删除；配对失败判定与旧条目替换改由 `unit/moonlight_test_cases.md` 的 MO-048 至 MO-058 覆盖。SP-04 至 SP-07 继续有效。

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 首次配对后多出 Moonlight 的"配对成功"提示，必须手动点击才继续连接 | 首次连接一台未配对设备 | `Launcher.Pair` 等待 `moonlight pair` 退出，Moonlight 6.2.0 成功后弹出提示，关闭提示才调用 `Qt.quit()` |
| R-02 | Moonlight 配对失败时 DeskLink 仍认为配对成功 | 配对过程中 PIN 校验失败 | Moonlight 失败提示关闭后同样以 0 退出，`Pair` 只看退出码 |
| R-03 | DeskLink 显示未配对，连接时 Moonlight 提示"已经配对"，被控端等到配对超时 | Moonlight 保留旧证书而被控端记录为未配对 | Moonlight 对已保存证书的主机直接报"已经配对"，不提交 PIN |
| R-04 | DeskLink 与 Moonlight 都认为已配对，但串流时 Moonlight 报未配对 | 被控端撤销或禁用了该客户端证书 | `ReconcileHost` 只看 Moonlight 配置里是否有 `srvcert`，没有向被控端核验 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| SP-01 | 假 Moonlight 300 毫秒后写入被控端证书，然后停在提示上不退出 | `Pair` 在 3 秒内返回成功并终止进程 | `apps/desktop/internal/moonlight/moonlight_test.go` 的 `TestPairEndsMoonlightOnceServerCertificateSaved` |
| SP-02 | 假 Moonlight 以 0 退出但没有写入证书 | 返回 `ErrPairFailed` | `TestPairReportsFailureWhenMoonlightExitsWithoutCertificate` |
| SP-03 | 配置中已有同一被控端标识的证书 | 配对前删除该条目，旧证书不被当作本次成功 | `TestPairRemovesStaleEntryOfSameServerBeforePairing` |
| SP-04 | 被控端 HTTPS 承认客户端证书 | `ReconcileHost` 返回已配对 | `apps/desktop/internal/moonlight/pairstatus_test.go` 的 `TestReconcileHostKeepsPairingAcceptedBySunshine` |
| SP-05 | 被控端对客户端证书返回 401 | 返回未配对，连接器随后忘记配对并自动重新配对 | `TestReconcileHostReportsUnpairedWhenSunshineRejectsClient` |
| SP-06 | 被控端证书与 Moonlight 保存的不一致 | 返回未配对 | `TestReconcileHostReportsUnpairedWhenServerCertificateChanged` |
| SP-07 | Qt INI 的 `@ByteArray` 值带引号与转义 | 正确还原原始字节 | `TestDecodeQtByteArrayHandlesQuotesAndEscapes` |

## 复现测试先失败的记录
- SP-01、SP-02、SP-03 在修复前失败：旧实现等待进程退出（SP-01 超时），把 0 退出当作成功（SP-02），不删除旧条目（SP-03）。
- SP-05、SP-06 在修复前失败：旧实现只要配置有 `srvcert` 就返回已配对。

## 未验证
- 实机：macOS 与 Windows 上首次配对时 Moonlight 配对窗口出现后自动关闭，不再需要点击；被控端撤销配对后再次连接自动重新配对。
