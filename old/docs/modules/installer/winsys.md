# Windows 系统适配层（winsys）
> 模块职责：为安装与卸载引擎提供可替换的 Windows 系统操作接口，真实实现只在 Windows 编译，测试用内存实现 winsysfake
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer
> 关联表：HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\<KeyName>（64 位视图）
> 关联服务：desk-link 与 desk-link-sunshine 两个 Windows 服务、Windows 防火墙、开始菜单与桌面快捷方式
> 需求来源：docs/prd.md 3.1 安装、卸载与组件管理中的 Windows 安装与卸载

## 当前状态
接口、真实实现与内存实现都已完成并通过单元测试和 Windows 交叉编译 go vet。真实实现的 Windows 专属用例（`winsys_windows_test.go`）只在 Windows 上编译，本机（macOS）仅验证了编译与 vet，没有在 Windows 上实跑，见 `docs/notes.md` 待实测项。安装与卸载引擎（T3、T4）尚未接入。

## 目录结构
```text
apps/installer/internal/winsys/
  winsys.go                 接口、数据类型、错误、命令行、卸载项键值与各用户 Roaming 和 Local 下 DeskLink 目录组装的纯函数
  winsys_other.go           非 Windows 占位实现，NewSystem 返回 ErrUnsupportedPlatform
  system_windows.go         NewSystem、COM 初始化、系统目录、磁盘空间、用户目录、文件操作
  service_windows.go        服务控制管理器操作
  firewall_windows.go       防火墙规则（HNetCfg.FwPolicy2 COM）
  registry_windows.go       卸载项注册表
  shortcut_windows.go       快捷方式（IShellLinkW + IPersistFile）
  process_windows.go        进程枚举与结束
  elevation_windows.go      提权检测、提权重启、普通权限启动
  winsys_test.go            跨平台测试
  winsys_windows_test.go    Windows 专属测试
  winsysfake/fake.go        内存实现
  winsysfake/fake_test.go   内存实现测试
```

## 设计约定
```text
安装/卸载引擎 --> winsys.System{Services, Firewall, Registry, Shortcuts, Processes, Info, Files}
                        |
          +-------------+--------------+
          |                            |
   NewSystem()  Windows 真实实现    winsysfake.New().System()  测试用内存实现
```

- 引擎只依赖 `winsys.System` 里的接口，不直接 import `golang.org/x/sys/windows` 或 COM。
- `NewSystem` 在非 Windows 平台返回 `ErrUnsupportedPlatform`，因此 macOS 上能编译、能跑引擎的单元测试（用 winsysfake）。
- 每个操作单独连接 SCM 或初始化 COM，不持有长连接，调用方无需关心句柄释放与线程。
- 提权与启动三个函数不是接口，是包级函数：`IsElevated`、`RelaunchElevated`、`LaunchUnelevated`。
- 防火墙与快捷方式走 COM（`github.com/go-ole/go-ole`），不解析 netsh 的本地化输出。

## 错误
| 错误 | 含义 | 产生位置 |
| --- | --- | --- |
| ErrUnsupportedPlatform | 当前平台不是 Windows | 非 Windows 的 NewSystem、RelaunchElevated、LaunchUnelevated |
| ErrServiceExists | 创建服务时同名服务已存在 | ServiceController.Create |
| ErrFileInUse | 文件被占用 | 引擎在复制或删除文件失败时包装底层错误返回，供 IsFileInUse 识别 |
| ErrAccessDenied | 权限不足 | 真实实现把系统的拒绝访问错误同时包装为它，调用方可用 errors.Is 判断 |

`IsFileInUse(err) bool`：`errors.Is(err, ErrFileInUse)` 为真即返回 true；Windows 上还识别 `ERROR_SHARING_VIOLATION`、`ERROR_LOCK_VIOLATION`，以及包在 `*fs.PathError` 里的 `ERROR_ACCESS_DENIED`（删除或覆盖正在运行的 exe 时系统返回的是拒绝访问，只有文件操作的路径错误才按占用处理，裸的拒绝访问仍按权限不足处理）。

## 服务控制（ServiceController）
### 功能描述
创建、更新、查询、启动、停止与删除 Windows 服务。启动类型由 `spec.StartType` 决定（`ServiceStartAutomatic` 为零值，`ServiceStartManual` 对应 SCM 的按需启动），运行账户固定为 LocalSystem。

