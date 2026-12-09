# 连接码与固定密码（connectcode）
> 模块职责：被控端维护 6 位临时连接码与固定密码，校验控制端提交的凭据，执行输错锁定与本机确认，并向桌面界面提供设置接口
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service（`internal/connectcode`、`internal/localservice`），界面侧在 apps/desktop（`internal/localproxy`、`frontend/src/services/modules/local.ts`）
> 关联表：无，固定密码哈希与确认开关保存在数据目录的 `connect-code.json`
> 关联服务：实现 `remoteapi.CredentialVerifier`（见 docs/modules/proto/remote-api.md 的 RequestSession），本地接口见 docs/modules/proto/local-api.md，代为配对复用 `SubmitPairingPin`（见 pairing.md）
> 需求来源：docs/prd.md 3.5 未登录时的连接码连接（被控端部分）

## 总览
```ascii
控制端                    被控端 desk-link                              被控端界面
+--------+  RequestSession  +---------------------+  WatchConnectRequests  +--------+
| 控制端 | ---------------> | remoteapi           | ---------------------> | 确认   |
+--------+  method+凭据     |   |                 | <--------------------- | 弹窗   |
    |                       |   v                 |  RespondConnectRequest +--------+
    |                       | connectcode.Manager |
    |  SubmitPairingPin     |   |  临时码/密码    |  GetConnectCodeInfo 等  +--------+
    +---------------------> |   |  锁定/确认      | <--------------------- | 页面   |
      会话令牌              +---------------------+                        +--------+
```

- 控制端用临时码或固定密码调用 `RequestSession`（`auth_method` 为 TEMPORARY_CODE 或 FIXED_PASSWORD），通过校验后签发会话令牌，之后用令牌调用 `SubmitPairingPin`，由被控端代为向本机 Sunshine 提交 PIN，控制端不再需要在被控端输入 PIN。
- 界面经桌面应用的 `/api/local` 代理访问 LocalService，访问令牌只留在 Go 进程内。数据源入口 `services/index.ts` 导出独立的 `connectCodeDataSource`：Wails 窗口内用本机服务实现，浏览器开发模式使用模拟数据；读取失败时界面清空连接码与局域网 IP。

## 校验凭据
### 功能描述
`Manager.VerifyCredential(ctx, method, credential, remoteAddr, checkConnectable)` 依次检查暂停状态与来源锁定、核验凭据；凭据匹配后先调用 `checkConnectable` 预检被控开关与会话占用，再让临时码在开启本机确认时等待设备主人响应。会话建立成功后，调用方再调用 `Manager.CompleteConnection(method)` 更换临时码。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| method | AuthMethod | 是 | 仅 TEMPORARY_CODE 与 FIXED_PASSWORD 有效 | 其他取值按凭据错误处理 |
| credential | string | 是 | 临时码为 6 位数字；固定密码按 argon2id 核验 | 临时码用常量时间比较 |
| remoteAddr | string | 是 | host:port，取主机部分作为来源 | 锁定按来源主机统计，不含端口 |
| checkConnectable | func() error | 否 | 凭据匹配后、本机确认前调用 | 返回的错误原样返回，不计入输错也不弹确认；remoteapi 在此检查"允许被远程控制"与会话占用 |

### 返回
成功返回 nil。失败错误经 `remoteapi` 映射为 Connect 错误码：

| 场景 | 错误类别 | Connect 错误码 | 文案 |
| --- | --- | --- | --- |
| 码或密码错误 | ErrCredentialRejected | Unauthenticated | 连接码或密码不正确，还可以再试 {n} 次 |
| 来源被锁定 | ErrCredentialLocked | ResourceExhausted | 尝试次数过多，请 {m} 分钟后再试 |
| 全局暂停 | ErrCredentialLocked | ResourceExhausted | 对方已暂停连接码连接，请让对方在电脑上恢复后再试 |
| 本机未开启被控 | 预检错误 | FailedPrecondition | 对方没有开启允许被远程控制 |
| 对方正在被其他设备控制 | 预检错误 | Aborted | 对方正在被 {name} 控制 |
| 本机拒绝 | ErrConnectDenied | PermissionDenied | 对方拒绝了连接请求 |
| 本机超时 | ErrConnectTimeout | DeadlineExceeded | 对方没有响应，请让对方点击'允许' |

### 业务流程
```ascii
+----------+     +----------+     +----------+     +----------+     +----------+
| 暂停或   | --> | 核验码   | --> | 预检可   | --> | 临时码且 | --> | 打开会话 |
| 来源锁定 |     | 或密码   |     | 否连接   |     | 需确认   |     | 并换码   |
+----------+     +----------+     +----------+     +----------+     +----------+
     |                |                |                |
     v 返回锁定       v 记录输错       v 返回预检错误   v 等待允许 / 拒绝 / 30 秒超时
```

