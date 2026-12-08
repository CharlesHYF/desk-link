# 剪贴板转发与本地传输接口（clipboardsync、localtransfer）
> 模块职责：desk-link 服务在桌面端与对端之间转发剪贴板内容，实现桌面端调用的本地传输接口，并把控制端的文件上传转发给被控端
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：被控端 ClipboardService 与 FileService 处理器见 docs/modules/proto/remote-api.md 与 file-receive.md，本地接口见 docs/modules/proto/local-transfer.md，会话来源为 connection 包（connection.md），限额常量来自 packages/core/transferlimit
> 需求来源：docs/prd.md 3.8 剪贴板与文件传输，docs/decisions.md 决定 18（只有 desk-link 服务持有 tsnet 节点，用户会话内的操作由桌面端完成）

## 当前状态
已实现并接入 daemon：`clipboardsync.Hub` 转发剪贴板，`clipboardsync.Controller` 在控制角色下向对端打开 Sync 流，`localtransfer` 提供 LocalTransferService，connection 包新增活动会话查询与会话事件订阅。桌面端侧的剪贴板监听与文件选择由桌面端任务负责。被控端发往控制端的 Download 本次不做。

## 总览
```ascii
桌面端(用户会话)            desk-link 服务                              对端
+------------+  SyncClipboard  +--------------------------+
| 剪贴板监听 | <-------------> | localtransfer.Service    |
+------------+                 |   ServeLocal             |
                               +--------------------------+
                                           |
                                           v
                               +--------------------------+  ServeRemote   +-------------------+
                               | clipboardsync.Hub        | <------------- | 控制端 Sync 流    |
                               |  1 个本地端              |   (被控角色)   | (tailnet 或局域网)|
                               |  每角色 1 个远端         |                +-------------------+
                               +--------------------------+
                                           ^
                                           | ServeController  (控制角色)
                               +--------------------------+  Sync(令牌)    +-------------------+
                               | clipboardsync.Controller | -------------> | 被控端 Clipboard  |
                               +--------------------------+                | Service           |
                                           ^                               +-------------------+
                                           | WatchSessions
                               +--------------------------+  PrepareUpload / Upload
                               | connection.Service       | -------------> 被控端 FileService
                               +--------------------------+  (localtransfer 取会话与客户端)
```

### 目录结构
```text
apps/host-service/internal/clipboardsync/
  hub.go          Hub：本地端与远端的登记、替换、转发与会话状态推送
  controller.go   Controller：按会话事件向对端打开 Sync 流，失败退避重试
apps/host-service/internal/localtransfer/
  service.go      LocalTransferService：剪贴板流、预检、上传转发与接收目录读写
apps/host-service/internal/connection/
  active_session.go  ActiveSession、GetActiveSession、WatchSessions
  remote_client.go   按对端地址创建支持明文 HTTP/2 的 ClipboardService 与 FileService 客户端
```

## Hub
### 功能描述
同一时刻至多一个本地端（桌面端的 SyncClipboard 流）与若干远端。远端分两个角色，每个角色至多一个：被控角色是控制端经 tailnet 接口或连接码直连的局域网接口打开的 Sync 流，控制角色是本机向对端打开的 Sync 客户端流。`Hub` 实现 `remoteapi.ClipboardRelay`，即被控角色的 `ServeRemote`。

### 接口信息
| 方法 | 说明 |
| --- | --- |
| `NewHub(logger)` | 创建中枢，logger 为 nil 时丢弃日志 |
| `ServeLocal(ctx, receive, send)` | 桌面端流，receive 读到流结束返回 io.EOF，send 发送对端内容或会话状态 |
| `ServeRemote(ctx, receive, send)` | 被控角色远端，按 SyncRequest 读取、SyncResponse 发送 |
| `ServeController(ctx, receive, send)` | 控制角色远端，按 SyncResponse 读取、SyncRequest 发送 |

### 数据流
```ascii
                                                      +----------------------------+                          +----------------+
+-------------------+                                 | clipboardsync.Hub          | ServeRemote              | 控制端 Sync 流 |
| 桌面端            | 本机内容                        | 本地端 x1                  |<------------------------>| 被控角色远端   |
| SyncClipboard 流  |-------------------------------->| 远端 每角色 x1             | 控制端经 tailnet/局域网  +----------------+
| 本地端，至多 1 个 |<--------------------------------| 每端发送队列 4 条          |
+-------------------+ 对端内容与 is_session_active    | 两个方向都校验大小         | ServeController          +-----------------------+
                                                      | 集合空与非空切换才推送状态 |<------------------------>| 对端 ClipboardService |
                                                      +----------------------------+ Controller 向对端打开    | 控制角色远端          |
                                                                                                              +-----------------------+
```

