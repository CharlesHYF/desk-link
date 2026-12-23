# 安装布局、所有权与进度类型单元测试用例
> 被测代码：`apps/installer/internal/layout/layout.go`、`apps/installer/internal/progress/progress.go`，测试代码：`layout_test.go`、`progress_test.go`
> 执行命令：`cd apps/installer && go test ./internal/layout ./internal/progress -race -v`
> 说明：带盘符的路径在任何系统上都按反斜杠规则处理，用例在 macOS 与 Linux 上也能验证 Windows 路径；测试函数名与用例主题对应

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LAY-001 | P0 | 默认安装目录 | - | New(roots, "") | InstallDir 为 ProgramFiles\DeskLink | 与预计一致 | Pass | - |
| LAY-002 | P0 | 选择 D:\Apps 追加产品目录 | - | `D:\Apps` | 归一化为 `D:\Apps\DeskLink` | 与预计一致 | Pass | - |
| LAY-003 | P1 | 已是 DeskLink 目录不重复追加 | - | `D:\Apps\DeskLink`、`D:\Apps\DeskLink-Beta`、`D:\Apps\desklink` | 原样返回 | 与预计一致 | Pass | - |
| LAY-004 | P1 | 清理分隔符 | - | `D:\Apps\`、`D:/Apps/Tools` | `D:\Apps\DeskLink`、`D:\Apps\Tools\DeskLink` | 与预计一致 | Pass | - |
| LAY-005 | P1 | 宿主系统路径 | 临时目录 | t.TempDir() | 返回 filepath.Join(目录, "DeskLink") | 与预计一致 | Pass | - |
| LAY-006 | P0 | 拒绝空串与相对路径 | - | `""`、空白、`Apps\DeskLink`、`D:Apps` | 返回 ErrInstallDirInvalid | 与预计一致 | Pass | - |
| LAY-007 | P0 | 拒绝含 .. 的路径 | - | `D:\Apps\..\Windows`、`D:/Apps/../Windows` | 返回 ErrInstallDirInvalid | 与预计一致 | Pass | - |
| LAY-008 | P0 | 拒绝盘符根 | - | `D:\`、`D:/`、`D:` | 返回 ErrInstallDirInvalid | 与预计一致 | Pass | - |
| LAY-009 | P2 | 拒绝网络路径 | - | `\\server\share\DeskLink` | 返回 ErrInstallDirInvalid | 与预计一致 | Pass | - |
| LAY-010 | P1 | New 归一化用户选择 | - | `D:\Apps`、`Apps` | 前者 `D:\Apps\DeskLink`，后者返回 ErrInstallDirInvalid | 与预计一致 | Pass | - |
| LAY-011 | P1 | 系统目录根缺字段 | CommonDesktop 为空 | New(roots, "") | 返回 ErrRootsInvalid，信息含 CommonDesktop | 与预计一致 | Pass | - |
| LAY-012 | P0 | 全部路径方法 | Windows 风格 roots | New(roots, "") | 程序、sunshine、moonlight、图标、卸载程序、标记文件、数据目录、配置、日志、开始菜单、桌面快捷方式路径与文档一致 | 与预计一致 | Pass | - |
| LAY-013 | P0 | 数据目录不随安装目录变化 | 安装到 D:\Apps | New(roots, `D:\Apps`) | DataDir 仍为 `C:\ProgramData\DeskLink`，程序路径在 `D:\Apps\DeskLink` | 与预计一致 | Pass | - |
| LAY-014 | P1 | 宿主系统 roots | t.TempDir() | New(roots, "") | 路径用 filepath.Join 拼接 | 与预计一致 | Pass | - |
| LAY-015 | P0 | 卸载命令带引号 | - | UninstallString() | `"C:\Program Files\DeskLink\uninstall.exe" --uninstall` | 与预计一致 | Pass | - |
| LAY-016 | P0 | 服务定义顺序与命令 | - | Services() | 先 desk-link-sunshine（显示名 DeskLink Sunshine，程序 sunshine\tools\sunshinesvc.exe，无参数），后 desk-link（显示名 DeskLink，程序 desk-link.exe，无参数） | 与预计一致 | Pass | TestServicesOrderAndCommands |
| LAY-017 | P0 | 防火墙规则只放行自己的程序 | - | FirewallRules() | `DeskLink Service` 放行 desk-link.exe，`DeskLink Desktop` 放行 desklink.exe，不含 Sunshine 程序 | 与预计一致 | Pass | - |
| LAY-018 | P0 | 服务名所有权 | - | desk-link、desk-link-sunshine、SunshineService、Tailscale、desk-link-other、Desk-Link、空串 | 前两个 true，其余 false | 与预计一致 | Pass | - |
| LAY-019 | P0 | 防火墙规则名所有权 | - | DeskLink Service、DeskLink Desktop、DeskLink、desklink service、Sunshine、My DeskLink、空串 | 前三个 true，其余 false | 与预计一致 | Pass | 区分大小写，只认 DeskLink 前缀 |
| LAY-020 | P0 | 目录所有权 | - | `C:\Program Files\DeskLink`、`D:\Apps\desklink-beta`、`C:\Program Files\Sunshine`、`C:\Program Files\DeskLink\sunshine`、`D:\`、空串、`/` | 前两个 true，其余 false | 与预计一致 | Pass | - |
| LAY-021 | P0 | 服务启动类型 | - | Services() | desk-link-sunshine 为 ServiceStartManual，desk-link 为 ServiceStartAutomatic | 与预计一致 | Pass | TestServicesStartTypes；LAY-016 的名称、程序与参数断言不变 |

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PRG-001 | P0 | 安装步骤均有中文标题 | - | InstallSteps() 的 10 个步骤 ID | TitleOf 返回含中文且不等于 ID 的标题 | 与预计一致 | Pass | - |
| PRG-002 | P0 | 卸载步骤均有中文标题 | - | UninstallSteps() 的 10 个步骤 ID | 同上 | 与预计一致 | Pass | - |
| PRG-003 | P0 | 步骤 ID 取值与顺序 | - | InstallSteps()、UninstallSteps() | 与 prd 约定的 ID 及顺序一致 | 与预计一致 | Pass | - |
| PRG-004 | P2 | 同一流程步骤 ID 不重复 | - | 两个流程 | 无重复 | 与预计一致 | Pass | - |
| PRG-005 | P2 | 未登记步骤返回 ID | - | TitleOf("unknown-step") | 返回 unknown-step | 与预计一致 | Pass | - |
| PRG-006 | P1 | 状态取值 | - | 五个 StepState 常量 | running、done、failed、skipped、rolled-back | 与预计一致 | Pass | - |
| PRG-007 | P2 | Noop 丢弃事件 | - | Noop()(Progress{}) | 非 nil 且不 panic | 与预计一致 | Pass | - |
