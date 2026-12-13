# 设备 ID、临时验证码与固定密码（connectcode）
> 模块职责：被控端生成并保存 9 位设备 ID，维护 8 位临时验证码、固定密码与验证方式，用挑战-响应在本机校验控制端提交的凭据，执行输错锁定与本机确认，并向桌面界面提供设置接口；控制端按设备 ID 查找对端并在本机派生校验值
> 负责人：Claude Opus 5.5
> 所属应用：apps/host-service（`internal/connectcode`、`internal/discovery`、`internal/localservice`、`internal/connection`），界面侧在 apps/desktop（`internal/localproxy`、`internal/connector`、`frontend/src/services/modules/local.ts`）
> 关联表：无，设备 ID 保存在数据目录的 `device-id.json`，固定密码哈希、验证方式与确认开关保存在 `connect-code.json`
> 关联服务：实现 `remoteapi.CredentialVerifier`（见 docs/modules/proto/remote-api.md 的 GetDeviceIdentity、CreateAuthChallenge 与 RequestSession），本地接口见 docs/modules/proto/local-api.md，控制端接口见 docs/modules/proto/connection-api.md，代为配对复用 `SubmitPairingPin`（见 pairing.md）
> 需求来源：docs/prd.md 3.5 未登录时的设备 ID 连接（2026-12-12 需求变更：6 位临时连接码改为"设备 ID + 验证码"，对齐网易 UU 远程）

## 总览
```ascii
控制端界面        控制端 desk-link                           被控端 desk-link                   被控端界面
+--------+  设备ID+输入  +---------------+  ① 查找设备 ID   +---------------------+  确认弹窗  +--------+
| 设备 ID| ------------> | connection    | ---------------> | discovery 应答      |            | 本机   |
| 页面   |              |  DeviceResolver|  UDP 47980 广播  | GetDeviceIdentity   |            | 卡片   |
+--------+              |  (局域网/      |  或 tailnet 查询 +---------------------+            +--------+
                        |   tailnet)     |  ② CreateAuthChallenge                 ^                 |
                        |               | ---------------> | remoteapi           |  Watch...       | GetConnectCodeInfo
                        |  本机派生校验值 | <--------------- |   |                 | ------------> | SetVerificationMode
                        |  HMAC-SHA256   |  盐 + 质询值      |   v                 |                 | RefreshConnectCode
                        |               |  ③ RequestSession | connectcode.Manager | <---------------+
                        |               | ---------------> |  验证码/密码/锁定    |
                        +---------------+  只有校验值      +---------------------+
```

- 设备 ID 只用于找到对方，不是凭据；验证码与固定密码只在被控端本机核验，任何服务器都不保存、不转发、不校验它们，控制端发给被控端的只有 HMAC 校验值。
- 控制端与被控端之间的接口只走加密通道：tailnet 路径是 WireGuard，局域网路径是 TLS 1.3 并按证书指纹固定（见"威胁模型"）。
- 界面经桌面应用的 `/api/local` 代理访问 LocalService，访问令牌只留在 Go 进程内。数据源入口 `services/index.ts` 导出 `connectCodeDataSource`：Wails 窗口内用本机服务实现，浏览器开发模式使用模拟数据；读取失败时界面清空设备 ID、验证码与局域网 IP。

## 设备 ID
### 功能描述
`LoadOrCreateDeviceCode(path)` 在服务首次启动时用 `crypto/rand` 生成 9 位数字设备 ID（首位 1 到 9，其余 0 到 9，各位均匀），写入数据目录的 `device-id.json`（`{"device_code":"541995352"}`，权限 0600，临时文件加改名原子写入）；之后每次启动读取同一个值。界面按 3-3-3 分组显示（`541 995 352`）。代码里统一叫 `DeviceCode`，与 Tailscale StableNodeID 的 `DeviceID` 区分。

