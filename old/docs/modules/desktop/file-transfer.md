# 桌面端文件发送（desktop / transfer）
> 模块职责：在桌面端扫描待发送的文件与文件夹，经 LocalTransferService 预检后逐个上传到被控端，并计算进度、速度与剩余时间
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：本机 desk-link 服务的 `LocalTransferService`（`PrepareFileUpload`、`UploadFile`、`GetReceiveDirectory`、`SetReceiveDirectory`），见 `docs/modules/proto/local-transfer.md`
> 需求来源：docs/prd.md 3.8 剪贴板与文件传输，docs/decisions.md 决定 18

## 当前状态
Go 侧已实现：`internal/transfer` 提供 `Scan`、`Sender` 与进度计算，`deskservice` 暴露 `PickFilesToSend`、`SendFiles`、`CancelTransfer`、`GetReceiveDirectory`、`PickReceiveDirectory` 与 `desk:transfer-*` 事件（见 `desk-service.md`）。主窗口已开启文件拖放，收到拖放事件且有活动连接时自动发送。界面已接入（见 `overview.md`），拖放目标元素需带 `data-file-drop-target` 属性（Wails v3.1.0 的 `EnableFileDrop` 约定）。

## 目录结构
```text
apps/desktop/internal/transfer/scan.go      Scan、FileEntry、ErrTooManyFiles、ErrNoFiles
apps/desktop/internal/transfer/sender.go    Sender、事件类型、错误分类
apps/desktop/internal/transfer/progress.go  SpeedMeter、CalculateRemainingSeconds、ProgressThrottle
apps/desktop/internal/deskservice/transfer.go    发送、取消、选择与拖放方法，传输事件推送
apps/desktop/internal/deskservice/receivedir.go  接收目录读取、选择与默认目录
```

## 总览
```ascii
+-------+  Scan  +--------+  PrepareFileUpload  +-----------+
| paths | -----> | Sender | ------------------> | desk-link |
+-------+        +--------+  UploadFile x N     +-----------+
                     |
                     | started, progress, finished
                     v
                +-------------+
                | DeskService |
                +-------------+
```

## Scan
| 输入 | 结果 |
| --- | --- |
| 文件路径 | 条目的 `RelativePath` 为文件名 |
| 文件夹路径 | 递归展开，`RelativePath` 为 `顶层名/子路径`，分隔符统一为 `/`，按目录顺序排列 |
| 同一批次内重名的顶层文件夹 | 第一个保持原名，后续依次为 `docs (1)`、`docs (2)`，比较忽略大小写（`Docs` 与 `docs` 视为重名），且不与本批次已用的顶层名（含顶层文件名）冲突；只改 `RelativePath` 的顶层段，顶层单个文件同名由接收端每次重新解析，发送端不改 |
| 符号链接、设备与管道等非普通文件 | 跳过，包括顶层路径与文件夹内的条目 |
| 总数超过 1000 | 返回 `ErrTooManyFiles`：`单次最多发送 1000 个文件，请分批发送`，遍历时提前终止 |
| 没有任何文件（含空输入、空文件夹） | 返回 `ErrNoFiles`：`没有可发送的文件` |
| 路径不存在或无法读取 | 返回带路径的错误 |

校验在任何网络调用之前完成。

## Sender
### 流程
```ascii
Start -> 占用批次 -> Scan -> PrepareFileUpload -> 返回 transferID
                                |
                                +--> 后台逐个文件 UploadFile：header，再按 256 KiB 分块
```
同一时刻只允许一批，进行中再次 `Start` 返回 `ErrTransferBusy`：`正在传输文件，请等待完成或取消后再发送`。`Start` 同步完成扫描与预检，返回对端的 `transferID`，上传在后台进行。

### 发送流程图
```ascii
+-----------------------------------------+ 已有批次进行中                         +-----------------+
| Start：占用批次                         |--------------------------------------->| ErrTransferBusy |
+-----------------------------------------+                                        +-----------------+
                     | 空闲
                     v
+-----------------------------------------+ 无文件或超过 1000                      +-------------------------------+
| Scan：展开文件夹，跳过非普通文件        |--------------------------------------->| ErrNoFiles 或 ErrTooManyFiles |
+-----------------------------------------+                                        | 释放批次，返回错误            |
                     | 通过                                                        +-------------------------------+
                     v
+-----------------------------------------+ 失败                                   +--------------------------------------------+
| PrepareFileUpload：文件数与总字节       |--------------------------------------->| local-N 回调 started 与 finished           |
+-----------------------------------------+                                        | ResourceExhausted 为 rejected，其余 failed |
                     | 通过                                                        +--------------------------------------------+
                     v
+-----------------------------------------+
| 返回 transferID，后台 runBatch          |
| 回调 started                            |
+-----------------------------------------+
                     | 每个文件
                     v
+-----------------------------------------+                                        +-------------------------------------------------------+
| 逐个文件顺序 UploadFile                 | 单个文件失败                           | 本地读取失败或其他错误则继续发送其余文件              |
| header，再按 256 KiB 分块               |--------------------------------------->| 会话类与磁盘不足错误则其余文件 cancelled，整批 failed |
| 回调 progress，每文件 250 ms 内最多一次 |                                        +-------------------------------------------------------+
+-----------------------------------------+
                     | 全部处理完
                     v
+-----------------------------------------+ Cancel 或 Interrupt                    +------------------------+
| 回调 finished                           |--------------------------------------->| 取消当前文件的流       |
| done、failed 或 cancelled               |                                        | 被控端删除未完成部分   |
+-----------------------------------------+                                        | 排队文件标记 cancelled |
                                                                                   +------------------------+
```

