# 自动更新（updater）
> 模块职责：检查 GitHub Releases 的最新正式版，下载并校验安装包，会话结束后按平台替换应用
> 所属库：packages/core/updater
> 关联应用：apps/desktop（Wails 服务 `internal/update`）、apps/installer（`--silent` 静默覆盖模式）
> 需求来源：docs/prd.md 3.11

## 功能描述
| 功能 | 说明 |
| --- | --- |
| 检查更新 | 启动时检查一次，之后每 24 小时检查一次；自动检查可关闭，"立即检查"始终可用 |
| 版本比较 | 只认 Release 里的正式版（非 draft、非 prerelease、版本号无预发布后缀），仅当版本号高于当前版本才提示 |
| 下载与校验 | 下载本平台安装包，用同一 Release 的 `SHA256SUMS` 核对；不一致删除文件并报错 |
| 一起升级 | 一个 Release 的安装包含 DeskLink、Sunshine 分支与 Moonlight；更新器只查 DeskLink 的 Release，不查任何组件自身的更新源 |
| 会话中推迟安装 | 有会话（本机是控制端或被控端）时下载照常进行，安装等会话结束后自动开始 |
| Windows 替换 | 以 `--silent` 运行新的安装器，安装器自行申请一次 UAC，覆盖原安装目录并重启桌面应用 |
| macOS 替换 | 挂载 DMG，管理员授权后暂停应用包监视、替换 `/Applications/DeskLink.app`、恢复监视，再重新打开 |
| 失败处理 | 不自动回滚；安装失败时保留旧版本继续运行，并提示到 Releases 手动下载 |

## 流程
```ascii
+----------+  24h/启动  +-----------+  更高版本  +-----------+
| idle     | ---------> | checking  | ---------> | available |
+----------+            +-----------+            +-----------+
     ^                                                 |
     |                                                 | 用户点"下载并安装"
     |                                                 v
     |                                           +-------------+  校验失败  +--------+
     |                                           | downloading | ---------> | failed |
     |                                           +-------------+            +--------+
     |                                                 | 校验通过                ^
     |                                                 v                         |
     |                   有会话  +-----------------+  无会话  +------------+  失败 |
     +-----------------------<-- | waiting-session | -------> | installing | -----+
                                 +-----------------+          +------------+
```

## 接口信息
### 包 `updater`
| 对象 | 说明 |
| --- | --- |
| `Updater` | 状态机与调度器，方法 `Start`、`CheckNow`、`StartUpdate`、`SetAutoCheck`、`GetStatus`、`Close` |
| `ReleaseSource` | 获取最新正式版，`GitHubSource` 为生产实现 |
| `Downloader` | 下载安装包与校验文件、核对 SHA-256、失败删除 |
| `Installer` | 按平台替换应用，`WindowsInstaller`、`MacInstaller` 为生产实现 |
| `SessionProbe` | 查询是否有会话，`SessionCounter` 记录本机作为控制端的会话，`AnyProbe` 组合多个探测 |
| `Store` | 保存"自动检查"开关与"待确认的安装"记录，`FileStore` 存为用户配置目录下的 `update.json` |

### 命名约定
| 项 | 约定 |
| --- | --- |
| Windows 安装包 | `DeskLink-Setup-<版本>-windows-x64.exe`，版本不带 `v` |
| macOS 安装包 | `DeskLink-<版本>-macos-universal.dmg` |
| 校验文件 | 名为 `SHA256SUMS`，每行 `<64 位十六进制>  <文件名>`，文件名前可带 `*` |
| 版本号 | 取 Release 的 `tag_name`，允许前缀 `v`，格式 `主.次.修订`，开发构建 `0.0.0-dev` 不检查更新 |

## 入参要求
| 参数 | 要求 |
| --- | --- |
| `Options.CurrentVersion` | 当前版本，必填 |
| `Options.Source`、`Downloader`、`Installer`、`Probe`、`Store` | 必填，测试注入假实现 |
| `Options.Interval` | 检查间隔，默认 24 小时 |
| `Options.SessionPollInterval` | 等待会话结束时的探测间隔，默认 5 秒 |
| `Options.QuitApp` | 安装完成需要退出本进程时在独立协程中调用（退出链路会调用 `Close` 等待后台任务），可为空 |
| 下载地址 | 必须是 https，除非 `Downloader.IsInsecureAllowed` 为真（仅测试使用） |

## 返回
`Status` 字段：`state`、`currentVersion`、`latestVersion`、`releaseNotes`、`releaseUrl`、`downloadedBytes`、`totalBytes`、`lastCheckedAt`、`isAutoCheckEnabled`、`message`、`errorMessage`、`installResultMessage`、`isInstallResultFailed`。`message` 是可直接展示的中文提示；`installResultMessage` 是启动核对上次安装得到的结果提示，与检查状态分开存放。