规则：
- 临时码为密码学随机的 6 位数字，不随时间过期；应用启动、手动刷新、临时码连接的会话建立成功后（`CompleteConnection`）、全局暂停时刷新。预检失败、本机拒绝、确认超时、会话打开失败都不更换临时码。
- 固定密码 8 到 64 个字符，至少包含字母与数字；以 argon2id（内存 19 MiB、2 次迭代、1 线程、16 字节盐）保存为 PHC 串，文件权限 0600。修改或清除不影响已建立的会话。
- 本机确认默认开启，可在设置中关闭；只对临时码生效，固定密码连接不弹确认。同一时刻只处理一个确认请求，其余请求直接返回"对方正在处理另一个连接请求，请稍后再试"。确认超时默认 30 秒，按拒绝处理，拒绝与超时不计入输错，也不刷新临时码。
- 同一来源连续输错 5 次锁定 5 分钟，输对后清零该来源的连续次数；核验前先预占名额，已输错次数加核验中的次数达到 5 时直接按锁定处理，所以并发输错也最多核验 5 次；固定密码的 argon2id 核验同时最多 2 个，限制内存占用；全局 1 小时内累计输错 20 次，暂停全部连接码连接并自动刷新临时码，直到设备主人调用 `ResumeConnectCode`。已处于锁定或暂停时的请求不再计入输错。
- 设置文件损坏时服务启动失败，不静默清除固定密码；保存失败时内存保持原值。
- 本机断开会话后刷新临时码：`LocalService.EndActiveSession` 成功后调用 `RefreshCode`，桌面 Go 侧从 `WatchConnectRequests` 收到 `is_state_changed` 并通知界面重读状态。没有会话时返回 `NotFound`。

## 允许局域网连接码连接
### 功能描述
设置 被控 的"允许局域网连接码连接"开关，默认允许。`storedSettings` 新增字段 `is_lan_connect_disabled`（取反保存，旧文件没有该字段时按允许处理，保存时不丢失固定密码与确认开关）。`Manager.SetLANConnectAllowed(isAllowed)` 保存后，`LocalService.SetLANConnectAllowed` 调用 `hostStream.HandleLANConnectChanged` 重新判定局域网接口与局域网转发。

### 入参与返回
| 接口 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| `SetLANConnectAllowed` | is_allowed | 空 | 保存失败返回 `Internal`，设置保持原值 |
| `GetConnectCodeInfo` | 无 | 新增 `is_lan_connect_allowed` | 默认 true |

### 判定规则
局域网接口监听与局域网转发共用同一规则（`hostStream.isLANForwardingEnabled` 与 `shouldForwardOnLAN`）：被控开关开启，并且（tailnet 要求登录，或 `Options.IsLANForwardingEnabled` 与用户设置都为允许）。所以关闭设置后，已登录 tailnet 的电脑不再监听局域网接口与局域网转发；未登录 tailnet 时没有其他连接途径，仍按 PRD 3.5 保持监听。重启后从 `connect-code.json` 读取设置，局域网接口按设置启动。

## 本机确认事件
`WatchRequests(ctx)` 先推送等待中的请求，再推送新请求与结束事件（`IsResolved` 为 true）；临时码更换、全局暂停、恢复连接时推送 `IsStateChanged` 为 true 的事件（其余字段为空），界面据此重新读取 `GetConnectCodeInfo`；订阅者通道已满时丢弃事件，不阻塞校验。`RespondRequest(id, isAllowed)` 在请求不存在、已答复或已过期时返回 `ErrUnknownRequest`，重复响应不会阻塞。

`IsRequestPending(id)` 与 `RespondRequest(id, isAllowed)` 在同一管理器锁下检查当前请求编号、答复标记和截止时间。`VerifyConnectRequest` 通过这项只读核验确认请求是否仍可答复，即使流中的结束事件还未送达，已经答复的请求也会返回 `false`。

## 控制端直连与局域网监听
未登录 tailnet 的双方也能用连接码连接，链路如下：

```ascii
控制端界面             控制端 desk-link             被控端 desk-link
+------------+  ConnectByCode  +----------------+  RequestSession  +-----------------+
| 连接码页面 | --------------> | ConnectDevice  | ---------------> | 局域网接口      |
+------------+  IP+码/密码     | (peer_address) |  IP:47980        | 0.0.0.0:47980   |
                               +----------------+                  +-----------------+
                                      |  回环转发(本机网络栈)            |
                                      v                                  v
                               Moonlight 连 127.0.0.1 ------> 0.0.0.0 标准端口 -> Sunshine
```