### 保存与清除范围
| 场景 | 设备 ID | 依据 |
| --- | --- | --- |
| Windows 覆盖安装、升级 | 保留 | 数据目录 `C:\ProgramData\DeskLink` 在覆盖安装中不清空（docs/modules/installer/setup.md 步骤 5 `create-data-dir`） |
| Windows 卸载，勾选"保留我的数据" | 保留 | `KeepData=true` 跳过 `remove-data`（docs/modules/installer/teardown.md 步骤 9） |
| Windows 卸载，不勾选（默认） | 删除，重新安装后重新生成 | `remove-data` 删除整个 DataDir |
| macOS 应用更新 | 保留 | 更新不触发清理（PRD 3.1 macOS 卸载第 8 条） |
| macOS 删除应用 | 删除，重新安装后重新生成 | 清理删除 `/Library/Application Support/DeskLink`（`cleanup` 的 `remove-data` 步骤），macOS 没有保留数据的选项 |

文件内容损坏或不是 9 位数字时，把原文件改名为 `device-id.json.corrupt` 保留，记录错误日志并重新生成；写入失败时服务启动失败，不使用只在内存里的设备 ID，避免每次启动变化。

## 临时验证码
### 功能描述
- 8 位，字符集为大写字母与数字去掉易混淆的 `0 O 1 I L`，共 31 个字符（`23456789ABCDEFGHJKMNPQRSTUVWXYZ`）；用 `crypto/rand` 逐字节拒绝采样（只接受小于 248 的字节，再对 31 取余），每个字符均匀分布，没有模偏差，熵约 39.6 位。
- 只保存在内存。刷新时机：服务启动、手动刷新、每次远控会话结束（任何认证方式的会话结束，由会话结束处理函数调用 `RefreshCode`）、同一来源连续输错 5 次或累计输错 10 次被锁定时、全局暂停时。连接成功本身不刷新，会话进行中对方看到的验证码保持不变。
- 刷新时把旧码的摘要放进"已失效验证码"列表，最多保留最近 3 个、各保留 10 分钟，用于区分"验证码已过期"与"验证码错误"，见"校验凭据"。
- 界面默认明文显示，点眼睛图标切换显示与隐藏（只影响界面，不影响接口返回）。

## 验证方式
| 取值 | 界面文案 | 接受的凭据 | 本机确认 |
| --- | --- | --- | --- |
| `VERIFICATION_MODE_TEMPORARY_CODE`（默认） | 仅使用临时验证码 | 临时验证码 | 开启"需要本机确认"时弹出 |
| `VERIFICATION_MODE_FIXED_PASSWORD` | 仅使用固定密码 | 固定密码 | 不弹 |
| `VERIFICATION_MODE_ANY` | 临时验证码和固定密码均可 | 两者任一 | 用临时验证码时弹出，用固定密码时不弹 |

- 没有固定密码时只能设为仅使用临时验证码，`SetVerificationMode` 对另外两个取值返回 `FailedPrecondition`（"请先设置固定密码"）；清除固定密码时验证方式自动改回仅使用临时验证码，一并保存。
- 设置首次固定密码时，如果当前是仅使用临时验证码，验证方式保持不变，由设备主人另外选择。
- "复制并分享"文案：`DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT`；验证方式为仅使用固定密码时只含设备 ID：`DeskLink 设备 ID：541 995 352`。

## 固定密码
8 到 64 个字符，至少包含字母与数字；以 argon2id（内存 19 MiB、2 次迭代、1 线程、16 字节盐、32 字节输出）保存为 PHC 串，文件权限 0600。修改或清除不影响已建立的会话。被控端只保存哈希，挑战-响应以哈希输出作为密钥材料，核验时不需要明文密码（见"挑战-响应协议"）。

