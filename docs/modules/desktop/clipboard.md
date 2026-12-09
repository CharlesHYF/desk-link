# 桌面端剪贴板同步（desktop / clipboard）
> 模块职责：在桌面应用进程内监测本机剪贴板变化，经 LocalTransferService 与对端双向同步纯文本和 PNG 图片
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：本机 desk-link 服务的 `LocalTransferService.SyncClipboard`，见 `docs/modules/proto/local-transfer.md`
> 需求来源：docs/prd.md 3.8 剪贴板同步，docs/decisions.md 决定 18

## 当前状态
Go 侧已实现：`internal/clipboard` 提供 `Access`、`Agent`，由 `deskservice.DeskService` 在 `ServiceStartup` 时后台运行，开关与状态经 `GetClipboardState`、`SetClipboardSyncEnabled` 与 `desk:clipboard-*` 事件暴露给界面（见 `desk-service.md`）。界面已接入（见 `overview.md`），服务端处理器见 `docs/modules/host-service/clipboard-sync.md`。

## 目录结构
```text
apps/desktop/internal/clipboard/access.go          Access 接口、ErrUnsupported、Windows 位图与 PNG 转换
apps/desktop/internal/clipboard/access_darwin.go   NSPasteboard 实现（cgo，链接 AppKit）
apps/desktop/internal/clipboard/access_windows.go  user32 与 kernel32 实现（golang.org/x/sys/windows）
apps/desktop/internal/clipboard/access_other.go    其他系统返回 ErrUnsupported
apps/desktop/internal/clipboard/agent.go           Agent：轮询、去抖、回环抑制、本地流与重连
apps/desktop/internal/clipboard/agent_test.go      Agent 与位图转换的单元测试
apps/desktop/internal/clipboard/agent_stop_test.go 真实明文 HTTP/2 流上取消退出的回归测试
```

## 总览
```ascii
+-----------+  poll, read, write  +-------+  SyncClipboard  +-----------+
| Clipboard | <-----------------> | Agent | <-------------> | desk-link |
+-----------+                     +-------+  H2C + token    +-----------+
                                      |
                                      | OnState, OnSynced, OnSkipped
                                      v
                                +-------------+
                                | DeskService |
                                +-------------+
```

## Access 接口
| 方法 | 说明 |
| --- | --- |
| GetChangeCount() int64 | 剪贴板变化计数，内容变化后必定改变 |
| ReadText() (string, bool, error) | 读取纯文本表示，没有文本时第二个返回值为 false；富文本只取纯文本 |
| ReadPNG() ([]byte, bool, error) | 读取 PNG 图片，没有图片时第二个返回值为 false |
| WriteText(string) error | 清空后写入纯文本 |
| WritePNG([]byte) error | 清空后写入 PNG |

### 平台实现
| 系统 | 变化计数 | 文本 | 图片 |
| --- | --- | --- | --- |
| macOS | `NSPasteboard.changeCount` | `public.utf8-plain-text` | 读写 `public.png`，只有 TIFF 时不读取 |
| Windows | `GetClipboardSequenceNumber` | `CF_UNICODETEXT` | 优先读注册格式 `PNG`，只有 `CF_DIBV5` 或 `CF_DIB` 时转换为 PNG；写入时同时写 `PNG` 与 `CF_DIB` |
| 其他 | 无 | `NewSystemAccess` 返回 `ErrUnsupported`，Agent 不启动 | 同左 |

Windows 打开剪贴板被其他进程占用时每 10 ms 重试，最多 10 次。位图转换只支持 24 位与 32 位非压缩或 BITFIELDS 位图，32 位位图的第四个字节全为零时按不透明处理，不支持的位图被跳过并回退到文本。复制文件不经剪贴板，由文件传输负责。

