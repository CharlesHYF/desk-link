# Windows 安装引擎（setup）
> 模块职责：执行 DeskLink 的全新安装与覆盖安装，任一步失败时逆序回滚本次写入的全部对象
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer
> 关联表：HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\DeskLink（64 位视图）
> 关联服务：desk-link 与 desk-link-sunshine 两个 Windows 服务、Windows 防火墙、开始菜单与公共桌面快捷方式
> 需求来源：docs/prd.md 3.1 安装、卸载与组件管理中的 Windows 安装第 3、4、5 条

## 当前状态
引擎、单元测试与本文档已完成，测试使用 `winsysfake` 与 `t.TempDir()`，在 macOS 上实跑通过。引擎尚未接入安装器界面与 `desklink-setup` 入口，真实 Windows 系统调用（服务、防火墙、COM 快捷方式）没有在 Windows 上端到端实跑，见 `docs/notes.md` 待实测项。

## 目录结构
```text
apps/installer/internal/setup/
  setup.go           入口 Run、选项与依赖类型、InstallError、失败原因归类、BundlePayload 适配器
  steps.go           十个安装步骤与步骤间共享的 installation 状态
  rollback.go        各步骤的撤销动作与逆序回滚
  existing.go        DetectExisting 与安装目录比较
  setup_test.go      全新安装、磁盘空间、选项校验与共用测试辅助
  upgrade_test.go    覆盖安装
  rollback_test.go   全新安装与覆盖安装的失败回滚
```

## 设计约定
```text
Run --> DetectExisting --> 目录不同 --> ErrInstallDirMismatch（不执行任何步骤）
          |
          | 全新安装且目录已存在并非空
          +----------------------------> ErrInstallDirNotEmpty（不执行任何步骤）
          |
          v
    按顺序执行步骤 --> 全部成功 --> 删除 .backup --> Result
          |
          | 某步失败
          v
    上报 failed --> 逆序撤销已开始的步骤（含失败步骤）--> *InstallError
```

- 引擎只依赖 `Dependencies` 里的 `winsys` 接口，文件操作直接用标准库，测试把系统目录根指向临时目录。
- 回滚使用 `context.WithoutCancel(ctx)`，ctx 取消视同失败，但回滚本身不受取消影响。
- 回滚只操作本次写入的对象：服务名必须通过 `layout.IsOwnedServiceName`，防火墙规则名必须通过 `layout.IsOwnedFirewallRuleName`，删除目录前必须通过 `layout.IsOwnedDir`，任一判定为 false 时跳过或拒绝。
- 写入对象在写入成功后才登记，登记过的对象才会被撤销，失败的那一步也会撤销它已经完成的部分。
- 覆盖安装时已有安装目录固定为卸载项的 InstallLocation，比较不区分大小写，正反斜杠等价。
- 全新安装拒绝已存在且非空的安装目录：`ValidateFreshInstallDir` 在 `Run` 的 `DetectExisting` 与目录一致性校验之后、任何步骤之前执行，目录不存在或是空目录才放行，目标路径是文件、含任何文件或子目录（包括已有 `desklink-install.json`）都返回 `ErrInstallDirNotEmpty`。原因是卸载会整体删除安装目录，安装前就在该目录里的用户文件会随之丢失；覆盖安装不受此校验影响。
- 组件包由 `BundlePayload` 适配：`*payload.Bundle` 没有 `ProductVersion` 方法，适配器从 `Manifest().ProductVersion` 取版本。

## 安装入口（Run）
### 功能描述
按固定顺序执行十个步骤。已有安装（卸载项存在且 InstallLocation 非空）时为覆盖安装，否则为全新安装。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `Run(ctx context.Context, opts Options, deps Dependencies, report progress.Reporter) (Result, error)` |
| 探测 | `DetectExisting(registry winsys.RegistryController) (Existing, bool, error)` |

### 入参要求
| 参数 | 说明 |
| --- | --- |
| `Options.Layout` | 安装布局，覆盖安装时安装目录必须与已有安装一致 |
| `Options.Payload` | 组件包，提供 `ProductVersion`、`RequiredBytes`、`Extract` |
| `Options.CreateDesktopShortcut` | 是否创建公共桌面快捷方式 |
| `Options.SelfExePath` | 复制为 `uninstall.exe` 的安装器自身路径，不能为空，其文件大小计入所需磁盘空间；导出函数 `RequiredInstallBytes(payload, selfExePath)` 是"组件包大小 + uninstall.exe 大小"的唯一计算入口 |
| `Options.Logger` | 诊断日志，为空时丢弃 |
| `Options.LogPath` | 写入 `InstallError.LogPath`，供界面提示诊断日志位置 |
| `Dependencies` | 七个 `winsys` 接口，缺任一个返回 `ErrOptionsInvalid` |
| `report` | 进度回调，为空时丢弃 |