## 挑战-响应协议
### 消息与字段
| 步骤 | 接口 | 方向 | 字段 |
| --- | --- | --- | --- |
| 1 | `SessionService.CreateAuthChallenge` | 控制端到被控端 | 请求：`client_id`、`auth_protocol_version=2`；响应：`challenge_id`（16 字节随机，十六进制）、`nonce`（32 字节）、`challenge_salt`（16 字节）、`host_device_code`、`verification_mode`、`password_kdf`（argon2id 的盐、`memory_kib`、`iterations`、`parallelism`、`key_length`，不允许固定密码或没有固定密码时为空）、`auth_protocol_version=2`、`expires_in_seconds=60` |
| 2 | 控制端本机 | 无网络 | 按下面的算法计算 `code_proof` 与 `password_proof` |
| 3 | `SessionService.RequestSession` | 控制端到被控端 | `auth_method=AUTH_METHOD_CHALLENGE_RESPONSE`、`client_id`、`client_name`、`challenge_id`、`code_proof`、`password_proof`，不含验证码与密码 |

### 算法
```text
lp(x)            = 4 字节大端长度 || x
transcript(m)    = "desklink-auth-v2" || lp(challenge_id) || lp(nonce) || lp(host_device_code)
                   || lp(client_id) || lp(m) || lp(channel_binding)
m                = "temporary-code" 或 "fixed-password"
channel_binding  = 局域网路径：控制端校验通过的被控端 TLS 证书 SHA-256 指纹（大写十六进制）；tailnet 路径：空串

验证码：  code_digest = SHA-256("desklink-verify-code-v2" || 0x00 || 规范化验证码)
          code_key    = HMAC-SHA256(key = code_digest, msg = challenge_salt)
          code_proof  = HMAC-SHA256(key = code_key, msg = transcript("temporary-code"))

固定密码：password_hash = argon2id(密码, password_kdf.salt, iterations, memory_kib, parallelism, key_length)
          password_key  = HMAC-SHA256(key = password_hash, msg = challenge_salt)
          password_proof= HMAC-SHA256(key = password_key, msg = transcript("fixed-password"))
```

- 规范化验证码：去掉空格与连字符后转大写，结果必须是字符集内的 8 个字符，否则不计算 `code_proof`。
- 控制端按 `verification_mode` 决定计算哪个校验值：仅临时验证码只算 `code_proof`；仅固定密码只算 `password_proof`；均可时输入符合验证码格式则两个都算，否则只算 `password_proof`。两个都算不出时不发 `RequestSession`，直接提示"验证码是 8 位字母和数字，请核对后重新输入"。
- 控制端只接受 `memory_kib` 在 19456 到 65536、`iterations` 在 2 到 4、`parallelism` 在 1 到 4、`key_length` 为 32、盐长 16 到 64 字节的参数，超出范围按版本不兼容处理，防止伪装的被控端把参数调低以便离线猜测，或调高耗尽控制端内存。
- 被控端核验：用内存里的当前验证码摘要、保存的 argon2id 哈希输出按同一算法计算期望值，`hmac.Equal` 常量时间比较；`channel_binding` 取请求到达的入口，局域网入口为本机局域网证书指纹，tailnet 入口为空串。

### 质询规则
- 质询只能使用一次：`RequestSession` 无论成败都先删除它；60 秒过期；必须来自创建它的同一来源主机与同一 `client_id`；不存在、过期、已使用或来源不符时返回 `Unauthenticated`（"验证已失效，请重新连接"），不计入输错。
- 每个来源最多同时持有 4 个未使用的质询，全部来源合计最多 64 个，超出时返回 `ResourceExhausted`（"对方正忙，请稍后再试"）；被锁定或暂停的来源不能创建质询，直接返回锁定文案。
- 被控开关关闭时 `CreateAuthChallenge` 返回 `FailedPrecondition`（"对方没有开启允许被远程控制"）。

