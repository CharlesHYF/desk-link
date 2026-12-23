# 自动配对提交器（pairing）
> 模块职责：被控端串行自动配对，收到控制端的 PIN 与客户端名后，向本机 Sunshine 查询待配对请求并提交 PIN
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：通过 `sunshine.Client` 调用本机 Sunshine 的 `GET /api/pin` 与 `POST /api/pin`（见 docs/modules/core/sunshine.md），实现 `remoteapi.PairingSubmitter`（见 docs/modules/proto/remote-api.md），daemon 接入见本文 daemon 接入一节
> 需求来源：docs/prd.md 3.4 同账号连接与自动配对第 2、3 条，配对锁超时见 docs/notes.md

## 总览
```ascii
+-----------+  SubmitPairingPin   +-----------+  GET/POST /api/pin  +----------+
| remoteapi | ------------------> | Submitter | ------------------> | Sunshine |
+-----------+  (sessionID, pin,   +-----------+                     +----------+
               clientName)
                                        |
                                        | ClientSource（每次配对获取）
                                        v
                                +---------------+
                                | 当前 Sunshine |
                                | 客户端        |
                                +---------------+
```

- 所有控制端经转发后在 Sunshine 看来都来自 127.0.0.1，Sunshine 无法区分是谁在配对，所以同一时刻只处理一个配对。
- 控制端用 `moonlight pair --pin` 发起配对，Sunshine 才会出现待配对请求；本模块只负责在请求出现后提交 PIN。
- RequestSession 时 `RecordExistingPairings` 记录 Sunshine 里已有的 pairing_id 作为该会话的基线，`SubmitPairingPin` 只提交基线之后新出现的请求，避免把 PIN 提交给上一次被放弃的请求。
- 不缓存 Sunshine 客户端：Sunshine 重启后端口会变，每次配对通过 `ClientSource` 重新获取。

## 提交配对 PIN
### 功能描述
`Submitter.SubmitPairingPin` 校验参数，排队获取配对锁，拿到锁后开始 30 秒计时，轮询待配对请求并提交 PIN。只提交 `RequestSession` 时已有 pairing_id 之后新出现的请求。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/pairing` |
| 方法 | `func (submitter *Submitter) SubmitPairingPin(ctx context.Context, sessionID string, pin string, clientName string) error` |
| 记录基线 | `func (submitter *Submitter) RecordExistingPairings(ctx context.Context, sessionID string)`，由 `RequestSession` 调用，没有返回值 |
| 构造 | `func NewSubmitter(source ClientSource, options Options) *Submitter` |
| 客户端接口 | `SunshineClient`：`ListPendingPairings(ctx)`、`SubmitPin(ctx, sunshine.SubmitPinRequest)`，`*sunshine.Client` 已满足 |
| 客户端来源 | `type ClientSource func() (SunshineClient, error)`，返回错误时包装为 `ErrSunshineUnavailable` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| ctx | context.Context | 是 | 排队等锁只受 ctx 约束 | 取消时返回 ctx.Err() 且不占锁 |
| sessionID | string | 是 | 无格式校验 | 用来读取该会话的基线，与基线记录的会话不一致时按基线缺失处理 |
| pin | string | 是 | 恰好 4 位 ASCII 数字 | 控制端生成的 PIN |
| clientName | string | 是 | 去掉首尾空白后非空 | 提交给 Sunshine 的 name 使用去空白后的值 |

`Options`：

| 字段 | 默认 | 说明 |
| --- | --- | --- |
| Timeout | 30 秒 | 拿到锁后的配对超时，小于等于 0 取默认 |
| PollInterval | 500 毫秒 | 轮询 `GET /api/pin` 的间隔，小于等于 0 取默认 |

### 返回
成功返回 nil，表示 `POST /api/pin` 已成功提交。失败返回下表中的错误。

### 业务流程
```ascii
+----------+     +----------+     +--------------+
| 校验参数 | --> | 排队取锁 | --> | 开始 30 秒   |
+----------+     +----------+     | 获取客户端   |
                                  +--------------+
                                         |
                                         v
                                  +--------------+
                                  | 轮询 GET     |
                                  | /api/pin     |
                                  +--------------+
                                         |
                                         v
                                  +--------------+
                                  | POST         |
                                  | /api/pin     |
                                  +--------------+
                                         |
                                         v
                                  +--------------+
                                  | 释放配对锁   |
                                  +--------------+