## Agent 规则
### 发送路径
```ascii
+---------------------------------+ 开关关闭或 is_session_active=false     +--------------------+
| 每 100 ms 读取 GetChangeCount() |--------------------------------------->| 只更新计数，不补发 |
+---------------------------------+                                        +--------------------+
                 | 计数变化
                 v
+---------------------------------+
| 变化后等待 300 ms 不再变化      |
| 期间再次变化则重新计时          |
+---------------------------------+
                 | 到时
                 v
+---------------------------------+
| 读取一次，优先 PNG 再文本       |
+---------------------------------+
                 | 有内容
                 v
+---------------------------------+ 超限                                   +-----------------------------------+
| 大小校验                        |--------------------------------------->| OnSkipped：剪贴板内容过大，未同步 |
| 文本 <= 1 MiB，PNG <= 16 MiB    |                                        | 不发送                            |
+---------------------------------+                                        +-----------------------------------+
                 | 合规
                 v
+---------------------------------+ 相同                                   +------------------+
| 回环抑制                        |--------------------------------------->| 跳过一次，不发送 |
| 内容哈希与对端写入内容相同      |                                        | 并清除回环记录   |
+---------------------------------+                                        +------------------+
                 | 不同
                 v
+---------------------------------+ 发送失败                               +--------------------------+
| SyncClipboard 发送              |--------------------------------------->| 记录日志，不回调 synced  |
| OnSynced：direction=outgoing    |                                        | 同一内容再次复制仍会发送 |
+---------------------------------+                                        +--------------------------+
```

### 接收写入路径
```ascii
+--------------------------------+ session_state                          +------------------------+
| SyncClipboardResponse          |--------------------------------------->| 更新 is_session_active |
+--------------------------------+                                        | 变化时 OnState         |
                 | content                                                +------------------------+
                 v
+--------------------------------+ 类型未指定或超限                       +----------------+
| content：ValidateClipboardSize |--------------------------------------->| 记录日志，丢弃 |
+--------------------------------+                                        +----------------+
                 | 合规
                 v
+--------------------------------+ 关闭                                   +------+
| 开关开启？                     |--------------------------------------->| 丢弃 |
+--------------------------------+                                        +------+
                 | 开启
                 v
+--------------------------------+ 写入失败                               +-------------------------+
| WriteText 或 WritePNG          |--------------------------------------->| 记录日志，不回调 synced |
| 写入本机剪贴板                 |                                        +-------------------------+
+--------------------------------+
                 | 成功
                 v
+--------------------------------+
| 记录回环哈希与写入后的变化计数 |
| OnSynced：direction=incoming   |
+--------------------------------+
```

### 规则表
| 项 | 规则 |
| --- | --- |
| 轮询 | 每 `transferlimit.ClipboardPollInterval`（100 ms）读取变化计数 |
| 去抖 | 计数变化后等待 `transferlimit.ClipboardDebounce`（300 ms），期间再次变化重新计时，到时读取一次，优先图片再文本 |
| 大小限制 | 文本超过 1 MiB 或 PNG 超过 16 MiB 不发送，回调 skipped，文案 `剪贴板内容过大，未同步`；恰好等于上限仍发送 |
| 回环抑制 | 只记录最近一次写入的对端内容哈希，本地读取到相同哈希时跳过一次并清除记录，每次读取结束都清除，含超限、空内容与非文本内容；会话状态变化、本地流断开、开关变化时清除；本端已发送的内容再次复制仍发送，发送不记录哈希 |
| 远端内容 | 开关开启时写入本地剪贴板，记录哈希与写入后的变化计数，回调 synced（incoming）；开关关闭时丢弃 |
| 会话 | 只在服务推送 `is_session_active=true` 时读取与发送；没有会话或开关关闭期间的变化只更新计数，不补发 |
| 开关 | 只保存在进程内存，默认开启 |
| 建流 | 建流后先调用 `Send(nil)` 发出请求头，否则 connect-go 要等到首次发送内容才建立请求，服务端的会话状态推送收不到 |
| 重连 | 本地流断开后等待 1 秒起、每次翻倍、最多 10 秒后重连，收到消息后回到 1 秒；断开时会话状态复位为 false |
| 取消停止 | `Run` 的 ctx 取消时主动关闭当前本地流的请求端与响应端，再等待轮询与连接任务返回；仅取消 ctx 不会唤醒阻塞在 HTTP/2 上的 `Receive` 或发送，见下文 |
| 不支持 | `Options.Access` 为空时 `Run` 返回 `ErrUnsupported`，`GetState` 的 `IsSupported` 为 false |

