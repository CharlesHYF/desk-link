# Windows 安装器总览（installer）
> 模块职责：DeskLink Windows 安装器的入口、Wails 绑定服务，以及复用桌面前端的安装与卸载界面
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer
> 关联表：无
> 关联服务：安装与卸载 desk-link、desk-link-sunshine 两个 Windows 服务
> 需求来源：docs/prd.md 3.1 安装、卸载与组件管理中的 Windows 安装与卸载

## 当前状态
入口、Wails 绑定服务 `InstallerService` 与界面接入已完成：窗口加载桌面前端的 `/#/installer` 与 `/#/uninstaller` 页面（四步安装向导与卸载向导），安装与卸载引擎经服务异步执行并向界面推送进度。离线组件包由 `make bundle` 生成后内嵌，没有内嵌组件包时安装页显示"没有可用的离线组件包"。会话探测目前用 `teardown.NoSessionProbe`，host-service 暴露会话状态接口后替换。

## 目录结构
```text
apps/installer/
  cmd/desklink-setup/main.go   安装器入口：参数解析、提权、临时副本卸载、日志、Wails 应用与窗口
  internal/app/service.go      InstallerService：绑定到前端的安装、卸载与目录校验服务
  internal/app/types.go        服务的请求、响应与事件载荷类型
  internal/app/relaunch.go     卸载程序复制到临时目录所需的路径判断与文件复制
  internal/winsys/             Windows 系统适配层，见 winsys.md
```
界面不在本应用内：`apps/desktop` 的 `desktop.FrontendAssets()` 提供内嵌的前端页面，`apps/installer/go.mod` 用 `replace ../desktop` 引用它，`make build-installer` 先构建前端。

## 安装器入口
### 功能描述
入口按命令行参数决定模式，必要时先以管理员身份重新启动，再创建 720 x 520 不可缩放的 Wails 窗口：安装模式加载 `/#/installer`，卸载模式加载 `/#/uninstaller`。

### 入参要求
| 参数 | 模式 | 说明 |
| --- | --- | --- |
| 无 | 安装 | 加载 `/#/installer`；自身文件名为 `uninstall.exe`(不区分大小写)时改为卸载，用于直接双击安装目录内的卸载程序 |
| `--silent` | 静默覆盖安装 | 不创建窗口，由自动更新启动；见下文"静默覆盖模式" |
| `--uninstall` | 卸载 | 加载 `/#/uninstaller`，由开始菜单与"应用和功能"的卸载命令传入 |
| `--uninstall --from-temp` | 临时副本卸载 | 内部参数，表示当前进程已是复制到临时目录的副本 |

其他参数、单独的 `--from-temp`、`--silent` 与卸载参数同时出现，都报错，退出码 2；自身文件名为 `uninstall.exe` 时 `--silent` 同样报错。参数解析与模式判定是纯函数 `parseLaunchMode(args, isUninstallerExe)`，`isUninstallerExe` 由 `layout.IsUninstallerExe(os.Executable())` 按自身文件名得出。

### 业务流程
```text
解析参数(含自身文件名) --> 创建日志 --> 未提权? --是--> RelaunchElevated(同参数) --> 退出
                              |                 |
                              否                用户拒绝 UAC: 记日志，退出码 1
                              v
          卸载模式且自身在安装目录内? --是--> 复制自身到 %TEMP%\DeskLink-Uninstall-<pid>.exe
                              |                 以 --uninstall --from-temp 启动副本 --> 退出
                              否
                              v
                   创建 Wails 应用与窗口 --> 窗口关闭
                              |
          --from-temp? --是--> ScheduleDeleteOnReboot(自身)
```
- 非 Windows 平台不提权，便于在开发机上查看界面；此时 `winsys.NewSystem` 失败，安装与卸载推送 Reason 为"仅支持 Windows"的失败事件
- 日志写到 `%TEMP%\DeskLink\setup-<YYYYMMDD-HHMMSS>.log`（安装）或 `uninstall-<YYYYMMDD-HHMMSS>.log`（卸载），回滚不会删除；日志无法创建时只写标准错误，失败事件的 LogPath 为空
- 卸载程序自身位置的判断：优先取卸载项登记的 InstallLocation，没有登记时取自身所在目录并要求存在 `desklink-install.json`
- 复制副本或启动副本失败时记录日志并直接在原位置运行，此时引擎会把自身登记为重启后删除

