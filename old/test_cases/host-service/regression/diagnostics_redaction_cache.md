# 诊断日志脱敏性能与安全回归

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DRP-01 | P0 | 重复导出原有日志 | 两份约 1 MiB 日志 | 原 13 场请求混合压测，诊断每秒 2 次 | 原全部阈值通过，诊断 p95 小于 1.5 秒 | 诊断 p95 465.98 ms、41 次均成功，另两场原阈值未达标，原全场景退出 99 | Fail | `test_cases/stress/run.sh remote_api` |
| DRP-02 | P0 | 相同大小与修改时间的内容变化 | 首次导出的条目可复用 | 同大小替换原文件、恢复修改时间、随后删除 | 新内容经过脱敏，文件删除后不再导出 | 相同大小与时间下读取替换内容，删除后 ZIP 无该条目 | Pass | `TestExportRereadsLogWhenSizeAndModificationTimeMatch` |
| DRP-03 | P0 | 整段敏感内容与读失败 | 服务与 Sunshine 日志相同 | 跨行私钥、邮箱、地址、PIN，再让 Sunshine 日志读取失败 | 两条目的脱敏与原函数逐字节一致。读失败记入 manifest | 两个来源逐字节一致，私钥与凭据已脱敏，读失败进入 manifest | Pass | `TestExportRedactionMatchesWholeLogOnBothSources` |
| DRP-04 | P0 | 同内容并发与取消 | 一个请求正在脱敏 | 并发请求相同内容，或高并发下取消等待和计算请求 | 同内容只计算一次，取消不保存结果，也不妨碍随后导出 | 同内容只计算一次，取消不保存结果，后续请求可继续 | Pass | `TestLogRedactionCacheCombinesIdenticalRequests`、`TestLogRedactionCacheCancelsWithoutRetainingUnfinishedResults` |
| DRP-05 | P0 | 条数和字节上限 | 缓存已满或单项超限 | 新内容、超限输入、输出膨胀 | 保持上限，超限仍正常脱敏，失败不保留占用 | 条数、字节和单项上限均生效，异常释放计算名额 | Pass | `TestLogRedactionCacheLimitsEntriesAndBytes`、`TestLogRedactionCacheSkipsOversizedInputOrOutput`、`TestLogRedactionCacheReleasesFlightAfterFailedComputation` |
| DRP-06 | P0 | 非标准文本差分 | 缓存新建且规则固定 | 多行私钥、转义引号、无效 UTF-8 及最大 8 KiB 的模糊输入 | 首次和复用的输出都等于原整段脱敏结果 | 6 个初始输入与 24,903 次模糊执行均通过 | Pass | `FuzzLogRedactionCacheMatchesWholeInput` |