## 校验凭据
### 功能描述
`Manager.VerifyCredential(ctx, request, checkConnectable)` 依次检查暂停状态与来源锁定、取出并删除质询、按验证方式核验校验值；匹配后先调用 `checkConnectable` 预检被控开关与会话占用，再在用临时验证码且开启本机确认时等待设备主人响应。返回实际匹配的认证方式（临时验证码或固定密码），供连接记录使用。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| request.ChallengeID | string | 是 | 本来源未使用且未过期的质询 | 不符时返回"验证已失效" |
| request.ClientID | string | 是 | 与创建质询时一致 | |
| request.CodeProof / PasswordProof | []byte | 至少一个 | 32 字节 | 验证方式不允许的校验值忽略 |
| request.RemoteAddr | string | 是 | host:port，取主机部分作为来源 | 锁定按来源主机统计，不含端口 |
| request.ChannelBinding | string | 否 | 局域网入口的证书指纹，tailnet 入口为空 | 由处理器按入口注入，不取自请求体 |
| checkConnectable | func() error | 否 | 凭据匹配后、本机确认前调用 | 返回的错误原样返回，不计入输错也不弹确认 |

### 返回
成功返回匹配的认证方式。失败错误经 `remoteapi` 映射为 Connect 错误码：

| 场景 | 错误类别 | Connect 错误码 | 文案 |
| --- | --- | --- | --- |
| 验证码错误（仅临时验证码） | ErrCredentialRejected | Unauthenticated | 验证码错误，还可以再试 {n} 次 |
| 固定密码错误（仅固定密码） | ErrCredentialRejected | Unauthenticated | 固定密码错误，还可以再试 {n} 次 |
| 均可时都不匹配 | ErrCredentialRejected | Unauthenticated | 验证码或固定密码错误，还可以再试 {n} 次 |
| 校验值与 10 分钟内刷新掉的旧验证码匹配 | ErrCredentialRejected | Unauthenticated | 验证码已过期，请向对方索取新的验证码 |
| 质询不存在、过期、已使用或来源不符 | ErrCredentialRejected | Unauthenticated | 验证已失效，请重新连接 |
| 来源被锁定 | ErrCredentialLocked | ResourceExhausted | 尝试次数过多，请 {m} 分钟后再试 |
| 全局暂停 | ErrCredentialLocked | ResourceExhausted | 对方已暂停验证码连接，请让对方在电脑上恢复后再试 |
| 旧版控制端提交明文临时码或固定密码 | 无 | PermissionDenied | 双方 DeskLink 版本不兼容，请把本机 DeskLink 升级到最新版本后再连接 |
| 本机未开启被控 | 预检错误 | FailedPrecondition | 对方没有开启允许被远程控制 |
| 对方正在被其他设备控制 | 预检错误 | Aborted | 对方正在被 {name} 控制 |
| 本机拒绝 | ErrConnectDenied | PermissionDenied | 对方拒绝了连接请求 |
| 本机超时 | ErrConnectTimeout | DeadlineExceeded | 对方没有响应，请让对方点击'允许' |

### 业务流程
```ascii
+----------+     +----------+     +----------+     +----------+     +----------+     +----------+
| 暂停或   | --> | 取出并   | --> | 按验证方 | --> | 预检可   | --> | 临时码且 | --> | 打开会话 |
| 来源锁定 |     | 删除质询 |     | 式核验   |     | 否连接   |     | 需确认   |     |          |
+----------+     +----------+     +----------+     +----------+     +----------+     +----------+
     |                |                |                |                |
     v 返回锁定       v 验证已失效     v 旧码：已过期   v 预检错误       v 等待允许 / 拒绝 / 30 秒超时
                        (不计输错)       其余：记录输错
```

