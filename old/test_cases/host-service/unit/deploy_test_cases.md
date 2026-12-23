# desk-link 部署子命令单元测试用例
> 测试代码：`apps/host-service/internal/deploy/command_test.go`、`install_test.go`、`pause_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/deploy/ -v`
> 约束：全部使用临时目录布局、假命令执行器、假 root 判定与假所有者变更，不写 `/Library`，不调用真实 launchctl

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DP-001 | P0 | 未知或缺失子命令 | 假环境为 darwin 且是 root | 子命令 unknown、空参数 | 返回 ErrUsage | 与预计一致 | Pass | TestRunCommandRejectsUnknownOrMissingCommand |
| DP-002 | P0 | 非 macOS 拒绝执行 | goos 为 windows | resume-watch | 返回"仅支持 macOS" | 与预计一致 | Pass | TestRunCommandRejectsNonDarwin |
| DP-003 | P0 | 非 root 拒绝执行 | root 判定返回 false | install、pause-watch、resume-watch | 均返回"需要管理员权限"，没有执行任何命令 | 与预计一致 | Pass | TestRunCommandRejectsNonRoot |
| DP-004 | P0 | pause-watch 默认 15 分钟 | 假时钟 | pause-watch | 14 分钟后仍暂停，16 分钟后恢复 | 与预计一致 | Pass | TestPauseWatchCommandDefaultsToFifteenMinutes |
| DP-005 | P0 | pause-watch 指定分钟与上限 30 | 假时钟 | --minutes 5、--minutes 90 | 5 分钟生效；90 分钟按 30 分钟截断 | 与预计一致 | Pass | TestPauseWatchCommandUsesMinutesAndCapsAtThirty |
| DP-006 | P1 | pause-watch 非法参数 | 无 | --minutes abc、--unknown、多余位置参数、--minutes 0 | 前三者返回 ErrUsage，0 分钟返回错误，均不写标记 | 与预计一致 | Pass | TestPauseWatchCommandRejectsInvalidArguments、TestPauseWatchCommandRejectsZeroMinutes |
| DP-007 | P0 | resume-watch 删除标记 | 已 pause-watch | resume-watch | 标记文件不存在；多余参数返回 ErrUsage | 与预计一致 | Pass | TestResumeWatchCommandRemovesMarker |
| DP-008 | P0 | install 缺少 --app-bundle | 无 | install | 返回 ErrUsage，文案含 --app-bundle | 与预计一致 | Pass | TestInstallCommandRequiresAppBundle |
| DP-009 | P1 | install 非法参数 | 无 | --bogus、多余位置参数 | 返回 ErrUsage | 与预计一致 | Pass | TestInstallCommandRejectsInvalidArguments |
| DP-010 | P0 | install 参数传入部署流程 | 临时应用包无 Sunshine.app | 不带与带 --allow-missing-sunshine | 前者返回 ErrSunshinePayloadMissing，后者不再是该错误 | 与预计一致 | Pass | TestInstallCommandPassesArgumentsToInstall |
| DP-011 | P0 | version 输出 | 无 | WriteVersion | 输出与 version.Get() 一致的一行 | 与预计一致 | Pass | TestWriteVersionPrintsCurrentVersion；实跑 `bin/desk-link version` 见交付记录 |
| DP-012 | P2 | 真实环境分发 | 无 | RunCommand 传 unknown | 返回 ErrUsage | 与预计一致 | Pass | TestRunCommandUsesRealEnvironment |
| DP-013 | P0 | 正常安装 | 临时根目录，假 Runner，含假 Sunshine.app 与旧暂停标记 | Install | HelperBinary 权限 0755 且内容一致；两个 plist 与 T1 生成一致且权限 0644；install.json 记录应用路径、版本与时间；暂停标记被删除；日志与 Sunshine 配置目录存在；命令顺序为 bootout sunshine、bootout core、bootstrap sunshine、bootstrap core；三个文件执行所有者变更 | 与预计一致 | Pass | TestInstallDeploysEverything |
| DP-014 | P0 | 整包复制 Sunshine.app 并替换旧 bin | 旧 DataDir/bin 含 stale.txt 与旧 sunshine | Install | 旧文件被删除；SunshineBinary 存在、内容一致且权限 0755；_CodeSignature 与 Frameworks 内文件保留 | 与预计一致 | Pass | TestInstallCopiesSunshineAppBundleReplacingOldBin |
| DP-015 | P0 | 拒绝不稳定路径 | 无 | /Volumes/ 与含 /AppTranslocation/ 的路径 | 返回 ErrBundleNotInstalled，文案含"请先把 DeskLink 拖进'应用程序'再打开"，没有执行命令 | 与预计一致 | Pass | TestInstallRejectsUnstableBundlePaths |
| DP-016 | P0 | 拒绝无效应用包 | 无 | 相对路径、后缀非 .app、bundle id 不符、缺少 Info.plist | 前三者返回 ErrBundleInvalid，缺少 Info.plist 返回 ErrNotExist，均不执行命令与复制 | 与预计一致 | Pass | TestInstallRejectsInvalidBundle |
| DP-017 | P0 | 缺少 Sunshine 载荷 | 应用包无 Sunshine.app | Install | 返回 ErrSunshinePayloadMissing，没有执行命令，没有复制文件 | 与预计一致 | Pass | TestInstallFailsWhenSunshinePayloadMissing |
| DP-018 | P0 | Sunshine 可选时跳过 | 应用包无 Sunshine.app | IsSunshineOptional 为 true | 不写 Sunshine plist、不建 Sunshine 目录；命令为 bootout x2 与 bootstrap core | 与预计一致 | Pass | TestInstallSkipsSunshineWhenOptional |
| DP-019 | P0 | 残留数据先清理 | DataDir 有旧文件，无 helper 与 plist | Install | 旧文件被清理；清理命令（tccutil）先于安装的 bootout core；之后安装记录写入，最后一条命令是 bootstrap core | 与预计一致 | Pass | TestInstallCleansResidueWhenHelperMissing |
| DP-020 | P0 | 覆盖安装保留数据 | helper 与 plist 已存在，DataDir 有 tailnet 状态 | Install | 状态文件保留，helper 被新版覆盖，不触发残留清理（共 4 条命令） | 与预计一致 | Pass | TestInstallKeepsDataWhenAlreadyDeployed |
| DP-021 | P1 | 服务未加载视为成功 | bootout 返回退出码 113 | Install | 安装成功 | 与预计一致 | Pass | TestInstallIgnoresServicesNotLoaded |
| DP-022 | P1 | bootout 其他错误 | bootout 返回退出码 1 | Install | 返回含"卸载旧服务 com.desklink.sunshine 失败"的错误，没有复制文件 | 与预计一致 | Pass | TestInstallFailsWhenBootoutFails |
| DP-023 | P1 | bootstrap 失败 | bootstrap 返回错误 | Install | 返回含"加载服务"的错误，可用 errors.Is 判断，已复制的文件保留 | 与预计一致 | Pass | TestInstallKeepsCopiedFilesWhenBootstrapFails |
| DP-024 | P1 | 服务程序源文件缺失 | HelperSource 不存在 | Install | 返回含"复制服务程序失败"的错误，不写 plist | 与预计一致 | Pass | TestInstallFailsWhenHelperSourceMissing |
| DP-025 | P1 | 所有者变更失败 | ChangeOwner 返回错误 | Install | 返回该错误，目标文件不存在，不残留临时文件 | 与预计一致 | Pass | TestInstallFailsWhenOwnerChangeFails |
| DP-026 | P2 | 缺少部署布局 | Layout 为零值 | Install | 返回含"缺少部署布局"的错误 | 与预计一致 | Pass | TestInstallRejectsMissingLayout |
| DP-027 | P1 | launchctl 未加载判定 | 无 | 退出码 3、5、113，stderr 含 Could not find 或 No such process，其他退出码与非退出错误 | 前五类为真，后两类为假 | 与预计一致 | Pass | TestIsServiceNotLoaded |
| DP-028 | P0 | PauseWatch 写入标记 | 临时布局 | 5 分钟 | 4 分钟内暂停，6 分钟后恢复 | 与预计一致 | Pass | TestPauseWatchWritesMarker |
| DP-029 | P1 | PauseWatch 时长不大于 0 | 临时布局 | 0 | 返回含"暂停监视应用包失败"的错误，不写标记 | 与预计一致 | Pass | TestPauseWatchRejectsNonPositiveDuration |
| DP-030 | P0 | ResumeWatch 删除标记 | 临时布局 | 无标记时与有标记时各调用 | 均成功，标记不存在 | 与预计一致 | Pass | TestResumeWatchRemovesMarkerAndToleratesMissing |
| DP-031 | P1 | ResumeWatch 删除失败 | 标记路径是非空目录 | ResumeWatch | 返回含"恢复监视应用包失败"的错误 | 与预计一致 | Pass | TestResumeWatchReturnsErrorWhenRemoveFails |
| DP-032 | P0 | 保留 Sunshine.app 符号链接 | 假 Sunshine.app 含 Contents/MacOS/Frameworks 指向 ../Frameworks 与 Versions/Current 指向 A | Install | 两个链接仍是符号链接，目标原样为 ../Frameworks 与 A，经链接可读到 Frameworks 内文件 | 与预计一致 | Pass | TestInstallPreservesSunshineSymlinks |
| DP-033 | P0 | Sunshine plist 只加载不启动 | 假 Sunshine.app | Install | 写入的 plist 含 Contents/MacOS 下可执行文件路径，RunAtLoad 与 KeepAlive 为 false，不含测试 root | 与预计一致 | Pass | TestInstallWritesSunshinePlistThatOnlyLoads |
| DP-034 | P1 | 约定可执行文件名不存在时读取 CFBundleExecutable | 假 Sunshine.app 的可执行文件名为 SunshineApp，假 plutil 输出该名称 | Install | 调用 `plutil -extract CFBundleExecutable raw -o - <源 Info.plist>`；plist 使用 SunshineApp；仍先加载 Sunshine | 与预计一致 | Pass | TestInstallFallsBackToBundleExecutableName |
| DP-035 | P0 | 可执行文件解析失败 | plutil 输出为空、含 `/`、或对应文件不存在 | Install | 返回 ErrSunshineExecutableMissing；只调用了 plutil，没有 launchctl，没有复制服务程序 | 与预计一致 | Pass | TestInstallFailsWhenSunshineExecutableCannotBeResolved |
| DP-036 | P0 | 只有旧版 sunshine 目录 | 应用包仅有 Contents/Resources/sunshine | Install | 返回 ErrSunshinePayloadMissing，没有执行命令 | 与预计一致 | Pass | TestInstallFailsWhenOnlyOldSunshineDirectoryExists |
| DP-037 | P1 | Sunshine.app 路径是普通文件 | Contents/Resources/Sunshine.app 是文件 | Install | 返回 ErrSunshinePayloadMissing，没有执行命令 | 与预计一致 | Pass | TestInstallFailsWhenSunshinePayloadIsFile |