### 接口信息
| 方法 | 签名 |
| --- | --- |
| Query | `Query(name string) (ServiceStatus, error)` |
| Create | `Create(spec ServiceSpec) error` |
| UpdateConfig | `UpdateConfig(spec ServiceSpec) error` |
| EnableRuntimeActivation | `EnableRuntimeActivation(name string) (bool, error)` |
| DisableRuntimeActivation | `DisableRuntimeActivation(name string) error` |
| Start | `Start(ctx context.Context, name string) error` |
| Stop | `Stop(ctx context.Context, name string) error` |
| Delete | `Delete(ctx context.Context, name string) error` |

### 入参要求
| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| spec.Name | string | 是 | 服务名 |
| spec.DisplayName | string | 否 | 服务显示名 |
| spec.Description | string | 否 | 服务描述 |
| spec.BinaryPath | string | 是 | 可执行文件完整路径，含空格时自动加引号 |
| spec.Args | []string | 否 | 启动参数，含空格或引号的参数自动转义 |
| spec.StartType | ServiceStartType | 否 | 启动类型，缺省为自动；Create 与 UpdateConfig 都按它设置，覆盖安装时旧服务的启动类型随之改变 |
| ctx | context.Context | 是 | 控制等待时长；没有截止时间时默认最多等待 30 秒 |

### 返回
| 方法 | 成功 | 特殊情况 |
| --- | --- | --- |
| Query | 状态为 not-found、stopped、start-pending、running、stop-pending 之一，BinaryPath 是不含引号与参数的可执行文件路径，StartType 为手动或自动 | 服务不存在返回 not-found 且无错误；暂停相关状态按 running 处理；除手动以外的启动类型一律按自动返回 |
| Create | nil | 同名已存在返回 ErrServiceExists |
| UpdateConfig | nil | 服务不存在返回错误 |
| EnableRuntimeActivation | 返回本次是否新增后台激活触发器 | 保留已注册的其他触发器 |
| DisableRuntimeActivation | nil | 仅移除后台激活触发器，未注册该触发器时直接返回 |
| Start | 服务进入 running 后返回 nil | 服务启动后提前退出返回含退出码的错误；ctx 超时返回含 context 错误的错误 |
| Stop | 服务进入 stopped 后返回 nil | 服务不存在或已停止返回 nil；ctx 超时返回错误 |
| Delete | 服务从 SCM 消失后返回 nil | 服务不存在返回 nil；服务仍在运行时不会自行停止，调用方应先 Stop，否则会等到 ctx 超时 |

### 业务流程
```text
Start:  OpenService --> StartService --> 每 200ms 查询 --> running 返回 / stopped 报错 / ctx 超时报错
Stop:   OpenService --> 查询 --> 非 stop-pending 则发送停止 --> 每 200ms 重试到 stopped
Delete: DeleteService(标记删除) --> 每 200ms 尝试打开 --> 打不开(不存在)即返回
```

安装与升级只为 `desk-link` 注册 `DeskLink.Core.Activation` 命名管道启动触发器。安装事务后续失败时，仅移除本次新增的触发器。服务保留自动启动类型。

## 防火墙（FirewallController）
### 功能描述
管理入站、允许、全部配置文件、全部协议的按程序放行规则，实现用 COM 对象 `HNetCfg.FwPolicy2`。

### 接口信息
| 方法 | 签名 |
| --- | --- |
| Add | `Add(rule FirewallRule) error` |
| ListNames | `ListNames(prefix string) ([]string, error)` |
| Delete | `Delete(name string) error` |

### 入参要求
| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| rule.Name | string | 是 | 规则名，卸载时按前缀"DeskLink"查找并删除 |
| rule.Description | string | 否 | 规则描述 |
| rule.ProgramPath | string | 是 | 放行的程序完整路径 |
| prefix | string | 是 | 规则名前缀，不区分大小写 |

### 返回
Add 同名规则存在时先删除再添加，成功返回 nil；ListNames 返回匹配前缀的规则名；Delete 规则不存在返回 nil。

## 卸载项注册表（RegistryController）
### 功能描述
读写 `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\<KeyName>`，固定使用 64 位视图，写入时附带 `NoModify=1` 与 `NoRepair=1`。

### 接口信息
| 方法 | 签名 |
| --- | --- |
| WriteUninstallEntry | `WriteUninstallEntry(entry UninstallEntry) error` |
| ReadUninstallEntry | `ReadUninstallEntry(keyName string) (UninstallEntry, bool, error)` |
| DeleteUninstallEntry | `DeleteUninstallEntry(keyName string) error` |

