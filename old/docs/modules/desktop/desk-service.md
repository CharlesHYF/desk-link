# 桌面应用 DeskService（desktop / deskservice）
> 模块职责：桌面应用 Go 侧持有本地接口令牌，经 Wails 绑定把本机服务的账号、设备与连接流程转交给界面
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：本机 desk-link 服务的 `LocalService` 与 `ConnectionService`（见 `docs/modules/proto/local-api.md`、`docs/modules/proto/connection-api.md`）
> 需求来源：docs/prd.md 3.3 账号与设备列表、3.4 同账号连接与自动配对、3.14 设置与诊断（诊断包导出）、3.7 被控会话提示（被控会话订阅）、3.8 剪贴板与文件传输

## 当前状态
Go 侧已实现并注册到 `cmd/desklink/main.go`，界面数据层已按本文的方法名、事件名与 JSON 字段名接入（`apps/desktop/frontend/src/services/modules/desk.ts`）。这三项是调用契约，不得改名。

权限的检测与打开系统设置不属于 DeskService：`OpenPermissionSettings` 方法已作废并删除，统一经 `setup.Service`（`GetPermissionStatus`、`OpenPermissionSettings`，见 `setup.md`）。

前端请求带 Origin，会被本地接口的 Guard 拒绝，令牌也不能暴露给网页脚本，所以界面数据经桌面应用 Go 侧转交（见 `local-api.md` 取舍第 2 条）。

## 目录结构
```text
apps/desktop/internal/deskservice/service.go    DeskService、可注入依赖、登录与被控相关方法
apps/desktop/internal/deskservice/types.go      返回结构、事件载荷、取值转换
apps/desktop/internal/deskservice/client.go     发现文件读取、客户端缓存、令牌失效重试
apps/desktop/internal/deskservice/watch.go      Wails 服务生命周期、节点状态监视与退避重连
apps/desktop/internal/deskservice/connect.go    异步连接、画质计划、会话画质监视、取消、结束会话
apps/desktop/internal/deskservice/session_watch.go  被控会话订阅、desk:active-session 事件、Go 侧监听方
apps/desktop/internal/deskservice/connect_request_watch.go  确认请求订阅、快照与 desk:connect-requests 事件
apps/desktop/internal/deskservice/diagnostics.go    导出诊断包：保存对话框、合并本机服务诊断包与桌面端日志
apps/desktop/internal/deskservice/datadir.go    GetDataDir（desklink-connect 共用）
apps/desktop/internal/deskservice/clipboard.go  剪贴板同步开关、状态与 Agent 装配，见 clipboard.md
apps/desktop/internal/deskservice/transfer.go   文件选择、发送、取消与拖放，见 file-transfer.md
apps/desktop/internal/deskservice/receivedir.go 接收目录读取、选择与默认目录
```

## 总览
### 组件关系
```ascii
+-----------+  Call.ByName    +-------------+  localapi 客户端  +--------------------------+
| Vue 界面  | --------------> | DeskService | ----------------> | desk-link 服务           |
| store/    |                 | (Wails 绑定)|  ConnectRPC       |  LocalService            |
| services/ | <-------------- |             |  + Bearer 令牌    |  ConnectionService       |
+-----------+  desk:* 事件    +-------------+                   +--------------------------+
  Events.On        |                |
                   |                | connector.Connect
                   |                v
                   |          +-----------+
                   |          | Moonlight |
                   |          +-----------+
                   |
                   +-- 读取 local-api.json 获取地址与令牌
```
Wails 绑定名固定为 `github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice.DeskService`。界面经 `@wailsio/runtime` 的 `Call.ByName` 调用方法，经 `Events.On` 订阅 `desk:*` 事件；`LocalService` 的 `GetLocalStatus`、`WatchNodeState`、`Login`、`Logout`、`SetRemoteControlAllowed`、`SetPrivacyModeEnabled`、`EndActiveSession`、`ListPeerLinks` 由 DeskService 的同名方法转交，`ConnectionService` 的 `ConnectDevice`、`PairDevice`、`EndConnection` 由 `connector` 在连接流程中调用。

