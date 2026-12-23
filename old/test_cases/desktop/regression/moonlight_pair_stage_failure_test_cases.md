# Moonlight 配对阶段失败判定回归用例
> 创建日期：2026-12-12
> 修改日期：2026-12-13

**作废说明**：C-01、C-02、C-03、C-06 作废（2026-12-13，决定 81）：`Pair` 不再启动 Moonlight，也不读取 Moonlight 日志判定配对结果，对应测试已删除；各阶段 paired=0 改由 `unit/moonlight_test_cases.md` 的 MO-052 覆盖。C-04、C-05 只验证日志标记识别，继续保留。

## 问题
| 编号 | 问题 | 原因 |
| --- | --- | --- |
| R-01 | Moonlight 配对在 HTTPS 第 5 阶段（pairchallenge）或更早阶段失败后停在需要点击的错误对话框上，DeskLink 一直等到 70 秒配对期限，最终提示"自动配对超时"，而不是立即提示配对失败 | `Launcher.Pair` 只按配置中是否新保存有效被控端证书判定结果，Moonlight 失败后不退出，配置里也不会出现证书 |
| R-02 | 若配置中出现有效证书而日志记录了配对阶段失败，DeskLink 会报告配对成功 | 判定只看证书，不看 Moonlight 日志的失败标记 |
| R-03 | Windows 上 C-01、C-02 失败：DeskLink 读不到 Moonlight 输出日志里完整的失败标记行 | 合并配对参数脱敏后，输出日志经 PIN 脱敏写入器写出，写入器总是暂存末尾 PIN 长度减 1 个字节，失败行末尾 `#5` 与换行要等进程结束后的 Flush 才写出；Windows 的 Moonlight 日志就是这份输出日志 |

## 源码核实（moonlight-qt 6.2.0）
- `app/backend/nvpairingmanager.cpp:263` 只把未验证的被控端证书设置到配对专用的 `NvHTTP` 副本（`NvPairingManager` 构造时 `m_Http(computer)` 复制证书，`app/backend/nvhttp.cpp:48`），不改 `NvComputer`。
- 第 5 阶段经 HTTPS 发送 `phrase=pairchallenge`，`paired` 不为 1 时记录 `Failed pairing at stage #5` 并返回 `FAILED`（`nvpairingmanager.cpp:359-367`）；HTTPS 请求出错时 `NvHTTP` 抛异常，同样不会走到下一步。
- 只有第 5 阶段成功后才执行 `serverCert = std::move(unverifiedServerCert)`（`nvpairingmanager.cpp:370`），并由 `PendingPairingTask` 在 `PAIRED` 分支调用 `saveHost` 写入 `[hosts]`（`app/backend/computermanager.cpp:615-619`）。
- 结论：6.2.0 在第 5 阶段失败时不会把被控端证书写入 `[hosts]`，配置中只会留下添加主机时的空 PEM 模板，R-02 在当前版本不会出现；R-01 会出现。修复按日志标记优先判定失败，同时覆盖 R-02，防止以后的 Moonlight 版本改变保存时机。
- 被控端 Sunshine 在第 4 阶段 `clientpairingsecret` 校验通过后就把客户端证书加入已配对列表（desk-link-sunshine `src/nvhttp.cpp:912`），第 5 阶段对 HTTPS 请求直接返回 `paired=1`（`src/nvhttp.cpp:1116-1119`）；Moonlight 失败后发送的 HTTP `unpair` 在 Sunshine 中没有对应接口。第 5 阶段失败时被控端可能已记录该客户端，DeskLink 判定失败后由连接器调用 `ForgetPairing` 回滚 DeskLink 的配对记录，下次连接重新配对。

## 用例
| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | Moonlight 保存空 PEM 主机条目，日志写入 `Failed pairing at stage #5` 后停在对话框 | 2 秒内返回 `ErrPairFailed`，结束 Moonlight，错误信息不含 PIN | `apps/desktop/internal/moonlight/pairing_stage_failure_test.go` `TestPairReportsFailureWhenMoonlightLogsStageFiveFailure` |
| C-02 | 日志先写入第 5 阶段失败，随后配置出现有效新证书 | 返回 `ErrPairFailed`，不报告成功 | `TestPairReportsFailureWhenStageFiveFailedEvenIfCertificateSaved` |
| C-03 | Moonlight 只保存空 PEM 主机条目后以 0 退出 | 返回 `ErrPairFailed` | `TestPairReportsFailureWhenMoonlightExitsAfterSavingEmptyCertificate` |
| C-04 | `Failed pairing at stage #N`、`Incorrect PIN`、`MITM detected`、`Server likely already pairing`、`"pair" request failed with error` | 都识别为配对失败；普通信息行不识别 | `apps/desktop/internal/moonlight/logwatch_test.go` `TestParsePairFailureRecognizesMoonlightMarkers` |
| C-05 | 配置目录同时有旧的 Moonlight 日志与 DeskLink 输出日志 | 只读取进程启动后 Moonlight 新建的日志 | `TestFindMoonlightLogSkipsOlderAndDeskLinkLogs`、`TestLogTailWaitsForMoonlightLogToAppear` |
| C-06 | 脱敏写入器收到末尾不是 PIN 开头的内容，或末尾是 PIN 开头几位 | 前者立即整段写出；后者只暂存与 PIN 开头相同的字节；进程退出后先写出暂存字节再读日志 | `apps/desktop/internal/moonlight/moonlight_test.go` `TestPinMaskingWriterWritesTailThatCannotStartPin` |

## 复现测试先失败的记录
修复前在 `1d25f24` 上执行 `go test ./internal/moonlight/ -run 'StageFive|EmptyCertificate' -v`：C-01 到 3 秒期限才返回 `context deadline exceeded`，期望 `执行 Moonlight 配对失败`；C-02 返回 nil，即 DeskLink 报告配对成功。C-03 修复前已通过。R-03：PR #86 的 Windows CI（运行 49094688934）中 C-01、C-02 失败；C-06 在修复前的本机执行输出 `actual  : "Failed pairing at stage "`。

## 空 PEM 回归
`moonlight_empty_certificate_test_cases.md` 的 C-01 至 C-04 在 #74（只认本次新保存的证书）之后仍保留并有效：临时把 `getCertificateDigest` 改为不解析 X.509 后，`TestHostEntryRejectsInvalidServerCertificates`、`TestReconcileHostRejectsEmptyCertificateInWindowsSettings`、`TestPairKeepsWaitingWhenMoonlightSavesEmptyCertificate` 全部失败，恢复后通过。本次的 C-03 补上空 PEM 在进程退出路径上的覆盖。
