# 应用包删除监视模块（appwatch）
> 模块职责：监视 DeskLink.app 是否被用户删除，应用包消失后等待 60 秒，再查找废纸篓以外的副本，找不到才确认删除并触发清理回调
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：读取 packages/core/macdeploy 的安装记录、暂停标记与命令执行接口；确认删除后的清理由 docs/modules/host-service/cleanup.md 的执行器完成
> 需求来源：docs/prd.md 3.1 macOS 卸载第 1 至 4 条、第 8 条，验收标准 3、4

## 总览
```ascii
+-------------+  变化信号   +-----------+  事件   +-------+
| EventSource | ----------> |           | ------> | Judge |
| (kqueue)    |             |  Watcher  |         +-------+
+-------------+  轮询 10 秒 |           |  动作       |
                ----------> |           | <-----------+
+-------------+             +-----------+
| 暂停标记    | -> IsWatchPaused  |  |
| install.json| -> InstallRecord  |  | FindCopies
+-------------+                   |  v
                                  | +------------------+
                                  | | SystemCopyFinder |
                                  | +------------------+
                                  v
                       OnConfirmDelete(ctx)
```

- Judge 是纯逻辑状态机，不访问文件系统与时间源；Watcher 负责读取文件、管理 60 秒定时器并执行动作。
- Watcher 通过 `Clock` 与 `EventSource` 注入时间与文件事件，测试用假时钟与假信号源。

## 判定规则
### 功能描述
状态机有三个状态：watching（应用包在位）、waiting（等待期内）、paused（更新期间暂停）。

| 当前状态 | 输入事件 | 输出动作 | 新状态 |
| --- | --- | --- | --- |
| watching | AppMissing | StartWait | waiting |
| waiting | AppPresent（从废纸篓放回） | CancelWait | watching |
| waiting | WaitExpired，副本非空 | Rewatch(按路径排序的第一个副本) | watching |
| waiting | WaitExpired，副本为空 | ConfirmDelete | watching |
| watching 或 waiting | PauseOn | waiting 时 CancelWait | paused |
| paused | PauseOff | Recheck（立即重新检查一次） | watching |
| paused | PauseOn | 无 | paused |

其余组合（例如 watching 收到 WaitExpired、paused 收到 AppMissing）一律忽略，不产生动作。

状态机示意：

```ascii
+----------+  (1) AppMissing / StartWait   +---------+
| watching | ----------------------------> | waiting | --(3) 副本非空 / Rewatch--> watching
|          | <---------------------------- |         | --(4) 副本为空 / ConfirmDelete--> OnConfirmDelete
+----------+  (2) AppPresent / CancelWait  +---------+
    |   ^                                       |
    |   |                                       |
(5) |   | (6)                               (7) |
    v   |                                       v
+-----------------------------------------------------+
|                       paused                        |
+-----------------------------------------------------+
```

