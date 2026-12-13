# 配对只认本次新保存的被控端证书回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-13

**作废说明**：R-01 至 R-04 作废（2026-12-13，决定 81）：`Pair` 不再轮询 Moonlight 配置，`pairing_snapshot_test.go` 已删除；旧证书不被当作本次成功、旧证书被新证书替换改由 `unit/moonlight_test_cases.md` 的 MO-055、MO-056 覆盖。

## 问题
`Launcher.Pair` 在 Moonlight 配置里出现该被控端标识的有效证书时就判定配对成功。启动前读不到被控端标识时不会删除旧条目，配置里残留的同标识旧证书会被当成本次配对结果，串流随后在 HTTPS 阶段失败。

## 根因
轮询与进程退出判定只检查"是否存在有效证书"，没有区分证书是本次 Moonlight 进程保存的还是启动前就有的。Moonlight 6.2.0 只在 HTTPS pairchallenge 返回 paired=1 后才保存证书（`app/backend/nvpairingmanager.cpp`、`app/backend/computermanager.cpp`）。

## 用例
| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 启动前读不到被控端标识，配置中已有同标识旧证书，Moonlight 不写新证书 | 不在轮询中提前判定成功 |
| R-02 | 同上，Moonlight 进程退出 | 返回配对失败 |
| R-03 | 启动前能读到被控端标识，Moonlight 写入新证书 | 判定成功 |
| R-04 | 旧证书被 Moonlight 替换为新证书 | 判定成功 |

测试代码：`apps/desktop/internal/moonlight/pairing_snapshot_test.go`，对应 `TestPairIgnoresStaleCertificateWhenUUIDUnavailableBeforeLaunch`、`TestPairReportsFailureOnExitWhenOnlyStaleCertificateRemains`、`TestPairSucceedsWhenUUIDReadableBeforeLaunch`、`TestPairSucceedsWhenStaleCertificateReplacedByNewOne`。

## 复现测试先失败的记录
R-01、R-02 在 f4d70e5 上失败：旧证书被判定为本次配对成功，Pair 提前返回 nil；修复后 4 个用例通过。空 PEM 模板的回归见 `moonlight_empty_certificate_test_cases.md`，继续保留。
