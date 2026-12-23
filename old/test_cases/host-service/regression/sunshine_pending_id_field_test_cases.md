# 真实响应下 Client 到 Submitter 提交链回归用例
> 创建日期：2026-12-09
> 修改日期：2026-12-09

## 问题
`sunshine.Client` 读不到 GET /api/pin 的 `id`（见 `test_cases/core/regression/sunshine_pending_id_field.md`），Submitter 在 Sunshine 已出现新待配对请求时仍等满 30 秒并返回 `ErrPairingTimeout`，不会发出 POST。另外超时瞬间被取消的查询会产生取消错误，覆盖此前真实的查询失败原因，使排查看到的只有 context deadline exceeded。

## 根因
解析字段名错误；`pollPendingPairing` 无条件用最新查询错误覆盖 `lastListErr`。

## 修复
客户端改读 `id`；`pollPendingPairing` 在配对上下文已结束时不用取消错误覆盖已有的真实查询错误。提交仍只选基线之后新出现的编号，不按首个待配对请求盲目提交，不取消其他客户端的配对。

## 复现测试失败输出（修复前）
```text
--- FAIL: TestChainSubmitsNewPendingWithRealSunshineResponse
--- FAIL: TestChainSubmitsOnlyNewPendingAndKeepsOlderRequest
--- FAIL: TestChainReportsUnexpectedListResponses/空响应体
--- FAIL: TestSubmitPairingPinKeepsListErrorWhenInFlightQueryIsCancelled
    expected: "接口返回失败"
    in chain: "等待配对超时: 50ms 内没有出现待配对请求，最后一次查询失败: context deadline exceeded"
```

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-CHAIN-001 | 空基线后 GET 返回真实格式新请求 | 超时，无 POST | 提交成功，POST 体含 pairing_id、pin、name | TestChainSubmitsNewPendingWithRealSunshineResponse |
| RG-CHAIN-002 | 基线含旧请求，之后 GET 返回旧与新两个请求 | 超时，无 POST | 只 POST 新请求编号，旧请求不被提交 | TestChainSubmitsOnlyNewPendingAndKeepsOlderRequest |
| RG-CHAIN-003 | 基线含旧请求，之后没有新请求 | 超时 | 返回 `ErrPairingTimeout`，没有 POST | TestChainDoesNotSubmitWhenOnlyOlderPendingExists |
| RG-CHAIN-004 | 空基线，50 毫秒后才出现新请求 | 超时 | 等到新请求后提交成功 | TestChainWaitsForNewPendingAfterEmptyBaseline |
| RG-CHAIN-005 | GET 返回旧字段 pairing_id 的列表 | 静默等到超时 | 超时错误包装 `ErrUnexpectedResponse`，没有 POST | TestChainRejectsLegacyPairingIDListWithoutSubmitting |
| RG-CHAIN-006 | GET 返回空响应、非法 JSON、缺少 pairings | 静默等到超时 | 超时错误包装 `ErrUnexpectedResponse`，没有 POST | TestChainReportsUnexpectedListResponses |
| RG-CHAIN-007 | GET 返回业务 status 为 false 或状态码 401 | 取消错误覆盖原因 | 超时错误包装 `ErrAPIRejected`，没有 POST | TestChainReportsListAPIRejection |
| RG-CHAIN-008 | POST 返回业务 status 为 false 或状态码 400 | 无法到达 | 返回 `ErrAPIRejected`，不是超时，且只 POST 一次 | TestChainReportsSubmitRejection |
| RG-CHAIN-009 | 第 1 次查询失败，第 2 次起阻塞到超时取消 | 错误链只有 context deadline exceeded | 错误链保留第 1 次的真实错误，不含 deadline exceeded | TestSubmitPairingPinKeepsListErrorWhenInFlightQueryIsCancelled |

测试代码：`apps/host-service/internal/pairing/pairing_client_test.go`、`apps/host-service/internal/pairing/pairing_test.go`。

## 未验证
单元测试与 httptest 服务端不代表产品配对成功。成功须在真实被控端与控制端以 PairDevice 成功、Moonlight 握手与首帧为准，本任务未执行实机验收。