### 静默覆盖模式
- 触发：桌面应用的自动更新下载新安装器后以 `--silent` 运行（docs/prd.md 3.11），安装器按常规流程自提权，用户只看到一次 UAC。
- 行为：读取卸载项得到原安装目录，沿用该目录；原来有桌面快捷方式就保留，没有就不新建；复用安装引擎，失败自动回滚到旧版本；进度只写日志，不推送事件。
- 没有已有安装时失败（原因"静默更新只支持覆盖安装，没有找到已安装的 DeskLink"），不做全新安装。
- 结束后无论成败都以普通权限启动桌面应用：成功是新版本，失败时已回滚为旧版本，由桌面应用启动时读取"待确认的安装"记录提示失败。
- 日志文件名与安装相同，为 `setup-<时间>.log`。

### 返回
进程退出码：0 正常关闭、已交给提权后的新进程或静默更新成功，1 用户拒绝 UAC、无法读取自身路径、前端页面读取失败、Wails 运行失败或静默更新失败，2 命令行参数错误。

## InstallerService
### 功能描述
`internal/app` 的 `InstallerService` 通过 Wails v3 绑定给前端，前端用 `Call.ByName("github.com/CharlesHYF/desk-link/apps/installer/internal/app.InstallerService.<方法>")` 调用，不生成绑定代码。依赖全部经 `app.Options` 注入：`winsys.System`、离线组件包 `app.Payload`、会话探测器 `teardown.SessionProbe`、事件推送、目录选择、启动进程与退出函数。同一时刻只执行一个安装或卸载，重复调用返回 `ErrBusy`。

### 接口信息
| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| GetInstallInfo | 无 | InstallInfoResponse{ProductVersion, DefaultInstallDir, IsUpgrade, PreviousVersion, RequiredBytes, Components[]{ID, Name, Version, License}} | 已安装时 IsUpgrade 为 true，DefaultInstallDir 为已有安装目录 |
| GetLicenseText | componentID | string | componentID 为 product 返回产品 GPL-3.0 全文，其余返回组件许可文本 |
| ValidateInstallDir | ValidateInstallDirRequest{Path} | ValidateInstallDirResponse{NormalizedPath, FreeBytes, IsEnough, ErrorMessage} | 归一化目录（D:\Apps 变为 D:\Apps\DeskLink）并查询空间；目录不可用时 ErrorMessage 非空 |
| BrowseInstallDir | 无 | string | 目录选择对话框，用户取消返回空字符串 |
| Install | InstallRequest{InstallDir, CreateDesktopShortcut} | error | 异步执行 `setup.Run`，已有任务时返回 ErrBusy |
| LaunchDesktop | 无 | error | 经 `winsys.LaunchUnelevated` 以普通权限启动 `Layout.DesktopExe`，不使用管理员身份 |
| GetUninstallInfo | 无 | UninstallInfoResponse{HasActiveSession, InstallDir} | 安装目录取自卸载项登记，会话探测失败按没有会话处理 |
| Uninstall | UninstallRequest{KeepData} | error | 异步执行 `teardown.Run`，已有任务时返回 ErrBusy |
| Quit | 无 | 无 | 退出安装器 |

### 事件
| 事件 | 载荷 | 说明 |
| --- | --- | --- |
| installer:progress | progress.Progress（字段名为 StepID、Title、State、Percent、Message） | 每个安装步骤开始、完成、失败、跳过各推送一次 |
| installer:finished | InstallFinishedResponse{IsSuccess, Reason, FailedStepID, LogPath} | 失败时 Reason 为面向用户的原因，LogPath 为诊断日志路径 |
| uninstaller:progress | progress.Progress | 同安装 |
| uninstaller:finished | UninstallFinishedResponse{IsSuccess, Reason, Leftovers[]{Item, Reason, ManualAction}, KeptDataDirs, RebootRequired, LogPath} | 前置校验失败（例如不是 DeskLink 安装目录）时 IsSuccess 为 false 且 Reason 非空 |

前端用 JSON 键：响应与结束事件为 camelCase（如 `isSuccess`、`failedStepId`），进度事件沿用 `progress.Progress` 的 Go 字段名，由前端适配器转换。

