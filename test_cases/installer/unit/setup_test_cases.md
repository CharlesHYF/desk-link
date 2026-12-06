# Windows 安装引擎单元测试用例
> 被测代码：`apps/installer/internal/setup/*.go`，测试代码：`setup_test.go`、`upgrade_test.go`、`rollback_test.go`
> 执行命令：`cd apps/installer && go test ./internal/setup -race -v`；Windows 交叉编译检查：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./internal/setup`
> 说明：测试用 `winsysfake` 与 `t.TempDir()`，安装文件真实写入临时目录，服务、规则、卸载项与快捷方式只存在于内存实现中，没有在 Windows 上端到端实跑

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| SET-001 | P0 | 全新安装产物齐全 | 无已有安装，预置 SunshineService 与 Tailscale-In | Run，CreateDesktopShortcut=true | 两个服务自动启动且已运行；两条 DeskLink 规则；卸载项字段完整；开始菜单与桌面共三个快捷方式；安装目录含解压文件、uninstall.exe、desklink-install.json；无 .backup | 与预计一致 | Pass | TestRunFreshInstall |
| SET-002 | P0 | 进度事件按步骤 ID 顺序 | 全新安装 | Run 带 Reporter | 事件序列为 check-space 到 start-services，stop-services 与 stop-processes 为 skipped，百分比不回退且最后为 100 | 与预计一致 | Pass | TestRunReportsStepsInOrder |
| SET-003 | P1 | 服务启动顺序 | 全新安装 | Run | 先 desk-link-sunshine 后 desk-link，启动在全部快捷方式创建之后；创建顺序同样 sunshine 在前；无删除调用 | 与预计一致 | Pass | - |
| SET-004 | P0 | 不创建桌面快捷方式 | 全新安装 | CreateDesktopShortcut=false | 只有开始菜单两个快捷方式 | 与预计一致 | Pass | - |
| SET-005 | P0 | 可用空间不足 | 可用空间为 RequiredBytes + 64 MiB - 1 | Run | 返回 ErrDiskInsufficient，Reason 为磁盘空间不足，错误含所需与可用字节数；安装目录、数据目录、服务、规则、快捷方式都未创建 | 与预计一致 | Pass | 边界 |
| SET-006 | P1 | 可用空间刚好够 | 可用空间为 RequiredBytes + 64 MiB | Run | 安装成功 | 与预计一致 | Pass | 边界 |
| SET-007 | P1 | 查询可用空间失败 | FreeBytes 注入错误 | Run | InstallError.StepID 为 check-space，不是 ErrDiskInsufficient | 与预计一致 | Pass | 异常 |
| SET-008 | P0 | 数据目录受保护且保留已有文件 | DataDir 下已有 credentials.json | Run | SecureDataDir 调用一次，已有文件内容不变，sunshine 与 logs 子目录存在 | 与预计一致 | Pass | - |
| SET-009 | P1 | 选项不完整 | 缺组件包、缺安装布局或缺某个系统接口 | Run | 返回 ErrOptionsInvalid，没有任何系统调用 | 与预计一致 | Pass | 异常 |
| SET-010 | P1 | SelfExePath 为空 | 全新安装 | Run | copy-files 失败并回滚，安装目录不存在 | 与预计一致 | Pass | 异常 |
| SET-011 | P1 | 安装目录预先存在且为空 | 目录已存在，解压第三个文件前失败 | Run | 失败后目录仍在且为空，本次写入的文件与子目录已删除 | 与预计一致 | Pass | 边界 |
| SET-012 | P0 | DetectExisting | 无卸载项、完整卸载项、InstallLocation 为空、读取失败 | DetectExisting | 依次返回未命中、命中并带目录与版本、未命中、错误 | 与预计一致 | Pass | 表驱动 |
| SET-013 | P1 | DetectExisting 读取的键名 | 空注册表 | DetectExisting | 只调用 registry.read DeskLink | 与预计一致 | Pass | - |
| SET-014 | P1 | 目录比较 | 完全相同、大小写不同、正反斜杠与末尾分隔符、不同目录、同名前缀目录 | isSameDir | 前三种相同，后两种不同 | 与预计一致 | Pass | 边界 |
| SET-015 | P1 | 估算大小 | -1、1023、1024、超出 uint32 | estimateSizeKB | 0、0、1、uint32 最大值 | 与预计一致 | Pass | 边界 |
| SET-016 | P0 | 拒绝删除不属于 DeskLink 的目录 | 目录名为 Other | removeOwnedTree | 返回错误且目录仍在；DeskLink 目录可删除 | 与预计一致 | Pass | 安全 |
| SET-017 | P0 | 失败原因归类 | 磁盘不足、文件占用、服务创建、取消、其他、占用与服务创建并存 | classifyReason | 分别返回对应 Reason，占用优先于服务创建 | 与预计一致 | Pass | 表驱动 |
| SET-018 | P0 | 真实组件包经适配器安装 | payload.Open 打开内存组件包 | NewBundlePayload 后 Run | 版本取自清单，文件按清单内容写入，卸载项版本为清单版本 | 与预计一致 | Pass | - |
| SET-019 | P2 | InstallError 文本与 Unwrap | - | Error、Unwrap、errors.Is | 文本含步骤与原因，能识别 ErrDiskInsufficient | 与预计一致 | Pass | - |
| SET-020 | P0 | 全新安装拒绝非空的已有目录 | 无已有安装；Documents/DeskLinkNotes 下已有 my-notes.txt | 以该目录建布局后 Run | errors.Is ErrInstallDirNotEmpty，Result 为空；my-notes.txt 内容不变且目录只有该文件；无 desklink-install.json、uninstall.exe、.backup 与数据目录；无进度事件；调用记录只有 registry.read DeskLink；无服务、规则、快捷方式与卸载项写入 | 与预计一致 | Pass | TestRunRejectsNonEmptyExistingInstallDir |
| SET-021 | P0 | 已有 desklink-install.json 的目录也拒绝 | 无注册表记录；安装目录内只有 desklink-install.json | Run | errors.Is ErrInstallDirNotEmpty，不写入 desklink.exe | 与预计一致 | Pass | 边界，TestRunRejectsExistingInstallDirContainingMarkerFile |
| SET-022 | P0 | 安装路径是普通文件 | 安装目录路径上是一个文件 | Run | errors.Is ErrInstallDirNotEmpty，文件内容不变 | 与预计一致 | Pass | 异常，TestRunRejectsInstallDirThatIsAFile |
| SET-023 | P0 | 全新安装到已存在的空目录 | 安装目录已存在且为空 | Run | 安装成功，IsUpgrade 为 false，写入 desklink.exe 与 desklink-install.json | 与预计一致 | Pass | 边界，TestRunInstallsIntoExistingEmptyDir |
| SET-024 | P1 | 全新安装到不存在的目录 | 安装目录不存在 | Run | 安装成功，写入 desklink.exe | 与预计一致 | Pass | TestRunInstallsIntoMissingInstallDir |
| SET-025 | P0 | 覆盖安装的非空目录不受影响 | 已装 1.0.0，安装目录含旧版本文件 | Run 2.0.0 | 安装成功，IsUpgrade 为 true，旧版本独有文件被替换，新增文件存在 | 与预计一致 | Pass | TestRunUpgradeIntoNonEmptyDirStillSucceeds，现有 upgrade_test.go 全部用例同时回归 |
| SET-026 | P0 | ValidateFreshInstallDir 判定 | 不存在、空目录、含文件、只含空子目录、普通文件 | ValidateFreshInstallDir | 前两种返回 nil，后三种返回 ErrInstallDirNotEmpty 且错误含路径 | 与预计一致 | Pass | 边界，TestValidateFreshInstallDir |
| UPG-001 | P0 | 覆盖安装的停止与启动顺序 | 已装 1.0.0，预置安装目录下两个进程与目录外一个进程 | Run 2.0.0 | 先停 desk-link-sunshine 再停 desk-link，再结束安装目录进程，再 UpdateConfig，最后启动；无 Create 与 Delete；目录外进程保留；Result 为 IsUpgrade 与 PreviousVersion 1.0.0 | 与预计一致 | Pass | - |
| UPG-002 | P0 | 覆盖安装的步骤事件与文件替换 | 同上 | Run 2.0.0 | 十个步骤均为 running 与 done；文件为新版本内容，旧版独有文件消失，新增文件存在；.backup 已删除；卸载项版本为 2.0.0；安装记录为新版本 | 与预计一致 | Pass | - |
| UPG-003 | P0 | 保留数据目录 | DataDir 下有用户数据与日志 | Run 2.0.0 | 文件内容不变 | 与预计一致 | Pass | - |
| UPG-004 | P0 | 安装目录不同 | 已装在默认目录，传入另一目录 | Run | 返回 ErrInstallDirMismatch，无进度事件，只有 registry.read 调用，旧文件不变 | 与预计一致 | Pass | 异常 |
| UPG-005 | P1 | 目录大小写与末尾分隔符不同 | 卸载项 InstallLocation 带末尾分隔符 | Run | 视为同一目录，覆盖安装成功 | 与预计一致 | Pass | 边界 |
| UPG-006 | P1 | 不要桌面快捷方式时删除已有桌面快捷方式 | 已装且有桌面快捷方式 | Run，CreateDesktopShortcut=false | 桌面快捷方式被删除，开始菜单快捷方式保留 | 与预计一致 | Pass | - |
| UPG-007 | P1 | 全新安装不删除桌面快捷方式 | 无已有安装 | Run，CreateDesktopShortcut=false | 没有 shortcut.delete 调用 | 与预计一致 | Pass | - |
| UPG-008 | P1 | 遗留的 .backup 目录 | 上次失败遗留 .backup | Run | 安装成功，.backup 不存在 | 与预计一致 | Pass | 边界 |
| UPG-009 | P0 | 停止服务失败后重启已停止的服务 | desk-link 的 Stop 注入错误 | Run | StepID 为 stop-services，desk-link-sunshine 恢复运行，旧文件不变 | 与预计一致 | Pass | 异常 |
| RB-001 | P0 | 全新安装各步骤失败后全部回滚 | 分别在 create-data-dir、register-services、add-firewall-rules、write-uninstall-entry、create-shortcuts、start-services 注入错误 | Run | StepID 与 Reason 正确；安装目录、数据目录、服务、规则、卸载项、快捷方式全部不存在；failed 事件只有失败步骤；rolled-back 事件为已开始步骤的逆序；RollbackErrors 为空 | 与预计一致 | Pass | 表驱动，含 register-services 的 ReasonServiceCreateFailed |
| RB-002 | P0 | 复制文件中途失败 | 解压第三个文件前失败 | Run | StepID 为 copy-files，已写入文件与安装目录被删除，没有调用 SecureDataDir | 与预计一致 | Pass | - |
| RB-003 | P0 | 文件占用的 Reason | Extract 返回包装了 ErrFileInUse 的错误 | Run | Reason 为 ReasonFileInUse，errors.Is 能识别 ErrFileInUse，全部回滚 | 与预计一致 | Pass | - |
| RB-004 | P1 | 结束进程时文件占用 | 覆盖安装，TerminateUnderDir 返回占用错误 | Run | StepID 为 stop-processes，Reason 为 ReasonFileInUse | 与预计一致 | Pass | - |
| RB-005 | P0 | 全新安装保留已有数据目录 | DataDir 已有文件，start-services 失败 | Run | 已有文件保留，本次创建的 sunshine 与 logs 子目录被删除 | 与预计一致 | Pass | - |
| RB-006 | P0 | 保留安装前已存在的规则与服务 | 已有 DeskLink Service 规则与 desk-link 服务，start-services 失败 | Run | 已有规则与服务不被删除，服务启动路径恢复，新增的规则与 desk-link-sunshine 被删除 | 与预计一致 | Pass | - |
| RB-007 | P0 | ctx 在解压中取消 | Extract 中途取消 ctx | Run | Reason 为 ReasonCanceled，errors.Is 识别 context.Canceled，全部回滚 | 与预计一致 | Pass | - |
| RB-008 | P0 | ctx 在步骤之间取消 | add-firewall-rules 完成后取消 ctx | Run | 失败步骤为 write-uninstall-entry，回滚不受已取消的 ctx 影响，RollbackErrors 为空 | 与预计一致 | Pass | - |
| RB-009 | P0 | 回滚出错后继续 | desk-link 的 Delete 注入错误，start-services 失败 | Run | RollbackErrors 含删除服务失败，其余服务、规则、目录、快捷方式仍被撤销 | 与预计一致 | Pass | 异常 |
| RB-010 | P0 | 覆盖安装 start-services 失败 | 已装 1.0.0，desk-link 第一次 Start 失败 | Run 2.0.0 | 旧文件从 .backup 恢复，新增文件消失，.backup 不存在；卸载项与服务配置与安装前相同；两个旧服务重新运行；用户数据保留；rolled-back 顺序以 stop-services 结尾；无 Delete 调用 | 与预计一致 | Pass | - |
| RB-011 | P0 | 覆盖安装 copy-files 失败 | 已装 1.0.0，解压第二个文件前返回占用错误 | Run 2.0.0 | Reason 为 ReasonFileInUse，旧版本文件恢复，两个旧服务重新运行 | 与预计一致 | Pass | - |
| RB-012 | P1 | 覆盖安装回滚恢复桌面快捷方式 | 桌面快捷方式文件存在，CreateDesktopShortcut=false，start-services 失败 | Run | 桌面快捷方式被恢复，开始菜单快捷方式保留 | 与预计一致 | Pass | - |
| RB-013 | P0 | 不触碰不属于 DeskLink 的对象 | 预置 SunshineService 与 Tailscale-In | 全部成功与失败路径 | 调用记录里没有出现这两个名称，服务仍在运行，规则仍在 | 与预计一致 | Pass | 每个用例都经 assertForeignUntouched 校验 |
