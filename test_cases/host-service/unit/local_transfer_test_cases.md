# 本地传输接口单元测试用例
> 测试代码：`apps/host-service/internal/localtransfer/service_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/localtransfer -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LT-001 | P0 | 依赖缺失时创建失败 | Options 为空 | NewHandler | 返回 ErrInvalidOptions | 与预计一致 | Pass | TestNewHandlerRejectsMissingDependencies |
| LT-002 | P0 | 没有活动会话时预检失败 | device_id 无会话 | PrepareFileUpload | FailedPrecondition，文案含 没有与该设备的会话 | 与预计一致 | Pass | TestPrepareFileUploadRequiresActiveSession |
| LT-003 | P0 | 预检转发给对端并带会话令牌 | device_id 有会话 | PrepareFileUpload(3 个文件, 99 字节) | 对端收到会话令牌请求头、活动会话的 session_id 与相同的数量和字节数，返回对端的 transfer_id | 与预计一致 | Pass | TestPrepareFileUploadForwardsWithSessionToken |
| LT-004 | P0 | 预检透传对端错误码 | 对端分别返回 ResourceExhausted、InvalidArgument、FailedPrecondition、Unimplemented | PrepareFileUpload | 返回与对端相同的错误码 | 与预计一致 | Pass | TestPrepareFileUploadPassesThroughRemoteCode |
| LT-005 | P0 | 上传逐块转发并返回保存路径 | device_id 有会话 | header 加两个分块，CloseAndReceive | 对端收到令牌、file_info 与两个分块，返回对端的 saved_path | 与预计一致 | Pass | TestUploadFileForwardsChunksAndReturnsSavedPath |
| LT-006 | P0 | 首条不是 header 被拒绝 | 无 | 首条发送分块；不发送任何消息 | InvalidArgument | 与预计一致 | Pass | TestUploadFileRejectsFirstMessageThatIsNotHeader、TestUploadFileRejectsEmptyStream |
| LT-007 | P0 | 上传时没有活动会话 | header 的 device_id 无会话 | UploadFile | FailedPrecondition，文案含 没有与该设备的会话 | 与预计一致 | Pass | TestUploadFileRequiresActiveSession |
| LT-008 | P0 | 上传透传对端错误码 | 对端 Upload 返回 NotFound | UploadFile | 返回 NotFound | 与预计一致 | Pass | TestUploadFilePassesThroughRemoteCode |
| LT-009 | P0 | 本地取消时对端流被取消 | 对端已收到首个分块 | 本地取消 ctx | 对端流读取失败，收到取消 | 与预计一致 | Pass | TestUploadFileCancelsRemoteStreamWhenLocalCanceled |
| LT-010 | P1 | 本地流出错时对端流被取消 | 对端已收到首个分块 | 本地再发送一条 header | 本地返回 InvalidArgument，对端流被取消 | 与预计一致 | Pass | TestUploadFileCancelsRemoteStreamWhenInvalidChunkArrives |
| LT-011 | P0 | 设置接收目录拒绝空与相对路径 | 无 | SetReceiveDirectory 传入空串、relative/dir、./dir | InvalidArgument，目录记录保持未设置 | 与预计一致 | Pass | TestSetReceiveDirectoryRejectsRelativeAndEmptyPath |
| LT-012 | P0 | 读写接收目录 | 临时目录 | SetReceiveDirectory 绝对路径，再 GetReceiveDirectory | 读回相同路径，DirectoryStore 里也是该路径 | 与预计一致 | Pass | TestSetAndGetReceiveDirectory |
| LT-013 | P1 | 未配置存储时接收目录读写失败 | Directory 为 nil | Get 与 Set | FailedPrecondition | 与预计一致 | Pass | TestReceiveDirectoryWithoutStoreReturnsFailedPrecondition |
| LT-014 | P0 | 剪贴板流挂到转发中枢直到取消 | 假中枢阻塞到 ctx 取消 | SyncClipboard 后取消 ctx | 中枢被调用，取消后流以非 EOF 错误结束 | 与预计一致 | Pass | TestSyncClipboardAttachesToHubUntilCanceled |
| LT-015 | P1 | 中枢返回 Aborted 时原样透传 | 假中枢返回 Aborted | SyncClipboard | 客户端收到 Aborted | 与预计一致 | Pass | TestSyncClipboardPassesThroughAbortedFromHub |
| LT-016 | P0 | 预检把对端会话结束转为 FailedPrecondition | 对端 PrepareUpload 分别返回 Unauthenticated、PermissionDenied | PrepareFileUpload | FailedPrecondition，文案含 与对端的会话已结束或令牌失效 | 与预计一致 | Pass | TestPrepareFileUploadConvertsRemoteSessionEndedCode |
| LT-017 | P0 | 上传把对端会话结束转为 FailedPrecondition | 对端 Upload 分别返回 Unauthenticated、PermissionDenied | UploadFile 发送 header 与分块后 CloseAndReceive | FailedPrecondition，文案含 与对端的会话已结束或令牌失效 | 与预计一致 | Pass | TestUploadFileConvertsRemoteSessionEndedCode |