### 防暴力尝试
- 同一来源连续输错 5 次锁定 5 分钟，并强制刷新临时验证码；输对后清零连续次数。
- 同一来源 24 小时内累计输错 10 次锁定 30 分钟，并强制刷新临时验证码；累计次数不因输对清零，锁定后清零。两条同时满足时按 30 分钟锁定。
- 全局 1 小时内累计输错 20 次，暂停全部验证码与固定密码连接并刷新临时验证码，直到设备主人点"恢复连接"（保留原规则，理由见 docs/decisions.md 第 71 条）。
- 核验前先预占名额，已输错次数加核验中的次数达到上限时直接按锁定处理，并发输错也不能绕过上限。被控端核验只做 HMAC，不做 argon2id 计算，并发核验不占额外内存。
- "验证码已过期"与"验证已失效"不计入输错：旧码只有看到过它的人才知道，随机猜中 3 个旧码之一的概率约为 3/31^8，不构成绕过；已处于锁定或暂停时的请求也不计入。
- 锁定、暂停与已失效验证码列表只保存在内存，服务重启后清零。

### 其他规则
- 本机确认默认开启，可在设置中关闭；只对临时验证码生效，固定密码连接不弹确认。同一时刻只处理一个确认请求，其余请求直接返回"对方正在处理另一个连接请求，请稍后再试"。确认超时默认 30 秒，按拒绝处理，拒绝与超时不计入输错，也不刷新临时验证码。
- 设置文件损坏时服务启动失败，不静默清除固定密码；保存失败时内存保持原值。
- 本机断开会话（`LocalService.EndActiveSession`）由会话结束处理函数统一刷新临时验证码，桌面 Go 侧从 `WatchConnectRequests` 收到 `is_state_changed` 并通知界面重读状态。没有会话时返回 `NotFound`。

## 威胁模型
| 威胁 | 处理 | 剩余风险 |
| --- | --- | --- |
| 网络上被动窃听 | tailnet 路径是 WireGuard；局域网接口只提供 TLS 1.3，明文 HTTP 不监听；凭据本身也不上网，只有一次性校验值 | 无 |
| 局域网主动中间人 | 控制端按设备 ID 固定被控端证书指纹（首次使用信任，之后证书变化时提示）；校验值绑定控制端看到的证书指纹（`channel_binding`），中间人转发到真被控端时指纹不同，校验失败 | 首次连接某设备 ID 时无法发现同一时刻的中间人：中间人能拿到一组校验值，可离线猜测验证码（约 2^39.6 次 HMAC，GPU 上数小时量级），但验证码在会话结束、锁定时刷新；猜固定密码每次需要一次 argon2id，且控制端拒绝弱参数 |
| 重放旧的 RequestSession | 质询一次性、60 秒过期、绑定来源与 `client_id` | 无 |
| 在线暴力猜测 | 连续 5 次锁 5 分钟、累计 10 次锁 30 分钟、全局 20 次暂停，锁定时刷新验证码 | 攻击者用大量来源 IP 时受全局暂停限制 |
| 被控端设置文件泄露 | `connect-code.json` 权限 0600，只有服务账号（Windows SYSTEM、macOS root）可读 | 泄露的 argon2id 输出可直接用于挑战-响应（与密码等价），离线还原明文密码仍需逐次 argon2id；设备主人应在怀疑泄露时重设固定密码 |
| 服务器参与 | 没有任何服务器保存或校验验证码；跨账号解析（另一任务）只负责找到地址 | 无 |

局域网发现（UDP）报文不加密也不认证，只携带设备 ID 与可连接状态，伪造的应答最多把控制端引向错误的地址，凭据校验与证书固定仍然生效。

## 按设备 ID 查找对端
### 解析接口
控制端 `connection` 包定义 `DeviceResolver`：

```go
type DeviceResolver interface {
	// ResolveDevice 按 9 位设备 ID 返回对端地址；找不到返回 ErrDeviceUnresolved，对方关闭被控返回 ErrDeviceRemoteControlDisabled。
	ResolveDevice(ctx context.Context, deviceCode string) (ResolvedDevice, error)
}
```

本任务提供两个实现并由 `multiDeviceResolver` 并行调用，任一实现找到即用，tailnet 结果优先：