### 返回
成功返回 `Result{IsUpgrade, PreviousVersion, InstallDir}`。失败返回 `*InstallError`（执行阶段）或普通错误（执行前的选项校验、已有安装探测、目录不一致）。

## 步骤表
每个步骤上报 `running` 与 `done`，不适用时只上报 `skipped`。copy-files 解压期间追加若干条 `running` 事件，只更新 `Percent` 与 `Message`。总进度按步骤均分，每步 10%。

| 序号 | 步骤 ID | 全新安装 | 覆盖安装 | 动作 |
| --- | --- | --- | --- | --- |
| 1 | check-space | 执行 | 执行 | 读取 `SelfExePath` 文件大小，取安装目录所在卷的可用字节数，小于"组件包大小 + uninstall.exe 大小 + 64 MiB"时失败，错误含所需与可用字节数；`SelfExePath` 为空或读取失败时按普通错误失败，不归为磁盘不足 |
| 2 | stop-services | 跳过 | 执行 | 按 desk-link-sunshine、desk-link 顺序停止已存在的服务，每个最多 30 秒，只记录停止前处于运行中的服务供回滚重启 |
| 3 | stop-processes | 跳过 | 执行 | `TerminateUnderDir` 结束安装目录下的进程，覆盖桌面界面与 Moonlight |
| 4 | copy-files | 执行 | 执行 | 覆盖安装先把安装目录改名为 `<目录>.backup`；`Extract` 到安装目录；复制 `SelfExePath` 为 `uninstall.exe`；写入 `desklink-install.json` |
| 5 | create-data-dir | 执行 | 执行 | `SecureDataDir(DataDir)`，再创建 `sunshine` 与 `logs` 子目录，已有数据不清空 |
| 6 | register-services | 执行 | 执行 | 按 `Layout.Services()` 顺序，不存在则 `Create`，存在则 `UpdateConfig`；启动类型取自服务定义，覆盖安装把旧版的自动启动改为手动 |
| 7 | add-firewall-rules | 执行 | 执行 | 按 `Layout.FirewallRules()` 逐条 `Add` |
| 8 | write-uninstall-entry | 执行 | 执行 | 写入卸载项，字段见下表 |
| 9 | create-shortcuts | 执行 | 执行 | 开始菜单两个快捷方式；选项为真时建桌面快捷方式，覆盖安装且选项为假时删除已有桌面快捷方式 |
| 10 | start-services | 执行 | 执行 | 只启动自动启动的服务，即只启动 desk-link，最多 30 秒；手动启动的 desk-link-sunshine 不由安装器启动，由 desk-link 写好 `sunshine.conf` 后启停 |

全部成功后删除 `.backup` 目录，删除失败只记录警告。

### 卸载项字段
| 字段 | 值 |
| --- | --- |
| KeyName | `DeskLink` |
| DisplayName | `DeskLink` |
| DisplayVersion | `Payload.ProductVersion()` |
| DisplayIcon | `Layout.IconFile()` |
| Publisher | `DeskLink 项目` |
| UninstallString | `Layout.UninstallString()` |
| InstallLocation | 安装目录 |
| EstimatedSizeKB | (组件包大小 + uninstall.exe 大小) / 1024，超出 uint32 时取最大值 |

### desklink-install.json
```json
{
  "productVersion": "1.0.0",
  "installedAt": "2026-12-04T08:00:00Z",
  "files": ["desklink.exe", "sunshine/tools/sunshinesvc.exe", "uninstall.exe"]
}
```
`files` 为相对安装目录的斜杠路径，含 `uninstall.exe`，不含记录文件自身。

## 回滚表
任一步失败时，对已开始的步骤（含失败步骤）按逆序执行撤销，每个有撤销动作的步骤上报 `rolled-back`。stop-processes 与 check-space 没有撤销动作。

| 步骤 | 全新安装的撤销 | 覆盖安装的撤销 |
| --- | --- | --- |
| start-services | 逆序停止本次尝试启动的服务 | 同左 |
| create-shortcuts | 删除本次创建的快捷方式 | 保留快捷方式（路径与旧安装相同），恢复被删除的桌面快捷方式 |
| write-uninstall-entry | 删除卸载项 | 写回旧卸载项 |
| add-firewall-rules | 删除本次新增的规则 | 同左，安装前已存在的同名规则保持不动 |
| register-services | 停止并删除本次创建的服务；已存在的服务把启动路径与启动类型恢复为原值 | 同左 |
| create-data-dir | 数据目录是本次创建的则删除，否则只删除本次创建且为空的子目录 | 同左，旧数据不动 |
| copy-files | 删除本次写入的文件，安装目录是本次创建的则整个删除 | 删除新安装目录，把 `.backup` 改名回安装目录 |
| stop-services | 无 | 重新启动覆盖安装前处于运行中的服务（最后执行），原本停止的服务不启动 |

回滚过程中某一步出错不会中止，其余撤销照常执行，错误收集到 `InstallError.RollbackErrors`，该步事件的 `Message` 提示出错数量。

