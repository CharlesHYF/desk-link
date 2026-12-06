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

## 本机确认事件
`WatchRequests(ctx)` 先推送等待中的请求，再推送新请求与结束事件（`IsResolved` 为 true）；临时码更换、全局暂停、恢复连接时推送 `IsStateChanged` 为 true 的事件（其余字段为空），界面据此重新读取 `GetConnectCodeInfo`；订阅者通道已满时丢弃事件，不阻塞校验。`RespondRequest(id, isAllowed)` 在请求不存在、已结束或已被响应过时返回 `ErrUnknownRequest`，重复响应不会阻塞。

## 界面
| 位置 | 行为 |
| --- | --- |
| 首页本机卡片 | 显示局域网 IP（双栈网络下优先私网 IPv4，排除 Tailscale 地址，复制的也是这个地址）、临时码、刷新按钮；固定密码弹窗保存或清除，失败原因显示在密码框下；连接码被暂停时显示"恢复连接" |
| 设置 被控 | "临时连接码连接需要本机确认"开关；固定密码已设置时可清除 |
| 窗口外壳 | 订阅 `WatchConnectRequests`，状态变化事件到达后刷新本机卡片的临时码与暂停提示；`ConnectRequestDialog` 弹出"{IP} 正在请求控制这台电脑"，允许或拒绝，显示剩余秒数；订阅失败或流断开后按 1 秒起、最长 10 秒的退避间隔自动重连，断开时清除旧弹窗并重读状态 |

## 异常与错误码
见"校验凭据"的返回表；本地接口错误见 docs/modules/proto/local-api.md。

## 已知边界
1. 被控端在局域网地址上监听 DeskLink 接口与 Sunshine 端口的转发（未登录时），以及控制端"用连接码连接"表单对真实接口的调用，不在本模块范围，当前表单仍为原型行为。
2. 本机页只显示局域网 IP，不显示 tailnet IP 以外的公网 IP 检测结果；公网 IP 需要访问外部服务，需产品确认是否允许后再做。
3. 全局暂停与来源锁定只保存在内存，服务重启后清零；固定密码与确认开关持久化。

## 测试
测试代码在 `apps/host-service/internal/connectcode/`（`manager_test.go`、`remote_flow_test.go`）、`apps/host-service/internal/localservice/connect_code_test.go`、`apps/desktop/internal/localproxy/proxy_test.go`、`apps/desktop/frontend/tests/`（`services/local.test.ts`、`store/connectCode.test.ts`），用例清单见 `test_cases/host-service/unit/connect_code_test_cases.md`。