| 实现 | 范围 | 做法 |
| --- | --- | --- |
| `tailnetDeviceResolver` | 本机已登录时同一 tailnet 内的在线设备 | 列出 tailnet 在线对端（`tailnet.Node.ListPeers`），并行调用各对端的 `GetDeviceIdentity`（单个 2 秒超时），设备 ID 相同即命中，地址取 tailnet IPv4 |
| `lanDeviceResolver` | 同一局域网 | 向 UDP 47980 发送发现请求（受限广播 `255.255.255.255` 加各 IPv4 网卡的定向广播），在 1.5 秒内收集应答，设备 ID 与本次随机数都相符才采用，地址取应答的来源 IP |

跨账号连接（项目方 tailnet、设备共享）由另一个任务新增 `DeviceResolver` 实现并加入 `multiDeviceResolver`，不改连接流程。

### 局域网发现协议
报文为 UTF-8 JSON，最长 512 字节，端口 UDP 47980（与局域网接口同号，TCP 与 UDP 互不冲突）：

```json
{"type":"desklink-discover","version":1,"device_code":"541995352","nonce":"9f2c4e7a1b3d5f60"}
{"type":"desklink-answer","version":1,"device_code":"541995352","nonce":"9f2c4e7a1b3d5f60","is_remote_control_allowed":true,"is_reachable":true,"auth_protocol_version":2}
```

- 被控端 `discovery.Responder` 随服务启动，在本机全部 IPv4 网卡上监听；只对设备 ID 与本机相同的请求应答，应答单播回请求来源，大小与请求相当，不放大流量。
- 应答条件：未登录 tailnet，或"允许局域网连接码连接"为允许（与局域网接口的判定一致）；不满足时不应答。被控开关关闭时仍应答，`is_remote_control_allowed=false`，控制端据此提示"对方未开启远程协助"；`is_reachable` 表示局域网接口正在监听，权限未就绪或证书无法准备时为 false，控制端按离线处理。
- 端口被占用时只记录告警，局域网内无法按设备 ID 找到本机，tailnet 查找不受影响。

### "设备 ID 不存在"与"对方离线"的区分
没有中心登记服务，控制端无法确认一个从未见过的设备 ID 是否存在。控制端在设备记录（`connection-state.json`）里按设备 ID 保存上次解析到的地址 `last_address`：

| 解析结果 | 本机是否见过该设备 ID | 结果 | 文案 |
| --- | --- | --- | --- |
| 找到，被控开关开启 | 任意 | 继续连接，并更新 `last_address` | 无 |
| 找到，被控开关关闭 | 任意 | `REMOTE_CONTROL_DISABLED` | 对方未开启远程协助，请让对方在 DeskLink 首页打开'允许被远程控制' |
| 找到但局域网接口未监听 | 任意 | `PEER_OFFLINE` | 对方离线，请让对方打开 DeskLink 并连接网络后再试 |
| 找不到 | 见过 | `PEER_OFFLINE` | 同上 |
| 找不到 | 没见过 | `DEVICE_NOT_FOUND` | 设备 ID {541 995 352} 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网 |
| 质询返回的 `host_device_code` 与输入不同 | 任意 | `DEVICE_NOT_FOUND` | 同上（地址已被另一台电脑使用） |

## 控制端连接流程
`ConnectionService.ConnectDevice` 的 `peer_device_code` 非空时：去掉空格校验为 9 位数字且首位不为 0 → `DeviceResolver` 查找 → `CreateAuthChallenge`（局域网路径首次连接时先完成 TLS 握手取得指纹，按设备 ID 保存，之后证书变化时返回 `CERTIFICATE_UNVERIFIED`，由用户确认后带新指纹重试）→ 核对 `host_device_code` 与协议版本 → 本机计算校验值 → `RequestSession` → 回环转发与代为配对（与原连接码直连相同）。本机记录键 `device_id` 取 9 位设备 ID，串流页路由为 `/stream/<设备 ID>`。`peer_address` 按 IP 直连的旧入口保留给测试与诊断，同样走挑战-响应，界面不再提供。