### 业务流程
1. 本地端内容转发给全部远端，远端内容转发给本地端；对端不在时直接丢弃，不缓存。
2. 每个端点有一个最多 4 条的发送队列，队列满时丢弃新内容，慢对端不会阻塞另一侧的读取。
3. 新本地端接入时替换旧本地端，旧流以 `Aborted` 结束；新的同角色远端同样替换旧远端。被替换的旧端点退出时不会误删新端点。
4. 远端集合从空变非空或从非空变空时，向本地端推送 `ClipboardSessionState{is_session_active}`；本地端接入时立即推送一次当前状态。同角色替换不改变远端数量，不推送。
5. 两个方向的内容都用 `transferlimit.ValidateClipboardSize` 再校验一次，超限或类型未指定的内容记录调试日志后丢弃，不断开流。

## Controller
### 功能描述
控制角色下，会话建立后用会话令牌（请求头 `x-desklink-session-token`）经 tsnet 以明文 HTTP/2 向对端打开 `ClipboardService.Sync`，作为远端挂到 Hub；会话释放时关闭流并从 Hub 摘除。

### 建立与释放
```ascii
     桌面端                        Hub                       Controller                  connection.Service                      被控端 ClipboardService
        |                           |                             | SessionEstablished            |                                         |
        |                           |                             |<------------------------------|                                         |
        |                           |                             |                               |                                         |
        |                           |                             | Sync，带令牌头，再 Send(nil)  |                                         |
        |                           |                             |------------------------------------------------------------------------>|
        |                           |                             |                               |                                         |
        |                           | ServeController 挂为远端    |                               |                                         |
        |                           |<----------------------------|                               |                                         |
        |                           |                             |                               |                                         |
        | is_session_active=true    |                             |                               |                                         |
        |<--------------------------|                             |                               |                                         |
        |                           |                             |                               |                                         |
        |                           |                             | SessionReleased               |                                         |
        |                           |                             |<------------------------------|                                         |
        |                           |                             |                               |                                         |
        |                           |                             | 关闭 Sync 流                  |                                         |
        |                           |                             |------------------------------------------------------------------------>|
        |                           |                             |                               |                                         |
        |                           | ctx 取消，摘除远端          |                               |                                         |
        |                           |<----------------------------|                               |                                         |
        |                           |                             |                               |                                         |
        | is_session_active=false   |                             |                               |                                         |
        |<--------------------------|                             |                               |                                         |
        |                           |                             |                               |                                         |
```

### 业务流程
1. `Start(ctx)` 订阅 `connection.Service.WatchSessions`，`Stop()` 取消订阅、关闭全部流并等待协程退出。
2. 收到 `SessionEstablished` 为该设备启动一个协程；同一设备已有协程时先停止旧的。收到 `SessionReleased` 且会话标识一致时停止协程并等待其退出。
3. 协程反复打开 Sync 流：先 `Send(nil)` 发出请求头（connect-go 的双向流在首次发送前不发请求），再挂到 Hub 的控制角色。流失败后按 1 秒起步、翻倍、最多 10 秒的间隔重试；流持续超过 10 秒后再失败时退避重置为 1 秒。
4. 对端返回 `Unimplemented`（被控端没有接入剪贴板转发）时停止重试，只记录日志。
5. 因为请求在挂到 Hub 之后才真正发出，对端不可用时本地端会短暂收到 `is_session_active=true` 再收到 `false`。

## 本地传输接口
### 功能描述
`localtransfer.NewHandler(options)` 返回 LocalTransferService 的路由，挂在本地接口 mux 上，经 `localapi.NewGuard` 校验访问令牌。服务的单条消息读取上限取 `transferlimit.ClipboardReadMaxBytes`，文件分块另外在代码里按 `transferlimit.FileReadMaxBytes` 限制。

