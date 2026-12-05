# 手机控制端接入说明（proto / 3.15）
> 模块职责：说明手机控制端将来如何调用被控端接口、认证并发起串流；1.0 手机端本身不做，只保证接口可被直接复用
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto
> 关联表：无
> 关联服务：被控端接口见 remote-api.md，设备信息见 host-info.md
> 需求来源：docs/prd.md 3.15 手机控制端接口预留

## 当前状态
只有文档。接口与服务端已在桌面端实现，手机端接入只需要网络可达与 Connect 客户端。手机端自带 tsnet 节点（iOS 上内嵌 tsnet 的可行性见 PRD 第 7 章风险）与 Moonlight 解码都不在 1.0 范围。

## 接入前提
| 项 | 要求 |
| --- | --- |
| 网络 | 手机能访问被控端的 TCP 47980：同账号方式需要手机和被控端在同一 tailnet；连接码方式在被控端的局域网地址上监听（局域网监听由连接码任务接入） |
| 客户端 | 任意支持 Connect 协议的客户端。TypeScript 用 `packages/proto/gen/ts` 的生成消息配合 `@connectrpc/connect`，Swift 与 Kotlin 用 `connect-swift`、`connect-kotlin` 按 `packages/proto/desklink/v1/*.proto` 生成 |
| 解码 | 视频、音频、键鼠走 Sunshine 原生协议，由手机端的 Moonlight 兼容解码器连接被控端 tailnet 地址的 Sunshine 标准端口，不经过 ConnectRPC |

## 调用顺序
```ascii
手机端                                   被控端
  |  GetHostInfo (同账号)                  |
  |--------------------------------------->|  读取能力，决定可选画质
  |  RequestSession(认证方式, 档位, 显示器) |
  |--------------------------------------->|  校验认证，创建会话
  |<---------------------------------------|  session_id、session_token、端口
  |  SubmitPairingPin(令牌, PIN, 客户端名)  |
  |--------------------------------------->|  被控端代为提交 Sunshine
  |  Moonlight 兼容解码器配对并串流 (Sunshine 标准端口)
  |  SwitchDisplay / SetPrivacyMode (令牌)  |
  |--------------------------------------->|
  |  Heartbeat(令牌) 每 10 秒               |
  |--------------------------------------->|  续约 30 秒租约
  |  EndSession(令牌)                       |
  |--------------------------------------->|  令牌失效，允许下一个会话
```

1. 读取能力：同账号设备直接调用 `GetHostInfo`；连接码用户在 `RequestSession` 之后带令牌调用。需要跟踪变化时调用 `WatchHostInfo`，每条消息是完整快照，用最新一条替换本地状态。
2. 申请会话：按认证方式填写 `auth_method` 与 `credential`，成功后保存 `session_id` 与 `session_token`。令牌只在内存里，被控端重启或会话结束就失效。
3. 配对：手机端生成 4 位数字 PIN，让自己的 Moonlight 兼容解码器用该 PIN 发起配对，同时调用 `SubmitPairingPin`。已经配对过的客户端不需要再配对。
4. 串流：连接被控端 tailnet 地址上的 Sunshine 标准端口组，基准端口取 `sunshine_base_port`（标准 47989）。
5. 会话内操作：`SwitchDisplay`、`SetPrivacyMode` 带令牌与 `session_id`；剪贴板与文件接口已定义，实现后续补充。
6. 保持会话：会话期间每 10 秒调用一次 `Heartbeat`，返回的 `lease_seconds` 是租约时间，发送间隔取它的三分之一。超过租约没有任何带令牌的调用，被控端会回收会话；之后调用返回 `Unauthenticated`，应重新 `RequestSession`。
7. 结束：调用 `EndSession`；被控端的用户也可以在本机界面断开当前会话，手机端下一次调用会收到 `Unauthenticated`。
8. 异常断开后重连：应用崩溃或断网恢复后，用同一个 `client_id` 从同一台设备重新 `RequestSession` 会直接替换旧会话，不必等租约到期；`client_id` 要持久保存，不要每次启动重新生成。

## 认证方式
| auth_method | 适用场景 | 手机端做法 |
| --- | --- | --- |
| SAME_ACCOUNT | 手机和被控端登录同一个 Tailscale 账号 | 不填 credential，被控端对请求来源做 WhoIs |
| TEMPORARY_CODE | 对方不登录 Tailscale，口头报 6 位临时码 | credential 填临时码，被控端可能弹出本机确认，30 秒无响应按拒绝 |
| FIXED_PASSWORD | 无人值守的固定密码 | credential 填密码 |

连接码与固定密码的校验、限速与锁定由连接码任务实现，在它完成前这两种方式返回 `Unimplemented`。

## 请求示例
Connect 协议的一元调用就是普通 HTTP POST，可以用 curl 验证：

```bash
curl -s -X POST \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"clientId":"phone-1","clientName":"我的手机","authMethod":"AUTH_METHOD_SAME_ACCOUNT"}' \
  http://100.64.0.1:47980/desklink.v1.SessionService/RequestSession
```

成功返回：

```json
{"sessionId":"...","sessionToken":"...","sunshineBasePort":47989}
```

会话内调用把令牌放在请求头：

```bash
curl -s -X POST \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -H 'x-desklink-session-token: <session_token>' \
  -d '{"sessionId":"<session_id>"}' \
  http://100.64.0.1:47980/desklink.v1.SessionService/EndSession
```

## 错误处理
错误以 Connect 错误码返回，含义见 remote-api.md 各接口的错误码表。手机端界面应按错误码给出 PRD 3.4 的失败文案，不要直接展示错误信息原文。

| 错误码 | 手机端处理 |
| --- | --- |
| `Unauthenticated` | 令牌失效或凭据错误：重新申请会话或让用户重输 |
| `PermissionDenied` | 账号不一致：提示改用连接码 |
| `FailedPrecondition` | 对方关闭被控：提示在对方电脑开启 |
| `Aborted` | 对方正被其他设备控制，且对方设备仍在续约：提示对方设备名；对方设备异常断开时最长等待 30 秒后可重试 |
| `ResourceExhausted` | 被锁定：提示稍后再试 |
| `Unimplemented` | 对方版本过旧或能力尚未提供：提示升级 DeskLink |
| `Unavailable` | 被控端暂时无法完成操作：允许重试 |

## 兼容性
接口包名 `desklink.v1`，向后兼容只加不改：只新增字段、方法与枚举值，不删除、不改编号、不改语义；`make proto-check` 对提交的生成代码做一致性校验，`buf breaking` 配置在 `packages/proto/buf.yaml`。手机端应忽略不认识的字段与枚举值。
