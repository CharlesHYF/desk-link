# desktop 部署与权限服务单元测试用例
> 被测代码：`apps/desktop/internal/setup/*.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd apps/desktop && go test ./internal/setup -race -v`
> 替身说明：osascript、open、launchctl 用假 Runner；权限检测用假 PermissionProbe；应用包路径用假 BundlePathResolver；权限状态文件用临时目录；`Service.GOOS` 可注入以覆盖非 macOS 分支。依赖 `macdeploy.QueryStatus` 真实平台判断的用例在非 darwin 上跳过，`not-required` 探测用例只在非 darwin 上执行

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| SET-001 | P0 | 应用包在磁盘映像或随机化路径 | 假 Runner | `/Volumes/DeskLink/DeskLink.app`、含 `/AppTranslocation/` 的路径 | GetDeployStatus 与 Deploy 均返回 bundle-not-installed 与提示文案，Runner 无任何调用 | 与预计一致 | Pass | TestBundleNotInstalledPathsRejectedWithoutOsascript |
| SET-002 | P0 | AppleScript 转义 | - | 路径含空格、双引号、反斜杠、反斜杠紧邻双引号、换行 | 与 prd 约定的脚本逐字相等，特殊字符按 AppleScript 规则转义 | 与预计一致 | Pass | TestBuildDeployScript |
| SET-003 | P0 | 开发构建追加参数 | 版本 0.0.0-dev，应用包含 Sunshine.app | Deploy | 脚本含 `--allow-missing-sunshine`；发布版本不含 | 与预计一致 | Pass | TestDeployAddsAllowMissingSunshineOnlyForDevVersion |
| SET-004 | P0 | 用户取消授权 | osascript 错误信息或标准输出含 -128 | Deploy | 返回 ErrDeployCanceled，文案"已取消管理员授权" | 与预计一致 | Pass | TestDeployReturnsCanceledWhenOutputContainsMinus128 |
| SET-005 | P0 | 其他部署失败 | osascript 返回错误与输出 | Deploy | 返回包装错误，含输出摘要，errors.Is 可取到底层错误，不是取消错误 | 与预计一致 | Pass | |
| SET-006 | P1 | 输出摘要截断 | 输出 4096 字节 | Deploy | 错误文本不超过 512 字节 | 与预计一致 | Pass | 边界 |
| SET-007 | P0 | 成功后重新查询 | darwin，osascript 成功后临时布局出现已部署文件 | Deploy | 返回 ready 与服务版本，osascript 仅调用一次 | 与预计一致 | Pass | TestDeployReturnsRequeriedStatusOnSuccess |
| SET-008 | P1 | helper 来源 | 默认；设置 DESKLINK_HELPER_BINARY | Deploy | 默认为 `<App>/Contents/Resources/desk-link`，环境变量优先；脚本含应用包路径 | 与预计一致 | Pass | |
| SET-009 | P0 | 非 macOS | GOOS 注入 windows | GetDeployStatus、Deploy | 返回 unsupported，无命令调用 | 与预计一致 | Pass | |
| SET-010 | P1 | 不在应用包内运行 | 解析器返回 ErrBundleNotFound | Deploy；GetDeployStatus | Deploy 返回 ErrBundleNotFound 且不调用命令；GetDeployStatus 跳过位置检查直接查询 | 与预计一致 | Pass | 开发场景 |
| SET-011 | P1 | 解析器其他失败 | 解析器返回普通错误 | GetDeployStatus | 返回该错误 | 与预计一致 | Pass | |
| SET-012 | P1 | 并发部署 | 第一次 osascript 阻塞 | 再调用一次 Deploy | 第二次立即返回 ErrDeployInProgress，osascript 只执行一次 | 与预计一致 | Pass | |
| SET-013 | P1 | 向上查找应用包 | - | 标准应用包、含空格、非应用包、根路径 | 找到最近的 `.app` 目录，否则未找到 | 与预计一致 | Pass | TestFindBundlePath |
| SET-014 | P1 | 真实解析器 | 测试二进制不在 .app 内 | ResolveBundlePath | 返回 ErrBundleNotFound | 与预计一致 | Pass | |
| SET-015 | P0 | 状态映射 | darwin，临时布局与假 Runner | 未部署、版本不一致、未加载、就绪 | 响应 state、appVersion、serviceVersion、message 与 macdeploy 状态一一对应 | 与预计一致 | Pass | TestGetDeployStatusMapsMacdeployStates |
| SET-016 | P0 | 权限类型非法 | - | 空、camera、大小写不同、尾随空格 | 返回 ErrPermissionKindInvalid，不执行 open | 与预计一致 | Pass | |
| SET-017 | P0 | 打开对应设置页 | 假 Runner | screen-recording；accessibility | 执行 `open` 且参数为对应的 Privacy_ScreenCapture、Privacy_Accessibility 深链 | 与预计一致 | Pass | |
| SET-018 | P1 | open 失败与非 macOS | open 返回错误；GOOS 为 windows | OpenPermissionSettings | 前者返回包装错误；后者返回 ErrPermissionSettingsUnsupported 且不执行命令 | 与预计一致 | Pass | |
| SET-019 | P0 | 非 darwin 权限检测 | 非 darwin | 真实探测器 | 两项都为 not-required | 未执行 | Skip | 当前在 macOS 上运行，用例按平台跳过 |
| SET-020 | P0 | darwin 权限检测 | darwin | 真实探测器（cgo） | 两项返回 granted 或 missing，不弹系统框 | 与预计一致 | Pass | 验证 cgo 链接 |
| SET-021 | P1 | 两项都不需要权限 | 探测器均返回 not-required，状态存储不可用 | GetPermissionStatus | 不读写状态文件，isReauthRequired 为 false，settingsEntryName 为 DeskLink | 与预计一致 | Pass | |
| SET-022 | P0 | 首次运行 | 无状态文件 | 全部授权；缺一项 | isReauthRequired 为 false；写入 `{当前版本, 当前是否全部授权}` | 与预计一致 | Pass | |
| SET-023 | P0 | 更新后权限丢失 | 文件 `{0.9.0, true}`，当前版本 1.0.0，缺一项 | 连续两次 GetPermissionStatus | 均为 true，状态文件不变 | 与预计一致 | Pass | |
| SET-024 | P0 | 确认后不再提示 | 同上 | AcknowledgeReauth 后再检测 | isReauthRequired 为 false，文件为 `{1.0.0, false}` | 与预计一致 | Pass | |
| SET-025 | P1 | 全部授权时确认 | 文件 `{0.9.0, true}`，全部授权 | AcknowledgeReauth | 文件为 `{1.0.0, true}` | 与预计一致 | Pass | |
| SET-026 | P0 | 同版本缺权限 | 文件 `{1.0.0, true}`，缺一项 | GetPermissionStatus | false | 与预计一致 | Pass | |
| SET-027 | P1 | 之前就没有全部授权 | 文件 `{0.9.0, false}`，缺一项 | GetPermissionStatus | false | 与预计一致 | Pass | |
| SET-028 | P1 | 版本变化且全部授权 | 文件 `{0.9.0, true}`，全部授权 | GetPermissionStatus | false，文件更新为 `{1.0.0, true}` | 与预计一致 | Pass | |
| SET-029 | P0 | 恢复授权后停止提示 | 已处于需要重新授权 | 恢复授权后检测；之后又缺权限 | 恢复后 false 并写回 true；同版本再缺权限 false | 与预计一致 | Pass | |
| SET-030 | P0 | 状态文件损坏 | 内容 `{broken`、空、`[]`、lastVersion 为数字、`{}` | GetPermissionStatus | 视为首次运行，false，并改写为合法状态 | 与预计一致 | Pass | |
| SET-031 | P1 | 状态文件往返与格式 | 临时目录 | 保存两次后读取 | 读到最后一次内容；JSON 字段为 lastVersion、wasAllGranted；无 `.part` 残留 | 与预计一致 | Pass | |
| SET-032 | P1 | 状态文件读写失败 | 路径是目录；父路径是普通文件 | Load；Save；GetPermissionStatus | 均返回错误，不静默忽略 | 与预计一致 | Pass | |
| SET-033 | P1 | 状态文件路径 | - | resolveReauthStatePath | 位于 `os.UserConfigDir()/DeskLink/permission-state.json` | 与预计一致 | Pass | |
| SET-034 | P0 | 权限响应映射 | 假探测器 granted 与 missing | GetPermissionStatus | screenRecording、accessibility 原样映射，settingsEntryName 为 DeskLink | 与预计一致 | Pass | |
| SET-035 | P1 | 真实装配 | - | NewService | 依赖全部非空，GOOS 与版本取运行时值，Layout 根为 `/` | 与预计一致 | Pass | |
| SET-036 | P0 | 发布版本缺少 Sunshine.app | 版本 1.2.3，应用包无 Contents/Resources/Sunshine.app | Deploy | 返回 ErrSunshineBundleMissing 且文案含 Sunshine.app；Runner 无任何调用，不弹管理员授权 | 与预计一致 | Pass | TestDeployRejectsReleaseBundleWithoutSunshineApp |
| SET-037 | P1 | Sunshine.app 路径是普通文件 | 版本 1.0.0，Sunshine.app 是文件 | Deploy | 返回 ErrSunshineBundleMissing，Runner 无任何调用 | 与预计一致 | Pass | TestDeployRejectsReleaseBundleWhenSunshineAppIsFile |
| SET-038 | P0 | 开发版本缺少 Sunshine.app | 版本 0.0.0-dev，应用包无 Sunshine.app | Deploy | 调用一次 osascript，脚本含 `--allow-missing-sunshine` | 与预计一致 | Pass | TestDeployDevVersionAllowsMissingSunshineApp |
