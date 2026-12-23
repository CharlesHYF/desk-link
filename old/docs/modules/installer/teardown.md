# Windows 卸载引擎（teardown）
> 模块职责：按固定步骤停止并删除 DeskLink 的服务、防火墙规则、程序文件、快捷方式、卸载项与数据，失败时继续并汇总残留报告
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer（internal/teardown）
> 关联表：HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DeskLink（64 位视图）
> 关联服务：desk-link 与 desk-link-sunshine 两个 Windows 服务、Windows 防火墙、开始菜单与公共桌面快捷方式
> 需求来源：docs/prd.md 3.1 Windows 卸载第 1 至 5 条、验收标准"安装、卸载、更新"第 2 条

## 总览
```ascii
+------------+  Options/Dependencies  +----------+  winsys 接口   +-------------------+
| 卸载界面   | ---------------------> | Run      | -------------> | winsysfake / 真实 |
| (T5)       |                        +----------+                +-------------------+
+------------+                              |
      ^   CheckActiveSession                | progress.Reporter
      |                                     v
      |                              +--------------+
      +------------ Report <-------- | 步骤进度事件 |
                                     +--------------+
```

- 引擎不 import Windows API，只依赖 `winsys` 的接口；文件删除通过 `Options.RemoveAll`（默认 `os.RemoveAll`）完成，测试可注入占用错误。
- 服务名只取自 `layout` 常量并再用 `IsOwnedServiceName` 校验，防火墙规则删除前再用 `IsOwnedFirewallRuleName` 校验，目录删除前再用 `IsOwnedDir` 校验。
- 任何时候都不对 SunshineService、Tailscale、Moonlight 的服务、规则与目录发起调用。
- 单步失败上报 `failed` 并记录残留，继续执行后续步骤；只有前置校验失败才返回 error。

## 目录结构
```text
apps/installer/internal/teardown/
  teardown.go         类型、Run 入口、前置校验、步骤循环与取消处理
  steps.go            各卸载步骤、目录删除与重启后删除登记
  session.go          SessionProbe、NoSessionProbe、CheckActiveSession
  teardown_test.go    主流程、保留数据、组件隔离、前置校验、会话探测
  leftover_test.go    失败继续、文件占用、重启后删除、取消
```