- 被控端 `LANRemoteAPIAddress`（默认 `:47980`）上提供接口，不依赖 tailnet 登录；监听条件与局域网转发一致（被控开关开启，并且 tailnet 要求登录或 `IsLANForwardingEnabled` 为 true），由 `hostStream.reconcileForwarding` 在开关变化与 tailnet 状态变化时重新判定，条件不满足时关闭监听。局域网处理器使用独立的账号核验器，来源一律判定为非同账号（WhoIs 只按来源 IP 查找，局域网上的来源 IP 可被伪造），所以 `SAME_ACCOUNT` 认证方式、设备信息读取（无令牌）与唤醒接口都被拒绝，只有 `RequestSession` 的临时码与固定密码校验和会话令牌能通过鉴权。监听失败只记录告警，不影响 tailnet 接口。局域网接口只提供 TLS 1.3（自签名 ECDSA 证书，保存在数据目录 `lan-api-cert.pem`，权限 0600），不接受明文 HTTP，所以临时码、固定密码与会话令牌不会在网络上明文出现；证书无法准备时不提供局域网接口。控制端对非 tailnet 地址一律走 HTTPS，第一次握手记录对端证书的 SHA-256 指纹，本次运行内同一 IP 的指纹变化时拒绝连接且不发送凭据；tailnet 地址仍走明文 HTTP（WireGuard 已加密）。取舍见 docs/decisions.md 第 27 条。
- 被控端 Sunshine 启动后，在本机全部网卡上把 Sunshine 标准端口（47984、47989、48010、47998、47999、48000）转发到实际端口，不依赖 tailnet 地址。启动条件按 PRD 3.5 与 3.7：被控开关开启，并且 tailnet 要求登录（未登录）或 `IsLANForwardingEnabled`（对应设置"允许局域网连接码连接"，默认开启）为 true；被控开关关闭时立即关闭转发，tailnet 转发也一并关闭，开关重新开启后恢复。标准端口被用户自己的 Sunshine 占用时转发启动失败，记录告警，连接码直连不可用。
- 经临时码或固定密码建立的会话（`Session.IsPairingRevocable`）结束时，被控端取消该会话新增的 Sunshine 配对，所以连过一次的控制端在会话正常结束后不能绕过 `RequestSession` 直接用 Moonlight 连接局域网地址；这类会话里的 `SubmitPairingPin` 一律以会话的 `ClientName` 作为 Sunshine 配对名，忽略请求里的 `client_name`；`daemon` 的 `sessionPairingTracker` 在会话首次提交 PIN 前记录 Sunshine 已有的配对 UUID，提交成功后与会话结束时各对比一次列表，只取消基线之外新增且名称等于会话 `ClientName` 的 UUID，不按名称取消，因此与会话客户端同名的已配对同账号设备不受影响；提交 PIN 前读取列表失败时该会话不取消任何配对并记录告警；同一设备重连替换旧会话时 `Manager` 调用替换处理函数，旧会话是连接码或固定密码会话则把它新增的配对编号并入新会话，由新会话结束时一并取消，旧会话是同账号会话则只清理记录；连接码与固定密码会话提交 PIN 新增的配对 UUID 同时写入数据目录的 `revocable-pairings.json`（权限 0600，临时文件加改名原子写入，同账号会话的配对不写入），会话结束取消成功后删除对应记录，取消失败的记录保留；服务启动并且 Sunshine 就绪后、对外提供服务前，只按记录里的 UUID 取消仍存在的配对（Sunshine 里已不存在的记录直接删除，取消失败的保留到下次重试），服务正常退出时先结束进行中的会话并取消它新增的配对，再清扫一次记录，所以服务崩溃、系统重启或取消失败遗留的连接码配对会在下次启动时取消；记录文件损坏时记录错误日志、把文件改名为 `.corrupt` 保留并从空记录开始，不取消任何配对（不按名称、不取消全部），同账号设备的配对因此不受影响，代价是该次遗留的配对需要人工清理；启动时不取消记录之外的已有配对，控制端的已配对标记持久化在本地，清理会让同账号设备此后每次连接被 Sunshine 拒绝；同账号会话结束保留配对，仍遵循 PRD 3.4 的已配对设备直连。控制端 `connectByAddress` 每次直连前清除设备记录里的已配对标记，响应 `is_paired=false` 并带 PIN，桌面端据此重新配对。
- 控制端 `ConnectionService.ConnectDevice` 的 `peer_address` 直连流程见 `docs/modules/proto/connection-api.md`；桌面端 `DeskService.ConnectByCode(address, method, credential)` 异步执行，进度与结果复用 `desk:connect-progress`、`desk:connect-finished` 事件，设备 ID 为对方 IP。
- 控制端连接码页面调用真实接口：提交后进入连接中，收到 `desk:connect-finished` 成功时 700 毫秒后进入 `/stream/<对方 IP>`，失败时显示被控端返回的文案；串流页的设备取自 `codePeerState`，不依赖设备列表。
- 前端模拟模式下，凭据为 `000000` 时在验证身份步骤失败，其余成功，便于浏览器预览。

