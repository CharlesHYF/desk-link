# Windows 系统适配层单元测试用例
> 被测代码：`apps/installer/internal/winsys/`，测试代码：`winsys_test.go`、`winsys_windows_test.go`、`winsysfake/fake_test.go`
> 执行命令：`cd apps/installer && go test ./internal/... -v`；Windows 交叉编译检查：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...`
> 说明：Windows 专属用例只在 Windows 上编译；需要管理员权限的用例在非提权时 `t.Skip`。macOS 上没有实跑 Windows 专属用例，实际结果列写明未验证。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WS-001 | P0 | 含空格的服务路径加引号 | - | `C:\Program Files\DeskLink\desk-link.exe` | `"C:\Program Files\DeskLink\desk-link.exe"` | 与预计一致 | Pass | TestBuildServiceCommandLine |
| WS-002 | P1 | 不含空格的路径不加引号 | - | `C:\DeskLink\desk-link.exe` | 原样返回 | 与预计一致 | Pass | - |
| WS-003 | P1 | 参数含空格、空参数、引号与结尾反斜杠 | - | 含空格的参数、`""`、`say "hi"`、以 `\` 结尾的路径 | 按 CommandLineToArgvW 规则转义 | 与预计一致 | Pass | 边界 |
| WS-004 | P1 | 从服务命令行解析可执行文件路径 | - | 带引号与参数、无引号带参数、仅路径、引号未闭合、空串 | 返回不含引号与参数的路径，空串返回空串 | 与预计一致 | Pass | TestParseServiceBinaryPath |
| WS-005 | P1 | 命令行组装后再解析得到原路径 | - | 含空格路径加两个参数 | 解析结果等于原路径 | 与预计一致 | Pass | - |
| WS-006 | P0 | 卸载项键值表含全部必需值 | - | 填满全部字段的 UninstallEntry | 字符串值含 DisplayName、DisplayVersion、DisplayIcon、Publisher、UninstallString、InstallLocation；DWORD 值含 EstimatedSize、NoModify=1、NoRepair=1 | 与预计一致 | Pass | TestBuildUninstallValues |
| WS-007 | P1 | 卸载项键值表跳过空字段 | - | 只有 KeyName 与 DisplayName | 只有 DisplayName 与 NoModify、NoRepair | 与预计一致 | Pass | 边界 |
| WS-008 | P1 | 键值表还原为卸载项 | - | 先组装再解析 | 与原卸载项相等 | 与预计一致 | Pass | - |
| WS-009 | P1 | 卸载项校验 | - | 键名为空、含 `\`、含 `/`、显示名为空、合法 | 前四种返回对应中文错误，合法返回 nil | 与预计一致 | Pass | 异常 |
| WS-010 | P0 | IsFileInUse 识别包装的 ErrFileInUse | - | nil、ErrFileInUse、多层 fmt.Errorf %w 包装、其他错误、ErrAccessDenied、ErrNotExist 路径错误 | nil 为 false；ErrFileInUse 及其多层包装为 true；其他错误、ErrAccessDenied、ErrNotExist 路径错误为 false | 与预计一致 | Pass | TestIsFileInUse |
| WS-011 | P1 | 路径归属判断 | - | 直接子文件、深层子文件、大小写不同、末尾分隔符、正斜杠、同名前缀兄弟目录、目录自身、无关路径、空值 | 前五种 true，其余 false | 与预计一致 | Pass | TestIsPathUnderDir |
| WS-012 | P1 | 用户 SID 判定 | - | `S-1-5-21-...`、`S-1-12-1-...`、`S-1-5-18/19/20`、空串 | 前两种 true，其余 false | 与预计一致 | Pass | - |
| WS-013 | P0 | 非 Windows 平台 NewSystem 返回不支持 | 非 Windows 平台 | 调用 NewSystem | 返回 ErrUnsupportedPlatform，各接口为 nil | 与预计一致 | Pass | Windows 上自动跳过 |
| WS-014 | P1 | 非 Windows 平台提权相关函数 | 非 Windows 平台 | IsElevated、RelaunchElevated、LaunchUnelevated | false、ErrUnsupportedPlatform、ErrUnsupportedPlatform | 与预计一致 | Pass | - |
| WS-015 | P0 | Windows 上 NewSystem 返回全部控制器 | Windows | 调用 NewSystem | 无错误，七个接口都非 nil | 未验证（未在 Windows 实跑） | 未验证 | winsys_windows_test.go |
| WS-016 | P0 | IsElevated 与进程令牌一致 | Windows | 调用 IsElevated | 与令牌的 IsElevated 相同 | 未验证（未在 Windows 实跑） | 未验证 | 非提权也能跑 |
| WS-017 | P0 | Folders 返回存在的系统目录 | Windows | 调用 Folders | 五个目录非空且存在 | 未验证（未在 Windows 实跑） | 未验证 | 非提权也能跑 |
| WS-018 | P0 | FreeBytes 对已存在与不存在路径 | Windows | 临时目录、尚未创建的深层路径 | 都返回大于 0 | 未验证（未在 Windows 实跑） | 未验证 | 非提权也能跑 |
| WS-019 | P1 | UserAppDataDirs 只返回存在的目录 | Windows | 调用 UserAppDataDirs | 每项以 `AppData\Roaming\DeskLink` 结尾且是目录 | 未验证（未在 Windows 实跑） | 未验证 | - |
| WS-020 | P1 | 非提权查询不存在与已存在的服务 | Windows | Query 不存在的服务、Query EventLog | not-found 且路径为空、running 且路径非空 | 未验证（未在 Windows 实跑） | 未验证 | - |
| WS-021 | P1 | Stop 与 Delete 不存在的服务 | Windows | 对不存在的服务调用 | 都返回 nil | 未验证（未在 Windows 实跑） | 未验证 | 需要连接 SCM |
| WS-022 | P1 | IsFileInUse 识别 Windows 错误码 | Windows | 共享冲突、锁冲突、路径错误包装的拒绝访问、裸拒绝访问、路径错误包装的文件不存在 | 前三种 true，后两种 false | 未验证（未在 Windows 实跑） | 未验证 | - |
| WS-023 | P0 | 服务创建、重复创建、更新与删除 | Windows 管理员 | Create、再次 Create、Query、UpdateConfig、Stop、Delete | 第二次返回 ErrServiceExists；Query 为 stopped 且路径匹配；删除后为 not-found | 未验证（未在 Windows 实跑） | 未验证 | 非提权时跳过 |
| WS-024 | P0 | 防火墙规则同名替换、前缀列出与删除 | Windows 管理员 | Add 两次、ListNames、Delete 两次 | 同名只有一条；删除两次都成功；删除后列表为空 | 未验证（未在 Windows 实跑） | 未验证 | 非提权时跳过 |
| WS-025 | P0 | 卸载项写入、读取与删除 | Windows 管理员 | Write、Read、Delete 两次、再 Read | 读取与写入一致；删除两次都成功；再读 found 为 false | 未验证（未在 Windows 实跑） | 未验证 | 非提权时跳过 |
| WS-026 | P1 | 快捷方式创建与删除 | Windows | 在不存在的子目录创建，再删除两次 | 文件生成；两次删除都成功；文件消失 | 未验证（未在 Windows 实跑） | 未验证 | 非提权也能跑 |
| WS-027 | P0 | 结束目录内的进程及其子进程 | Windows | 在两个目录各复制 cmd.exe 运行 ping，对其中一个目录调用 TerminateUnderDir | 返回并结束目录内 cmd 与它的子进程 ping.exe；另一个目录的 cmd 与它的 ping 仍运行 | 2026-12-12 在 Windows 11 ARM64 虚拟机实跑通过 | Pass | TestTerminateUnderDirEndsProcessesInsideDirectoryAndTheirChildren，非提权也能跑 |
| WS-027A | P1 | 真实用户的界面缓存目录 | Windows | UserWebViewDataDirs | 每项名称以 desklink 开头、以 .exe 结尾，父目录为 AppData\Roaming | 2026-12-12 在 Windows 11 ARM64 虚拟机实跑通过 | Pass | TestUserWebViewDataDirsReturnsOnlyDeskLinkExeNamedDirectories |
| WS-028 | P1 | 登记重启后删除 | Windows 管理员 | 对已存在的临时文件调用 | 返回 nil | 未验证（未在 Windows 实跑） | 未验证 | 非提权时跳过，文件会在重启后删除 |
| WS-029 | P1 | 保护数据目录 | Windows 管理员 | 对不存在的多级目录调用 SecureDataDir | 目录被创建且无错误，DACL 为保护型：SYSTEM 与管理员完全控制，Users 只读根目录下的文件 | 未验证（未在 Windows 实跑） | 未验证 | 非提权时跳过 |
| WS-030 | P0 | 数据目录只给 Users 授予根目录文件读取 | Windows 管理员；根目录与 sunshine 子目录下各有预先存在的文件 | SecureDataDir 后在根目录与 sunshine 下各新建一个文件，读取各对象的 DACL | 根目录 DACL 为保护型；根目录及其下已有与新建文件都有 Users 允许 FILE_GENERIC_READ 的 ACE 且无写入权限位；sunshine 子目录及其文件没有 Users ACE | 未验证（未在 Windows 实跑） | 未验证 | 回归，TestSecureDataDirGrantsUsersReadOnRootFilesOnly，非提权时跳过 |
| WF-001 | P0 | 调用记录按调用顺序 | - | Stop、Create、Start、防火墙 Add、卸载项 Write、快捷方式 Create、SecureDataDir、Folders | Calls 顺序与格式一致，ResetCalls 后为空 | 与预计一致 | Pass | winsysfake |
| WF-002 | P0 | 按方法名与对象注入错误 | - | 对 desk-link-sunshine 注入、对方法整体注入、清除 | 只影响匹配的调用；清除后恢复；调用仍被记录 | 与预计一致 | Pass | - |
| WF-003 | P1 | 注入错误时不改变状态 | - | 对 Create 注入错误 | 返回注入的错误且服务不存在 | 与预计一致 | Pass | - |
| WF-004 | P0 | 预置 SunshineService 后删除其他服务不影响它 | 预置运行中的 SunshineService | Delete desk-link-sunshine、desk-link、不存在的服务 | SunshineService 仍存在且为 running，Query 返回其路径 | 与预计一致 | Pass | PRD 3.1 卸载第 4 条 |
| WF-005 | P1 | 服务语义与真实实现一致 | - | Query 不存在、Stop 不存在、Start 或 UpdateConfig 不存在、重复 Create、Start、UpdateConfig、Stop | 不存在 Query 为 not-found、Stop 为 nil、Start 与 UpdateConfig 报错；重复 Create 为 ErrServiceExists；状态与配置按预期变化 | 与预计一致 | Pass | - |
| WF-006 | P1 | ctx 已取消时等待类方法失败 | ctx 已取消 | Start、Stop、Delete | 都返回 context.Canceled，服务保持存在 | 与预计一致 | Pass | 边界 |
| WF-007 | P1 | 防火墙预置保留、前缀过滤与同名覆盖 | 预置 Tailscale-In | 添加三条 DeskLink 规则后按前缀列出并删除 | 前缀不区分大小写；同名覆盖；删除后只剩 Tailscale-In | 与预计一致 | Pass | PRD 3.1 卸载第 4 条 |
| WF-008 | P1 | 卸载项预置、覆盖与删除 | 预置旧版本卸载项 | Read、Write 新版本、Delete 两次、再 Read | 读到旧版本；覆盖为新版本；删除后 found 为 false | 与预计一致 | Pass | - |
| WF-009 | P1 | 快捷方式预置、创建与删除 | 预置一个快捷方式 | Create、查询路径、Delete 两次 | 路径按字母序；删除后保留预置项 | 与预计一致 | Pass | - |
| WF-010 | P1 | TerminateUnderDir 只结束目录内的预置进程 | 预置两个进程 | 对 DeskLink 目录调用 | 只返回并移除目录内进程 | 与预计一致 | Pass | - |
| WF-011 | P1 | 系统目录、磁盘空间、用户目录与文件操作 | - | 默认与预置值、两次 ScheduleDeleteOnReboot、SecureDataDir | 返回预置值；重启删除路径保持登记顺序；记录被保护目录 | 与预计一致 | Pass | - |
| WF-012 | P1 | 各控制器都能被注入错误 | - | 对防火墙、卸载项读取、快捷方式、进程、磁盘空间、重启删除注入 ErrAccessDenied | 都返回 ErrAccessDenied 且记录一次调用 | 与预计一致 | Pass | - |