### 业务流程
```text
前端 Install --> acquire 任务位 --失败--> ErrBusy
                      |
                      v
              goroutine: 取组件包与系统接口 --> layout.New --> setup.Run
                      |                                           |
                      |                              进度 --> installer:progress
                      v
        成功: 记录安装目录          失败: setup.InstallError 取 Reason/StepID/LogPath
                      |
                      v
              installer:finished --> 释放任务位
```
- 组件包不可用、非 Windows 平台、安装目录无效都不返回 error，而是推送失败的结束事件，界面统一在进度页显示原因
- goroutine 内的 panic 被捕获并按失败事件推送
- 应用退出时 `ServiceShutdown` 先拒绝新任务并取消正在执行的任务，再等待任务结束(含安装回滚、卸载残留汇总)，等待上限为 `Options.ShutdownTimeout`(默认 2 分钟)，超时记录日志后返回；回滚使用不受取消影响的上下文，保证已写入的文件、服务、规则与注册表项被撤销
- `ValidateInstallDir` 的可用空间判断为"组件包大小 + uninstall.exe 大小 + 64 MiB"，与安装引擎的检查一致；`GetInstallInfo.RequiredBytes` 为"组件包大小 + uninstall.exe 大小"，三处都经 `setup.RequiredInstallBytes` 计算；已有安装时选择其他目录会返回"覆盖安装必须使用原安装目录"
- 全新安装时 `ValidateInstallDir` 与 `setup.Run` 都拒绝已存在且非空的安装目录（`ErrInstallDirNotEmpty`，界面提示"所选目录已存在且不为空"），因为卸载会整体删除安装目录；覆盖安装不受影响，详见 `setup.md`

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| ErrBusy | 已有安装或卸载正在执行 | Install 与 Uninstall 直接返回 |
| ErrShuttingDown | 应用已进入退出流程 | Install 与 Uninstall 直接返回 |
| ErrPayloadUnavailable | 没有内嵌离线组件包 | GetInstallInfo 等返回错误，Install 推送失败事件 |
| ErrSystemUnavailable | `winsys.NewSystem` 失败（非 Windows） | Install 与 Uninstall 推送 Reason 为"仅支持 Windows"的失败事件 |

## 测试
单元测试与源码同目录：`cmd/desklink-setup/main_test.go` 覆盖参数解析(含 uninstall.exe 双击进入卸载模式)、日志文件名、页面地址与提权判断，`internal/app/service_test.go` 用 `winsysfake` 与假组件包覆盖服务，用例见 `test_cases/installer/unit/app_test_cases.md`。窗口创建与提权依赖 Wails 运行时和 Windows，验收方式是 `GOOS=windows go build ./apps/installer/cmd/desklink-setup` 与 CI 构建矩阵。

## 安装布局、进度与离线组件包
安装器的纯 Go 基础包，不依赖 Windows API，已有单元测试；安装与卸载流程、系统调用层与界面接入后复用它们。

```text
apps/installer/
  internal/layout/             安装路径、服务与防火墙规则定义、所有权判定
  internal/progress/           安装与卸载共用的进度类型与步骤标题
  internal/payload/            离线组件包：清单、打开校验、逐文件校验解压、go:embed 入口
  cmd/desklink-bundle/main.go  组装离线组件包的命令行工具
```

详见 `layout.md`（layout 与 progress）与 `payload.md`（payload 与 desklink-bundle）。

## Windows 系统适配层
安装与卸载引擎通过 `internal/winsys` 的接口操作服务、防火墙、注册表、快捷方式、进程与文件权限，真实实现只在 Windows 编译，引擎测试使用 `winsysfake`。接口、行为与测试见 `docs/modules/installer/winsys.md`，用例见 `test_cases/installer/unit/winsys_test_cases.md`。

## Windows 卸载引擎
卸载引擎在 `internal/teardown`，按卸载步骤停止并删除 DeskLink 的服务、防火墙规则、程序文件、快捷方式、卸载项与数据，单步失败时继续并返回残留报告。步骤表、残留处理与会话探测见 `docs/modules/installer/teardown.md`，用例见 `test_cases/installer/unit/teardown_test_cases.md`。