### 取消停止
```ascii
+--------------------+  取消 ctx   +-----------------------------+
| DeskService 退出   |------------>| Run 的 ctx                  |
| ServiceShutdown    |             +-----------------------------+
+--------------------+                  |                  |
         ^                              | AfterFunc        | Sleep 返回
         | tasks.Wait 返回              v                  v
         |              +-----------------------+   +-------------+
         |              | closeStreamEnds       |   | Run 等待    |
         |              | CloseRequest 再       |   | 连接任务    |
         |              | CloseResponse         |   +-------------+
         |              +-----------------------+          ^
         |                       | Receive 或 Send 返回    |
         |                       v                         |
         |              +-----------------------+          |
         +--------------| serveStream 退出      |----------+
                        | releaseStream         |
                        +-----------------------+
```
- 根因：ConnectRPC 的请求体是 `io.Pipe`，HTTP/2 读取协程阻塞在响应体上，取消 ctx 本身不会唤醒 `Receive`，原先流只在 `Receive` 返回后的 defer 里关闭，退出清理永远等不到。
- `serveStream` 建流后立即登记 `context.AfterFunc(ctx, ...)`，先于 `Send(nil)` 与 `Receive`；流退出时调用返回的停止函数，不遗留监听任务。
- `closableStream` 让请求端与响应端各只关闭一次，取消监听与 `releaseStream` 并发调用时后到者等待先到者完成，关闭不在 Agent 锁内执行。
- `releaseStream` 只在 Agent 仍持有该流时清除流引用、回环记录并复位会话状态，旧流退出不影响已建立的新流。
- `runConnection` 在 ctx 已取消时不再建流，对已取消的 ctx 重复调用 `Run` 立即返回。
- 本次只解除桌面退出时的阻塞，整体自有后台服务的停止由后续退出任务负责。

## 回调
| 回调 | 载荷 | 触发 |
| --- | --- | --- |
| OnState | State{IsEnabled, IsSessionActive, IsSupported} | 开关或会话状态变化 |
| OnSynced | SyncedEvent{Direction, ContentType, SizeBytes} | 发送成功或写入成功，direction 取 `incoming`、`outgoing`，contentType 取 `text`、`image` |
| OnSkipped | SkippedEvent{ContentType, SizeBytes, Message} | 内容超过大小上限 |

## 可注入依赖
`Options` 中的 `Access`、`OpenStream`（本地流工厂）、`Clock`（当前时间与可取消等待）、日志与三个回调都可注入。`LocalStream` 的真实实现为 `connect.BidiStreamForClient`。

## 依赖变更
`golang.org/x/sys v0.48.0` 由间接依赖改为 `apps/desktop` 的直接依赖，仅 Windows 实现使用；不引入第三方剪贴板库，Linux 可编译与测试。

## 异常与边界
| 情况 | 行为 |
| --- | --- |
| 读取剪贴板出错 | 记录日志，本次不发送 |
| 发送失败 | 记录日志并清除同步记录，同一内容再次复制时可重新发送 |
| 对端内容类型未指定或超限 | 记录日志并丢弃 |
| 写入本地剪贴板失败 | 记录日志，不回调 synced |
| Agent 协程 panic | 捕获并记录，不影响进程 |
| 空闲 Receive、发送卡在流控窗口、重连后、服务断开时取消 | 主动关闭当前流两端，`Run` 立即返回 |
| 重复取消或对已取消的 ctx 再次 Run | 幂等，不再建流 |

## 测试
用例见 `test_cases/desktop/unit/clipboard_test_cases.md`，退出回归见 `test_cases/desktop/regression/clipboard_stop_stream_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/clipboard/`。