### 入参要求
| 字段 | 注册表值 | 类型 | 说明 |
| --- | --- | --- | --- |
| KeyName | 键名 | string | 必填，不含 `\` 与 `/` |
| DisplayName | DisplayName | REG_SZ | 必填 |
| DisplayVersion | DisplayVersion | REG_SZ | 空字符串不写入 |
| DisplayIcon | DisplayIcon | REG_SZ | 空字符串不写入 |
| Publisher | Publisher | REG_SZ | 空字符串不写入 |
| UninstallString | UninstallString | REG_SZ | 空字符串不写入 |
| InstallLocation | InstallLocation | REG_SZ | 空字符串不写入 |
| EstimatedSizeKB | EstimatedSize | REG_DWORD | 单位 KB，0 不写入 |
| 固定 | NoModify、NoRepair | REG_DWORD | 都为 1 |

### 返回
Read 键不存在时第二个返回值为 false 且无错误；Delete 键不存在返回 nil；键名或显示名不合法时返回中文错误，不触碰注册表。

## 快捷方式（ShortcutController）
Create 先创建父目录，再用 `IShellLinkW` 写入目标、参数、工作目录、图标与描述（空值不设置，图标位置 "路径,索引" 拆开传给 SetIconLocation），经 `IPersistFile.Save` 保存，同路径已有快捷方式时覆盖。不用 WScript.Shell 的原因：它保存时按 ANSI 代码页转换路径，非中文系统下含中文的文件名与目录保存失败。Delete 删除文件，不存在返回 nil。

## 进程（ProcessController）
`TerminateUnderDir(ctx, dir)` 用 Toolhelp 快照枚举进程，读取每个进程的映像路径，只结束位于 `dir` 之下的进程，排除调用方自身，并等待进程真正退出（最多 5 秒）。某个进程无法打开或无法结束时继续处理其余进程，已结束的进程照常返回，失败原因用 `errors.Join` 汇总返回。路径比较由 `IsPathUnderDir` 完成：不区分大小写，同时接受正反斜杠，`dir` 自身与同名前缀的兄弟目录（如 `DeskLink2`）都不匹配。

## 系统信息（SystemInfo）
| 方法 | 说明 |
| --- | --- |
| Folders | 用 SHGetKnownFolderPath 取 Program Files、ProgramData、公共开始菜单程序、公共桌面，Temp 取 `os.TempDir()` |
| FreeBytes | 用 GetDiskFreeSpaceEx 取调用方可用字节数；path 不存在时向上找到最近的已存在目录，便于在安装目录创建前检查磁盘空间 |
| UserAppDataDirs | 枚举 `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`，只取 SID 以 `S-1-5-21-` 或 `S-1-12-1-` 开头的用户（排除 SYSTEM、LocalService、NetworkService），对每个用户同时拼接 `AppData\Roaming\DeskLink`（界面设置）与 `AppData\Local\DeskLink`（桌面端日志），只返回存在的目录；组装逻辑在无构建标签的 `BuildUserAppDataDirs`，真实实现只负责读取注册表；未加载的用户配置单元不影响，因为只检查目录是否存在 |

## 文件操作（FileController）
| 方法 | 说明 |
| --- | --- |
| ScheduleDeleteOnReboot | 用 MoveFileEx 的 MOVEFILE_DELAY_UNTIL_REBOOT 登记重启后删除。系统按登记顺序处理，目录必须在登记完其中的文件之后再登记，否则重启时目录非空删不掉；这个顺序由调用方（卸载引擎）保证 |
| SecureDataDir | 创建目录并设置保护型 DACL `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1200a9;;;BU)(A;OINP;FR;;;BU)`，不继承上级权限。SYSTEM 与管理员完全控制并传播到子对象；Users 只能列出根目录并读取根目录下的文件（`NP` 不再向子目录传播），`tailnet`、`sunshine`、`logs` 子目录及其文件仍只限 SYSTEM 与管理员。覆盖安装时已有的 `local-api.json` 随 DACL 传播拿到 Users 读取权限 |

## 提权与启动
| 函数 | 说明 |
| --- | --- |
| IsElevated | 读取当前进程令牌是否已提权 |
| RelaunchElevated | 用 ShellExecute 的 runas 动作触发 UAC 启动 exePath；用户在 UAC 中取消时返回同时包装了 ErrAccessDenied 的错误 |
| LaunchUnelevated | 经桌面 Shell 的 IShellDispatch2.ShellExecute 以当前登录用户的普通权限启动；失败时退回 `explorer.exe <exePath>`。退回方式无法传参，所以带参数时不退回，直接返回失败原因 |

非 Windows 平台：IsElevated 恒为 false，另外两个返回 ErrUnsupportedPlatform。

## 命令行与卸载项的纯函数
这些函数无构建标签，在所有平台上有测试：

| 函数 | 说明 |
| --- | --- |
| escapeCommandLineArg | 按 CommandLineToArgvW 规则转义单个参数，含空格、制表符或引号时加引号，引号前的反斜杠加倍 |
| buildServiceCommandLine | 路径与参数各自转义后用空格拼接，用于 UpdateConfig；提权重启与普通权限启动只转义参数，用 buildCommandLineArgs |
| parseServiceBinaryPath | 从服务命令行取出可执行文件路径，去掉引号与参数，用于 Query 的 BinaryPath |
| buildUninstallValues、parseUninstallValues | 卸载项与注册表键值表的互相转换 |
| validateUninstallEntry | 校验键名与显示名 |
| IsPathUnderDir、isUserProfileSID | 路径归属与用户 SID 判定 |

## 内存实现（winsysfake）
### 功能描述
`winsysfake.New()` 返回 `*Fake`，`Fake.System()` 得到各接口都指向同一份内存状态的 `winsys.System`，供 T3、T4 的引擎测试使用。所有方法并发安全。

### 调用记录
`Calls()` 按调用顺序返回字符串，格式为"方法名 对象"，没有对象的调用只有方法名，例如：

```text
service.stop desk-link
service.create desk-link
firewall.add DeskLink App
registry.write DeskLink
shortcut.create C:\Menu\DeskLink.lnk
file.secure-data-dir C:\ProgramData\DeskLink
info.folders
```

方法名常量（`MethodServiceStop` 等）同时是 `SetError` 的 method 参数。

### 预置状态与断言
| 类别 | 方法 |
| --- | --- |
| 预置 | SeedService、SeedFirewallRule、SeedUninstallEntry、SeedShortcut、SeedProcess、SetFolders、SetFreeBytes、SetUserAppDataDirs |
| 注入错误 | `SetError(method, name, err)`：name 为空匹配该方法的所有调用，err 为 nil 清除；错误在状态变更之前返回，调用仍会被记录 |
| 查询 | HasService、ServiceState、ServiceSpec、ServiceNames、FirewallNames、FirewallRule、UninstallEntry、ShortcutPaths、Shortcut、RunningProcesses、RebootDeletePaths、SecuredDataDirs、Calls、ResetCalls |

### 行为约定
winsysfake 在 `ServiceSpec` 里记录启动类型，Query 返回它，测试用 `ServiceSpec(name)` 断言。与真实实现一致的语义：Query 对不存在的服务返回 not-found 且无错误；Create 同名返回 ErrServiceExists；Stop、Delete 对不存在的服务返回 nil；Delete 只删除指定名称，预置的 `SunshineService` 不受影响；防火墙与卸载项、快捷方式的删除不存在时返回 nil。不同之处：Start、Stop、Delete 不真正等待，只检查 ctx 是否已取消；FreeBytes 与路径无关，返回预置值（默认 1 TiB）。

## 异常与错误码
| 场景 | 处理方式 |
| --- | --- |
| 未以管理员身份运行 | 修改类操作返回包装了 ErrAccessDenied 的错误，Query 仅需连接权限，非提权也能用 |
| COM 初始化失败 | 返回"初始化 COM 失败"，线程已用其他套间模型初始化时直接复用 |
| 服务启动后立即退出 | Start 返回含退出码的错误，而不是等到超时 |
| 防火墙规则无法删除 | 同名规则重复删除 32 次后仍存在时返回错误，防止死循环 |

## 测试
单元测试：`apps/installer/internal/winsys/winsys_test.go`、`userdirs_test.go`、`winsys_windows_test.go`、`winsysfake/fake_test.go`，用例清单见 `test_cases/installer/unit/winsys_test_cases.md`。Windows 专属用例里需要管理员权限的（服务、防火墙、注册表、文件权限）在非提权时 `t.Skip`。
