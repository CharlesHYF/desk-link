# 旧待配对请求被误提交回归用例
> 创建日期：2026-12-05
> 修改日期：2026-12-05

## 问题
Sunshine 里留着上一次被放弃的待配对请求 stale 时，控制端并发启动 Moonlight pair 与 PairDevice，PairDevice 先到被控端，第一次查询只看到 stale，PIN 被提交给 stale。被控端返回成功，控制端写入已配对，本次 Moonlight 请求等到超时。

## 根因
`pollPendingPairing` 拿到配对锁后立即查询并取最后一个未提交过的 pairing_id，被控端没有可以区分新旧请求的基线。

## 修复
RequestSession 时记录 Sunshine 里已有的 pairing_id 作为该会话的基线，SubmitPairingPin 只提交基线之后新出现的请求；基线缺失时把拿锁后第一次成功查询的结果作为基线。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-STALE-001 | 假 Sunshine 在 RecordExistingPairings 时返回 stale；SubmitPairingPin 时前两次查询返回 stale，之后返回 stale 与 fresh | 提交的 pairing_id 为 stale | 只提交 fresh，没有提交 stale | TestSubmitPairingPinSkipsPairingExistingBeforeSession |
| RG-STALE-002 | 记录基线时列表为空，SubmitPairingPin 第一次查询就返回 fresh | 无 | 只查询 1 次并提交 fresh，不超时 | TestSubmitPairingPinSubmitsFreshOnFirstQueryWhenBaselineEmpty |
| RG-STALE-003 | 记录基线时查询失败，提交时第一次成功查询返回 stale，之后返回 stale 与 fresh | 提交的 pairing_id 为 stale | 把第一次成功查询作为基线，只提交 fresh | TestSubmitPairingPinUsesFirstQueryAsBaselineWhenRecordFailed |
| RG-STALE-004 | 基线只有 stale，之后没有新请求 | 提交 stale 并返回成功 | 返回 `ErrPairingTimeout`，没有提交任何 PIN | TestSubmitPairingPinTimesOutWhenOnlyBaselinePairingRemains |
| RG-STALE-005 | RequestSession 成功后查看提交器收到的调用 | 没有记录基线的调用 | 提交器收到 RecordExistingPairings，sessionID 为返回的 session_id | TestRequestSessionRecordsExistingPairingsBeforeResponse |

测试代码：`apps/host-service/internal/pairing/pairing_test.go`、`apps/host-service/internal/remoteapi/session_service_test.go`。