### 接口信息
| 方法 | 行为 | 错误码 |
| --- | --- | --- |
| `SyncClipboard` | 作为本地端挂到 Hub，阻塞到 ctx 取消或被替换 | 被替换为 `Aborted`，其余内部错误为 `Internal` |
| `PrepareFileUpload` | 取活动会话，带令牌调用对端 `PrepareUpload`，session_id 取活动会话 | device_id 为空 `InvalidArgument`；没有会话 `FailedPrecondition`，文案"没有与该设备的会话"；对端 `Unauthenticated`/`PermissionDenied` 转为 `FailedPrecondition`（会话已结束），其余对端错误码原样透传 |
| `UploadFile` | 首条必须是 header（含 device_id 与 file_info），向对端打开 `Upload` 流逐块转发，成功返回对端的 saved_path | 首条不是 header 或缺 device_id、file_info 为 `InvalidArgument`；没有会话 `FailedPrecondition`；对端 `Unauthenticated`/`PermissionDenied` 转为 `FailedPrecondition`（会话已结束），其余对端错误码原样透传 |
| `GetReceiveDirectory` | 读取 `filerecv.DirectoryStore` | 未配置存储 `FailedPrecondition` |
| `SetReceiveDirectory` | 写入 `filerecv.DirectoryStore` | 路径为空或不是绝对路径 `InvalidArgument`；未配置存储 `FailedPrecondition` |

### 上传转发流程
1. 读取首条 header 并校验，取活动会话，用会话令牌向对端打开 `Upload` 流，先发送 file_info。
2. 逐块把本地流的分块写给对端，不在内存里缓存整个文件；分块之后再出现 header 返回 `InvalidArgument`。
3. 本地流出错或 ctx 取消时取消对端流，对端据此删除未完成的文件；对端提前关闭时读取对端的最终错误码并返回。
4. 本地流正常结束后关闭对端流并返回对端的 saved_path。

## connection 包的新增能力
| 项 | 说明 |
| --- | --- |
| `ActiveSession` | deviceID、对端地址 PeerAddress、sessionID、sessionToken、用户核对过的对端证书指纹 PeerFingerprint（tailnet 会话为空） |
| `Service.GetActiveSession(deviceID)` | 有进行中的连接时返回会话与 true，否则 false |
| `Service.WatchSessions(ctx)` | 订阅会话建立与释放事件，不重放订阅前的事件；每个订阅者有独立的无上限队列，慢订阅者不阻塞连接流程；ctx 取消后关闭通道 |
| 事件时机 | `startConnection` 登记连接后发出建立事件；`releaseConnection` 摘除当前连接后、通知被控端之前发出释放事件，心跳判定会话结束时同样发出 |
| `Options.NewClipboardClient`、`NewFileClient` | 按对端地址与已核对指纹创建客户端，为 nil 时与会话客户端同一规则：tailnet 地址经 `Peers.Dial` 以明文 HTTP/2 访问 `ports.RemoteAPIPort`，其余地址走 HTTPS 且只信任规范化后等于该指纹的证书，直连客户端按对端地址与指纹缓存复用；测试用于指向假被控端 |
| `Service.NewClipboardClient(session)`、`NewFileClient(session)` | 传入 `ActiveSession`，取其 `PeerAddress` 与 `PeerFingerprint` 选择传输，会话令牌仍由调用方写入请求头；指纹为空或不一致时调用返回可用 `errors.As` 解析为 `*DirectCertificateError` 的错误，被控端收不到请求（决定 51） |

## daemon 接线
1. 接收目录记录文件路径由 `getReceiveDirectoryPath(options)` 取 `Options.ConnectionStatePath` 所在的数据目录加 `receive-dir.json`；`ConnectionStatePath` 为空时不创建文件接收器，`remoteapi.Dependencies.Files` 保持 nil（FileService 返回 `Unimplemented`），接收目录读写返回 `FailedPrecondition`。
2. `startAPIServers` 创建 Hub，配置了路径时再创建 `filerecv.DirectoryStore` 与 `filerecv.Receiver`；`Clipboard` 与 `Files` 填入 tailnet 与局域网两个接口共用的依赖，连接码直连会话的剪贴板与文件经证书指纹 TLS 访问对端局域网接口（决定 51，替代决定 41）。
3. `startLocalAPI` 把 LocalTransferService 挂到本地 mux，创建并启动 Controller；退出时先 `Stop` Controller，再关闭连接服务。

## 注入与测试
测试代码在 `apps/host-service/internal/clipboardsync/`、`localtransfer/`、`connection/active_session_test.go` 与 `daemon/apiservers_test.go`，用例清单见 `test_cases/host-service/unit/clipboard_sync_test_cases.md`、`local_transfer_test_cases.md`、`connection_test_cases.md` 与 `daemon_test_cases.md`。压测只覆盖文件上传，脚本 `test_cases/stress/file_upload.js`，报告见 `test_cases/stress/report.md`；Sync 与本地传输接口压测：不适用，理由见 `test_cases/stress/README.md`。
