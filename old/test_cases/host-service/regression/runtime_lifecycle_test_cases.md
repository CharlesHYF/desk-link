# 已安装后台启停回归

| 场景 | 期望 | 用例 |
| --- | --- | --- |
| 无令牌重复发起停止 | 拒绝请求，不登记操作 | `TestRuntimeStopPersistsBeforeAcceptanceAndReturnsSameOperation`，k6 |
| 持久化停止意图失败 | 返回错误且停止任务没有启动 | `TestRuntimeStopDoesNotBeginWhenIntentCannotBeSaved` |
| 并发重传已受理请求 | 返回同一操作编号，只保存一次停止意图 | `TestRuntimeStopPersistsBeforeAcceptanceAndReturnsSameOperation`，k6 |
| 认证的明确停止 | 取消运行资源，持久结果关联同一操作和核心进程代次 | `TestRuntimeRunPublishesVerifiedResultAndStopsNode` |
| 受管资源停止失败 | 结果包含真实阶段错误，下一次明确重试只清理遗留实例 | `TestRuntimeCrossInstanceRetryMustMatchFailedOperationAndKeepsStopped` |
| 待机停止重试的启动代次、记录无效或业务已恢复 | 拒绝且未受理停止 | `TestRuntimeIdleStopRequiresSuccessfulStopInCurrentBoot` |
| 在途的长流请求 | 取消流的请求上下文并等待处理结束 | `TestServeCancelsActiveStreamWhenStopping` |
| tailnet 与 LAN 请求生命周期路由 | 双方共用的对端处理器没有本机生命周期接口 | `TestRuntimeLifecycleRouteIsNotMountedOnRemoteAPI` |
| 非受信自动启动、无实际连接 | 不启动业务、不发布认证发现文件 | `TestRuntimeLaunchPolicyUsesVerifiedSourceAndCurrentIntent`，已安装设备 |
| tsnet 正在启动时明确退出 | 系统启动与用户激活均能受理和返回状态。等待真实 Start 结束后关闭一次，重复读取真实 Close 结果 | `TestRuntimeStopWhileNodeIsStarting`、`TestStopReturnsCloseError` |
| 扫描路径不可访问且找不到有效副本 | 失败保留数据。若查到已核验的移动副本，则继续跟踪该副本 | `TestFindCopiesReturnsFailureForUnreadableApplicationDirectory`、`TestFindCopiesKeepsVerifiedAlternativeWhenAnotherDirectoryFails` |
| 退出后应用路径变化 | 只唤醒安装维护。60 秒内放回、发现移动副本或处于更新暂停时均保留数据 | 临时 launchd 作业及现有 appwatch 回归、安装态验收 |
| 有会话时删除应用 | 保留 60 秒等待及 90 秒总验收，使用真实产品核验 | PRD 第 5 节 |
| 原会话结束应答丢失、同设备已有新会话 | 带原编号重传只确认原会话已结束，旧客户端未传编号仍可结束当前会话 | `TestEndConnectionRetryDoesNotEndReplacementSession`，k6 |
| macOS 运行文件属组或读取权限超过用途 | 拒绝共享意图、过宽发现文件、错误共享属组或不受信父目录 | `TestRuntimeFileAccessMatchesReadScope`、`TestRuntimeFileAccessAcceptsActualAdminAndPrivateModes` |