### 登录时序
```ascii
Vue 界面          DeskService            LocalService        系统浏览器
  |  StartLogin       |                       |                   |
  |------------------>|  Login                |                   |
  |                   |---------------------->|                   |
  |                   |  WatchNodeState 推送(authUrl)             |
  |                   |<----------------------|                   |
  |  desk:node-state  |                       |                   |
  |<------------------|  OpenURL(authUrl)     |                   |
  |  显示等待登录     |---------------------------------------->  |
  |                   |                       |   用户完成登录    |
  |                   |  WatchNodeState 推送(running, isLoginFinished)
  |                   |<----------------------|                   |
  |  desk:node-state  |                       |                   |
  |<------------------|                       |                   |
  |  isLoginFinished: 刷新本机状态与设备列表，进入下一步或设备列表
```
`StartLogin` 在调用 `Login` 之前先置位，第一个非空 authUrl 只打开一次浏览器，界面可用 `OpenLoginPage` 重新打开。状态变为 `running` 或收到 `isLoginFinished` 后，store 把 `isLoginPending` 置为 false 并调用 `refreshLocalStatus` 与 `refreshDevices`（`apps/desktop/frontend/src/store/modules/desk.ts` 的 `handleNodeState`），引导页检测到 `nodeState` 为 `running` 进入下一步，点"进入设备列表"后跳转 `/devices`。

用户在等待登录时点"不登录，用设备 ID 连接"，引导页调用 `cancelLoginWait` 清除 `isLoginPending` 与 `loginError`，不调用 `Logout`，`lastAuthURL` 与节点状态保持不变；再次进入登录步骤可重新调用 `StartLogin` 或 `OpenLoginPage`，旧浏览器随后完成登录时仍经 `desk:node-state` 的 `running` 同步账号。

前端仅在 `OpenLoginPage` 返回时仍处于发出请求的登录轮次，才根据结果更新 `loginError`。放弃等待或再次发起登录都会结束上一轮。

### 连接时序
```ascii
Vue 界面          DeskService          connector / ConnectionService      Moonlight
  |  ConnectDevice    |                          |                           |
  |------------------>|  BuildConnectQuality(streaming.Service) 算生效选择   |
  |  立即返回         |  Connect(..., WithQuality)                           |
  |                   |------------------------->|                           |
  |                   |  stage: network   (ConnectDevice 申请会话)           |
  |  desk:connect-progress                       |                           |
  |<------------------|                          |                           |
  |                   |  stage: identity  (确认同账号)                       |
  |<------------------|                          |                           |
  |                   |  stage: pairing   (已配对设备跳过)                   |
  |<------------------|  PairDevice + pair --pin |-------------------------->|
  |                   |  stage: streaming (启动画面)                         |
  |<------------------|                          |  stream                   |
  |                   |                          |-------------------------->|
  |  desk:connect-finished(isSuccess=true)       |                           |
  |<------------------|                          |                           |
  |                   |  WatchSession(streaming.Service) 登记会话并监视链路  |
  |                   |                          |    Moonlight 退出         |
  |                   |<-------------------------------------------------------|
  |                   |  Wait 返回，停止 WatchSession，EndConnection 清理服务端会话 |
  |  desk:session-ended                          |                           |
  |<------------------|                          |                           |
```
`BuildConnectQuality` 由 `streaming.Service` 读取该设备保存的画质与显示器并调用 `quality.Compute`，返回的生效选择与显示器经 `connector.WithQuality` 传给 `Connect`，`Connect` 把画质参数追加到 Moonlight 串流命令。连接成功后 `WatchSession` 登记会话并启动 `RelayMonitor.Watch`，会话中显示器切换、中继降档与恢复档位依赖该登记。
`ConnectQuality.StreamDisplayID` 是被控端实际串流的显示器编号，只用于会话登记，不随 `WithQuality` 发给被控端；发给被控端的仍是 `DisplayID`，未保存显示器或保存 `virtual-privacy` 时为空。
任一步失败时推送 `desk:connect-finished(isSuccess=false, stage, reason, message)`，不再有后续步骤事件与会话结束事件；`CancelConnect` 推送 `reason=cancelled` 的结束事件。

## 发现文件与客户端
### 功能描述
首次调用时读取数据目录下的 `local-api.json`（数据目录由 `GetDataDir` 解析：环境变量 `DESKLINK_DATA_DIR` 优先，之后与 `daemon.getDataDir` 一致），用 `localapi.NewClient` 与 `localapi.NewConnectionClient` 创建客户端并缓存。

### 重试规则
| 情况 | 行为 |
| --- | --- |
| 一元调用返回 `Unauthenticated` 或拨号失败(错误链含 `*net.OpError` 且 Op 为 dial，含连接被拒绝) | 重新读取发现文件并重试一次 |
| 服务已响应的 `Unavailable`(如 tailnet 节点未启动) | 不重试，原样返回 |
| 重试后仍是 `Unauthenticated` 或拨号失败 | 返回 `未连接到 DeskLink 后台服务，请确认服务已启动` |
| 发现文件不存在或无法读取 | 同上，不发起调用 |
| 其他错误 | 原样返回，不重试 |
| `WatchNodeState` 每次建立流、`ConnectDevice` 每次开始连接 | 先重新读取发现文件，使用最新令牌 |

