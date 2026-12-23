# 连接记录单元测试用例
> 测试代码：`apps/host-service/internal/records/store_test.go`、`internal/session/manager_test.go`、`internal/localservice/records_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/records/... ./internal/session/... ./internal/localservice/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| RC-001 | P0 | 追加超过上限只保留最新 5000 条 | 内存存储 | 追加 5001 条，开始时间递增 | List 返回 5000 条，最新的在最前，最旧的一条被删除 | 与预计一致 | Pass | TestAppendKeepsOnlyNewestMaxRecordCount |
| RC-002 | P0 | 加载时超过上限只保留最新 5000 条 | 文件含 5001 条 | New | 保留最新 5000 条 | 与预计一致 | Pass | TestLoadKeepsOnlyNewestMaxRecordCount |
| RC-003 | P0 | 追加时删除超过 180 天的记录 | 先追加一条，时钟推进 180 天加 1 小时 | 追加新记录 | 只剩新记录 | 与预计一致 | Pass | TestAppendDeletesRecordsOlderThanMaxRecordAge |
| RC-004 | P0 | 加载时删除超过 180 天的记录 | 文件含 180 天零 1 分钟与 179 天 23 小时 59 分的记录 | New | 只保留后者，清理结果写回文件 | 与预计一致 | Pass | TestLoadDeletesRecordsOlderThanMaxRecordAge |
| RC-005 | P0 | 清空 | 已有记录 | Clear，再重新加载 | List 为空，文件中也为空 | 与预计一致 | Pass | TestClearEmptiesListAndFile |
| RC-006 | P0 | 损坏文件不阻止启动并备份 | 文件内容不是 JSON | New | 不返回错误，List 为空，生成 `.corrupt` 备份且内容保留，之后可正常追加 | 与预计一致 | Pass | TestCorruptFileDoesNotFailNewAndIsBackedUp |
| RC-007 | P0 | 重启后进行中记录标记为网络中断 | 成功记录进行中 | 重新 New | 记录不再进行中，断开原因 NETWORK_LOST | 与预计一致 | Pass | TestLeftoverInProgressRecordIsMarkedNetworkLostOnLoad |
| RC-008 | P0 | Finish 填写时长并清除进行中 | 进行中记录 | 90 秒后 Finish | duration_ms 为 90000，断开原因为传入值 | 与预计一致 | Pass | TestFinishFillsDurationAndClearsInProgress |
| RC-009 | P1 | Finish 重复调用保持第一次结果 | 已 Finish | 再次 Finish | 时长与原因不变 | 与预计一致 | Pass | TestFinishKeepsFirstReasonWhenCalledTwice |
| RC-010 | P1 | Finish 不存在的记录 | 无 | Finish 未知编号 | 返回 ErrRecordNotFound | 与预计一致 | Pass | TestFinishUnknownRecordReturnsNotFound |
| RC-011 | P1 | 失败记录不是进行中且时长为 0 | 失败结果带时长 | Append | is_in_progress 为 false，duration_ms 为 0 | 与预计一致 | Pass | TestAppendFailureRecordIsNeverInProgress |
| RC-012 | P0 | 按方向与结果筛选、倒序、limit | 四条不同方向与结果的记录 | 八种筛选与 limit 组合（表驱动） | 结果与顺序符合预期 | 与预计一致 | Pass | TestListFiltersSortsAndLimits |
| RC-013 | P1 | 文件权限与原子写入 | 写入一次 | 读取文件信息与目录 | 权限 0600，没有残留临时文件 | 与预计一致 | Pass | TestStoredFileHasOwnerOnlyPermissionAndNoTempFiles |
| RC-014 | P0 | 会话结束补全记录并映射原因 | 进行中记录登记到会话 | HandleSessionEnd 五种结束原因 | 断开原因分别为控制端断开、网络中断、本机断开、关闭被控、未指定按本机断开，时长按时钟计算 | 与预计一致 | Pass | TestHandleSessionEndFinishesRecordWithMappedReason |
| RC-015 | P0 | 同设备替换结束旧记录 | 旧会话有记录 | HandleSessionReplaced | 旧记录断开原因 CONTROLLER_ENDED | 与预计一致 | Pass | TestHandleSessionReplacedFinishesOldRecordAsControllerEnded |
| RC-016 | P1 | 没有记录编号或记录已清空时不 panic | 无 | HandleSessionEnd | 无异常 | 与预计一致 | Pass | TestHandleSessionEndIgnoresSessionWithoutRecord |
| RC-017 | P1 | 对端名取设备名，没有时取地址 | 无 | ResolvePeerName | 设备名优先，空白时取地址 | 与预计一致 | Pass | TestResolvePeerNamePrefersDeviceName |
| RC-018 | P1 | 链路按快照判定 | 快照含直连、中继（带区域）、离线 | FindPeerLink 五种地址 | DIRECT、RELAY 加区域名、其余 UNSPECIFIED | 与预计一致 | Pass | TestFindPeerLinkMapsKindAndRegion |
| RC-019 | P0 | 本地接口查询筛选与限制 | 四条记录 | ListConnectionRecords 六种条件 | 过滤、倒序、limit 正确 | 与预计一致 | Pass | TestListConnectionRecordsFiltersSortsAndLimits |
| RC-020 | P1 | 本地接口返回全部字段 | 一条中继进行中记录 | ListConnectionRecords | 字段与存储一致 | 与预计一致 | Pass | TestListConnectionRecordsReturnsAllFields |
| RC-021 | P0 | 本地接口清空 | 已有记录 | ClearConnectionRecords，再查询 | 列表为空 | 与预计一致 | Pass | TestClearConnectionRecordsEmptiesList |
| RC-022 | P1 | 未接入存储返回未实现 | 未接入 | 查询与清空 | 均为 `Unimplemented` | 与预计一致 | Pass | TestConnectionRecordsAreUnimplementedWithoutStore |
| RC-023 | P0 | 会话管理器按原因结束 | 会话已建立 | EndWithReason 四种原因 | 结束处理函数收到相同原因 | 与预计一致 | Pass | TestEndWithReasonPassesReasonToEndHandler |
| RC-024 | P0 | 租约过期原因为网络中断 | 会话超过租约 | GetActive 触发回收 | 结束处理函数收到 EndReasonNetworkLost | 与预计一致 | Pass | TestLeaseExpiryReportsNetworkLostReason |
| RC-025 | P1 | 登记记录编号并传给结束处理函数 | 会话已建立 | MarkRecord，再 End | 处理函数收到记录编号；其他会话编号登记失败 | 与预计一致 | Pass | TestMarkRecordIsPassedToEndHandler、TestMarkRecordRejectsWhenNoSession |
| RC-026 | P0 | 订阅先推当前状态，开始与结束各推送一次 | 无会话 | Watch，Open，End | 依次收到无会话、有会话、无会话 | 与预计一致 | Pass | TestWatchPushesCurrentStateThenStartAndEnd |
| RC-027 | P1 | 订阅时已有会话 | 会话已建立 | Watch | 首条为该会话 | 与预计一致 | Pass | TestWatchPushesCurrentSessionFirst |
| RC-028 | P1 | 替换与租约过期推送 | 订阅中 | 同设备重连，再推进租约 | 先推送新会话，再推送无会话 | 与预计一致 | Pass | TestWatchPushesReplacementAndExpiry |
| RC-029 | P1 | 订阅者过慢保留最新状态 | 不读取通道 | 连续 12 次 Open | 最后读到的是最新会话 | 与预计一致 | Pass | TestWatchKeepsLatestStateWhenSubscriberIsSlow |
| RC-030 | P1 | 取消订阅关闭通道 | 订阅中 | 取消 ctx | 通道关闭 | 与预计一致 | Pass | TestWatchClosesChannelWhenContextIsCancelled |
