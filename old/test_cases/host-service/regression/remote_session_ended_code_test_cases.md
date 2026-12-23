# 对端会话结束被误报为本机服务不可用回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
被控端断开或会话令牌失效后，桌面端上传文件最多 10 秒内会提示"未连接到 DeskLink 后台服务"或"本机服务认证失效"，提示原因错误。

## 根因
被控端令牌失效或会话结束时返回 `Unauthenticated`，`localtransfer.passThroughRemoteError` 对 connect 错误原样返回；桌面端把 `Unauthenticated` 当作本机令牌失效，重新读取发现文件后返回服务不可用。

## 修复
`localtransfer.convertRemoteError` 把对端的 `Unauthenticated` 与 `PermissionDenied` 转为 `FailedPrecondition`，消息为"与对端的会话已结束或令牌失效"，其余错误码不变；桌面端已把 `FailedPrecondition` 映射为"会话已结束或对方未设置接收目录，已中止发送"。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-SESSEND-001 | 对端 PrepareUpload 返回 Unauthenticated，桌面端调用 PrepareFileUpload | 返回 Unauthenticated | 返回 FailedPrecondition，消息含 与对端的会话已结束或令牌失效 | TestPrepareFileUploadConvertsRemoteSessionEndedCode/unauthenticated |
| RG-SESSEND-002 | 对端 PrepareUpload 返回 PermissionDenied | 返回 PermissionDenied | 返回 FailedPrecondition，消息同上 | TestPrepareFileUploadConvertsRemoteSessionEndedCode/permission_denied |
| RG-SESSEND-003 | 对端 Upload 流收到 header 后返回 Unauthenticated，桌面端发送 header 与分块后 CloseAndReceive | 返回 Unauthenticated | 返回 FailedPrecondition，消息同上 | TestUploadFileConvertsRemoteSessionEndedCode/unauthenticated |
| RG-SESSEND-004 | 对端 Upload 流返回 PermissionDenied | 返回 PermissionDenied | 返回 FailedPrecondition，消息同上 | TestUploadFileConvertsRemoteSessionEndedCode/permission_denied |
| RG-SESSEND-005 | 对端返回 ResourceExhausted、InvalidArgument、FailedPrecondition、Unimplemented、NotFound | 原样透传 | 仍原样透传，断言不变 | TestPrepareFileUploadPassesThroughRemoteCode、TestUploadFilePassesThroughRemoteCode |

测试代码：`apps/host-service/internal/localtransfer/service_test.go`。