## 返回结构
全部带 camelCase json tag，Go 类型名为 XxxResponse 或 XxxEvent。

### LocalStatusResponse
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| state | string | `starting`、`needs-login`、`needs-machine-auth`、`running`、`stopped`、`unknown` |
| authUrl | string | 登录链接，没有时为空 |
| hostname、dnsName | string | 本机主机名与 tailnet DNS 名 |
| tailscaleIps | string[] | 本机 Tailscale 地址，没有时为空数组 |
| accountLoginName、tailnetName | string | 当前账号与 tailnet 名称 |
| deviceId | string | 本机 Tailscale StableNodeID |
| os | string | 由 `runtime.GOOS` 转换：`macos`、`windows`，其他系统为 `unknown` |
| isRemoteControlAllowed | bool | 是否允许被远程控制 |
| hasActiveSession | bool | 是否有控制端连入 |
| activeClientName | string | 当前控制端名称，没有会话时为空 |

### PeerLinkResponse
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| deviceId、name、dnsName、regionName | string | 对端标识与名称，regionName 仅中继时有值 |
| kind | string | `direct`、`relay`、`peer-relay`、`offline`、`unknown`（接口值为 UNSPECIFIED 时） |
| latencyMs | number | 最近延迟，毫秒 |

### 事件载荷
| 事件名 | 载荷 | 说明 |
| --- | --- | --- |
| `desk:node-state` | `NodeStateEvent{state, authUrl, isLoginFinished, errorMessage}` | `WatchNodeState` 的每条消息各推送一次 |
| `desk:service-status` | `ServiceStatusEvent{isAvailable, message}` | 后台服务可用性变化时推送，不可用时 message 为上表的未连接文案；界面收到 `isAvailable` 为 true 时重新读取本机状态，已登录时再刷新设备列表 |
| `desk:connect-progress` | `ConnectProgressEvent{deviceId, stage}` | stage 取 `network`、`identity`、`pairing`、`streaming`，依次对应 `StageCheckNetwork`、`StageVerifyIdentity`、`StagePairing`、`StageStartStream`；已配对设备没有 `pairing` |
| `desk:connect-finished` | `ConnectFinishedEvent{deviceId, deviceName, isSuccess, stage, reason, message}` | 连接成功或失败各推送一次，成功时 stage 为 `streaming`、reason 与 message 为空；message 直接使用 `ConnectError.Message` |
| `desk:session-ended` | `SessionEndedEvent{deviceId, errorMessage}` | Moonlight 退出或会话被结束时推送，正常结束 errorMessage 为空 |
| `desk:active-session` | `ActiveSessionState{hasActiveSession, clientName, sessionId}` | 本机被控会话开始、结束、替换时推送，没有会话时 clientName 与 sessionId 为空；本机服务不可用按无会话处理，详见被控会话订阅一节 |
| `desk:connect-requests` | `ConnectRequestsResponse{revision, pending, isStateChanged}` | 当前待确认请求变化或确认流中断时推送。`pending` 为 `null` 或 `{requestId, sourceHost, expiresAtMs}`，`isStateChanged` 为 true 时重读临时码及暂停状态 |
| `desk:clipboard-state` | `ClipboardStateEvent{isEnabled, isSessionActive, isSupported}` | 同步开关或会话状态变化时推送 |
| `desk:clipboard-synced` | `ClipboardSyncedEvent{direction, contentType, sizeBytes}` | 一次同步完成，direction 取 `incoming`、`outgoing`，contentType 取 `text`、`image` |
| `desk:clipboard-skipped` | `ClipboardSkippedEvent{contentType, sizeBytes, message}` | 内容超过大小上限未同步，message 为 `剪贴板内容过大，未同步` |
| `desk:transfer-started` | `TransferStartedEvent{transferId, deviceId, files:[{fileId, name, relativePath, sizeBytes}]}` | 一批文件通过预检后推送；预检被拒绝时用 `local-N` 作 transferId 也推送一次 |
| `desk:transfer-progress` | `TransferProgressEvent{transferId, fileId, sentBytes, sizeBytes, bytesPerSecond, remainingSeconds, status, message}` | 同一文件 250 ms 内最多一次，状态变化立即推送；status 取 `running`、`done`、`failed`、`cancelled`，remainingSeconds 为 -1 表示无法估算 |
| `desk:transfer-finished` | `TransferFinishedEvent{transferId, status, message, fileCount, failedCount}` | 整批结束推送一次，status 取 `done`、`cancelled`、`failed`、`rejected`；会话结束中断时 message 为 `会话已结束，传输中断` |

