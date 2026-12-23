# macOS 部署模块（macdeploy）
> 模块职责：描述 DeskLink 在 macOS 上的部署布局，管理系统服务与 Sunshine 用户会话配置、部署状态及安装记录
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（共享库，被 host-service 与 desktop 同时引用）
> 关联表：无
> 关联服务：desktop 部署页调用 NewLayout、QueryStatus；host-service internal/deploy 调用 BuildCorePlist、BuildSunshinePlist、WriteInstallRecord、RemovePauseMarker、WritePauseMarker、IsServiceNotLoaded、ValidateOwnedPath；internal/appwatch 调用 ReadInstallRecord、WriteInstallRecord、IsWatchPaused；internal/cleanup 调用 ValidateOwnedPath、IsServiceNotLoaded
> 需求来源：docs/prd.md 3.0 服务表、3.1 macOS 安装与卸载

## 总览
```ascii
+----------------------------------------+     +------------+
| desktop (internal/setup)               | --> |            |
| NewLayout, QueryStatus                 |     |            |
+----------------------------------------+     |            |
                                               |            |
+----------------------------------------+     |            |
| host-service internal/deploy           |     |            |
| BuildCorePlist, BuildSunshinePlist,    | --> |            |
| WriteInstallRecord, RemovePauseMarker, |     |            |
| WritePauseMarker, IsServiceNotLoaded,  |     |            |
| ValidateOwnedPath                      |     |            |
+----------------------------------------+     | macdeploy  |
                                               |            |
+----------------------------------------+     |            |
| host-service internal/appwatch         |     |            |
| ReadInstallRecord, WriteInstallRecord, |     |            |
| IsWatchPaused                          | --> |            |
+----------------------------------------+     |            |
                                               |            |
+----------------------------------------+     |            |
| host-service internal/cleanup          |     |            |
| ValidateOwnedPath, IsServiceNotLoaded  | --> |            |
+----------------------------------------+     +------------+
```

- 本包是纯 Go，不引用 tailscale 相关包，desktop 可以直接引用。
- 本包只生成内容与读写 DeskLink 自己的文件，不执行 launchctl load 或提权复制，desktop 只通过 osascript 以管理员权限调用 desk-link install，复制文件、写 plist 与 launchctl 加载由 host-service 完成。
- 版本号来自同级包 `packages/core/version`，`Makefile` 的 build 目标用 `-ldflags "-X .../version.Version=$(VERSION)"` 注入，`VERSION` 缺省取 `git describe --tags --always --dirty`，取不到为 `0.0.0-dev`。

## 常量与错误
| 名称 | 值或含义 |
| --- | --- |
| `CoreLabel` | `com.desklink.core`，desk-link 服务的 LaunchDaemon 标签 |
| `SunshineLabel` | `com.desklink.sunshine`，Sunshine 用户服务及旧系统服务的标签 |
| `AppBundleID` | `com.desklink.app`，应用标识 |
| `PrivacyLabel` | `com.desklink.privacy`，防窥辅助程序预留标签，清理时处理 |
| `ErrPathInvalid` | 路径不是 DeskLink 自己的路径，或部署根目录不是绝对路径 |
| `ErrNotDeployed` | 后台服务未部署，供调用方使用 |
| `ErrRecordMissing` | 安装记录文件不存在 |

