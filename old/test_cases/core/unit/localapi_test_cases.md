# 本地接口鉴权库单元测试用例
> 测试代码：`packages/core/localapi/localapi_test.go`、`packages/core/localapi/discovery_unix_test.go`、`packages/core/tailnet/listen_test.go`
> 执行命令：`cd packages/core && go test ./localapi ./tailnet -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LP-001 | P0 | 令牌随机 | - | 连续生成两个令牌 | 长度 64，两次不同 | 与预计一致 | Pass | TestGenerateTokenIsRandomAndLongEnough |
| LP-002 | P0 | 发现文件读写 | 临时目录，父目录不存在 | 写入后读取 | 读回相同地址与令牌，不遗留 `.new` 临时文件 | 与预计一致 | Pass | TestWriteAndReadDiscoveryRoundTrip |
| LP-003 | P0 | 发现文件权限 | 非 Windows | 写入 | 权限为 0600 | 与预计一致 | Pass | TestWriteDiscoveryRestrictsFilePermission |
| LP-004 | P1 | 覆盖旧令牌 | 已有旧文件 | 再次写入 | 读到新令牌 | 与预计一致 | Pass | TestWriteDiscoveryOverwritesPreviousToken |
| LP-005 | P1 | 无效发现文件 | - | 缺地址、缺令牌、非 JSON、文件不存在 | 写入与读取都返回错误，内容无效时为 `ErrInvalidDiscovery` | 与预计一致 | Pass | TestDiscoveryRejectsIncompleteContent |
| LP-006 | P2 | 删除发现文件 | - | 文件不存在与存在时各删除一次 | 都不报错，文件消失 | 与预计一致 | Pass | TestRemoveDiscoveryIgnoresMissingFile |
| LP-007 | P0 | 合法请求放行 | 回环来源，Host 为 127.0.0.1，无 Origin，令牌正确 | 请求 | 到达处理器 | 与预计一致 | Pass | TestGuardAllowsValidRequest |
| LP-008 | P1 | localhost 与 IPv6 回环 | - | Host 为 localhost、[::1] | 放行 | 与预计一致 | Pass | TestGuardAllowsLocalhostAndIPv6Loopback |
| LP-009 | P0 | 非回环来源 | - | 远端为 tailnet 与局域网地址、无法解析的地址 | 403 | 与预计一致 | Pass | TestGuardRejectsNonLoopbackRemote |
| LP-010 | P0 | 外部 Host | - | 域名、局域网 IP 作为 Host | 403 | 与预计一致 | Pass | TestGuardRejectsForeignHost |
| LP-011 | P0 | 浏览器 Origin | - | 带 Origin 头 | 403 | 与预计一致 | Pass | TestGuardRejectsBrowserOrigin |
| LP-012 | P0 | 令牌缺失或错误 | - | 无头、空令牌、错误令牌、Basic 方案、无前缀、多一个字符 | 401 | 与预计一致 | Pass | TestGuardRejectsMissingOrWrongToken |
| LP-013 | P0 | 服务端令牌为空 | 令牌为空串 | 带空令牌请求 | 401，不会因为空等于空而放行 | 与预计一致 | Pass | TestGuardRejectsEverythingWhenServerTokenIsEmpty |
| LP-014 | P0 | 客户端携带令牌 | 带校验的测试服务 | 正确与错误令牌的一元调用 | 成功与 `Unauthenticated` | 与预计一致 | Pass | TestClientCarriesTokenToGuardedServer |
| LP-015 | P1 | 客户端流调用携带令牌 | 同上 | 正确与错误令牌的服务端流调用 | 错误令牌 `Unauthenticated`，正确令牌越过校验到达处理器 | 与预计一致 | Pass | TestClientCarriesTokenOnStreamingCalls |
| LP-016 | P0 | 节点未启动不能监听 | 节点未启动 | Listen | `ErrNotStarted` | 与预计一致 | Pass | listen_test.go |
| LP-017 | P1 | 后端不支持监听 | 假后端 | Listen | `ErrListenUnsupported` | 与预计一致 | Pass | listen_test.go |
| LP-018 | P1 | 后端监听成功 | 支持监听的假后端 | Listen | 返回监听器 | 与预计一致 | Pass | listen_test.go |
| LP-019 | P0 | 重启后权限与属组保持 | 非 Windows，权限 0640 与当前用户所在属组 | 同一路径连续三次 WriteDiscoveryWithAccess | 每次写入后权限为 0640、属组为指定属组 | 与预计一致 | Pass | TestWriteDiscoveryWithAccessKeepsGroupAndModeAcrossRestarts |
| LP-020 | P0 | 属组不存在 | 非 Windows | WriteDiscoveryWithAccess 指定不存在的属组 | 返回错误，不留下发现文件与 `.new` 临时文件 | 与预计一致 | Pass | TestWriteDiscoveryWithAccessRejectsUnknownGroupWithoutLeavingFile |
| LP-021 | P0 | 覆盖时重置过宽权限 | 旧文件被改为 0666 | WriteDiscovery | 新文件权限为 0600 | 与预计一致 | Pass | TestWriteDiscoveryResetsLooseModeFromPreviousFile |
| LP-022 | P0 | 连接客户端携带令牌 | 带校验的 ConnectionService 测试服务 | NewConnectionClient 以正确令牌、错误令牌、空令牌调用 EndConnection | 正确令牌成功，其余 `Unauthenticated` | 与预计一致 | Pass | TestConnectionClientCarriesTokenToGuardedServer |
| LP-023 | P0 | 无令牌的原始请求被拒绝 | 同上 | 不带 Authorization 的 HTTP POST 到 EndConnection | HTTP 401 | 与预计一致 | Pass | TestConnectionClientRawRequestWithoutTokenIsRejectedWith401 |
| LP-024 | P1 | 自定义 HTTP 客户端仍携带令牌 | 记录请求头的测试服务 | NewConnectionClient 传入 server.Client() | 服务端收到 `Authorization: Bearer <令牌>` | 与预计一致 | Pass | TestConnectionClientKeepsCustomHTTPClient |
| LP-025 | P0 | 传输客户端一元调用携带令牌 | 带令牌校验的 LocalTransferService 测试服务 | NewTransferClient 调用 GetReceiveDirectory | 返回路径，服务端收到 `Authorization: Bearer <令牌>` | 与预计一致 | Pass | TestTransferClientCarriesTokenOnUnaryCall |
| LP-026 | P0 | 传输客户端错误令牌 | 同上 | 错误令牌调用 GetReceiveDirectory | `Unauthenticated` | 与预计一致 | Pass | TestTransferClientRejectsWrongToken |
| LP-027 | P0 | SyncClipboard 双向流 | 开启 h2c 的测试服务 | NewH2CHTTPClient 打开流，连续发送两条文本 | 每条都收到内容相同的回显，请求头带令牌 | 与预计一致 | Pass | TestTransferClientSyncClipboardBidirectionalStreamOverH2C |
| LP-028 | P1 | SyncClipboard 错误令牌 | 同上 | 错误令牌打开流并发送 | 接收返回 `Unauthenticated` | 与预计一致 | Pass | TestTransferClientSyncClipboardWrongTokenFailsStream |