reason 取值：`peer-offline`、`remote-control-disabled`、`account-mismatch`、`peer-busy`、`peer-permission-missing`、`pairing-timeout`、`pairing-failed`、`moonlight-launch-failed`、`credential-rejected`、`certificate-unverified`、`stream-failed`（2026-12-12 起，串流前预检失败或启动观察期内 Moonlight 日志出现失败标记，文案取预检或日志对应的原因）、`cancelled`、`unknown`。

## 方法
Go 方法的第一个参数 `ctx` 由 Wails 提供，界面调用时不传。

| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| GetLocalStatus | 无 | LocalStatusResponse | 本机节点状态、被控开关与当前会话 |
| ListPeerLinks | 无 | PeerLinkResponse[] | 对端链路与延迟，没有对端返回空数组而不是 null |
| StartLogin | 无 | 无 | 调用 Login，此后收到的第一个非空 authUrl 自动用系统浏览器打开一次 |
| OpenLoginPage | 无 | 无 | 用浏览器重新打开最近一次 authUrl，没有时报错 `还没有登录链接，请先点击登录 Tailscale` |
| Logout | 无 | 无 | 退出账号并清除最近的登录链接 |
| SetRemoteControlAllowed | isAllowed: bool | 无 | 设置允许被远程控制 |
| SetPrivacyModeEnabled | isEnabled: bool | 无 | 设置被控时本机屏幕是否显示遮罩；`GetLocalStatus` 返回的 `isPrivacyModeEnabled` 为当前设置 |
| EndActiveSession | 无 | 无 | 结束正在控制本机的会话，后台结束 Sunshine 串流；后台返回 `NotFound`(没有会话)时视为成功返回 nil，其他错误原样返回 |
| GetConnectRequests | 无 | ConnectRequestsResponse | 读取桌面进程缓存的确认请求，用于窗口加载和恢复前台。没有有效请求时 `pending` 为 `null` |
| ConnectDevice | deviceId: string, deviceName: string | 无 | 异步连接，立即返回，进度与结果经事件推送；deviceName 用于失败文案，为空时退回 deviceId |
| ConnectByDeviceCode | deviceCode: string, credential: string, peerFingerprint: string | 无 | 用设备 ID 与验证码或固定密码异步直连，不要求本机登录 tailnet，进度与结果经同一组事件推送；连接标识为去掉空格的 9 位设备 ID，设备名为 3-3-3 分组的设备 ID；设备 ID 不是首位非 0 的 9 位数字或凭据为空时返回错误。失败原因新增 `device-not-found` 与 `incompatible-version`。（作废，2026-12-12：`ConnectByCode` 按 IP 加认证方式直连，见 docs/modules/host-service/connect-code.md） |
| CancelConnect | 无 | 无 | 取消进行中的连接并推送 `reason=cancelled` 的结束事件，没有进行中的连接时返回 nil |
| EndConnection | 无 | 无 | 终止 Moonlight 并清理服务端会话，没有会话时返回 nil |
| ExportDiagnostics | 无 | DiagnosticsExportResponse{filePath, isCancelled} | 导出诊断包，用户在保存对话框取消时 isCancelled 为 true、filePath 为空；详见导出诊断包一节 |
| GetClipboardState | 无 | ClipboardStateResponse{isEnabled, isSessionActive, isSupported} | 剪贴板同步状态，当前系统不支持时三项都为 false |
| SetClipboardSyncEnabled | isEnabled: bool | 无 | 设置同步开关，只保存在进程内存，默认开启；当前系统不支持时返回错误 |
| PickFilesToSend | isDirectory: bool | string[] | 弹出系统对话框选择多个文件，isDirectory 为 true 时选择文件夹；用户取消返回空数组（Windows 取消时 Wails 返回错误文案 `cancelled by user`，同样按取消处理）|
| SendFiles | deviceId: string, paths: string[] | string（transferId） | 扫描并向对端预检后返回 transferId，上传在后台进行；没有文件、超过 1000 个文件、已有批次进行中时返回错误 |
| CancelTransfer | transferId: string | 无 | 取消整批，批次已结束或不存在时返回 nil |
| GetReceiveDirectory | 无 | string | 本机文件接收目录，未设置时为空字符串 |
| PickReceiveDirectory | 无 | string | 弹出系统对话框选择文件夹并保存，返回新目录；用户取消时不修改并返回当前目录（Windows 取消错误同样按取消处理）|
| HandleFilesDropped | paths: string[] | 无 | 主窗口收到拖放事件时由 `main.go` 调用，有活动连接时发送给该设备，没有时忽略；发送失败推送 `rejected` 的 `desk:transfer-finished`，界面一般不直接调用 |