- 对方不支持 `CreateAuthChallenge`（返回 `Unimplemented` 或 404）或协议版本不是 2 时返回 `INCOMPATIBLE_VERSION`："对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接"。
- 用户输入的验证码或密码只在控制端 desk-link 进程内用于计算校验值，不写日志、不写设备记录。
- Moonlight 配对 PIN 仍由控制端 desk-link 生成，经 `SubmitPairingPin` 交给被控端代为提交，界面不显示；Moonlight 配对输出写入日志文件前把 PIN 替换为 `****`。

## 迁移
| 旧版状态 | 覆盖安装后 |
| --- | --- |
| `connect-code.json` 有 `password_hash`，没有 `verification_mode` | 固定密码继续有效，验证方式为临时验证码和固定密码均可 |
| `connect-code.json` 没有 `password_hash` 或文件不存在 | 验证方式为仅使用临时验证码 |
| 6 位临时连接码 | 去掉，启动时生成 8 位临时验证码 |
| 设备 ID | 首次启动新版时生成 |

迁移只在读取时推导，下一次保存设置时写入 `verification_mode` 字段；旧字段 `is_confirm_disabled`、`is_lan_connect_disabled` 原样保留。

版本兼容：旧版控制端（只会发明文 `TEMPORARY_CODE` 或 `FIXED_PASSWORD`）连接新版被控端时，被控端不核验凭据、不计入输错，返回 `PermissionDenied`"双方 DeskLink 版本不兼容，请把本机 DeskLink 升级到最新版本后再连接"，旧版控制端把被控端文案原样显示；新版控制端连接旧版被控端时，`CreateAuthChallenge` 不存在，提示对方升级。同账号连接（`AUTH_METHOD_SAME_ACCOUNT`）不受影响。

## 允许局域网连接码连接
设置 被控 的"允许局域网连接码连接"开关，默认允许。`storedSettings` 字段 `is_lan_connect_disabled` 取反保存，旧文件没有该字段时按允许处理。`Manager.SetLANConnectAllowed(isAllowed)` 保存后，`LocalService.SetLANConnectAllowed` 调用 `hostStream.HandleLANConnectChanged` 重新判定局域网接口与局域网转发。局域网接口监听、局域网转发与局域网发现应答共用同一规则：被控开关开启（发现应答不要求），并且（tailnet 要求登录，或 `Options.IsLANForwardingEnabled` 与用户设置都为允许）。

## 本机确认事件
`WatchRequests(ctx)` 先推送等待中的请求，再推送新请求与结束事件（`IsResolved` 为 true）；临时验证码更换、验证方式变化、全局暂停、恢复连接时推送 `IsStateChanged` 为 true 的事件（其余字段为空），界面据此重新读取 `GetConnectCodeInfo`；订阅者通道已满时丢弃事件，不阻塞校验。`RespondRequest(id, isAllowed)` 在请求不存在、已答复或已过期时返回 `ErrUnknownRequest`，重复响应不会阻塞。`IsRequestPending(id)` 与 `RespondRequest` 在同一管理器锁下检查请求编号、答复标记和截止时间。

## 局域网接口与转发
- 被控端 `LANRemoteAPIAddress`（默认 `:47980`）上提供接口，不依赖 tailnet 登录；局域网处理器使用独立的账号核验器，来源一律判定为非同账号，所以 `SAME_ACCOUNT`、设备信息读取（无令牌）与唤醒接口都被拒绝，只有 `GetDeviceIdentity`、`CreateAuthChallenge`、`RequestSession` 与会话令牌能通过鉴权。局域网接口只提供 TLS 1.3（自签名 ECDSA 证书，保存在数据目录 `lan-api-cert.pem`，权限 0600），证书无法准备时不提供局域网接口。控制端对非 tailnet 地址一律走 HTTPS，证书指纹按设备 ID 保存。
- Sunshine 标准端口在本机全部网卡上的转发、连接码会话结束时取消新增配对、`revocable-pairings.json` 的清理规则不变，见 pairing.md 与 docs/decisions.md 第 27、59 条；`IsPairingRevocable` 覆盖 `CHALLENGE_RESPONSE` 方式的会话。

