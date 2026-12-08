# 安装布局、所有权与进度类型（layout、progress）
> 模块职责：定义 Windows 安装器的目标路径、服务与防火墙规则定义、DeskLink 资源所有权判定，以及安装与卸载共用的进度类型
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer（internal/layout、internal/progress）
> 关联表：无
> 关联服务：安装流程、卸载流程与 Windows 系统调用层读取本模块的路径与定义；本模块不调用 Windows API
> 需求来源：docs/prd.md 3.1 Windows 安装第 3 条、Windows 卸载第 4 条、组件隔离

## 总览
```ascii
+-----------------+  Roots   +-----------+  路径/服务/规则   +------------------+
| 系统调用层      | -------> | layout    | ----------------> | 安装与卸载流程   |
| (已知文件夹)    |          | .New      |                   +------------------+
+-----------------+          +-----------+                            |
                                   |  IsOwned*                        | Reporter
                                   v                                  v
                          卸载时只处理自己的                    +------------+
                          服务、规则、目录                      | progress   |
                                                                +------------+
```

- 纯 Go、不依赖 Windows API，系统目录由调用方注入，测试用 `t.TempDir()` 或 Windows 风格字符串。
- 带盘符的路径（如 `D:\Apps`）在任何系统上都按反斜杠规则处理，其余路径用 `filepath` 处理，所以在 macOS 与 Linux 上也能测试 Windows 路径。
- 不支持网络路径（`\\server\share`）：服务程序与防火墙规则需要本地固定路径。

## 常量
| 常量 | 值 |
| --- | --- |
| `ServiceCoreName` | `desk-link` |
| `ServiceSunshineName` | `desk-link-sunshine` |
| `FirewallRulePrefix` | `DeskLink` |
| `UninstallKeyName` | `DeskLink` |
| `ProductName` | `DeskLink` |
| `Publisher` | `DeskLink 项目` |
| `InstallMarkerFile` | `desklink-install.json` |
| `DefaultInstallDirName` | `DeskLink` |