### ConnectDevice 业务流程
```ascii
ConnectDevice(deviceId, deviceName)
  |
  +-- deviceId 为空 ---------------> 返回错误 设备 ID 不能为空
  +-- 已有连接或会话 --------------> 返回错误 已有连接正在进行
  +-- 发现文件读取失败 ------------> 返回错误 未连接到 DeskLink 后台服务...
  |
  v
后台 goroutine
  |
  +-- Options.Quality 为空 ---------> 不带画质参数
  +-- BuildConnectQuality 失败 -----> 记录日志, 不带画质参数
  +-- BuildConnectQuality 成功 -----> WithQuality(生效选择, 显示器)
  |
  v
connector.Connect(deviceId, deviceName, WithQuality)
  |  每步推送 desk:connect-progress
  +-- 失败 --> desk:connect-finished(isSuccess=false, reason, message)
  +-- 成功 --> desk:connect-finished(isSuccess=true)
                 |
                 v
              WatchSession 登记会话, RelayMonitor.Watch 监视链路
                 |
                 v
              ActiveConnection.Wait 返回, 停止 WatchSession
                 |
                 v
              desk:session-ended
```
`Options.Quality` 是 `SessionQuality` 接口，桌面应用注入 `streaming.Service`；该接口由 `deskservice` 定义，避免与 `streaming` 包循环依赖。`Options.Quality` 为空时不计算画质、不带 `WithQuality`、不启动会话监视，`Connect` 使用 Moonlight 默认画质。`BuildConnectQuality` 失败时记录日志并同样不带画质参数连接。
`deviceName` 由界面按设备列表传入，用于第一步失败（对端离线、关闭被控、账号不一致、正被控、缺权限）的文案 `{设备名} 已离线` 等，为空时退回 `deviceId`；失败与取消事件的 `deviceName` 同样取该值。成功后 `deviceName` 仍优先取服务端响应里的设备名。
连接与会话期间一直占用 DeskService，Moonlight 退出或失败后才允许下一次 `ConnectDevice`。`CancelConnect` 返回后占用要等服务端会话清理完成才释放，期间再次连接会得到 `已有连接正在进行`。

### 错误文案
| 场景 | 文案 |
| --- | --- |
| 发现文件不存在或重试后仍连不上 | 未连接到 DeskLink 后台服务，请确认服务已启动 |
| 没有登录链接 | 还没有登录链接，请先点击登录 Tailscale |
| 已有连接或会话 | 已有连接正在进行 |
| 设备 ID 为空 | 设备 ID 不能为空 |
| 发送文件超过 1000 个 | 单次最多发送 1000 个文件，请分批发送 |
| 发送时没有文件 | 没有可发送的文件 |
| 已有批次传输中 | 正在传输文件，请等待完成或取消后再发送 |
| 对端磁盘空间不足 | 对方磁盘剩余空间不足，已取消发送 |
| 没有注入选择对话框 | 没有可用的文件选择对话框 |
| 连接失败 | 使用 `connector.BuildFailureMessage` 生成的文案，不重复定义 |
| 创建 Moonlight 启动器失败（找不到 Moonlight） | 按 `moonlight-launch-failed` 推送结束事件，文案同连接失败 |
| 导出诊断包时本机服务未运行（发现文件不存在或重试后仍连不上） | 本机服务未运行，无法导出诊断包 |
| 导出诊断包时本机服务返回其他错误 | 导出本机服务诊断包失败: {原因} |
| 导出诊断包时没有可用的保存对话框 | 保存对话框不可用 |
| 解析本机服务返回的 zip 失败 | 解析本机服务诊断包失败: {原因} |
| 目标目录不可写 | 创建诊断包临时文件失败: {原因} |

## 节点状态监视
### 功能描述
实现 Wails v3 服务生命周期：`ServiceStartup` 在应用启动后创建后台循环，`ServiceShutdown` 在应用退出时取消循环并结束进行中的连接，等待进行中的事件推送结束后返回，之后不再推送任何事件。

