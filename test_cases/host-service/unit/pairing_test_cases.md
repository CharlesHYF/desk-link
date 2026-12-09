# 自动配对提交器单元测试用例
> 测试代码：`apps/host-service/internal/pairing/pairing_test.go`、`apps/host-service/internal/pairing/pairing_client_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/pairing/... -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PR-001 | P0 | 参数非法 | 假 Sunshine | PIN 为空、3 位、5 位、含字母、含空白、全角数字，或客户端名为空与全空白 | 返回 `ErrInvalidPairingRequest`，不查询 Sunshine | 与预计一致 | Pass | TestSubmitPairingPinRejectsInvalidRequest |
| PR-002 | P0 | Sunshine 不可用 | 客户端来源返回错误 | 4 位 PIN 与客户端名 | 返回 `ErrSunshineUnavailable` 并包装原错误，锁已释放，换成可用客户端后配对成功 | 与预计一致 | Pass | TestSubmitPairingPinReturnsUnavailableWhenSourceFails |
| PR-003 | P1 | 来源未配置或返回空客户端 | 来源为 nil，或返回 nil 客户端 | 4 位 PIN 与客户端名 | 返回 `ErrSunshineUnavailable` | 与预计一致 | Pass | TestSubmitPairingPinReturnsUnavailableWhenSourceMissing |
| PR-004 | P0 | 第 N 次轮询才出现待配对 | 前 3 次查询返回空，第 4 次返回 pairing-1 | PIN 4321，客户端名带首尾空白 | 查询 4 次后提交一次，参数为 pairing-1、4321、去空白后的客户端名 | 与预计一致 | Pass | TestSubmitPairingPinSubmitsWhenPairingAppearsOnNthPoll |
| PR-005 | P0 | 跳过已提交的 pairing_id | 每次提交前 RecordExistingPairings 记录空基线；第一次配对已提交 pairing-1，第二次列表先只有 pairing-1，第 3 次查询出现 pairing-2 | 连续两次提交 | 第二次不提交 pairing-1，查询 3 次后提交 pairing-2 | 与预计一致 | Pass | TestSubmitPairingPinSkipsSubmittedPairingIDs |
| PR-006 | P0 | 多个待配对取最后一个 | 已记录空基线，列表为 old-1、old-2、latest | 提交 PIN | 提交的 pairing_id 为 latest | 与预计一致 | Pass | TestSubmitPairingPinPicksLastPendingPairing |
| PR-007 | P2 | 忽略空 pairing_id | 列表为 pairing-1 与空 id | 提交 PIN | 提交 pairing-1 | 与预计一致 | Pass | TestSubmitPairingPinIgnoresEmptyPairingID |
| PR-008 | P0 | 查询瞬时错误继续重试 | 前 2 次查询返回错误，第 3 次返回 pairing-1 | 提交 PIN | 不提前返回，第 3 次查询后提交成功 | 与预计一致 | Pass | TestSubmitPairingPinRetriesTransientListErrors |
| PR-009 | P0 | 提交失败透传 | SubmitPin 返回错误 | 提交 PIN | 返回值可 `errors.Is` 到原错误且不是超时；锁已释放，下一次配对不再选中失败的 pairing_id | 与预计一致 | Pass | TestSubmitPairingPinReturnsSubmitError |
| PR-010 | P0 | 没有待配对请求超时 | 超时 50 毫秒，查询一直返回错误 | 提交 PIN | 返回 `ErrPairingTimeout` 并包装最后一次查询错误，不提交；锁已释放，下一次配对成功 | 与预计一致 | Pass | TestSubmitPairingPinTimesOutWhenNoPairingAppears |
| PR-011 | P0 | 提交未完成超时 | 超时 50 毫秒，SubmitPin 阻塞到 ctx 结束 | 提交 PIN | 返回 `ErrPairingTimeout` | 与预计一致 | Pass | TestSubmitPairingPinTimesOutWhenSubmitHangs |
| PR-012 | P0 | 轮询期间调用方取消 | 查询一直返回空 | 轮询开始后取消 ctx | 返回 `context.Canceled`，不是 `ErrPairingTimeout` | 与预计一致 | Pass | TestSubmitPairingPinReturnsCancelWhenCallerCancelsWhilePolling |
| PR-013 | P0 | 并发两个请求严格串行 | 第一个请求阻塞在 SubmitPin | 启动第二个请求 | 第一个完成前第二个不查询也不提交；第一个释放后第二个提交；SubmitPin 最大并发为 1，提交顺序为先 A 后 B | 与预计一致 | Pass | TestSubmitPairingPinSerializesConcurrentRequests |
| PR-014 | P0 | 排队时取消立即返回且不占锁 | 第一个请求持锁，第二个请求排队 | 取消第二个请求的 ctx，再释放第一个，再发起第三个请求 | 第二个立即返回 `context.Canceled` 且没有查询；第一个、第三个依次成功 | 与预计一致 | Pass | TestSubmitPairingPinReturnsImmediatelyWhenQueuedContextCanceled |
| PR-015 | P1 | ctx 已取消且锁空闲 | 锁空闲 | 传入已取消的 ctx | 返回 `context.Canceled`，不查询 Sunshine | 与预计一致 | Pass | TestSubmitPairingPinRejectsCanceledContextEvenWhenLockIsFree |
| PR-016 | P1 | 默认超时与轮询间隔 | Options 为零值 | NewSubmitter | 超时 30 秒，轮询间隔 500 毫秒；显式值被保留 | 与预计一致 | Pass | TestNewSubmitterUsesDefaultOptions |
| PR-017 | P1 | 已提交记录最多保留 64 个 | 连续记录 69 个 pairing_id | recordSubmitted | 保留最近 64 个，最早 5 个被丢弃 | 与预计一致 | Pass | TestRecordSubmittedKeepsLatestEntries |
| PR-018 | P0 | 只提交会话之后新出现的请求 | RecordExistingPairings 时列表为 stale；提交时前 2 次查询返回 stale，之后返回 stale 与 fresh | 提交 PIN | 只提交 fresh，没有提交 stale，共查询 3 次；复现 docs/notes.md 记录的 stale 误提交问题，见 regression 用例 RG-STALE-001 | 与预计一致 | Pass | TestSubmitPairingPinSkipsPairingExistingBeforeSession |
| PR-019 | P0 | 新请求先于提交到达 | 记录基线时列表为空，提交时第一次查询就返回 fresh | 提交 PIN | 只查询 1 次，立即提交 fresh，不超时 | 与预计一致 | Pass | TestSubmitPairingPinSubmitsFreshOnFirstQueryWhenBaselineEmpty |
| PR-020 | P0 | 记录基线查询失败时降级 | RecordExistingPairings 的查询返回错误；提交时第一次成功查询返回 stale，之后返回 stale 与 fresh | 提交 PIN | 把第一次成功查询的结果作为基线，最终只提交 fresh | 与预计一致 | Pass | TestSubmitPairingPinUsesFirstQueryAsBaselineWhenRecordFailed |
| PR-021 | P1 | 记录基线时客户端不可用时降级 | 记录基线时客户端来源返回错误，提交时来源恢复，第一次查询返回 stale，之后返回 stale 与 fresh | 提交 PIN | RecordExistingPairings 不返回错误，提交时降级为第一次成功查询作基线，只提交 fresh | 与预计一致 | Pass | TestSubmitPairingPinUsesFirstQueryAsBaselineWhenClientMissingAtRecord |
| PR-022 | P1 | 会话编号不匹配时降级 | 基线属于 session-old，提交时传 session-new，第一次查询返回 stale，之后返回 stale 与 fresh | 提交 PIN | 不使用 session-old 的基线，降级后只提交 fresh | 与预计一致 | Pass | TestSubmitPairingPinUsesFirstQueryAsBaselineWhenSessionMismatch |
| PR-023 | P0 | 基线里只有旧请求且没有新请求 | 基线为 stale，之后列表一直只有 stale，超时 50 毫秒 | 提交 PIN | 返回 `ErrPairingTimeout`，没有提交任何 PIN | 与预计一致 | Pass | TestSubmitPairingPinTimesOutWhenOnlyBaselinePairingRemains |
| PR-024 | P0 | 基线缺失且没有新请求 | 没有记录基线，列表一直只有 stale，超时 50 毫秒 | 提交 PIN | 不退回到接受任意未提交 ID，返回 `ErrPairingTimeout`，没有提交任何 PIN | 与预计一致 | Pass | TestSubmitPairingPinTimesOutWhenBaselineMissingAndNoNewPairing |
| PR-025 | P1 | 提交成功后清除基线 | 基线为 stale，提交 fresh 成功 | 同一会话再次提交，列表仍为 stale 与 fresh | 第一次成功后 getBaseline 返回 nil；第二次降级后没有新请求，返回 `ErrPairingTimeout`，累计只提交 1 次 | 与预计一致 | Pass | TestSubmitPairingPinClearsBaselineAfterSuccess |
| PR-026 | P1 | 提交失败时保留基线 | 基线为 stale，SubmitPin 返回错误 | 提交 PIN | 返回错误，基线仍包含 stale | 与预计一致 | Pass | TestSubmitPairingPinKeepsBaselineAfterSubmitFailure |
| PR-027 | P1 | 只保留最近一个会话的基线 | 先后为 session-old、session-new 记录基线 | 读取两个会话的基线 | session-old 的基线被覆盖为缺失，session-new 只含自己的 stale-new | 与预计一致 | Pass | TestRecordExistingPairingsKeepsOnlyLatestSession |
| PR-028 | P0 | 记录基线不等待配对锁 | 配对锁被占用 | RecordExistingPairings | 立即返回并保存基线，不被配对锁阻塞；PR-013 中第一个请求持锁时记录第二个会话的基线也不影响串行 | 与预计一致 | Pass | TestRecordExistingPairingsDoesNotWaitForPairingLock、TestSubmitPairingPinSerializesConcurrentRequests |
| PR-029 | P1 | 记录基线查询无响应 | 查询阻塞到 ctx 结束，调用方 ctx 50 毫秒后到期 | RecordExistingPairings | 按超时返回，不返回错误，该会话基线缺失；生产环境上限为 2 秒 | 与预计一致 | Pass | TestRecordExistingPairingsReturnsWhenQueryHangs |
| PR-030 | P0 | 在途查询被超时取消时保留真实查询错误 | 第 1 次查询返回错误，第 2 次起阻塞到 ctx 结束，超时 50 毫秒 | 提交 PIN | 返回 `ErrPairingTimeout` 并包装第 1 次的真实错误，不含 `context.DeadlineExceeded`，没有提交 | 与预计一致 | Pass | TestSubmitPairingPinKeepsListErrorWhenInFlightQueryIsCancelled |
| PR-031 | P0 | 真实响应的新待配对请求被提交 | 真实 sunshine.Client 加 httptest 服务端，空基线后 GET 返回真实格式新请求 | 提交 PIN | POST 体含 pairing_id、pin、name，提交成功 | 与预计一致 | Pass | TestChainSubmitsNewPendingWithRealSunshineResponse |
| PR-032 | P0 | 提交链只提交新请求 | 基线含旧请求，之后 GET 返回旧与新两个请求 | 提交 PIN | 只 POST 一次且为新请求编号，旧请求不被提交 | 与预计一致 | Pass | TestChainSubmitsOnlyNewPendingAndKeepsOlderRequest |
| PR-033 | P0 | 提交链基线只有旧请求 | 基线含旧请求，之后没有新请求 | 提交 PIN | 返回 `ErrPairingTimeout`，没有 POST | 与预计一致 | Pass | TestChainDoesNotSubmitWhenOnlyOlderPendingExists |
| PR-034 | P1 | 提交链空基线后延迟出现新请求 | 空基线，50 毫秒后才出现新请求 | 提交 PIN | 等到新请求后提交一次 | 与预计一致 | Pass | TestChainWaitsForNewPendingAfterEmptyBaseline |
| PR-035 | P0 | 提交链旧字段列表 | GET 返回元素只含旧字段 pairing_id | 提交 PIN | 返回 `ErrPairingTimeout` 且包装 `sunshine.ErrUnexpectedResponse`，没有 POST | 与预计一致 | Pass | TestChainRejectsLegacyPairingIDListWithoutSubmitting，异常 |
| PR-036 | P0 | 提交链列表响应不符合契约 | GET 返回空响应、非法 JSON、缺少 pairings | 提交 PIN | 均返回 `ErrPairingTimeout` 且包装 `sunshine.ErrUnexpectedResponse`，没有 POST | 与预计一致 | Pass | TestChainReportsUnexpectedListResponses，异常 |
| PR-037 | P0 | 提交链列表被接口拒绝 | GET 返回业务 status 为 false 或状态码 401 | 提交 PIN | 返回 `ErrPairingTimeout` 且包装 `sunshine.ErrAPIRejected`，没有 POST | 与预计一致 | Pass | TestChainReportsListAPIRejection，异常 |
| PR-038 | P0 | 提交链提交被接口拒绝 | POST 返回业务 status 为 false 或状态码 400 | 提交 PIN | 返回 `sunshine.ErrAPIRejected`，不是超时，只 POST 一次 | 与预计一致 | Pass | TestChainReportsSubmitRejection，异常 |