## 失败原因与错误表
`InstallError{StepID, Reason, Cause, RollbackErrors, LogPath}`，`Unwrap` 返回 `Cause`，因此 `errors.Is` 可识别下表的哨兵错误。`Reason` 按先后顺序归类：

| 归类 | 判定 | Reason |
| --- | --- | --- |
| 磁盘空间不足 | `errors.Is(cause, ErrDiskInsufficient)` | `ReasonDiskInsufficient` |
| 文件被占用 | `winsys.IsFileInUse(cause)` | `ReasonFileInUse` |
| 已取消 | `errors.Is(cause, context.Canceled)` | `ReasonCanceled` |
| 服务创建失败 | 失败步骤是 register-services | `ReasonServiceCreateFailed` |
| 其他 | 以上都不是 | `安装过程中出现错误：<步骤标题>失败` |

| 错误 | 含义 | 返回位置 |
| --- | --- | --- |
| `ErrDiskInsufficient` | 可用空间不足，信息含所需与可用字节数 | check-space，包在 `*InstallError` 里 |
| `ErrInstallDirMismatch` | 已有安装的位置与本次选择不同 | `Run` 在执行任何步骤前直接返回 |
| `ErrInstallDirNotEmpty` | 全新安装的目标目录已存在且不为空，或目标路径是文件 | `Run` 在执行任何步骤前直接返回，不写任何文件 |
| `ErrOptionsInvalid` | 缺组件包、安装布局或某个系统接口 | `Run` 在执行任何步骤前直接返回 |
| `*InstallError` | 某一步失败，已完成回滚 | `Run` 执行阶段 |

## 边界与已知限制
- 覆盖安装用目录改名备份，旧安装目录里没有登记在组件包中的文件不会带到新版本；用户数据在 `ProgramData` 下，不受影响。
- 上次失败遗留的 `.backup` 目录在下次覆盖安装开始时删除，名称不以 DeskLink 开头的目录一律拒绝删除。
- 全新安装目标目录已存在时（只可能是空目录）不改名也不整体删除，回滚只删除本次写入的文件与变空的子目录。
- 上次卸载因文件被占用留下的残留目录会被判为非空，需要重启电脑或手动删除后才能再次全新安装到同一目录；界面提示见 `app.reasonDirNotEmpty`。
- 服务查询只能得到启动路径与启动类型，回滚时已有服务只恢复这两项，显示名与参数沿用新版本定义（同一安装目录下两者相同）。
- 覆盖安装时 desk-link-sunshine 在 stop-services 被停止后不再由安装器启动，覆盖安装成功后它保持停止，由 desk-link 按需启动；覆盖安装失败回滚时 stop-services 只记录停止前处于 running 或 start-pending 的服务，只重新启动这些服务，原本停止的 desk-link-sunshine 不会被回滚启动。
- 覆盖安装回滚时是否恢复被删除的桌面快捷方式，依据删除前该路径上是否存在文件判断。
- 压测：不适用，安装引擎不对外提供接口，见 `test_cases/stress/README.md`。

## 测试
用例见 `test_cases/installer/unit/setup_test_cases.md`，执行命令 `cd apps/installer && go test ./internal/setup -race -v`。

## 与 desk-link 服务的约定
desk-link 服务在安装目录下按 `<当前程序目录>\sunshine\sunshine.exe` 定位 Sunshine，存在即用 `desk-link-sunshine` 服务模式启动，服务名与本模块的 `ServiceSunshineName` 一致。Sunshine 配置目录固定为 `%ProgramData%\DeskLink\sunshine`，与 `layout.SunshineConfigDir()` 一致，修改任一处需同步另一处，见 docs/modules/host-service/overview.md。

## 服务启动顺序图（M1 集成 T6）
下图是安装引擎注册与启动服务的顺序，`desk-link-sunshine` 为手动启动，不由安装器启动，取舍见 docs/decisions.md 第 29 条。

```ascii
+---------------------+     +----------------------+     +------------------------+
| 6 register-services | --> | 10 start-services    | --> | 安装完成               |
| 创建或更新两个服务  |     | 只启动 desk-link     |     | desk-link 运行中       |
+---------------------+     +----------------------+     +------------------------+
 desk-link          自动启动                                      |
 desk-link-sunshine 手动启动(demand start)                        | 需要被控时
                                                                  v
                                       +--------------------------------------------+
                                       | desk-link 选好端口，写好 sunshine.conf     |
                                       | 启动 desk-link-sunshine，健康检查通过      |
                                       +--------------------------------------------+
                                                                  |
                                                                  | 退出或关闭被控
                                                                  v
                                       +--------------------------------------------+
                                       | desk-link 停止 desk-link-sunshine          |
                                       +--------------------------------------------+
```

覆盖安装时 stop-services 先停 desk-link-sunshine 再停 desk-link，成功后 desk-link-sunshine 保持停止。