## 安装引擎
`internal/setup` 实现全新安装、覆盖安装与失败回滚，按 `internal/progress` 的步骤 ID 上报进度，通过 `winsys` 接口操作系统，由 `InstallerService.Install` 调用。步骤、回滚与错误见 `docs/modules/installer/setup.md`，用例见 `test_cases/installer/unit/setup_test_cases.md`。

## 模块总览图
以下三张图依据 `internal/progress` 的步骤常量与 `setup.md`、`teardown.md` 编写，步骤 ID 与常量值一致。

### 模块依赖图
箭头方向为"调用或引用"。`layout`、`payload`、`progress` 不依赖其他内部包，`winsys` 的真实实现只在 Windows 编译，引擎测试改用 `winsysfake`。

```ascii
+--------------------------------+
| 桌面前端 apps/desktop          |
| /#/installer、/#/uninstaller   |
+--------------------------------+
        |
        | @wailsio/runtime: Call.ByName 调用方法、事件推送进度
        v
+--------------------------------+     +---------------------------+
| cmd/desklink-setup             |     | cmd/desklink-bundle       |
| 参数、提权、临时副本、窗口     |     | 组装离线组件包            |
+--------------------------------+     +---------------------------+
        |                                           |
        | 创建并绑定                                | 写出 bundle/
        v                                           |
+--------------------------------+                  |
| internal/app                   |                  |
| InstallerService               |                  |
+--------------------------------+                  |
     |                    |                         |
     | Install            | Uninstall               |
     v                    v                         |
+----------------+  +----------------+              |
| internal/setup |  | internal/      |              |
| 安装引擎       |  | teardown       |              |
|                |  | 卸载引擎       |              |
+----------------+  +----------------+              |
     |                    |                         |
     | 共同使用下方基础包（teardown 不使用 payload）   |
     v                    v                         v
+---------+ +----------+ +----------+ +-----------------------+
| layout  | | progress | | winsys   | | payload               |
| 路径与  | | 步骤与   | | 系统适配 | | 清单、校验解压        |
| 所有权  | | 进度事件 | | (Windows)| | (setup 与 app 使用)   |
+---------+ +----------+ +----------+ +-----------------------+
```

- `internal/app` 同时引用 `layout`、`payload`、`progress`、`winsys`，用于归一化安装目录、提供组件包、转换进度事件与创建系统接口。
- `internal/setup` 引用 `layout`、`payload`、`progress`、`winsys`；`internal/teardown` 引用 `layout`、`progress`、`winsys`。
- 前端不生成绑定代码，用 `@wailsio/runtime` 的 `Call.ByName` 调用 `InstallerService`，进度与结束事件经 Wails 事件推送。

### 安装流程图
流程由 `setup.Run` 驱动，每步先上报 `running`，成功上报 `done`，不适用上报 `skipped`。失败时逆序撤销已开始的步骤，每个有撤销动作的步骤上报 `rolled-back`。

```ascii
+---------------------------+
| InstallerService.Install  |
+---------------------------+
             |
             v
+---------------------------+  已有安装且目录不同   +-----------------------+
| DetectExisting            | --------------------> | ErrInstallDirMismatch |
| 读取卸载项 DeskLink       |                       | 不执行任何步骤        |
+---------------------------+                       +-----------------------+
             |
             | 无卸载项为全新安装；目录相同为覆盖安装
             v
+---------------------------+
| 1 check-space             | 全新安装与覆盖安装都执行
+---------------------------+
             |
             v
+---------------------------+
| 2 stop-services           | 覆盖安装执行，全新安装 skipped
+---------------------------+
             |
             v
+---------------------------+
| 3 stop-processes          | 覆盖安装执行，全新安装 skipped
+---------------------------+
             |
             v
+---------------------------+
| 4 copy-files              | 覆盖安装先把安装目录改名为 .backup
+---------------------------+ 再解压、复制 uninstall.exe、写 desklink-install.json
             |
             v
+---------------------------+
| 5 create-data-dir         | Users 只读根目录下文件，子目录仅 SYSTEM 与管理员，旧数据不清空
+---------------------------+
             |
             v
+---------------------------+
| 6 register-services       | desk-link-sunshine、desk-link，已存在则更新配置
+---------------------------+
             |
             v
+---------------------------+
| 7 add-firewall-rules      | DeskLink Service、DeskLink Desktop 两条规则
+---------------------------+
             |
             v
+---------------------------+
| 8 write-uninstall-entry   | 写入"应用和功能"卸载项
+---------------------------+
             |
             v
+---------------------------+
| 9 create-shortcuts        | 开始菜单，按选项创建桌面快捷方式
+---------------------------+
             |
             v
+---------------------------+
| 10 start-services         | 先 desk-link-sunshine，后 desk-link
+---------------------------+
             |
             v
+---------------------------+      +-------------------------------+
| 删除 .backup，返回 Result | ---> | installer:finished 成功       |
+---------------------------+      +-------------------------------+

任一步失败（含 ctx 取消）：

+---------------------------+      +------------------------------+
| 失败步骤上报 failed       | ---> | 对已开始的步骤逆序撤销，     |
| Reason 归类               |      | 上报 rolled-back             |
+---------------------------+      +------------------------------+
                                                  |
                                                  v
                                   +------------------------------+
                                   | 返回 InstallError            |
                                   | installer:finished 失败      |
                                   +------------------------------+
```

