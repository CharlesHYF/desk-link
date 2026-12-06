# 弹性端口单元测试用例
> 被测代码：`packages/core/ports/`，测试代码：同目录 `*_test.go`
> 执行命令：`cd packages/core && go test ./ports -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PORT-001 | P0 | 推导 Sunshine 标准端口组 | - | base = 47989 | TCP 47984、47989、47990、48010；UDP 47998、47999、48000 | 与预计一致 | Pass | 对端看到的标准端口 |
| PORT-002 | P0 | 推导第一个候选端口组 | - | base = 41989 | TCP 41984、41989、41990、42010；UDP 41998、41999、42000 | 与预计一致 | Pass | - |
| PORT-003 | P1 | 最小合法基准端口 | - | base = 1029 | TCP 最小端口为 1024 | 与预计一致 | Pass | 边界 |
| PORT-004 | P1 | 最大合法基准端口 | - | base = 65514 | TCP 最大端口为 65535 | 与预计一致 | Pass | 边界 |
| PORT-005 | P1 | 基准端口低于范围 | - | base = 1028 | 返回 ErrBaseOutOfRange | 与预计一致 | Pass | 异常 |
| PORT-006 | P1 | 基准端口高于范围 | - | base = 65515 | 返回 ErrBaseOutOfRange | 与预计一致 | Pass | 异常 |
| PORT-007 | P0 | 候选基准端口序列 | - | 无 | 20 个，41989 起每次加 100，最后一个 43889 | 与预计一致 | Pass | - |
| PORT-008 | P0 | 相邻候选端口组不重叠 | - | 全部候选 | 上一组 P+21 小于下一组 P-5 | 与预计一致 | Pass | - |
| PORT-009 | P0 | 没有上次记录 | 全部端口空闲 | previousBase = 0 | 选中 41989 | 与预计一致 | Pass | - |
| PORT-010 | P0 | 沿用上次端口组 | 上次端口组空闲 | previousBase = 49589 | 选中 49589 | 与预计一致 | Pass | 不需要重新配对 |
| PORT-011 | P0 | 上次端口组被占用 | 41989、42089 被占用 | previousBase = 41989 | 选中 42189 | 与预计一致 | Pass | - |
| PORT-012 | P2 | 上次记录超出范围 | 全部端口空闲 | previousBase = 70000 | 忽略上次记录，选中 41989 | 与预计一致 | Pass | 配置文件残留异常值 |
| PORT-013 | P1 | 只剩最后一个候选空闲 | 41989 到 43789 被占用 | previousBase = 0 | 选中 43889 | 与预计一致 | Pass | 边界 |
| PORT-014 | P0 | 全部候选被占用 | 41989 到 43889 被占用 | previousBase = 0 | 返回 ErrNoFreePortSet | 与预计一致 | Pass | 异常 |
| FWD-001 | P0 | TCP 转发回显 | 回显服务 | 经转发写入 1 MB 数据 | 读回内容与写入一致 | 与预计一致 | Pass | TestForwardTCPEchoesPayload |
| FWD-002 | P0 | TCP 并发连接 | 回显服务 | 20 个并发连接各发 1 KB | 各自读回自己的数据 | 与预计一致 | Pass | TestForwardTCPHandlesConcurrentConnections |
| FWD-003 | P1 | TCP 半关闭 | 目标读到 EOF 才回复 | 客户端写入后 CloseWrite | 仍能读到目标回复 | 与预计一致 | Pass | TestForwardTCPPropagatesHalfClose |
| FWD-004 | P1 | 目标不可达 | 目标无监听 | 客户端连接转发端口 | 客户端连接被关闭(EOF) | 与预计一致 | Pass | TestForwardTCPClosesClientWhenTargetUnreachable |
| FWD-005 | P0 | 关闭转发器 | TCP 与 UDP 路由、已有活动连接 | Close 两次 | 活动连接断开、端口释放、重复 Close 无副作用 | 与预计一致 | Pass | TestForwarderCloseStopsListeningAndDropsConnections |
| FWD-006 | P1 | 启动回滚 | 第二条路由端口被占用 | StartForwarder | 返回错误，第一条路由的监听已释放 | 与预计一致 | Pass | TestStartForwarderRollsBackWhenRouteFails |
| FWD-007 | P2 | 未知协议 | - | Network 为 sctp | 返回错误 | 与预计一致 | Pass | TestStartForwarderRejectsUnknownNetwork |
| FWD-008 | P0 | UDP 按客户端分会话 | UDP 回显服务 | 两个客户端交替发送 | 各自收到自己的回包，同客户端的上游来源地址不变，不同客户端不同 | 与预计一致 | Pass | TestForwardUDPKeepsSessionPerClient |
| FWD-009 | P1 | UDP 空闲回收 | 空闲时间 100 ms | 发送后等待 400 ms 再发 | 上游来源地址变化，转发仍可用 | 与预计一致 | Pass | TestForwardUDPRecyclesIdleSession |
| FWD-010 | P1 | UDP 活动续期 | 空闲时间 200 ms | 每 60 ms 发一次共 8 次 | 上游来源地址始终不变 | 与预计一致 | Pass | TestForwardUDPKeepsActiveSessionBeyondIdleTimeout |
| HOST-001 | P0 | 不转发管理网页端口 | 标准端口组 | ForwardedTCPPorts | 只含 P-5、P、P+21 | 与预计一致 | Pass | TestForwardedTCPPortsSkipsAdminPort |
| HOST-002 | P0 | 被控端路由映射 | tailnet 100.64.0.1，实际基准 42189 | BuildHostRoutes | tailnet 标准端口按偏移对应实际端口，共 6 条，目标都在 127.0.0.1 | 与预计一致 | Pass | TestBuildHostRoutesMapsStandardPortsToActualPorts |
| HOST-003 | P1 | 配置校验 | 缺 tailnet、缺地址、缺实际端口组 | StartHostForwarding | 返回 ErrInvalidForwardConfig | 与预计一致 | Pass | TestStartHostForwardingValidatesConfig |
| HOST-004 | P0 | 标准端口转发流量 | 假 Sunshine 监听实际端口 | 经 6 个标准端口收发 | TCP、UDP 都能回显，只在 tailnet 地址监听 6 个端口，管理网页端口未转发 | 与预计一致 | Pass | TestStartHostForwardingDeliversTrafficOnStandardPorts |
| HOST-005 | P0 | 关闭后不再监听 | 已开始转发 | Close | 标准端口组全部释放 | 与预计一致 | Pass | TestStartHostForwardingStopsListeningAfterClose |
| LOOP-001 | P0 | 回环候选序列 | - | LoopbackCandidateBases | 20 个，44989 起每次加 100，最后 46889 | 与预计一致 | Pass | TestLoopbackCandidateBases |
| LOOP-002 | P0 | 回环路由映射 | 回环基准 44989，远端 100.64.0.2 | BuildLoopbackRoutes | 回环端口按偏移转发到远端标准端口，共 6 条，监听都在 127.0.0.1 | 与预计一致 | Pass | TestBuildLoopbackRoutesMapsLoopbackPortsToRemoteStandardPorts |
| LOOP-003 | P1 | 构造校验 | Tailnet 为 nil | NewLoopbackManager | 返回 ErrInvalidForwardConfig | 与预计一致 | Pass | TestNewLoopbackManagerRequiresTailnet |
| LOOP-004 | P1 | Open 入参校验 | 设备 ID 为空、地址无效 | Open | 返回 ErrInvalidForwardConfig | 与预计一致 | Pass | TestLoopbackManagerOpenRejectsInvalidInput |
| LOOP-005 | P0 | 首次开启并连通远端 | 无上次记录 | Open 后经回环端口收发 | 选中运行时找到的第一个空闲候选，TCP、UDP 都经 tailnet 拨号到远端标准端口并回显 | 与预计一致 | Pass | TestLoopbackManagerOpenUsesFirstCandidateAndReachesRemote |
| LOOP-006 | P0 | 沿用上次端口 | 上次端口组空闲 | Open(previousBase=运行时找到的空闲候选) | 选中该端口，IsReused 为 true | 与预计一致 | Pass | TestLoopbackManagerOpenReusesPreviousBase |
| LOOP-007 | P0 | 上次端口被占用 | 上次端口组不空闲 | Open | 换到运行时找到的第一个空闲候选，IsReused 为 false | 与预计一致 | Pass | TestLoopbackManagerOpenSkipsBusyPreviousBase |
| LOOP-008 | P1 | 探测后绑定失败 | 探测恒为空闲但首个候选实际端口被占 | Open | 排除该组，选中运行时找到的下一个空闲候选 | 与预计一致 | Pass | TestLoopbackManagerOpenFallsBackWhenBindFailsAfterProbe |
| LOOP-009 | P1 | 没有可用端口组 | 探测恒为不空闲 | Open | 返回 ErrNoFreePortSet，无残留转发 | 与预计一致 | Pass | TestLoopbackManagerOpenFailsWhenNoFreePortSet |
| LOOP-010 | P0 | 每台设备独立端口组 | 两台设备 | 各 Open 一次 | 基准端口不同，List 有 2 条 | 与预计一致 | Pass | TestLoopbackManagerGivesEachDeviceItsOwnPortSet |
| LOOP-011 | P1 | 同设备同地址重复 Open | 已有转发 | 再次 Open | 返回原端口组，不新增转发 | 与预计一致 | Pass | TestLoopbackManagerOpenSameDeviceAndAddressKeepsForward |
| LOOP-012 | P0 | 远端地址变化 | 已有转发 | 用新地址 Open | 回环端口不变，流量改向新地址 | 与预计一致 | Pass | TestLoopbackManagerOpenWithNewAddressKeepsPortsAndRetargets |
| LOOP-013 | P1 | 关闭单台设备 | 已开启 | Close 不存在的设备与存在的设备 | 端口释放，List 为空 | 与预计一致 | Pass | TestLoopbackManagerCloseReleasesPorts |
| LOOP-014 | P1 | 关闭全部 | 两台设备 | CloseAll | 全部端口释放，List 为空 | 与预计一致 | Pass | TestLoopbackManagerCloseAllReleasesEveryDevice |
| LAT-001 | P0 | TCP 附加延迟 | 本机回环 | 1000 次 64 字节往返，对比直连与转发中位数 | 附加延迟小于 2 ms | 与预计一致 | Pass | TestForwardTCPMedianOverheadWithinBudget |
| LAT-002 | P0 | UDP 附加延迟 | 本机回环 | 1000 次 64 字节往返，对比直连与转发中位数 | 附加延迟小于 2 ms | 与预计一致 | Pass | TestForwardUDPMedianOverheadWithinBudget |
| PORT-015 | P1 | 指定候选的选择 | 候选为 42089、42189，42089 被占用 | SelectPortSetFrom | 选中 42189；候选全占用返回 ErrNoFreePortSet | 与预计一致 | Pass | TestSelectPortSetFromUsesGivenCandidates |