## 归一化安装目录
### 功能描述
`NormalizeInstallDir(chosen)` 校验用户选择的安装目录；最后一级目录名不以 `DeskLink` 开头（不区分大小写）时追加 `DeskLink` 子目录，保证卸载时删除的一定是 DeskLink 自己的目录。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/installer/internal/layout` |
| 函数 | `func NormalizeInstallDir(chosen string) (string, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| chosen | string | 是 | 非空；绝对路径（盘符路径必须带分隔符）；不含 `..` 段；不是盘符根；不是网络路径 | 用户在安装位置页选择的目录 |

### 返回
清理后的目录：盘符路径统一用反斜杠并去掉末尾分隔符，例如 `D:\Apps` 返回 `D:\Apps\DeskLink`，`D:\Apps\DeskLink-Beta` 原样返回。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrInstallDirInvalid` | 空串、相对路径、含 `..`、盘符根、网络路径 | 安装位置页提示重新选择 |

## 创建布局
### 功能描述
`New(roots, installDir)` 返回一次安装的全部目标路径。`installDir` 为空时取 `roots.ProgramFiles\DeskLink`，否则先经 `NormalizeInstallDir`。数据目录固定在 `roots.ProgramData\DeskLink`，不随安装目录变化。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| roots | Roots | 是 | `ProgramFiles`、`ProgramData`、`CommonPrograms`、`CommonDesktop` 都非空 | 由系统调用层的已知文件夹查询结果注入 |
| installDir | string | 否 | 同 NormalizeInstallDir，空串表示用默认位置 | 用户选择的安装目录 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrRootsInvalid` | roots 有字段为空，错误信息列出缺少的字段 | 属于程序错误，直接终止安装 |
| `ErrInstallDirInvalid` | 安装目录不合法 | 同上 |

### 返回
| 方法 | 路径 |
| --- | --- |
| InstallDir | 安装目录 |
| DesktopExe | `<安装目录>\desklink.exe` |
| CoreServiceExe | `<安装目录>\desk-link.exe` |
| SunshineDir / SunshineToolsDir | `<安装目录>\sunshine`、`sunshine\tools` |
| SunshineServiceExe / SunshineExe | `<安装目录>\sunshine\tools\sunshinesvc.exe`、`sunshine\sunshine.exe`；sunshinesvc 把工作目录设为自身路径去掉文件名与所在目录，必须落在 `sunshine.exe` 所在目录 |
| MoonlightDir / MoonlightExe | `<安装目录>\moonlight`、`moonlight\Moonlight.exe` |
| IconFile | `<安装目录>\desklink.ico` |
| UninstallerExe | `<安装目录>\uninstall.exe` |
| MarkerFile | `<安装目录>\desklink-install.json` |
| DataDir | `<ProgramData>\DeskLink`，不可改 |
| SunshineConfigDir / SunshineConfigFile | `<DataDir>\sunshine`、`sunshine\sunshine.conf`，只表示数据目录下的旧位置；服务模式下 conf 的目标位置为 `<SunshineDir>\config\sunshine.conf`（由 desk-link 经 `daemon.Options.SunshineConfigFile` 写入），见 `docs/decisions.md` 第 31 条 |
| LogsDir | `<DataDir>\logs` |
| StartMenuDir | `<CommonPrograms>\DeskLink` |
| StartMenuShortcut / UninstallShortcut | `<StartMenuDir>\DeskLink.lnk`、`卸载 DeskLink.lnk` |
| DesktopShortcut | `<CommonDesktop>\DeskLink.lnk` |
| UninstallString | `"<UninstallerExe>" --uninstall`，程序路径带双引号 |

Sunshine 相关路径的关系（sunshinesvc 启动 Sunshine.exe 后读取 conf，其余状态在数据目录）：

```ascii
<InstallDir>\sunshine\                SunshineDir，工作目录
 +-- sunshine.exe                    SunshineExe，服务里以 Sunshine.exe 无参数启动
 +-- tools\sunshinesvc.exe           SunshineServiceExe
 +-- config\sunshine.conf            服务模式下 conf 的目标位置，由 desk-link 写入

<ProgramData>\DeskLink\               DataDir
 +-- sunshine\                       SunshineConfigDir，conf 内状态、凭据、证书、日志的绝对路径指向这里
 +-- logs\desk-link.log              LogsDir，desk-link 服务日志
```

## 服务与防火墙规则
### 功能描述
`Services()` 按创建顺序返回两个服务定义：先 `desk-link-sunshine`（显示名 "DeskLink Sunshine"，程序为 `SunshineServiceExe`，无参数，手动启动；sunshinesvc 不转交服务参数，Sunshine 无参数时读取 `SunshineDir\config\sunshine.conf`），后 `desk-link`（显示名 "DeskLink"，程序为 `CoreServiceExe`，无参数，自动启动）。每个定义带 `StartType ServiceStartType` 字段，取值 `ServiceStartAutomatic`（零值）与 `ServiceStartManual`。`desk-link-sunshine` 必须手动启动：`sunshine.conf` 只由 `desk-link` 写入，安装时它尚不存在，开机自启会让 Sunshine 在没有配置的状态下运行，所以改为 `desk-link` 写好配置后再启停。`FirewallRules()` 返回 `DeskLink Service`（放行 `CoreServiceExe`）与 `DeskLink Desktop`（放行 `DesktopExe`）；Sunshine 只监听回环地址，不建规则。

### 返回
| 类型 | 字段 |
| --- | --- |
| ServiceDefinition | Name、DisplayName、Description、BinaryPath、Args |
| FirewallRuleDefinition | Name、Description、ProgramPath |

## 所有权判定
### 功能描述
卸载只处理名字明确属于 DeskLink 的资源，用户自己的 Sunshine（`SunshineService`）、Tailscale、Moonlight 一概不碰。

### 接口信息
| 函数 | 规则 |
| --- | --- |
| `IsOwnedServiceName(name)` | 仅 `desk-link` 与 `desk-link-sunshine` 精确匹配返回 true |
| `IsOwnedFirewallRuleName(name)` | 前缀为 `DeskLink`，区分大小写 |
| `IsOwnedDir(path)` | 最后一级目录名以 `DeskLink` 开头，不区分大小写；盘符根、空串返回 false |

## 进度类型（progress）
### 功能描述
`internal/progress` 定义安装与卸载共用的进度事件，供界面与日志订阅。

### 接口信息
| 类型或函数 | 说明 |
| --- | --- |
| `StepState` | `running`、`done`、`failed`、`skipped`、`rolled-back`，常量 `StateRunning` 等 |
| `Progress` | `StepID`、`Title`、`State`、`Percent`（0 到 100）、`Message` |
| `Reporter` | `func(Progress)` |
| `Noop()` | 丢弃全部事件的 Reporter |
| `TitleOf(stepID)` | 返回步骤的中文标题，未登记的 ID 原样返回 |
| `InstallSteps()` / `UninstallSteps()` | 按执行顺序返回步骤 ID |

### 步骤 ID
| 流程 | 步骤 ID（常量名为 `Step` 加驼峰） |
| --- | --- |
| 安装 | `check-space`、`stop-services`、`stop-processes`、`copy-files`、`create-data-dir`、`register-services`、`add-firewall-rules`、`write-uninstall-entry`、`create-shortcuts`、`start-services` |
| 卸载 | `stop-processes`、`remove-service-sunshine`、`remove-service-core`、`remove-firewall-rules`、`remove-virtual-display`、`remove-program-files`、`remove-shortcuts`、`remove-uninstall-entry`、`remove-data` |

`stop-processes` 在两个流程里共用同一个 ID 与标题。

## 测试
用例见 `test_cases/installer/unit/layout_test_cases.md`，执行命令 `cd apps/installer && go test ./internal/layout ./internal/progress -v`。
