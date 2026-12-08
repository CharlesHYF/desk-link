# 剪贴板同步与文件传输本地接口（proto / LocalTransferService）
> 模块职责：定义桌面端调用本机 desk-link 服务完成剪贴板同步与文件上传的 ConnectRPC 接口，只在本机回环地址监听，用访问令牌鉴权
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（接口定义）、packages/core/transferlimit（限额常量）、packages/core/localapi（客户端）
> 关联表：无
> 关联服务：桌面应用通过 `localapi.NewTransferClient` 调用；本机服务再经 tailnet 调用被控端 `FileService`
> 需求来源：docs/prd.md 3.8 剪贴板与文件传输

## 当前状态
接口定义、生成代码、限额常量、客户端与服务端处理器（`apps/host-service/internal/localtransfer`，见 `docs/modules/host-service/clipboard-sync.md`）均已完成。与 `LocalService` 共用同一个本地接口端口与访问令牌，决定见 `docs/decisions.md` 决定 34 至 37。

## 总览
```ascii
剪贴板同步
+--------+                 +----------------------+                 +-------------------+                 +--------+
| 控制端 | SyncClipboard   | 控制端 desk-link     | Sync            | 被控端 desk-link  | SyncClipboard   | 被控端 |
| 桌面端 |<--------------->| LocalTransferService |<--------------->| ClipboardService  |<--------------->| 桌面端 |
|        | 回环 + 令牌     | clipboardsync.Hub    | tailnet 47980   | clipboardsync.Hub | 回环 + 令牌     |        |
+--------+                 +----------------------+                 +-------------------+                 +--------+


文件传输
+--------+                     +----------------------+                 +-------------------+                       +--------+
| 控制端 | PrepareFileUpload   | 控制端 desk-link     | PrepareUpload   | 被控端 desk-link  | SetReceiveDirectory   | 被控端 |
| 桌面端 |-------------------->| LocalTransferService |---------------->| FileService       |<----------------------| 桌面端 |
|        | UploadFile          | 转发上传             | Upload          | filerecv.Receiver | 回环 + 令牌           |        |
+--------+                     +----------------------+                 +-------------------+                       +--------+
```

## 接口信息
| 接口 | 类型 | 说明 |
| --- | --- | --- |
| SyncClipboard | 双向流 | 发送本机剪贴板变化，接收对端变化与会话状态 |
| PrepareFileUpload | 一元 | 发送一批文件前预检，返回 `transfer_id` |
| UploadFile | 客户端流 | 上传一个文件，首条为 header，其后为分块 |
| GetReceiveDirectory | 一元 | 获取本机接收目录，未设置时为空 |
| SetReceiveDirectory | 一元 | 设置本机接收目录 |

客户端：`localapi.NewTransferClient(httpClient, discovery)`；双向流需要 HTTP/2，`httpClient` 传 `localapi.NewH2CHTTPClient()`，服务端 `remoteapi` 与本地接口服务已开启明文 HTTP/2。

## 入参
| 消息 | 字段 | 要求 |
| --- | --- | --- |
| SyncClipboardRequest | `content_type`、`content` | 文本最大 1 MiB，PNG 最大 16 MiB，类型为 UNSPECIFIED 视为不支持 |
| PrepareFileUploadRequest | `device_id`、`file_count`、`total_bytes` | `file_count` 在 1 到 1000 之间，`device_id` 必须对应一个进行中的会话 |
| UploadFileRequest | 首条 `header`，其后 `chunk` | 首条必须是 header，每个分块不超过 256 KiB |
| UploadFileHeader | `device_id`、`file_info` | `file_info.transfer_id` 必填，`relative_path` 为相对路径且不得跳出接收目录 |
| SetReceiveDirectoryRequest | `path` | 必须是绝对路径，目录不存在时服务自动创建；服务以系统身份运行时，目录必须属于登录用户（unix 属主不是 root，Windows 位于控制台用户配置目录内） |

## 返回
| 消息 | 字段 | 说明 |
| --- | --- | --- |
| SyncClipboardResponse | `content` 或 `session_state` 二选一 | 对端剪贴板内容，或会话是否可用 |
| PrepareFileUploadResponse | `transfer_id` | 本批文件的传输标识 |
| UploadFileResponse | `saved_path` | 接收方实际保存路径，重名时带 (1) 后缀 |
| GetReceiveDirectoryResponse | `path` | 未设置为空 |

## 业务流程
```ascii
桌面端                本机服务                 被控端
  | PrepareFileUpload   |                        |
  |-------------------->| PrepareUpload          |
  |                     |----------------------->|
  |                     |<-----------------------| transfer_id
  |<--------------------|                        |
  | UploadFile(header)  |                        |
  | UploadFile(chunk..) | Upload                 |
  |-------------------->|----------------------->|
  |<--------------------|<-----------------------| saved_path
```

## 异常与错误码
| 情况 | 错误码 |
| --- | --- |
| 文件数为 0 或超过 1000、路径非法、实收字节与声明不符 | `InvalidArgument` |
| `SetReceiveDirectory` 的路径为空、不是绝对路径，或服务以系统身份运行时目录不属于登录用户（`filerecv.ErrDirectoryNotAllowed`） | `InvalidArgument` |
| 接收方磁盘剩余空间小于 `total_bytes` | `ResourceExhausted` |
| 被控端未设置接收目录，或记录的接收目录不再允许由服务写入 | `FailedPrecondition` |
| `transfer_id` 不存在、已过期或不属于当前会话 | `NotFound` |
| 本地接口找不到与 `device_id` 的会话 | `FailedPrecondition` |
| 对端会话结束或会话令牌失效（被控端返回 `Unauthenticated` 或 `PermissionDenied`） | `FailedPrecondition` |
| 本机令牌缺失或错误 | `Unauthenticated`（HTTP 401），只指本机访问令牌 |

本机服务转发被控端错误时保持原错误码不变，唯一例外是被控端的 `Unauthenticated` 与 `PermissionDenied` 转为 `FailedPrecondition`，消息为"与对端的会话已结束或令牌失效"。

## 限额常量
放在 `packages/core/transferlimit`：`MaxClipboardTextBytes`、`MaxClipboardPNGBytes`、`MaxFilesPerTransfer`、`FileChunkBytes`、`ClipboardDebounce`、`ClipboardPollInterval`、`ClipboardReadMaxBytes`、`FileReadMaxBytes`；`ValidateClipboardSize` 对超限返回 `ErrClipboardTooLarge`，类型未指定返回 `ErrClipboardTypeUnsupported`。

## 测试
测试代码在 `packages/core/transferlimit/limits_test.go` 与 `packages/core/localapi/localapi_test.go`，用例清单见 `test_cases/core/unit/transferlimit_test_cases.md` 与 `localapi_test_cases.md`。服务端处理器在 `apps/host-service/internal/localtransfer`，压测脚本 `test_cases/stress/file_upload.js`，报告 `test_cases/stress/report.md`。