```

申请会话时记录基线：控制端申请会话时，`RequestSession` 在返回响应前调用 `RecordExistingPairings`：用不超过 2 秒的超时查询一次 `GET /api/pin`，把列表中全部 pairing_id 存为该会话的基线。控制端收到响应后才会启动 Moonlight pair，所以此时已有的请求一定不是本次发起的。只保留最近一个会话的基线，新会话覆盖旧会话；基线用独立的互斥锁保护，不占配对锁，申请会话不等待正在进行的配对。获取客户端或查询失败时只记录日志，该会话基线缺失，不向调用方返回错误。

1. 校验 PIN 与客户端名，不合法返回 `ErrInvalidPairingRequest`，不进入排队。
2. 用容量为 1 的 channel 作配对锁，排队等待只受调用方 ctx 约束；ctx 已取消或排队时取消，立即返回 ctx.Err()，不占锁，不影响后续请求。
3. 拿到锁后开始本次 30 秒计时，调用 `ClientSource` 获取当前 Sunshine 客户端。
4. 读取该会话的基线，按 `PollInterval` 轮询 `ListPendingPairings`（首次立即查询）。待配对列表按 Sunshine 追加顺序返回，只在不在基线且未提交过的请求中选择：控制端提供了 Moonlight `client_unique_id` 且候选请求带 `unique_id`（DeskLink 的 Sunshine 分支返回）时，只选 `unique_id` 相同的最后一个，没有相同的就继续等待直到超时，绝不回退到其他客户端的请求；控制端没有提供 uniqueid 或 Sunshine 不返回 `unique_id`（上游版本）时取最后一个，并记录 WARN 说明无法按客户端绑定。选中时记录 `client_unique_id`、`selected_pairing_id`、`rule` 与全部候选的 `pairing_id/unique_id/地址`，不记录 PIN。基线缺失（记录时查询失败、客户端不可用，或会话编号不一致）时，把拿锁后第一次成功查询的结果作为基线，之后只接受新出现的请求，不退回到接受任意未提交的 ID。
5. 提交前先把 `pairing_id` 记入内存，再调用 `SubmitPin`（`pairing_id`、`pin`、`name=clientName`）。已记录的 `pairing_id` 最多保留 64 个，超过后丢弃最早的，轮询时跳过它们，避免把 PIN 提交给上一次被放弃的请求；服务重启后记录清空。提交成功后清除该会话的基线，提交失败时保留基线，重试仍只取新出现的请求。
6. 无论成功失败都释放配对锁。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrInvalidPairingRequest` | PIN 不是 4 位数字，或客户端名去空白后为空 | 调用方修正参数，不排队 |
| `ErrSunshineUnavailable` | `ClientSource` 返回错误、返回空客户端或来源未配置，原错误一并包装 | 提示被控端 Sunshine 未运行，调用方可重试 |
| `ErrPairingTimeout` | 拿到锁后 30 秒内没有出现基线之后新增且未提交的待配对请求，或 `SubmitPin` 在超时内没有完成；轮询期间最后一次查询错误一并包装 | 释放锁，控制端提示配对超时并可重试 |
| 包装原错误 | `SubmitPin` 返回错误（如 Sunshine 拒绝 PIN） | 不重试，错误原样透传，失败的 `pairing_id` 不再被后续请求选中 |
| `context.Canceled` / `context.DeadlineExceeded` | 调用方 ctx 在排队或轮询期间取消 | 立即返回，不占锁，不按配对超时处理 |

轮询中 `ListPendingPairings` 的错误（包括响应为空、非法 JSON、缺少 `pairings`、业务 `status` 为 false 的 `ErrUnexpectedResponse` 与 `ErrAPIRejected`）不立即返回，继续重试直到出现请求或超时；超时时包装最后一次真实的查询错误，配对超时取消正在进行的查询所产生的取消错误不会覆盖它。

`GET /api/pin` 返回的待配对元素编号字段是 `id`，`sunshine.Client` 把它读为 `PendingPairing.PairingID`，`POST /api/pin` 仍以 `pairing_id` 提交。提交器只按基线之后新出现的编号提交，不会把 PIN 提交给基线里的旧请求，也不取消或清理其他客户端的配对。控制端桌面在配对前读取 DeskLink 独立 Moonlight 配置 `[General] uniqueid`，没有时按 Moonlight 6.2.0 的格式（64 位随机数的小写十六进制）预先写入，Moonlight 启动时沿用该值，再经 `PairDevice.client_unique_id` 与 `SubmitPairingPin.client_unique_id` 传到被控端。