### 重连规则
| 项 | 值 |
| --- | --- |
| 起始等待 | 1 秒（`watchInitialBackoff`） |
| 增长 | 每次失败翻倍 |
| 上限 | 10 秒（`watchMaxBackoff`） |
| 重置 | 收到消息后回到起始等待 |
| 推送 | 流结束、出错或读不到发现文件时，从可用转为不可用只推送一次 `isAvailable=false`；重连后收到第一条消息推送 `isAvailable=true` |

每次重连前重新读取发现文件，服务重启后令牌变化也能恢复。后台循环内的 panic 会被捕获并记录，不会拖垮进程。

## 被控会话订阅
### 功能描述
包级函数 `StartSessionWatch(service)`（`session_watch.go`）在节点状态监视之外再起一个后台循环，订阅 `LocalService.WatchActiveSession`，返回的函数取消订阅并等待循环退出。服务端订阅时先推送当前状态，之后会话开始、结束、替换时各推送一次。桌面应用的 `main.go` 在创建应用后调用，并用 `app.OnShutdown` 登记返回的停止函数；`ServiceStartup` 不启动该循环，测试与命令行不受影响。

### 推送规则
| 情况 | 行为 |
| --- | --- |
| 收到消息，状态与上次推送的不同（或这是第一条） | 推送事件 `desk:active-session`，再按登记顺序调用 `AddActiveSessionListener` 登记的监听方，各一次 |
| 收到消息，状态与上次推送的相同 | 不推送 |
| 流结束、出错、读不到发现文件（本机服务不可用） | 按无会话处理：上次状态有会话时推送 `{hasActiveSession:false}`，之后按退避重连 |
| 重连后第一条消息 | 与上次推送比较，不同才推送 |
| `ServiceShutdown` | 取消循环，不再推送，也不因退出时的断开推送无会话；剪贴板本地流在取消时被主动关闭，空闲 `Receive` 不会阻塞等待任务结束，见 `clipboard.md` 取消停止 |
| 监听方 panic | 捕获并记录日志，不影响其他监听方与订阅循环 |

重连退避与节点状态监视相同（起始 1 秒、翻倍、上限 10 秒，收到消息后重置），每次重连前重新读取发现文件。Go 侧监听方由 T4 的托盘与提示条使用：`AddActiveSessionListener(listener func(ActiveSessionState))`，回调在订阅 goroutine 中执行，不得长时间阻塞。该方法带函数参数，只供 Go 侧调用，界面不调用。

本地客户端未实现 `ActiveSessionWatcher`（只有测试替身会出现）时记录一条错误并结束循环，不重试。

## 临时码确认请求订阅

DeskService 首次读取本机服务发现文件后启动独立的 `WatchConnectRequests` 订阅。服务端在登记订阅时补发仍待确认的请求，之后推送新的请求、结束事件及连接码状态变化。Go 将请求缓存为带序号的状态，并经 Wails 事件立即通知界面。旧的 WebView `fetch` 流方案已作废。Wails 3.1.0 的 Windows AssetServer 在 `Finish` 时才提交累积响应，持续打开的确认流无法及时递交。

断线时清除缓存的旧请求，重读发现文件，按 1 秒到 10 秒的退避间隔重连。收到消息后重置间隔。启动时重置确认订阅标记。明确退出时取消并等待确认订阅结束，主动关闭流的接收端以解除空闲 `Receive` 的等待。首次明确退出推送一次序号递增的空快照，关闭退出期间仍可见的确认提示并忽略更早的更新。窗口提示的监听方只把工作投递到主线程，由主线程按最新状态处理。

桌面加载时先尝试注册 Wails 事件。注册失败仍尝试读取当前快照，并按 500 毫秒、1 秒和 2 秒退避重试注册。恢复前台始终可以读取快照，并在尚未注册时启动一轮注册。卸载会取消注册、定时重试和前台监听。

允许或拒绝提交期间阻止相同请求重复提交，成功后忽略该请求的重放。答复失败后，桌面补读 Go 快照定位该请求，并调用本机 `VerifyConnectRequest` 核验主机是否仍待答复。只有主机返回待确认且当前 Go 快照仍指向同一有效请求时才恢复弹窗。用户再次点击时重新核验，核验接口失败或超过 2 秒时继续等待前台补读。主机已处理、超时或收到请求结束事件，弹窗保持关闭。后台按请求 ID 只接受一次决定。

## 导出诊断包
### 功能描述
`ExportDiagnostics(ctx)` 取本机服务生成的诊断包，追加桌面端日志，写入用户在系统保存对话框中选择的路径。只保存到本地，不提供任何上传。