## 界面
| 位置 | 行为 |
| --- | --- |
| 首页本机卡片 | 显示局域网 IP（双栈网络下优先私网 IPv4，排除 Tailscale 地址，复制的也是这个地址）、临时码、刷新按钮（局域网接口证书指纹不再显示，2026-12-10 起）；固定密码弹窗保存或清除，失败原因显示在密码框下；连接码被暂停时显示"恢复连接" |
| 设置 被控 | "临时连接码连接需要本机确认"开关；固定密码已设置时可清除 |
| 连接码页 | 输入对方 IPv4 或 IPv6 地址（格式错误提示"请输入正确的 IP 地址"）与 6 位临时码或固定密码，提交调用 `connectByCode`；失败显示被控端文案，成功进入串流页；首次连接某个 IP 自动信任对方证书；对方证书与上次不同时暂停并警告"对方电脑的证书与上次连接时不同"，用户点"仍然连接"才带着新指纹重发，点"取消"放弃；5 次输错、锁定、被拒绝与确认超时的文案都来自被控端 |
| 窗口外壳 | 经桌面 Go 侧的 `desk:connect-requests` 事件接收当前确认请求或连接码状态变化。`ConnectRequestDialog` 显示来源与剩余时间，可选择允许或拒绝。启动和恢复前台时查询当前请求。订阅断线时清除旧弹窗，Go 侧按 1 秒起、最长 10 秒的退避间隔重连，由后台补推仍待确认的请求 |

## 异常与错误码
见"校验凭据"的返回表；本地接口错误见 docs/modules/proto/local-api.md。

## 已知边界
1. 局域网接口与 Sunshine 转发监听在本机全部网卡上，没有按网卡或网段限制；局域网接口（47980）与 Sunshine 转发端口都随被控开关与登录状态起停；路由器或公司网络后面的电脑只能被同一局域网或有公网 IP 的控制端连到，其余情况需要双方登录同一 Tailscale 账号。
2. 本机页只显示局域网 IP，不显示 tailnet IP 以外的公网 IP 检测结果；公网 IP 需要访问外部服务，需产品确认是否允许后再做。
3. 局域网接口的证书是自签名的，采用首次使用信任：控制端首次连接某个 IP 时先完成 TLS 握手，记下对端证书指纹后用该指纹重新握手再发出凭据；指纹按 IP 持久化，之后证书变化时握手失败、凭据不发出，由用户确认是否信任新证书。首次连接无法防范同一时刻的局域网中间人，取舍见 docs/decisions.md 第 59 条（2026-12-10 起，原先首次连接需用户带外核对指纹的做法作废）。是否进一步限制固定密码只能经 tailnet 使用，待项目负责人确认（见 docs/decisions.md 第 27 条）。
4. 全局暂停与来源锁定只保存在内存，服务重启后清零；固定密码与确认开关持久化。

## 测试
测试代码在 `apps/host-service/internal/connectcode/`（`manager_test.go`、`remote_flow_test.go`）、`apps/host-service/internal/localservice/connect_code_test.go`、`apps/desktop/internal/localproxy/proxy_test.go`、`apps/host-service/internal/connection/direct_test.go`、`apps/host-service/internal/daemon/lanapi_test.go`、`apps/host-service/internal/daemon/lancert_test.go`、`apps/host-service/internal/connection/remote_client_tls_test.go`、`apps/host-service/internal/connection/direct_fingerprint_test.go`、`apps/host-service/internal/daemon/hoststream_policy_test.go`、`apps/desktop/internal/connector/connector_test.go`、`apps/desktop/internal/deskservice/connect_test.go`、`packages/core/ports/host_forward_test.go`、`apps/desktop/frontend/tests/`（`services/local.test.ts`、`services/desk.test.ts`、`store/connectCode.test.ts`、`store/connectByCode.test.ts`、`views/connectCode.test.ts`），用例清单见 `test_cases/host-service/unit/connect_code_test_cases.md`。