### 预检失败
预检失败时不返回错误，使用本地编号 `local-N` 回调一次 started 与 finished，界面可据此展示失败批次。

| 预检返回 | finished 状态 | 文案 |
| --- | --- | --- |
| `ResourceExhausted` | `rejected` | `对方磁盘剩余空间不足，已取消发送` |
| 其他错误（含服务不可用） | `failed` | 服务端消息，服务不可用时为 `未连接到 DeskLink 后台服务，请确认服务已启动` |

### 单个文件的错误分类
| 情况 | 该文件 | 剩余文件 |
| --- | --- | --- |
| 本地打开或读取失败 | `failed`，读取失败时取消该文件的流，由被控端删除未完成部分 | 继续 |
| 发送过程中文件大小变化 | `failed`，文案 `文件在发送过程中被修改`，取消该文件的流 | 继续 |
| `FailedPrecondition`（会话结束或对端未设置接收目录，含被控端令牌失效或会话结束时本机服务转换而来的情况） | `failed` | 标记 `cancelled`，整批 `failed`，文案 `会话已结束或对方未设置接收目录，已中止发送` |
| `NotFound`（transfer_id 失效） | `failed` | 同上，文案 `传输已失效，已中止发送` |
| `Unauthenticated`（只来自本机服务令牌失效，被控端的同名错误码已由本机服务转为 `FailedPrecondition`） | `failed` | 同上，文案 `本机服务认证失效，已中止发送` |
| `ResourceExhausted`（被控端写盘时磁盘空间不足） | `failed` | 同上，文案 `对方磁盘剩余空间不足，已取消发送` |
| 其他错误 | `failed`，文案 `发送失败: 服务端消息` | 继续 |

### 取消与中断
| 入口 | 行为 |
| --- | --- |
| `Cancel(transferID)` | 取消整批：当前文件的流被取消，被控端删除未完成部分；排队文件标记 `cancelled`；结束文案 `已取消发送`；transferID 不是当前批次时不做任何事 |
| `Interrupt(reason)` | 同上，结束文案为 reason；会话结束时 reason 为 `会话已结束，传输中断` |
| 应用退出（父上下文取消） | 同取消，文案 `已取消发送` |

### 结束状态
| 条件 | 整批状态 | 文案 |
| --- | --- | --- |
| 因会话类错误中止 | `failed` | 对应中止文案 |
| 有 `cancelled` 文件 | `cancelled` | 取消或中断文案 |
| 有 `failed` 文件 | `failed` | `N 个文件发送失败` |
| 全部成功 | `done` | 空 |

`failedCount` 为 `failed` 文件数，`fileCount` 为批次文件总数。

## 进度
| 项 | 规则 |
| --- | --- |
| 速度 | `SpeedMeter` 取最近 3 秒窗口内本批累计字节的变化除以经过时间，样本不足或时间没有推进时为 0 |
| 剩余时间 | 本批剩余字节除以速度，向上取整，单位秒；速度为 0 时为 -1，没有剩余字节时为 0 |
| 节流 | `ProgressThrottle` 对每个文件 250 ms 内最多回调一次；状态变化（running、done、failed、cancelled）立即回调并重新计时 |
| fileId | 批内按顺序编号 `f1`、`f2` 等，同一批内唯一 |

失败或取消的文件其已发送字节计入累计，未发送部分不再计入剩余字节，整批结束时剩余时间为 0。

## 接收目录
| 项 | 规则 |
| --- | --- |
| 读取 | `GetReceiveDirectory` 调用 `LocalTransferService.GetReceiveDirectory`，未设置返回空字符串 |
| 选择 | `PickReceiveDirectory` 弹出系统文件夹对话框后调用 `SetReceiveDirectory`；用户取消时不修改并返回当前目录 |
| 默认值 | 本机服务首次可用（节点状态流收到第一条消息）时，若接收目录为空则先创建目录再设置为系统下载文件夹下的 `DeskLink`，创建或设置失败只记录日志 |

下载文件夹解析：优先调用 `clipboard.GetKnownDownloadsDir`，Windows 经 `SHGetKnownFolderPath(FOLDERID_Downloads)` 取已知文件夹，跟随用户迁移后的位置；其余系统或查询失败时降级为主目录下的 `Downloads`（macOS 为 `~/Downloads`）。目录用 `os.MkdirAll(0o755)` 先创建，以便选择器和设置页直接显示该目录。

## 前端显示上限
传输面板每批最多渲染 `TRANSFER_VISIBLE_FILE_LIMIT`（50）个文件行，避免 1000 个文件全量渲染。文件行不超过 50 个时全部按原顺序显示。

超过 50 个时由 `selectVisibleRows` 按以下优先级挑选，直到凑满 50 个：
1. 进行中（`running`）的文件。
2. 失败与取消（`failed`、`cancelled`）的文件，以便显示后台 message。
3. 排队中（`queued`）的文件，按批内顺序。
4. 已完成（`done`）的文件补足剩余名额。

挑选完成后按文件在批内的原始顺序渲染，未显示的数量显示为"另有 N 个文件未显示"，N 为批内文件总数减去可见行数。

## 依赖变更
无新增第三方依赖；`golang.org/x/sys v0.48.0`（已在 `apps/desktop/go.mod`）新增用于 Windows 剪贴板读写。

## 测试
用例见 `test_cases/desktop/unit/file_transfer_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/transfer/`。