### 业务流程
```ascii
ExportDiagnostics
  |
  +-- 没有保存对话框 ---------------> 返回错误 保存对话框不可用
  |
  v
LocalService.ExportDiagnostics (带重试规则)
  +-- 本机服务不可用 ---------------> 返回错误 本机服务未运行，无法导出诊断包
  +-- 其他错误 ---------------------> 返回错误 导出本机服务诊断包失败: ...
  |
  v
打开保存对话框 (默认目录为桌面，默认文件名为 suggested_file_name)
  +-- 用户取消 ---------------------> 返回 isCancelled=true，不写文件
  |
  v
解析 zip -> 写同目录临时文件: 复制本机服务全部条目 + 追加 desktop/ 日志
  +-- 失败 -------------------------> 删除临时文件，返回错误
  |
  v
重命名为用户选择的路径 --------------> 返回 filePath
```
先取诊断包再打开对话框，因为默认文件名来自本机服务返回的 `suggested_file_name`，本机服务不可用时也不必让用户先选路径。

本机服务条目原样复制，其中 `connection-paths.json`（每次连接走 DeskLink 局域网通道还是 tailnet、tailnet 直连还是中继、直连端点的地址族与范围）与 `logs/desk-link/` 里的端口转发诊断日志由本机服务生成，见 `docs/modules/host-service/diagnostics.md` 与 `docs/modules/host-service/connection.md` 的"连接路径"。

### desktop/ 日志规则
| 项 | 规则 |
| --- | --- |
| 日志目录 | `DiagnosticsOptions.DesktopLogDir`，为空时取 `logging.DesktopLogDir(runtime.GOOS, home, LOCALAPPDATA)` |
| 范围 | 目录顶层、修改时间在最近 7 天内的 `desklink.log` 及其轮转备份 `desklink.log.1..3`（`logging.ListRecentLogFiles`，匹配 `*.log` 与 `*.log.<数字>`），条目名为 `desktop/<文件名>` |
| 大小 | 每个文件只取末尾 10 MB，截断点不在文件开头时丢弃第一个换行符之前的不完整行，避免截断点落在凭据字段或 IP 中间而绕过脱敏 |
| 脱敏 | 内容经 `packages/core/redact.RedactText`，邮箱只保留首字符与域名，IP 末段替换为 x，`code`、`password`、`pin`、`token`、`credential`、`secret` 等字段值替换为 `***`；Moonlight 日志请求 URL 中的配对参数（`salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret`）与 `rikey` 值替换为 `***` |
| 读取失败 | 单个文件读取失败或目录无法读取不让导出失败，原因写入 `desktop/errors.txt`；写入压缩包本身失败才返回错误 |

### 桌面端日志目录
| 系统 | 目录 |
| --- | --- |
| macOS | `~/Library/Logs/DeskLink` |
| Windows | `%LOCALAPPDATA%\DeskLink\logs`，环境变量为空时报错 |
| 其他 | `$XDG_CACHE_HOME/DeskLink/logs`，未设置或非绝对路径时为 `~/.cache/DeskLink/logs` |

`cmd/desklink/main.go` 用同一个目录调用 `logging.OpenLogger`，写入按大小轮转的 `desklink.log`（备份 `desklink.log.1..3`），桌面日志同时写 stderr 与该文件，文件打不开时只写 stderr。

## 剪贴板与文件传输
`Options.ClipboardAccess` 非空时，`ServiceStartup` 在后台运行剪贴板 Agent（见 `clipboard.md`）；为空表示不支持，`GetClipboardState` 返回全 false。Agent 每次重连本地流前重新读取发现文件。文件发送的预检复用 `callWithRetry`，上传流使用缓存客户端（见 `file-transfer.md`）。

`Clients.Transfer` 是 `LocalTransferService` 客户端，默认实现使用共享的明文 HTTP/2 客户端（`localapi.NewH2CHTTPClient`）；为空时传输相关调用返回 `本机服务未提供文件传输接口`。

启动时节点状态流收到第一条消息（服务可用）后，若接收目录为空，先创建再设置默认的 系统下载文件夹下 `DeskLink`（两个系统都取主目录下 `Downloads`）。Moonlight 退出或会话结束时，`runConnect` 在推送 `desk:session-ended` 之前中断进行中的传输，结束文案 `会话已结束，传输中断`。`ServiceShutdown` 取消进行中的传输并等待其退出。

