# daemon 测试夹具未等待 Sunshine 启动导致用例偶发失败回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | CI 负载高时 `TestSameAccountSessionPairingIsNotRecorded` 等用例偶发失败，提交 PIN 返回"本机没有运行 Sunshine"，重跑通过（2026-12-10 PR #47 Windows CI） | 临时在 `hoststream.go` 的 `startInstance` 开头加 `time.Sleep(300 * time.Millisecond)`，执行 `go test ./apps/host-service/internal/daemon` | `streamFixture.runFixture` 只等待本地接口发现文件出现；`Run` 在 `startAPIServers` 中写入发现文件，之后才调用 `stream.Start` 启动 Sunshine，用例可能在 Sunshine 启动完成前开始 |

业务代码不变：真实客户端在 Sunshine 启动完成前提交 PIN 时返回 Unavailable 属于预期行为，问题只在测试夹具的等待条件。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | Sunshine 启动耗时 300 毫秒 | `runFixture` 等到 `Run` 调用 `WatchState`（位于 `stream.Start` 之后）再返回，整包用例全部通过 | `apps/host-service/internal/daemon` 整包，使用 `runFixture` 的全部用例 |
| C-02 | Sunshine 启动失败、被控开关关闭、没有配置 Sunshine 二进制、权限路径 | `stream.Start` 在这些结局下都会返回，`runFixture` 不会永久等待 | `TestSunshineStartFailureKeepsServiceRunningAndPairingUnavailable`、`TestSubmitPairingPinIsUnimplementedWithoutSunshineBinary`、`hoststream_policy_test.go` 中的用例 |
| C-03 | `Run` 在启动流程结束前退出或超过 `apiWaitTimeout` | 用例立即失败并给出原因，不阻塞 | `runFixture` 中的 `select` 分支 |

## 复现测试先失败的记录
- 修复前加入临时延迟后整包 17 个用例失败，例如 `TestCodeSessionEndUnpairsOnlyPairingCreatedBySession`、`TestSubmitPairingPinSucceedsThroughInjectedSubmitter`、`TestSessionEndedLocallyClosesStreaming`、`TestHostForwardingStartsOnlyAfterTailnetRunningWithIPv4`、`TestRestartRevokesPairingLeftByFailedRevocation`。
- 修复后保留临时延迟连续执行 3 次与 `-race` 执行 1 次，整包全部通过；临时延迟未提交。
