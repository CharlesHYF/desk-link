# Sunshine 待配对请求编号字段回归用例
> 创建日期：2026-12-09
> 修改日期：2026-12-09

## 问题
Sunshine `GET /api/pin` 返回的待配对元素编号字段是 `id`，`sunshine.Client` 却读取 `pairing_id`。有待配对请求时解析结果静默变成空列表，自动配对提交器一直等不到新请求，30 秒后返回配对超时，用户被要求手动输入 PIN。

## 根因
`packages/core/sunshine/client.go` 的 `decodePairingList` 只定义了 `pairing_id` 标签，缺少该字段的元素被直接跳过；旧测试夹具也只构造了 `pairing_id`，没有真实响应。证据：Windows 实测响应 `{"pairings":[{"address":"127.0.0.1","id":"<32 位十六进制>","name":"roth"}]}`，Sunshine 源码 `confighttp.cpp` getPendingPairings 同样输出 `id`；`POST /api/pin` 的请求体字段仍是 `pairing_id`。

## 修复
`parsePendingPairings` 只按真实契约解析 `{"pairings":[{"id","name"}]}`；响应为空、非法 JSON、缺少 `pairings`、元素缺少 `id` 时返回 `ErrUnexpectedResponse`，不再静默当作没有待配对请求；业务 `status` 为 false 与非 2xx 沿用 `ErrAPIRejected`。`POST` 保持 `pairing_id`。

## 复现测试失败输出（修复前）
```text
--- FAIL: TestListPendingPairings/真实响应单个待配对请求
    expected: []sunshine.PendingPairing{{PairingID:"<ID>", Name:"roth"}}
    actual  : []sunshine.PendingPairing(nil)
--- FAIL: TestListPendingPairingsRejectsUnexpectedResponses/空响应体
    An error is expected but got nil.
```

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-PID-001 | GET 返回真实格式单个待配对请求 | 解析出 0 个 | 解析出 1 个，PairingID 为响应的 id | TestListPendingPairings |
| RG-PID-002 | GET 返回旧请求在前、新请求在后的两个请求 | 解析出 0 个 | 按响应顺序返回两个 | TestListPendingPairings |
| RG-PID-003 | GET 返回 `{"pairings":[]}` | 无错误、空列表 | 无错误、空列表 | TestListPendingPairings |
| RG-PID-004 | GET 返回空响应、非法 JSON、非 JSON、缺少 pairings、pairings 为 null 或非数组、顶层数组、旧字段 pairing_id、元素缺少 id | 多数静默返回空列表 | 返回错误且不返回列表 | TestListPendingPairingsRejectsUnexpectedResponses |
| RG-PID-005 | GET 返回业务 status 为 false、字符串 false、状态码 401、500 | 状态码类已报错 | 均返回 `ErrAPIRejected` | TestListPendingPairingsReportsAPIRejection |
| RG-PID-006 | 假 Sunshine 进程的 GET 改为真实格式，客户端取出编号后 POST | 无 | 管理进程内的客户端取得 id 并以 pairing_id 提交 | TestManagerClientTalksToRunningInstance |

测试代码：`packages/core/sunshine/client_test.go`、`packages/core/sunshine/manager_test.go`、`packages/core/sunshine/fakesunshine_test.go`。

## 未验证
单元测试不代表产品配对成功。成功须在真实 Windows 与 macOS 上以 PairDevice 成功、Moonlight 握手与首帧为准，本任务未执行实机验收。