## 业务规则
1. 启动时先读取"待确认的安装"记录：记录的目标版本等于当前版本，提示"已更新到 {版本}"；不等于，提示"上次更新到 {版本} 没有完成，已保留当前版本，请到 Releases 手动下载"；之后清除记录。结果写入 `installResultMessage`（未完成时 `isInstallResultFailed` 为真），检查、下载等流程不修改它，只在 `DismissInstallResult` 或下一次安装成功时清除。
2. 自动检查关闭时，启动与定时都不检查；`CheckNow` 不受影响。
3. 检查失败（网络、限流、缺少本平台安装包或校验文件）只更新 `errorMessage`，状态回到 idle，不弹出新版本提示。Release 不存在（404）视为没有新版本。
4. 只有 `available` 状态（或检查后仍可用的 `failed`）才能 `StartUpdate`；同一时刻只有一个下载或安装流程，重复调用返回 `ErrBusy`。
5. 下载完成并校验通过后，每个探测周期查询一次会话；有会话时状态为 `waiting-session`，提示"会话结束后将自动安装更新"；会话结束立即进入 `installing`。探测出错按没有会话处理并记录日志（会话依赖本机服务，服务不可达时不存在由它承载的会话）。
6. 安装前写入"待确认的安装"记录；安装成功后调用 `QuitApp`（macOS 先启动延迟重开）；安装失败清除记录与安装包，状态 `failed`，`message` 为"更新安装失败，当前版本继续运行，请到 {Release 地址} 手动下载"。
7. macOS 管理员授权被取消（osascript -128）时，状态回到 `available`，提示"已取消管理员授权，更新未安装"。

## 校验失败
下载的文件大小与 Release 记录不同，或 SHA-256 与 `SHA256SUMS` 不一致，立即删除文件，返回 `ErrChecksumMismatch`，文案固定为"下载的更新文件校验失败，已删除，请稍后重试"。

下载开始前删除下载目录里其他版本的子目录（只处理目录名是版本号的子目录），避免旧安装包累积。

## 平台替换细节
### Windows
1. `WindowsInstaller` 以 `<安装包> --silent` 启动，等待进程退出；退出码非 0（含 UAC 被拒绝）视为失败。
2. 安装器 `--silent`：自提权，读取卸载项得到原安装目录（没有已有安装时失败，静默模式只做覆盖），保留桌面快捷方式的现有状态，复用安装引擎（失败自动回滚到旧版本），结束后以普通权限启动桌面应用，退出码 0 成功、1 失败。
3. 安装引擎会结束安装目录下的全部进程，因此发起更新的桌面进程会被安装器结束；结果由下次启动时的"待确认的安装"记录判定。

### macOS
1. 校验通过后以 `hdiutil attach -nobrowse -readonly -mountpoint` 挂载 DMG，要求其中有 `DeskLink.app`，结束后无论成败都 `hdiutil detach`。
2. 当前应用包路径必须是已安装位置（不在 `/Volumes/`、不含 `/AppTranslocation/`），否则返回 `ErrBundleNotInstalled`。
3. 一次 osascript 管理员授权内执行：`desk-link pause-watch`；退出时无论成败 `desk-link resume-watch`；`ditto` 新应用到同目录暂存路径，恢复原属主；原应用改名为备份，暂存路径改名到原路径，失败时把备份改回；删除备份。
4. 成功后启动一个脱离当前进程的 `sleep 1; open -n <应用包>`，随后调用 `QuitApp`。新版本启动后由既有的部署状态检查完成服务升级与"更新后重新授权"。
5. DMG 由 Go 下载，没有隔离属性，替换后的应用不会再触发 Gatekeeper 的首次打开提示。

## 异常与错误
| 错误 | 触发条件 |
| --- | --- |
| `ErrChecksumMismatch` | 大小或 SHA-256 不一致 |
| `ErrAssetMissing` | Release 缺少本平台安装包或 `SHA256SUMS`，或校验文件没有安装包条目 |
| `ErrBusy` | 已有下载或安装流程 |
| `ErrNoUpdate` | `StartUpdate` 时没有可用的新版本 |
| `ErrBundleNotInstalled` | macOS 应用包不在已安装位置 |
| `ErrInstallCanceled` | macOS 用户取消管理员授权 |
| `ErrInsecureURL` | 下载地址不是 https |

## 不做
- 不做增量更新与断点续传。
- 不做自动回滚到旧版本。
- 不对 Sunshine 与 Moonlight 单独检查或提示更新。
- 控制端会话的接入点 `SessionCounter.Begin` 随控制端界面接入（见 decisions.md 决定 22）。

### 桌面明确退出

关闭后拒绝新检查、自动检查调度和下载安装。正在执行的手动检查与已有后台任务共享取消信号。台前原生退出线程发起关闭，后台协调等待已登记任务结束。