## 登录链接处理
节点状态监视收到每条非空 authUrl 时都记录为最近链接。`StartLogin` 在调用 Login 之前先置位，所以 Login 返回前或返回后收到的第一个非空 authUrl 都会触发一次浏览器打开；Login 失败时撤销置位。打开浏览器失败只记录日志，界面仍能通过 `OpenLoginPage` 重试。

## 可注入依赖
`Options` 中的事件推送器、浏览器、发现文件读取、客户端创建、Moonlight 启动器、画质服务（`Quality`）、重连等待、日志、系统名、剪贴板读写、剪贴板时钟、文件选择对话框与用户主目录获取都可注入。`LocalClient`、`NodeStateStream` 与 `TransferClient` 是窄接口，测试用假实现，不依赖真实 Wails 运行时与真实服务。

诊断导出与会话订阅新增的注入项不进 `Options`，经包级函数配置（状态按服务实例保存在包内登记表中）：
| 入口 | 说明 |
| --- | --- |
| `ConfigureDiagnostics(service, DiagnosticsOptions)` | 设置 `SaveDialog`（`SaveFileDialog`，打开系统保存对话框，取消返回空串，桌面应用由 `appBridge` 实现，为空时 `ExportDiagnostics` 返回错误）与 `DesktopLogDir`（为空时取 `logging.DesktopLogDir(runtime.GOOS, home, LOCALAPPDATA)`） |
| `StartSessionWatch(service)` | 开始订阅被控会话，返回停止函数 |

`WatchActiveSession` 与 `ExportDiagnostics` 不并入 `LocalClient`，而是单独的可选接口 `ActiveSessionWatcher`、`DiagnosticsExporter`，运行时对 `Clients.Local` 做类型断言；真实适配器 `localAdapter` 两者都实现。取舍见 `docs/decisions.md` 第 54 条。

## 异常与边界
| 情况 | 行为 |
| --- | --- |
| 连接途中调用 `ServiceShutdown` | 取消连接并清理服务端会话，不推送结束事件 |
| 连接成功瞬间被取消 | 立即终止刚启动的 Moonlight，只推送 `cancelled` |
| `CancelConnect` 重复调用 | 只推送一次 `cancelled` |
| 会话进行中调用 `CancelConnect` | 返回 nil，不影响会话，结束会话用 `EndConnection` |
| 导出诊断包时用户取消保存对话框 | 返回 `isCancelled=true`，不写文件，不留临时文件 |
| 导出诊断包时目标文件已存在 | 对话框已让用户确认覆盖，重命名替换，失败时旧文件保持不变 |

## 测试
用例见 `test_cases/desktop/unit/desk_service_test_cases.md` 与 `test_cases/desktop/unit/diagnostics_export_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/deskservice/`。

## 前端对接
真实适配器为 `apps/desktop/frontend/src/services/modules/desk.ts`，状态与动作见 `docs/modules/desktop/overview.md` 的界面数据源一节，用例见 `test_cases/desktop/unit/desk_data_test_cases.md`。数据流总图见 `docs/diagrams/desktop-wiring.drawio`。

## 前端快照字段来源
`apps/desktop/frontend/src/services/index.ts` 的 `loadDeskSnapshot` 在 Wails 环境内先构造空快照，再合并 `loadRealSnapshot` 的真实字段，不再展开模拟快照；浏览器预览（非 Wails）直接返回 `mockDeskDataSource.loadSnapshot()`。

| 字段 | Wails 环境取值 |
| --- | --- |
| account、localMachine.name、os、tailnetIp、devices | 真实：`GetLocalStatus` 与 `ListPeerLinks` |
| localMachine.lanIp、certificateFingerprint | 空字符串，随后由连接码状态读取写入 |
| localMachine.connectCode、hasFixedPassword | 空字符串与 false，随后由连接码状态读取写入 |
| connectionRecords、transfers、incomingFileNames、releaseNotes、installTasks、uninstallTasks | 空数组 |
| controller | displayText 为空、1080p、60 Hz、无 HDR、decoderCodecs 为空 |
| streamStats | null，后台暂无串流统计 |

后台服务晚于桌面应用就绪时，启动时的连接码状态读取会失败。`refreshLocalStatus` 读取本机状态成功且连接码仍为空时补读一次连接码状态，本机状态轮询每 2 秒执行，服务就绪后本机卡片自动显示连接码与局域网 IP。

读取真实字段失败时账号、本机与设备保持空值，其余字段取值不变。用例见 `test_cases/desktop/regression/real_env_no_mock_data_test_cases.md`。