## 界面
| 位置 | 行为 |
| --- | --- |
| 首页本机卡片 | 原"临时连接码"位置改为"设备 ID"（3-3-3 分组）与"验证码"（默认明文，眼睛图标切换显示与隐藏，刷新按钮），复制按钮改为"复制并分享"；验证方式为仅使用固定密码时验证码位置显示"仅使用固定密码"，不显示刷新与眼睛；"允许被远程控制"开关与固定密码入口位置不变，固定密码行下方新增"验证方式"下拉；被暂停时显示"恢复连接" |
| 设置 被控 | "临时验证码连接需要本机确认"开关；固定密码已设置时可清除 |
| 设备 ID 连接页（原连接码页，路由不变） | 输入伙伴的设备 ID，允许带空格，去掉空格后满 9 位数字且首位不为 0 才能点"连接"；点连接后弹窗输入验证码（或固定密码），提交调用 `connectByDeviceCode`；验证码错误、已过期、被锁定时弹窗保持打开并在输入框下显示被控端文案；设备 ID 不存在、对方离线、未开启远程协助、版本不兼容时关闭弹窗，在页面显示提示；证书变化时警告"对方电脑的证书与上次连接时不同"，用户点"仍然连接"才带新指纹重发 |
| 窗口外壳 | 经桌面 Go 侧的 `desk:connect-requests` 事件接收当前确认请求或状态变化，`ConnectRequestDialog` 显示来源与剩余时间，规则不变 |

前端模拟模式下，验证码为 `ZZZZZZZZ` 时返回验证码错误，`YYYYYYYY` 时返回已过期，设备 ID `100000000` 返回不存在，`200000000` 返回离线，`300000000` 返回未开启远程协助，其余成功，便于浏览器预览。

## 已知边界
1. 没有中心登记服务时，从未见过且当前找不到的设备 ID 一律提示"不存在"，对方关机或不在同一网络时也是这条提示；文案同时提示核对网络。
2. 局域网发现只覆盖 IPv4 广播可达的同一网段；跨网段、有公网 IP 的电脑需要等跨账号解析任务，按 IP 直连的界面入口已去掉。
3. 首次连接某设备 ID 无法防范同一时刻的局域网中间人（见威胁模型），取舍见 docs/decisions.md 第 59 条。
4. 全局暂停、来源锁定与已失效验证码列表只保存在内存，服务重启后清零；固定密码、验证方式与确认开关持久化。

## 测试
测试代码在 `apps/host-service/internal/authproof/authproof_test.go`、`apps/host-service/internal/connectcode/`（`helper_test.go`、`manager_test.go`、`challenge_test.go`、`code_test.go`、`device_code_test.go`、`lockout_test.go`、`migration_test.go`、`remote_flow_test.go`）、`apps/host-service/internal/discovery/`、`apps/host-service/internal/daemon/landiscovery_test.go`、`apps/host-service/internal/localservice/connect_code_test.go`、`apps/host-service/internal/remoteapi/session_service_test.go`、`apps/host-service/internal/connection/`（`device_code_test.go`、`resolver_test.go`、`direct_test.go`）、`apps/desktop/internal/connector/connector_test.go`、`apps/desktop/internal/deskservice/connect_test.go`、`apps/desktop/internal/moonlight/moonlight_test.go`、`apps/desktop/frontend/tests/`（`services/local.test.ts`、`services/desk.test.ts`、`store/connectCode.test.ts`、`store/connectByDeviceCode.test.ts`、`utils/deviceCode.test.ts`、`views/connectCode.test.ts`、`views/localMachineCard.test.ts`），用例清单见 `test_cases/host-service/unit/connect_code_test_cases.md` 与 `test_cases/desktop/unit/device_code_ui_test_cases.md`。压测见 `test_cases/stress/`。