覆盖安装的回滚差异：`copy-files` 删除新目录并把 `.backup` 改回安装目录，`write-uninstall-entry` 写回旧卸载项，`stop-services` 最后重新启动安装前已存在的服务。

### 卸载流程图
流程由 `teardown.Run` 驱动，只有前置校验失败才返回 error，单步失败记入残留并继续后续步骤。

```ascii
+---------------------------+
| InstallerService.Uninstall|
| KeepData 来自确认页       |
+---------------------------+
             |
             v
+---------------------------+  校验失败  +-------------------------+
| 前置校验安装目录          | --------> | ErrNotDeskLinkInstall   |
| 以 DeskLink 开头且有      |           | 不删除任何内容          |
| desklink-install.json     |           +-------------------------+
+---------------------------+
             |
             v
+---------------------------+
| 1 stop-processes          | 结束界面与 Moonlight，排除自身
+---------------------------+
             |
             v
+---------------------------+
| 2 remove-service-sunshine | 先 Stop 后 Delete
+---------------------------+
             |
             v
+---------------------------+
| 3 remove-service-core     | 先 Stop 后 Delete
+---------------------------+
             |
             v
+---------------------------+
| 4 remove-firewall-rules   | 只删除名称以 DeskLink 开头的规则
+---------------------------+
             |
             v
+---------------------------+
| 5 remove-virtual-display  | 1.0 不安装虚拟显示驱动，skipped
+---------------------------+
             |
             v
+---------------------------+
| 6 remove-program-files    | 占用文件登记重启后删除
+---------------------------+
             |
             v
+---------------------------+
| 7 remove-shortcuts        | 开始菜单、卸载快捷方式、桌面快捷方式
+---------------------------+
             |
             v
+---------------------------+
| 8 remove-uninstall-entry  | 删除"应用和功能"卸载项
+---------------------------+
             |
             v
+---------------------------+
| 9 remove-webview-cache    | 删除各用户 %APPDATA%\desklink*.exe，不看 KeepData
+---------------------------+
             |
             v
+---------------------------+  KeepData 为真   +--------------------------+
| 10 remove-data            | ---------------> | skipped，保留 DataDir、  |
| KeepData 为假时删除       |                  | %APPDATA%\DeskLink 与    |
| DataDir 与各用户          |                  | %LOCALAPPDATA%\DeskLink，|
| %APPDATA%\DeskLink 与     |                  | 填写 KeptDataDirs        |
| %LOCALAPPDATA%\DeskLink   |                  |                          |
+---------------------------+                  +--------------------------+
             |
             v
+---------------------------+
| 汇总 Report               |
+---------------------------+
             |
             v
+---------------------------+  有残留   +----------------------------------+
| 残留列表是否为空          | --------> | Leftovers 列出项目与手动处理方法 |
+---------------------------+           | 有登记重启后删除则 RebootRequired|
             |                          +----------------------------------+
             | 空
             v
+---------------------------+
| uninstaller:finished 成功 |
+---------------------------+
```

单步失败的步骤上报 `failed`，其余步骤照常执行；ctx 取消后未执行的步骤上报 `skipped` 并记入残留。