图注：(3) 与 (4) 都发生在 WaitExpired，按副本是否为空区分；(5) 与 (7) 是 PauseOn，(7) 同时 CancelWait；(6) 是 PauseOff，动作为 Recheck 并回到 watching；paused 收到 PauseOn 不产生动作。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch` |
| 构造 | `func NewJudge() *Judge` |
| 处理 | `func (judge *Judge) Handle(event Event) []Action` |
| 常量 | `DeleteConfirmWait = 60 * time.Second`，`PollInterval = 10 * time.Second` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| event.Kind | EventKind | 是 | AppPresent、AppMissing、PauseOn、PauseOff、WaitExpired 之一 | 输入事件 |
| event.Copies | []string | 否 | 只在 WaitExpired 使用 | 废纸篓以外找到的副本路径 |

### 返回
动作列表，类型为 StartWait、CancelWait、Rewatch、ConfirmDelete、Recheck；Rewatch 带 `NewPath`。传入的 `Copies` 不会被修改。

## 副本查找
### 功能描述
`SystemCopyFinder.FindCopies` 在等待期满后查找废纸篓以外的 DeskLink.app：

1. 执行 `mdfind 'kMDItemCFBundleIdentifier == "com.desklink.app"'`，失败只记日志，不影响后面的目录扫描。
2. 始终扫描 `<root>/Applications` 与 `UsersRoot` 下每个用户的 `Applications`，跳过 `Shared` 与以 `.` 开头的用户目录。
3. 扫描最多 3 层（`Applications/Tools/DeskLink.app` 为 2 层），遇到 .app 不再进入其内部，不进入以 `.` 开头的目录。
4. 每个候选读取 `Contents/Info.plist`，`CFBundleIdentifier` 必须等于 `com.desklink.app`；任何路径段为 `.Trash` 或 `.Trashes` 的候选排除。
5. 结果去重并按路径排序。

Spotlight 返回的候选已按标识匹配，所以 Info.plist 是二进制格式而无法解析时仍接受；目录扫描得到的候选无法解析时拒绝。

### 接口信息
| 项 | 值 |
| --- | --- |
| 接口 | `type CopyFinder interface { FindCopies(ctx context.Context) ([]string, error) }` |
| 实现 | `SystemCopyFinder{Layout, Runner, UsersRoot, Logger}` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Layout | macdeploy.Layout | 是 | 由 `NewLayout` 创建 | 取 `Layout.Root()` 下的 `Applications` 与默认 `Users` |
| Runner | macdeploy.CommandRunner | 否 | 为 nil 时不查询 Spotlight | 执行 mdfind，测试用假实现 |
| UsersRoot | string | 否 | 为空取 `<root>/Users` | 用户主目录的父目录 |
| Logger | *slog.Logger | 否 | 为 nil 时丢弃日志 | 记录 mdfind 失败与读取目录失败 |

### 返回
副本路径列表（去重、排序）。只有 ctx 被取消时返回错误；mdfind 与目录读取失败只记日志。

## 监视器
### 功能描述
`Watcher.Run` 的流程：

1. 读取安装记录；记录缺失或损坏时按应用包已消失处理，直接进入等待期与副本查找。
2. 启动时立即检查一次，覆盖关机期间被删除的情况。
3. 之后由文件事件信号、每 10 秒一次的轮询、等待期定时器驱动。
4. 每次检查先读暂停标记：有效则输入 PauseOn；标记消失或过期且状态为 paused 时输入 PauseOff，并在同一次检查里继续判断应用包。
5. 应用包在位的判定：路径不在废纸篓内、`Contents/Info.plist` 存在且标识为 `com.desklink.app`。Info.plist 格式无法解析或读取出错时无法确认，按在位处理，避免误删。
6. 等待期满先复查一次暂停与在位状态，再查找副本；副本查找失败不删除，重新开始一个等待期。
7. Rewatch 时把新路径写回 install.json（保留版本号与安装时间；记录缺失时安装时间取当前时刻）并切换监视路径。
8. ConfirmDelete 时调用 `OnConfirmDelete`，Run 随之返回；回调返回错误时 Run 返回包装后的错误。ctx 取消时返回 nil。

事件信号源：macOS 用 kqueue 监视应用包的父目录（NOTE_WRITE、NOTE_DELETE、NOTE_RENAME）与应用包目录本身，用 EVFILT_USER 唤醒循环以便立即关闭；路径不存在或父目录被删时退回 10 秒轮询。其他平台只有轮询。信号只表示"需要重新检查"，多次变化合并为一次。

### 接口信息
| 项 | 值 |
| --- | --- |
| 构造 | `func NewWatcher(options WatcherOptions) (*Watcher, error)` |
| 运行 | `func (watcher *Watcher) Run(ctx context.Context) error` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Layout | macdeploy.Layout | 是 | `Root()` 不为空 | 安装记录与暂停标记的位置 |
| Finder | CopyFinder | 是 | 不为 nil | 等待期满后查找副本 |
| OnConfirmDelete | func(ctx) error | 是 | 不为 nil | 确认删除后调用一次 |
| Clock | Clock | 否 | 为 nil 用系统时钟 | 测试注入假时钟 |
| Logger | *slog.Logger | 否 | 为 nil 丢弃日志 | 状态变化与失败的日志 |
| EventSource | EventSource | 否 | 为 nil 用平台默认 | 测试注入假信号源 |

### 返回
`NewWatcher` 在缺少必填项时返回错误。`Run` 在确认删除并完成回调后返回 nil，ctx 取消返回 nil，回调失败返回错误。

### 异常与错误码
| 场景 | 处理方式 |
| --- | --- |
| 安装记录缺失或损坏 | 记警告，按应用包已消失处理 |
| 暂停标记损坏 | 记警告，按未暂停处理 |
| kqueue 创建或注册失败 | 记警告，降级为轮询 |
| 副本查找失败 | 记错误，不删除，重新等待 60 秒 |
| 写回安装记录失败 | 记错误，继续监视新路径 |
| Info.plist 无法确认标识 | 记警告，按在位处理 |

## 目录结构
```text
apps/host-service/internal/appwatch/
  appwatch.go        常量、Clock、EventSource 接口、Info.plist 标识读取
  judge.go           判定状态机
  finder.go          副本查找器
  watcher.go         监视器
  events_darwin.go   kqueue 信号源
  events_other.go    非 macOS 的纯轮询信号源
```

## 待接入
`daemon.Run` 尚未启动 Watcher，也未把 `OnConfirmDelete` 接到 cleanup.Run，接入由后续任务完成；接入时应在回调后按 cleanup 报告决定是否让服务退出。
