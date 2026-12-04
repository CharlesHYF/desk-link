# 自动配对提交器单元测试用例
> 测试代码：`apps/host-service/internal/pairing/pairing_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/pairing/... -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PR-001 | P0 | 参数非法 | 假 Sunshine | PIN 为空、3 位、5 位、含字母、含空白、全角数字，或客户端名为空与全空白 | 返回 `ErrInvalidPairingRequest`，不查询 Sunshine | 与预计一致 | Pass | TestSubmitPairingPinRejectsInvalidRequest |
| PR-002 | P0 | Sunshine 不可用 | 客户端来源返回错误 | 4 位 PIN 与客户端名 | 返回 `ErrSunshineUnavailable` 并包装原错误，锁已释放，换成可用客户端后配对成功 | 与预计一致 | Pass | TestSubmitPairingPinReturnsUnavailableWhenSourceFails |
| PR-003 | P1 | 来源未配置或返回空客户端 | 来源为 nil，或返回 nil 客户端 | 4 位 PIN 与客户端名 | 返回 `ErrSunshineUnavailable` | 与预计一致 | Pass | TestSubmitPairingPinReturnsUnavailableWhenSourceMissing |
| PR-004 | P0 | 第 N 次轮询才出现待配对 | 前 3 次查询返回空，第 4 次返回 pairing-1 | PIN 4321，客户端名带首尾空白 | 查询 4 次后提交一次，参数为 pairing-1、4321、去空白后的客户端名 | 与预计一致 | Pass | TestSubmitPairingPinSubmitsWhenPairingAppearsOnNthPoll |
| PR-005 | P0 | 跳过已提交的 pairing_id | 第一次配对已提交 pairing-1，第二次列表先只有 pairing-1，第 3 次查询出现 pairing-2 | 连续两次提交 | 第二次不提交 pairing-1，查询 3 次后提交 pairing-2 | 与预计一致 | Pass | TestSubmitPairingPinSkipsSubmittedPairingIDs |
| PR-006 | P0 | 多个待配对取最后一个 | 列表为 old-1、old-2、latest | 提交 PIN | 提交的 pairing_id 为 latest | 与预计一致 | Pass | TestSubmitPairingPinPicksLastPendingPairing |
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