## 配对时序
### 功能描述
下图是一次配对在被控端的时间线：RequestSession 时先记录 Sunshine 里已有的 pairing_id，控制端随后运行 Moonlight `pair --pin`，Sunshine 因此出现新的待配对请求，`Submitter` 在持有配对锁期间轮询并只提交基线之后新出现的请求。第二个请求排队等待，只受自己的 ctx 约束。

```ascii
调用方(remoteapi)    Submitter(配对锁)             Sunshine
       |                    |                          |
       | RequestSession 时  |                          |
       | RecordExisting     |                          |
       | Pairings(session)  | GET /api/pin (2 秒超时)  |
       |------------------->|------------------------->|
       |                    |<-------------------------| [stale]
       |<-------------------| 保存基线 {stale}         |
       |                    |                          |
       | SubmitPairingPin   |                          |
       |------------------->| validateRequest          |
       |                    | acquireLock (获得)       |
       |                    | 开始 30 秒计时           |
       |                    | ClientSource()           |
       |                    | getBaseline(session)     |
       |                    |                          |
       |                    | GET /api/pin             |
       |                    |------------------------->|
       |                    |<-------------------------| [stale]
       |                    | 等 PollInterval 500 毫秒 |
       |                    | GET /api/pin             |
       |                    |------------------------->|
       |                    |<-------------------------| [stale, fresh]
       |                    | pickPairingID: 跳过基线, 取 fresh
       |                    | recordSubmitted(fresh)   |
       |                    | POST /api/pin            |
       |                    |   (fresh, pin, name)     |
       |                    |------------------------->|
       |<-------------------|<-------------------------| 成功
       |                    | clearBaseline(session)   |
       |                    | releaseLock              |
```

- 另一个控制端的请求在 `acquireLock` 排队，不计入自己的 30 秒；上面的请求释放锁后它才获得锁并开始计时。
- 基线缺失时，`getBaseline` 返回空，轮询把第一次成功查询的结果作为基线，其余步骤相同。

### 超时与释放
```ascii
轮询期间
  |
  +-- 出现基线之后新增且未提交的 pairing_id  --> POST /api/pin --> 成功返回 nil, 失败返回包装错误
  |
  +-- 30 秒内没有出现新请求    --> ErrPairingTimeout (附最后一次查询错误)
  |
  +-- 调用方 ctx 取消          --> 返回 ctx 错误, 不按超时处理

以上三种出口都经 defer releaseLock, 下一个排队请求随即获得锁
```

## daemon 接入
daemon 定位到 Sunshine 时（环境变量 `DESKLINK_SUNSHINE_BIN` 为开发覆盖，其余按平台自动定位内置 Sunshine，规则见 docs/modules/host-service/overview.md 的"Sunshine 定位规则与启动模式"）用 `pairing.NewSubmitter(clientSource, pairing.Options{})` 创建提交器并注入 `remoteapi.Dependencies.Pairing`，`clientSource` 每次从当前 Sunshine 实例取客户端。Sunshine 创建或启动失败时 `clientSource` 返回错误，提交器返回 `ErrSunshineUnavailable`，接口映射为 `Unavailable`。接口错误码映射：`ErrPairingTimeout` 为 `DeadlineExceeded`，`ErrInvalidPairingRequest` 为 `InvalidArgument`，其余为 `Unavailable`，详见 docs/modules/proto/remote-api.md。没有定位到 Sunshine 二进制时不注入提交器。

## 测试
- 用例文档：`test_cases/host-service/unit/pairing_test_cases.md`
- 测试代码：`apps/host-service/internal/pairing/pairing_test.go`，用假 Sunshine 客户端与毫秒级超时，不等待真实 30 秒。
- 提交链测试：`apps/host-service/internal/pairing/pairing_client_test.go`，用真实响应格式的 HTTPS 测试服务端驱动真实 `sunshine.Client` 与 `Submitter`，回归说明见 `test_cases/host-service/regression/sunshine_pending_id_field_test_cases.md`。
- 执行命令：`cd apps/host-service && go test ./internal/pairing/... -race -v`