## 运行卸载
### 功能描述
`Run(ctx, options, deps, reporter)` 校验安装目录后按步骤表依次执行，返回残留报告。`reporter` 为空时丢弃进度，`options.Logger` 为空时丢弃日志。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/installer/internal/teardown` |
| 函数 | `func Run(ctx context.Context, options Options, deps Dependencies, reporter progress.Reporter) (Report, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| options.Layout | layout.Layout | 是 | 安装目录最后一级以 DeskLink 开头，且目录内有 `desklink-install.json` 文件 | 目标路径 |
| options.KeepData | bool | 否 | 无 | true 保留 DataDir 与各用户 `%APPDATA%\DeskLink`、`%LOCALAPPDATA%\DeskLink` |
| options.SelfExePath | string | 否 | 空表示不处理 | 卸载程序自身路径，位于安装目录内时登记重启后删除 |
| options.Logger | *slog.Logger | 否 | 空则丢弃 | 中文日志 |
| options.LogPath | string | 否 | 无 | 日志文件路径，只写入开始卸载的日志 |
| options.RemoveAll | func(string) error | 否 | 空则用 `os.RemoveAll` | 删除文件或目录树 |
| deps | Dependencies | 是 | 七个接口都非空 | Services、Firewall、Registry、Shortcuts、Processes、Info、Files，类型同 `winsys.System` 字段 |
| reporter | progress.Reporter | 否 | 空则丢弃 | 每步先上报 running，再上报 done、failed 或 skipped |

### 返回
| 字段 | 说明 |
| --- | --- |
| Report.Leftovers | 没清理干净的项目，空表示全部清理干净 |
| Report.KeptDataDirs | KeepData 为 true 时保留的目录：DataDir 与各用户 `%APPDATA%\DeskLink`、`%LOCALAPPDATA%\DeskLink`（后者含桌面端日志） |
| Report.RebootRequired | 有文件或目录登记了重启后删除时为 true |

`Leftover` 含三个字段：`Item` 是项目（如"服务 desk-link"），`Reason` 是失败原因，`ManualAction` 是具体中文手动处理方法。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotDeskLinkInstall` | 安装目录名不以 DeskLink 开头（含布局为空）、缺少 `desklink-install.json` 或它是目录 | 不执行任何删除，界面提示无法识别安装 |
| 普通 error | `deps` 有接口为空 | 属于程序错误，不执行任何调用 |

## 步骤表
| 顺序 | 步骤 ID | 动作 | 失败时 |
| --- | --- | --- | --- |
| 1 | `stop-processes` | `TerminateUnderDir(安装目录)` 结束映像在安装目录下的界面与 Moonlight，再按进程快照的父进程号结束它们的全部后代（桌面端的 `msedgewebview2.exe`），排除自身及自身的后代；子进程创建时间早于父进程时不算后代，避免父进程号被复用后误伤 | 记残留，继续 |
| 2 | `remove-service-sunshine` | 对 `desk-link-sunshine` 先 `Stop` 后 `Delete`，`Stop` 失败只记日志并继续 `Delete` | `Delete` 失败记残留 |
| 3 | `remove-service-core` | 对 `desk-link` 同上 | 同上 |
| 4 | `remove-firewall-rules` | `ListNames("DeskLink")` 后逐条 `Delete`，名称不通过 `IsOwnedFirewallRuleName`（区分大小写）的跳过 | 列表或单条删除失败记残留 |
| 5 | `remove-virtual-display` | 1.0 安装器不安装虚拟显示驱动，上报 skipped，保留步骤位置 | 无 |
| 6 | `remove-program-files` | `RemoveAll(安装目录)`，失败时逐个文件删除，删不掉的登记重启后删除 | 登记失败记需要手动删除的残留 |
| 7 | `remove-shortcuts` | 删除开始菜单快捷方式、卸载快捷方式、公共桌面快捷方式，再删除开始菜单 DeskLink 目录 | 记残留 |
| 8 | `remove-uninstall-entry` | `DeleteUninstallEntry("DeskLink")`，随后 `DeleteUserRunValue("DeskLink")` 删除桌面应用登录项，两项互不影响 | 各自失败各记一条残留 |
| 9 | `remove-webview-cache` | 删除 `Info.UserWebViewDataDirs()` 返回的各目录：每个用户 `AppData\Roaming` 下以 `desklink` 开头、以 `.exe` 结尾的目录（不区分大小写），即 Wails 默认的 WebView2 用户数据目录 `%APPDATA%\<exe 名>`，覆盖桌面端 `desklink.exe` 与旧版安装器、卸载副本留下的目录。只存界面缓存，不受 `KeepData` 影响；删除走占用文件处理 | 列表失败或删不掉记残留 |
| 10 | `remove-data` | `KeepData=false` 删除 DataDir 与 `Info.UserAppDataDirs()` 返回的各目录（每个用户的 `AppData\Roaming\DeskLink` 与 `AppData\Local\DeskLink`，均经 `layout.IsOwnedDir` 校验）；`KeepData=true` 上报 skipped 并填写 `KeptDataDirs`，用户目录列表失败时只在步骤消息说明这些目录保留，不记删除类残留 | `KeepData=false` 时记残留 |

桌面应用登录项：桌面应用启动时在当前用户 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 写入 `DeskLink` 值，卸载时 `DeleteUserRunValue("DeskLink")` 同时删除当前进程 HKCU 下的该值，以及 `HKEY_USERS` 下全部已加载用户配置单元（`HKU\<SID>\Software\Microsoft\Windows\CurrentVersion\Run`，只取本地、域与微软账户用户的 SID，排除 `_Classes`）中的该值，覆盖提权账户与登录用户不同的情况。值或键不存在视为成功。已知限制：不加载未登录用户的配置单元，这些账户下的残留值需要用户登录后手动删除，值指向已删除的 exe 时登录只会提示找不到文件。

winsys 的 `RegistryController.DeleteUserRunValue(name string) error` 删除当前进程 HKCU 与 `HKEY_USERS` 下每个已加载用户配置单元的 Run 值，键或值不存在返回 nil，单个配置单元失败时继续处理其余并用 `errors.Join` 汇总；`winsysfake` 用 `SeedUserRunValue` 与 `UserRunValue` 预置和读取各配置单元的值。

安装器自身的 WebView2 用户数据目录：`desklink-setup` 用 `WindowsOptions.WebviewUserDataPath` 把它放在 `%TEMP%\DeskLink\webview2-<进程号>`，窗口关闭、`app.Run` 返回后删除，被占用时每 500 毫秒重试，最多 10 次，仍失败只记日志。卸载副本因此不再在 `%APPDATA%` 下每次新增一个 `DeskLink-Uninstall-<pid>.exe`。名为 `uninstall.exe` 的旧目录（副本启动失败、在安装目录原位运行时产生）名称不属于 DeskLink，不自动删除。

步骤状态：没有残留为 `done`，有残留为 `failed`，ctx 取消后未执行的步骤为 `skipped`，消息为"卸载已取消，该步骤没有执行"。

## 占用文件处理
```ascii
RemoveAll(目录) --成功--> 结束
      |
      | 失败（或 SelfExePath 位于目录内，跳过这一步）
      v
逐个文件 RemoveAll --失败--> ScheduleDeleteOnReboot(文件) --> 记残留、RebootRequired=true
      |
      v
各级目录由深到浅：含占用文件的目录登记重启后删除，其余目录 RemoveAll
```

- 登记顺序固定为先文件、后所在目录、再上级目录，满足 Windows 先删空目录的要求。
- 含占用文件的目录登记成功时不再单独列残留，只列占用的文件。
- 逐个文件删除用的也是 `Options.RemoveAll`，所以测试可以只让某一个路径返回占用错误。
- 数据目录与开始菜单目录采用同一套逐个删除和重启后删除处理。

## 残留处理表
| 场景 | Item | ManualAction |
| --- | --- | --- |
| 进程结束失败 | 安装目录下的进程 | 在任务管理器中结束安装目录下的 DeskLink 与 Moonlight 进程，然后重新卸载 |
| 服务删除失败 | 服务 desk-link | 以管理员身份运行 sc delete desk-link |
| 服务删除失败 | 服务 desk-link-sunshine | 以管理员身份运行 sc delete desk-link-sunshine |
| 防火墙规则删除失败 | 防火墙规则 DeskLink Service | 在 Windows 防火墙高级设置中删除规则 DeskLink Service |
| 防火墙规则列表失败 | 防火墙规则 DeskLink* | 在 Windows 防火墙高级设置中删除名称以 DeskLink 开头的入站规则 |
| 文件被占用或卸载程序自身 | 文件 <路径> | 重启电脑后自动删除（`RebootRequired=true`） |
| 重启后删除也登记失败 | 文件 <路径> | 关闭占用它的程序后手动删除 <路径> |
| 快捷方式删除失败 | 快捷方式 <路径> | 手动删除文件 <路径> |
| 卸载项删除失败 | 卸载项 DeskLink | 在注册表编辑器中删除 HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DeskLink |
| 登录项删除失败 | 登录项 DeskLink | 在注册表编辑器中删除每个用户 HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run\DeskLink 值 |
| 界面缓存列表失败或取消 | 各用户的界面缓存 %APPDATA%\desklink*.exe | 手动删除每个用户 %APPDATA% 下以 DeskLink 开头、以 .exe 结尾的目录 |
| 用户目录列表失败（KeepData=false） | 各用户的 %APPDATA%\DeskLink 与 %LOCALAPPDATA%\DeskLink | 手动删除每个用户的 %APPDATA%\DeskLink 与 %LOCALAPPDATA%\DeskLink 目录 |
| 目录名不属于 DeskLink | 数据目录 <路径> | 确认目录内容后手动删除 <路径>，引擎不会删除 |
| ctx 取消 | 对应步骤的项目 | 与上面同类的手动处理方法，Reason 为"卸载已取消，该步骤没有执行" |

## 会话探测
### 功能描述
`CheckActiveSession(ctx, probe)` 供确认页判断是否提示"有一个远程会话正在进行，卸载会立即断开它"。`SessionProbe` 接口只有 `HasActiveSession(ctx) (bool, error)`；`NoSessionProbe{}` 始终返回 false，作为 host-service 暴露会话状态接口前的生产实现。

### 返回
探测返回 true 则为 true；返回 false、探测出错或 probe 为空都按 false 处理，出错时记录警告日志，函数本身始终不返回 error。

## 测试
用例见 `test_cases/installer/unit/teardown_test_cases.md`，命令 `cd apps/installer && go test ./internal/teardown -race -v`。磁盘文件用 `t.TempDir()`，系统状态用 `winsysfake`，引擎只依赖接口，没有在 Windows 上实跑真实的系统调用实现。