## 部署布局
### 功能描述
`NewLayout(root)` 返回各部署文件的绝对路径。root 为空表示系统根 `/`，测试传临时目录。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/macdeploy` |
| 函数 | `func NewLayout(root string) (Layout, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| root | string | 否 | 为空表示 `/`；非空必须是绝对路径 | 只在测试中使用非空值 |

### 返回
| 方法 | 路径（相对 root） |
| --- | --- |
| HelperBinary | `/Library/PrivilegedHelperTools/com.desklink.core` |
| CorePlist | `/Library/LaunchDaemons/com.desklink.core.plist` |
| SunshinePlist | `/Library/LaunchDaemons/com.desklink.sunshine.plist`，旧版部署升级清理使用 |
| SunshineAgentPlist | `<DataDir>/launchd/com.desklink.sunshine.plist`，由 core 按 Aqua 会话加载 |
| DataDir | `/Library/Application Support/DeskLink` |
| SunshineBinDir | `<DataDir>/bin` |
| SunshineAppBundle | `<DataDir>/bin/Sunshine.app` |
| SunshineBinary | `<SunshineAppBundle>/Contents/MacOS/<SunshineExecutableName>` |
| WithSunshineExecutable(name) | 返回改用指定可执行文件名的布局，名称取自 Sunshine.app 的 `CFBundleExecutable`，只在约定名称不存在时由部署流程使用 |
| SunshineConfigDir | `<DataDir>/sunshine` |
| SunshineRuntimeDir | `<SunshineConfigDir>/runtime`，已登记 UID 的可写运行目录 |
| SunshineConfigFile | `<DataDir>/sunshine/sunshine.conf` |
| LogDir | `/Library/Logs/DeskLink` |
| InstallRecordFile | `<DataDir>/install.json` |
| PauseMarkerFile | `<DataDir>/watch-pause.json` |
| UserDataPaths(home) | `<home>/Library/Application Support/DeskLink`、`<home>/Library/Caches/com.desklink.app`、`<home>/Library/Logs/DeskLink`、`<home>/Library/Preferences/com.desklink.app.plist`、`<home>/Library/WebKit/com.desklink.app`（WKWebView 网站数据，含界面 localStorage），不加 root 前缀 |
| SystemPath(path) | 把带 root 的路径还原为系统根下的路径，plist 内容使用 |

部署后的文件布局（路径相对 root，括号内为 Layout 方法名）：

```ascii
<root>/
 +-- Library/
      +-- PrivilegedHelperTools/
      |    +-- com.desklink.core              HelperBinary，desk-link 服务程序，应用包外
      |
      +-- LaunchDaemons/
      |    +-- com.desklink.core.plist        CorePlist
      |    +-- com.desklink.sunshine.plist    SunshinePlist
      |
      +-- Application Support/DeskLink/       DataDir
      |    +-- bin/                           SunshineBinDir，部署时整个删除后重建
      |    |    +-- Sunshine.app/             SunshineAppBundle，完整的上游应用包
      |    |         +-- Contents/MacOS/<exe> SunshineBinary
      |    +-- sunshine/sunshine.conf         SunshineConfigDir 与 SunshineConfigFile
      |    +-- install.json                   InstallRecordFile，应用包路径与版本
      |    +-- watch-pause.json               PauseMarkerFile，更新期间的暂停标记
      |
      +-- Logs/DeskLink/                      LogDir
           +-- desk-link.log                  服务日志，run 模式写入，5 MiB 轮转保留 3 个备份
           +-- core.log, sunshine.log         launchd 捕获的标准输出与标准错误，不轮转

<home>/Library/                               UserDataPaths(home)，不加 root 前缀
 +-- Application Support/DeskLink
 +-- Caches/com.desklink.app
 +-- Logs/DeskLink                              桌面应用日志 desklink.log
 +-- Preferences/com.desklink.app.plist
 +-- WebKit/com.desklink.app                    WKWebView 网站数据（localStorage 等）
```

图注：DeskLink.app 本身不在 Layout 内，路径由 `install.json` 的 `appBundlePath` 记录。

Sunshine 常量：`SunshineBundleRelativePath = "Contents/Resources/Sunshine.app"` 是完整 Sunshine.app 在 DeskLink.app 内的相对路径；`SunshineExecutableName` 是其 `Contents/MacOS` 下的可执行文件名，当前值 `sunshine` 未经上游安装包核实（见 `docs/notes.md` 调查记录：Sunshine.app 可执行文件名），部署时找不到该文件会读取 `CFBundleExecutable` 解析实际名称，解析由导出函数 `ResolveSunshineExecutable` 完成，见下一节。上游 Sunshine.app 已签名公证且依赖 `../Frameworks`，只能整包使用，不能拆出可执行文件单独复制。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrPathInvalid` | root 是相对路径 | 调用方修正，不继续 |

## 自有路径校验
### 功能描述
`ValidateOwnedPath(path)` 供清理逻辑在删除前调用，保证只删除名字明确属于 DeskLink 的路径。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 |
| --- | --- | --- | --- |
| path | string | 是 | 绝对路径；任何一段都不是 `..`；至少一段以 `desklink` 或 `com.desklink` 开头（不区分大小写） |

### 返回
通过返回 nil，否则返回包装了 `ErrPathInvalid` 的错误。`/Library/Application Support`、`/Applications/Sunshine.app` 与含 `..` 的路径都被拒绝。

## 生成 plist
### 功能描述
`BuildCorePlist(layout)` 与 `BuildSunshinePlist(layout)` 返回 XML plist 内容，字符串值经 `encoding/xml` 转义。plist 内路径一律是系统根下的路径，不含测试 root 前缀。

### 返回
| 键 | core | sunshine |
| --- | --- | --- |
| Label | `com.desklink.core` | `com.desklink.sunshine` |
| ProgramArguments | `[HelperBinary, "run"]` | `[SunshineBinary, SunshineConfigFile]` |
| RunAtLoad / KeepAlive | true / true | false / false |
| WorkingDirectory | 不写 | Sunshine 可执行程序所在目录 |
| StandardOutPath / StandardErrorPath | `<LogDir>/core.log` | `/dev/null`，Sunshine 根据配置写用户运行日志 |
| LimitLoadToSessionType | 不写 | Aqua |
| HOME | 继承系统服务环境 | `<SunshineRuntimeDir>/home` |

Sunshine 的 RunAtLoad 与 KeepAlive 为 false：服务只加载不启动，由 desk-link 写好配置后启停（见 `docs/decisions.md`）。

### 异常与错误码
内容含 XML 不允许的字符时返回错误，不生成残缺内容。

## 查询部署状态
### 功能描述
`QueryStatus(ctx, layout, runner, expected)` 判断后台服务的部署状态，供启动时的部署页决定显示什么。版本号相同时还会对比服务程序内容，开发构建的版本号恒为 `0.0.0-dev`，只比版本号会让新构建沿用旧服务。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func QueryStatus(ctx context.Context, layout Layout, runner CommandRunner, expected ExpectedService) (DeployStatus, error)` |
| 入参 | `ExpectedService{Version, HelperSourcePath}`：Version 为应用版本号；HelperSourcePath 为应用内服务程序路径（`.app/Contents/Resources/desk-link`），为空时跳过内容比较 |
| 返回 | `DeployStatus{State, ServiceVersion, HasResidue}` |

### 状态
| State | 条件 |
| --- | --- |
| `unsupported` | 当前系统不是 darwin |
| `not-deployed` | HelperBinary 或任一必需 plist 缺失；此时 DataDir 或 LogDir 存在则 HasResidue 为 true |
| `outdated` | 执行 `<HelperBinary> version` 失败；输出首行去空白后与 expected.Version 不同；版本一致但已部署服务程序与 HelperSourcePath 的 SHA-256 不同（已部署文件读取失败同样视为不同） |
| `stopped` | 版本与内容一致，但 `launchctl print system/<label>` 对任一必需 label 非零退出 |
| `ready` | 以上都不满足 |

查询前先用 `ReadInstallRecord` 读取安装记录：读取成功且 `isSunshineSkipped` 为 true 时，必需文件只有 HelperBinary 与 CorePlist，只检查 CoreLabel，不检查 Sunshine plist 与 `system/com.desklink.sunshine`。记录缺失（`ErrRecordMissing`）、读取或解析失败，或记录中没有 Sunshine 用户且未跳过 Sunshine 时，按旧版部署检查两个系统 plist 与两个 label。读取记录失败不会让 `QueryStatus` 返回 error。

记录中有 Sunshine 用户时，核对完整 Sunshine.app 与用户会话 plist 是否存在，仅检查 core 的 system 域加载状态。采集权限和当前 Aqua 会话由权限查询单独判定。

内容比较流式读取两个文件计算 SHA-256；读取 HelperSourcePath 失败返回 error，读取已部署文件失败按 `outdated` 处理，`outdated` 结果仍带上 ServiceVersion。

### 业务流程
```ascii
+----------+  否   +----------------+
| darwin ? | ----> | unsupported    |
+----------+       +----------------+
     | 是
     v
+----------------+  缺失  +----------------------+
| 程序与 plist   | -----> | not-deployed(+残留)  |
+----------------+        +----------------------+
     | 齐全
     v
+----------------+  失败或不同  +----------+
| helper version | -----------> | outdated |
+----------------+              +----------+
     | 一致
     v
+----------------+  不同  +----------+
| 服务程序 SHA256| -----> | outdated |
+----------------+        +----------+
     | 相同或不比较
     v
+----------------+  非零  +---------+
| launchctl 两个 | -----> | stopped |
+----------------+        +---------+
     | 都成功
     v
   ready
```

### launchctl 权限
2026-12-05 在 macOS 26（Darwin 25.5.0）用普通用户（uid 501）实测：`launchctl print system/<label>` 对已加载的系统服务退出码 0，对未加载的服务退出码 113 并输出 `Could not find service`，不会因权限被拒。因此直接使用 `launchctl print`，不需要回退到 `launchctl list`。详见 `docs/notes.md`。`print` 只能区分"已加载"与"未加载"，不检查进程是否在运行。

### 异常与错误码
| 情况 | 处理方式 |
| --- | --- |
| 执行 helper 失败 | 返回 `outdated` 状态，不返回 error |
| 读取 HelperSourcePath 失败 | 返回 error |
| 读取已部署服务程序失败 | 返回 `outdated` 状态，不返回 error |
| 检查文件时遇到不存在以外的错误（如权限不足） | 返回 error |

## 命令执行
`CommandRunner` 接口的 exec 实现 `ExecRunner`：非零退出返回 `*ExitError`（含命令名、退出码、stderr 前 256 字节摘要），其他失败的错误信息同样带 stderr 摘要。

`IsServiceNotLoaded(err error) bool` 判断 `launchctl bootout` 的错误是否表示服务未加载，deploy 与 cleanup 共用这一条规则：

| 条件 | 结果 |
| --- | --- |
| 错误链中有 `*ExitError` 且退出码为 3、5 或 113 | true |
| `*ExitError` 的 stderr 含 Could not find 或 No such process | true |
| 其他 `*ExitError`、非 `*ExitError` 的错误、nil | false |

## core 运行意图与按需激活

core 延续现有 `system/com.desklink.core`、安装路径和 `RunAtLoad=true`。安装使用的 plist 将无条件 `KeepAlive=true` 替换为仅 `KeepAlive={SuccessfulExit:false}`，并在 `Sockets` 字典中声明 `Activation`。正常明确退出以进程码 0 表达有意结束，组件停止结果独立保存。异常非零退出可由 launchd 恢复。`SuccessfulExit` 条件与 socket 激活分别生效，禁止组合其他 KeepAlive 条件来模拟与运算。现有 macOS `launchd.plist(5)` 证据见调查目录 `lifecycle-evidence/launchd-plist-man.txt` 第 185、199 至 204 行。 [Apple launchd](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html)

| 对象 | 设计约束 |
| --- | --- |
| 激活 socket | `<DataDir>/core-activate.sock`。launchd 创建和持有监听端，`SockPathOwner=0`、`SockPathGroup=80`（admin）、`SockPathMode=432`（0660）。安装期复核固定父目录由 root 所有且授权客户端不可写。访问主体与现有 root:admin 0640 发现文件对齐。 |
| 进程侧 FD | core 在已安装模式调用 `launch_activate_socket("Activation", ...)` 接管已监听 FD，核验是约定的本地实例，释放 API 分配的数组和多余描述符。连接只用于唤醒，接收后立即关闭。FD 取得失败按真正部署或激活错误处理，旧 plist 引导更新。 [Apple launch_activate_socket](https://developer.apple.com/documentation/xpc/launch_activate_socket) |
| 卸载维护唤醒 | 同一 launchd job 通过 `WatchPaths` 订阅部署时登记的应用包路径，`StartInterval` 为 300 秒（2026-12-10 由 15 秒调整：15 秒会在用户退出后每 15 秒拉起一次 core），按当前安装记录补充检查；维护检查只轮询，不打开应用包所在目录，应用位于文稿等受隐私保护目录时也不重复告警。两种触发都只提示复核安装状态。路径通知可能漏报，休眠可能略过周期。重复唤醒交由同一 job 和同一检查任务处理。 |
| 运行意图 | `<DataDir>/runtime-intent.json`，root 所有、0600，受保护的同目录临时文件同步后原子替换。包含 `{bootSessionUUID, desiredState}`、当前明确停止的实例、请求和操作编号。重试时同时保留上一操作的实例及操作编号。合法开始和明确停止才更新意图，部署步骤可在已有管理员授权下初始化。 |

`unix.Sysctl("kern.bootsessionuuid")` 提供本次内核启动会话的 UUID。读取 socket FD 与 `launchctl print` 输出均只作资源和部署诊断。启动策略根据有效意图决定。 [Apple XNU 只读启动会话节点](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/kern/kern_sysctl.c)

| 当前启动会话与持久状态 | core 行为 |
| --- | --- |
| 有效记录的 UUID 属于上一次系统启动 | 在启动任何业务前持久写入本次 UUID 和 `active`，执行既有开机自启。 |
| 本次 UUID，`active` | 按既有策略恢复异常退出后的业务。 |
| 本次 UUID，`stopped`，当次停止已核实成功 | 短暂执行安装状态检查。存在本地激活连接时才开启有界认证入口。合法的显式启动请求把状态改为 `active` 后才启动业务。 |
| 本次 UUID，`stopped`，当次停止仍待核验或失败 | 短暂执行安装状态检查。本地连接开启的有界控制阶段只允许认证状态读取和显式停止重试。重试使用已安装 GUI 作业身份核验和清理遗留采集进程，保留 `stopped`。 |
| 记录缺失、损坏或 UUID 读取失败 | 记录实际原因。没有真实激活连接时完成一次短期安装检查即返回。收到本地连接才启动有界认证。UUID 有效时允许合法显式启动并重建记录。仍无法取得 UUID 时拒绝无从持久化的启动。 |

明确退出应先原子保存本次 UUID 的 `stopped`，再承诺受理停止。持久化失败时向桌面报告失败。及时接收并关闭已有激活连接，禁止停止中的进程受理启动请求。正常停止保留 job 和安装状态。若写入 `stopped` 后到进程退出前发生崩溃，launchd 可能创建一个短期替代进程，继续按同次启动的停止策略检查。安装、升级及卸载继续处理各自的注册与清理。升级已有部署时保留有效的同次启动停止意图。旧 `system/com.desklink.sunshine` 的迁移与 `gui/<UID>` 采集身份由 Sunshine 权限设计负责，见 [采集进程](../host-service/overview.md#明确退出和按需恢复)。

定时和路径触发可以临时唤醒现有 core 进程来维护卸载，正常在位检查完成即结束。应用移到有效新路径时更新现有安装记录，后续定时检查按新路径运行。路径提示可在下次授权部署时刷新。 维护等待期间收到明确打开连接时停止等待并进入认证。已移动的应用由现有副本查找器找到，Start 复核新路径的应用标识与废纸篓位置。维护保留 `stopped`、使用现有 job 及权限、无需增加常驻进程。检查与删除判定见 [退出后卸载](../host-service/overview.md#macos-明确退出后的卸载维护)。

部署状态分开记录 `installed`（文件和版本校验）、`loaded`（已知 core job 已加载）、`active`（认证的运行状态已就绪）。旧流程把 `launchctl print` 成功直接解释为后台运行正常的规则作废。`print` 成功只证明加载，实际冷启动、停止与恢复由 [桌面恢复流程](../desktop/setup.md#普通打开恢复) 核实。

本机隔离 `gui/501` 原型两次连接均启动新 PID，正常结束后 job 仍加载。证据见调查目录 `lifecycle-evidence/macos-socket-probe.log`。system 域实际部署、socket 属主与非授权用户拒绝、开机与休眠边界、停止后业务不恢复和短期维护进程的实际开销仍需核对。

用 `gui/501` 临时 job 分别验证定时和路径提示。改名后的新进程分别在约 14.93 秒和 10.03 秒读取到原路径不在位，两个 job 均保持已加载且无运行进程。仅监听路径的 job 在改名前也额外启动了一次。测试只执行假应用路径检查，观察到的延迟包含调度和冷启动，不能作为产品时限。原始日志见调查目录 `lifecycle-evidence/maintenance-probe.log`。

## 安装记录
### 功能描述
部署时保存 DeskLink.app 的路径与版本，服务据此监视应用包。文件为 `install.json`，权限 0644。

### 接口信息
| 函数 | 说明 |
| --- | --- |
| `ReadInstallRecord(layout) (InstallRecord, error)` | 读取；文件不存在返回 `ErrRecordMissing`，内容损坏返回解析错误 |
| `ReadTrustedInstallRecord(layout) (InstallRecord, error)` | 特权启动、安装、应用包监视和清理使用，从部署根目录逐级按目录描述符打开。校验目录与记录归属，拒绝他人可写目录、非普通文件、符号链接、硬链接和超过 64 KiB 的记录。不可信时保留部署 |
| `WriteInstallRecord(layout, record) error` | 先写同目录临时文件再 rename 覆盖，自动创建 DataDir |

### 返回
JSON 字段：`appBundlePath`（string）、`version`（string）、`installedAt`（RFC3339 时间）、`isSunshineSkipped`（bool，可选）。

`isSunshineSkipped` 为 true 表示部署时有意跳过 Sunshine（`install --allow-missing-sunshine` 且应用包缺少 Sunshine 程序），为 false 时不写入该字段。用户会话部署另外记录 `sunshineUser` 的 UID/GID 与已验签主程序的 SHA-256 `sunshineSignature` 及文件名 `sunshineExecutable`。appwatch 更改监视路径时保留这些字段。

## 暂停监视标记
### 功能描述
应用自我更新替换应用包前，写入暂停标记，服务在标记有效期内不把应用包消失判定为删除（prd 3.1 macOS 卸载第 8 条）。文件为 `watch-pause.json`，内容 `{"until":"<RFC3339>"}`。

### 接口信息
| 函数 | 说明 |
| --- | --- |
| `WritePauseMarker(layout, duration, now) error` | 写入 `now+duration`；duration 超过 `MaxPauseDuration`（30 分钟）截断；不大于 0 返回错误且不写文件 |
| `RemovePauseMarker(layout) error` | 更新完成后删除；文件不存在不报错 |
| `IsWatchPaused(layout, now) (bool, error)` | 文件不存在或已过期返回 false；内容损坏或缺 until 返回 false 与包装错误 |

### 业务流程
1. 应用更新前调用 `WritePauseMarker`，最长 30 分钟。
2. 服务每次检查应用包前调用 `IsWatchPaused`，为 true 则跳过本次判定。
3. 替换完成后调用 `RemovePauseMarker`；应用异常退出时标记到期自动失效。

### 异常与错误码
| 情况 | 处理方式 |
| --- | --- |
| 标记损坏 | `IsWatchPaused` 返回 false 与错误，调用方记录日志后按未暂停处理 |

## Sunshine 可执行文件名解析
`ResolveSunshineExecutable(ctx, runner CommandRunner, appBundle string) (string, error)` 是全项目唯一的 Sunshine.app 可执行文件名解析入口，部署流程（`internal/deploy`）与 desk-link 服务运行时定位（`internal/daemon`）共用，不得各自实现。

1. `<appBundle>/Contents/MacOS/sunshine` 是普通文件时直接返回 `SunshineExecutableName`，不执行外部命令。
2. 否则用 runner 执行 `plutil -extract CFBundleExecutable raw -o - <appBundle>/Contents/Info.plist`，去除首尾空白后校验：非空、不是 `.` 或 `..`、不含 `/`。
3. 校验通过后确认 `Contents/MacOS/<名称>` 是普通文件，返回该名称。

`plutil` 失败、名称非法、解析出的文件不存在时，返回包装了 `ErrSunshineExecutableMissing` 的错误；检查文件时的其他 IO 错误原样包装返回。`internal/deploy` 的 `ErrSunshineExecutableMissing` 是它的别名，部署错误保留 `部署失败:` 前缀。部署在解析出的名称不同于约定名称时用 `Layout.WithSunshineExecutable` 更新布局并记录告警，运行时定位用解析结果拼出可执行文件路径。

## 被 desk-link 服务引用的布局方法
desk-link 服务定位 Sunshine 时读取 `Layout.HelperBinary()`、`SunshineAppBundle()`、`SunshinePlist()`，用 `ResolveSunshineExecutable` 解析可执行文件名，并读取常量 `SunshineLabel`、`SunshineBundleRelativePath`，规则见 docs/modules/host-service/overview.md。服务模式下 `Layout.SunshineConfigDir()` 必须等于服务数据目录下的 `sunshine`，由 daemon 的单元测试断言。

## 应用包构建（make build-macos-app）
`scripts/build-macos-app.sh` 产出 `bin/DeskLink.app`。Sunshine.app 复制到 `SunshineBundleRelativePath`（`Contents/Resources/Sunshine.app`），Moonlight.app 复制到 `Contents/Resources/Moonlight.app`。使用 `ditto` 保留已有签名、符号链接与权限，对每个内置应用副本单独做严格验签。参数 `SUNSHINE_APP`、`MOONLIGHT_APP` 为空时跳过，路径不符合要求或签名校验失败时退出非 0。

完成资源和 `Info.plist` 后，先签名 desk-link 服务程序（`com.desklink.core`），再签名整个 DeskLink.app（`com.desklink.app`）。外层应用签名的标识与 `CFBundleIdentifier` 一致。签名和严格验签均通过后替换输出目录中的旧应用包。`Info.plist` 声明 `CFBundleLocalizations` 与 `CFBundleDevelopmentRegion` 为简体中文 `zh-Hans`，AppKit 据此为原生文件选择器选用简体中文。

`MACOS_SIGN_IDENTITY` 缺省或为 `-` 时使用本地 ad-hoc 签名，签名不带安全时间戳及 Hardened Runtime。可为该变量指定钥匙串中已有的 Developer ID Application 签名身份，构建将使用安全时间戳和 Hardened Runtime。公证属于后续发布步骤。本地 ad-hoc 签名的代码要求随构建内容变化，更新或重建后可能要重新授予 macOS 隐私权限。

版本规则：显式给 `VERSION` 时用该值；未给且 `SUNSHINE_APP` 为空时用开发版本 `0.0.0-dev`（部署允许缺少 Sunshine.app）；未给但 `SUNSHINE_APP` 非空时取 `git describe`。构建步骤见 `test_cases/desktop/manual/build_macos_app.md`，开发版本和签名回归用例分别见 `test_cases/desktop/regression/macos_app_dev_version.md` 与 `test_cases/desktop/regression/macos_app_bundle_identity.md`。

macOS 采集权限开发验收须内置带权限接口的完整维护版 Sunshine。当前已审定本地候选为提交 `89be477e5caeb6724b6ba83e515d7134b36dde9e`，归档及签名证据见 `docs/notes.md`。旧版返回 HTTP 404 时界面提示更新 Sunshine，并保持权限状态未确认。

## Sunshine 用户会话部署

用户确认的修复目标是让系统权限对应实际采集与键鼠投递进程。desk-link core 仍是现有 system LaunchDaemon，保留开机启动、tailnet、转发、认证与安装职责。授权安装时由 SystemConfiguration 的 `SCDynamicStoreCopyConsoleUser` 读取主控台 UID/GID，排除未登录、loginwindow、root 和系统账户，并核对该 UID 的 Aqua 登录域。首次部署或迁移旧部署时记录该 UID 及签名身份。覆盖安装保留已登记 UID。发现其他主控台用户时暂停采集，原用户重新登录或切回后恢复。没有可用 Aqua 会话时 core 可运行，采集状态为等待登录。 [Apple 主控台用户接口](https://developer.apple.com/documentation/systemconfiguration/scdynamicstorecopyconsoleuser(_:_:_:)) [LaunchAgents 与 LaunchDaemons](https://developer.apple.com/documentation/servicemanagement)

旧 `system/com.desklink.sunshine` 作废。管理员安装在校验新签名成品、用户会话和迁移来源后，停止旧服务与精确匹配的遗留自有进程，核实退出后再替换完整 Sunshine.app。新 plist 由 root 写入 `<DataDir>/launchd/com.desklink.sunshine.plist`，含固定程序、配置及独立 HOME 路径，只用于 `gui/<安装记录中的 UID>`，`RunAtLoad=false`、`KeepAlive=false`。安装仅引导 core；由 core 按需加载和启动 Sunshine。GUI 域尚未建立时保证不调用旧 root Sunshine，状态查询也不把 GUI 未登录当成安装缺失。卸载按已记录 UID 和程序路径清除自有 GUI job 与旧 system job。作业停止后复查加载状态，核实进程退出后才删除自有数据。进程枚举异常、作业查询失败或程序移除后仍有归属待确认的进程时保留数据，待核验后重试。 旧格式安装保留原有迁移入口。程序名未记载时从旧 Sunshine.app 解析。旧部署标记还在且无法还原程序路径时保留数据，要求恢复旧程序包后重试。已有用户会话 plist 时，必须先从可信安装记录核验 UID/GID，禁止以当前主控台用户接管。

| 对象 | 归属与约束 |
| --- | --- |
| `Sunshine.app`、plist、上级目录、控制配置与证书公钥 | 保持 root 所有且普通用户不可写。运行用户只读取所需程序和配置；仅配置路径、端口等无秘密内容可读 |
| `desklink-instance.json`、本地接口令牌、tailnet 账户状态 | 沿用现有 root 权限规则；令牌和 Sunshine Basic 认证凭据只在各自服务端及原有授权客户端使用 |
| `sunshine/runtime` | 专用 UID 所有，目录 0700，承载该实例可写的 Sunshine 状态、应用列表、日志与独立 HOME；单独限制写入范围 |
| `credentials/cacert.pem` 与 `credentials/cakey.pem` | 保留已有证书、公私钥内容与配对关系；公钥证书保持 root 所有，私钥文件仅授予该运行 UID 0600 访问，固定父目录仍由 root 所有。仅全新部署创建初始工作证书，已有任一材料残缺时报错 |

旧配对状态及应用清单按固定文件清单从可信旧目录迁移到新目录，不覆写已迁移的有效状态。复制只打开普通文件，拒绝符号链接、非受信目录或所有者，使用基于目录描述符且不跟随链接的打开与替换，应用所有权变更前先完成暂存文件校验。失败保留原账户、证书、配对与安装记录以便安全重试。root 不把 GUI 用户可写路径用作可执行、TLS 信任源或任意写入目标。服务需要读取用户日志等固定输入时，仅打开该目录下的有界普通文件。运行期调用 Sunshine 的凭据初始化命令也使用记录的 UID/GID 及隔离 HOME。

## 新部署布局目录树（M1 集成 T6）
应用包内置完整 `Sunshine.app`，部署时整包复制到 `DataDir/bin/Sunshine.app`，旧的 `Contents/Resources/sunshine/` 载荷位置已作废，见 docs/decisions.md 第 29 条。下图的 Sunshine LaunchDaemon 记录历史部署布局，用户会话部署以本节上方为准。

```ascii
/Applications/DeskLink.app/Contents/
 +-- MacOS/desklink
 +-- Resources/
      +-- desk-link                              服务程序，部署时复制为 HelperBinary
      +-- Sunshine.app/                          上游完整应用包，SunshineBundleRelativePath
      +-- Moonlight.app/                         上游完整应用包，桌面端内置位置

                    部署 desk-link install (root)
                              |
                              v
/Library/
 +-- PrivilegedHelperTools/com.desklink.core     HelperBinary
 +-- LaunchDaemons/
 |    +-- com.desklink.core.plist                RunAtLoad=true,  KeepAlive=true
 |    +-- com.desklink.sunshine.plist            RunAtLoad=false, KeepAlive=false
 +-- Application Support/DeskLink/
 |    +-- bin/Sunshine.app/                      整包复制，保留符号链接与权限
 |    +-- sunshine/sunshine.conf                 由 desk-link 选好端口后写入
 |    +-- install.json
 +-- Logs/DeskLink/desk-link.log                服务日志，详见 docs/modules/core/logging.md
```
