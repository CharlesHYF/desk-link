# 自动更新单元测试用例
> 被测代码：`packages/core/updater/*.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd packages/core && go test ./updater -race -v`
> 替身说明：Release 来源与下载用 httptest，平台命令用假 CommandRunner，会话探测、存储、定时器与安装器用内存假实现；macOS 替换流程只验证命令参数与顺序，真机验证见 docs/notes.md 待实测（T1 updater）

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| UPD-001 | P0 | 版本号解析 | - | 1.2.3、v1.2.3、1.0.0-rc.1、1.0.0+build、git describe 形式 | 解析成功，前缀与构建信息被忽略 | 与预计一致 | Pass | TestParseVersionAcceptsSupportedForms |
| UPD-002 | P0 | 非法版本号被拒绝 | - | 空串、1.2、1.2.3.4、a.b.c、1.2.3-、latest | 返回 ErrVersionInvalid | 与预计一致 | Pass | TestParseVersionRejectsInvalidForms |
| UPD-003 | P0 | 版本比较 | - | 主次修订、预发布与正式版、预发布数字段、0.0.0-dev | 结果符合语义化版本且互换取反 | 与预计一致 | Pass | TestCompareVersionsOrdersAccordingToSemver |
| UPD-004 | P1 | 版本号文本与是否正式版 | - | 正式版与带预发布后缀的版本 | String 不带 v；IsStable 仅正式版为真 | 与预计一致 | Pass | TestVersionStringAndStable |
| UPD-005 | P0 | 按平台生成安装包名 | - | windows、darwin、linux | 按约定命名；linux 返回 ErrPlatformUnsupported | 与预计一致 | Pass | TestBuildInstallerNameFollowsReleaseNaming |
| UPD-006 | P0 | 选出本平台安装包与 SHA256SUMS | Release 含两平台安装包、校验文件与无关文件 | SelectPackage windows 与 darwin | 各选出自己的安装包与同一个 SHA256SUMS | 与预计一致 | Pass | TestSelectPackagePicksPlatformAssetAndChecksums |
| UPD-007 | P0 | 缺安装包、缺校验文件、版本号不符 | Release 缺对应文件 | SelectPackage | 返回 ErrAssetMissing | 与预计一致 | Pass | TestSelectPackageRequiresInstallerAndChecksums |
| UPD-008 | P0 | 读取最新正式版 | httptest 返回 v1.4.0 | GetLatestRelease | 版本、说明、页面地址与资产正确 | 与预计一致 | Pass | TestGitHubSourceReadsLatestStableRelease |
| UPD-009 | P0 | 只查 DeskLink 的 Release 且不带识别信息 | httptest 记录请求 | GetLatestRelease | 仅 1 次请求，路径为 /repos/CharlesHYF/desk-link/releases/latest，User-Agent 通用，无 Authorization；不查 Sunshine 与 Moonlight | 与预计一致 | Pass | TestGitHubSourceOnlyQueriesDeskLinkLatestRelease |
| UPD-010 | P0 | 忽略草稿、预发布与带后缀的版本号 | 响应分别为 draft、prerelease、v2.0.0-rc.1 | GetLatestRelease | 均返回 ErrNoRelease | 与预计一致 | Pass | TestGitHubSourceIgnoresNonStableReleases |
| UPD-011 | P0 | HTTP 异常 | 404、403、500 | GetLatestRelease | 404 为 ErrNoRelease；403 提示请求过于频繁；500 为普通错误 | 与预计一致 | Pass | TestGitHubSourceMapsHTTPFailures |
| UPD-012 | P1 | 响应内容异常 | 非法 JSON、标签 nightly | GetLatestRelease | 返回错误，标签无效匹配 ErrVersionInvalid | 与预计一致 | Pass | TestGitHubSourceRejectsMalformedBodyAndTag |
| UPD-013 | P2 | 默认仓库与接口地址 | - | NewGitHubSource | 仓库 CharlesHYF/desk-link，地址 https://api.github.com | 与预计一致 | Pass | TestNewGitHubSourceUsesDeskLinkRepository |
| UPD-014 | P0 | 解析 SHA256SUMS | 含空行、大写摘要、带 * 的文件名 | ParseChecksums | 摘要转小写，文件名去掉 * | 与预计一致 | Pass | TestParseChecksumsReadsSha256sumFormat |
| UPD-015 | P0 | SHA256SUMS 行格式错误 | 字段数不对、摘要非十六进制、摘要长度不足 | ParseChecksums | 返回错误 | 与预计一致 | Pass | TestParseChecksumsRejectsBadLines |
| UPD-016 | P0 | 计算文件 SHA-256 | hello 文件、不存在的文件 | ComputeSHA256 | 小写十六进制；不存在返回错误 | 与预计一致 | Pass | TestComputeSHA256ReturnsLowercaseHex |
| UPD-017 | P0 | 下载并通过校验 | httptest 提供安装包与校验文件 | Download | 文件保存为 <目录>/<版本>/<安装包名>，进度回调到 100%，无 .part 残留 | 与预计一致 | Pass | TestDownloadSavesVerifiedInstallerAndReportsProgress |
| UPD-018 | P0 | 摘要不一致删除文件 | 安装包内容与摘要不符 | Download | 返回 ErrChecksumMismatch，文案为固定提示，目录下无任何文件 | 与预计一致 | Pass | TestDownloadDeletesFileWhenDigestMismatches |
| UPD-019 | P0 | 大小不一致删除文件 | Release 记录的大小比实际大 | Download | 返回 ErrChecksumMismatch，无残留 | 与预计一致 | Pass | TestDownloadDeletesFileWhenSizeDiffersFromRelease |
| UPD-020 | P0 | 校验文件没有安装包条目 | SHA256SUMS 只含其他文件 | Download | 返回 ErrAssetMissing，且没有下载安装包 | 与预计一致 | Pass | TestDownloadFailsWhenChecksumFileHasNoEntryForInstaller |
| UPD-021 | P0 | 拒绝非 https 地址 | 地址为 http | Download（IsInsecureAllowed 为假） | 返回 ErrInsecureURL，不发请求 | 与预计一致 | Pass | TestDownloadRejectsNonHTTPSURLByDefault |
| UPD-022 | P1 | 下载返回非 200 | 安装包地址 404 | Download | 返回含状态码的错误，无残留 | 与预计一致 | Pass | TestDownloadReportsHTTPErrorsAndLeavesNoFiles |
| UPD-023 | P1 | 取消下载 | ctx 已取消 | Download | 返回 context.Canceled | 与预计一致 | Pass | TestDownloadStopsWhenContextIsCanceled |
| UPD-024 | P0 | 控制端会话计数 | - | Begin 两次、重复调用同一个结束函数 | 重复结束不抵消另一个会话，全部结束后无会话 | 与预计一致 | Pass | TestSessionCounterTracksBeginAndEnd |
| UPD-025 | P0 | 组合探测 | 一个有会话、一个出错、全部出错、空组合 | AnyProbe.HasActiveSession | 任一有会话即为有；全部出错才返回错误；空组合为无会话 | 与预计一致 | Pass | TestAnyProbeReportsActiveWhenAnyProbeIsActive |
| UPD-026 | P1 | 存储默认值 | 文件不存在 | LoadSettings、LoadPending | 自动检查开启，没有待确认记录 | 与预计一致 | Pass | TestFileStoreDefaultsToAutoCheckEnabled |
| UPD-027 | P0 | 设置与待确认记录持久化且互不影响 | 临时目录 | 保存、重开、清除记录 | 设置与记录各自保留，清除记录不改设置 | 与预计一致 | Pass | TestFileStorePersistsSettingsAndPendingIndependently |
| UPD-028 | P1 | 状态文件损坏 | 文件内容非法 | 读取、再保存 | 读取返回默认值与错误；保存覆盖损坏文件 | 与预计一致 | Pass | TestFileStoreReportsCorruptFileAndFallsBackToDefaults |
| UPD-029 | P1 | 缺少必填依赖 | - | New | 返回错误 | 与预计一致 | Pass | TestNewRejectsMissingDependencies |
| UPD-030 | P0 | 发现新版本 | Source 返回 1.1.0，当前 1.0.0 | CheckNow | 状态 available，版本、说明、地址、提示正确 | 与预计一致 | Pass | TestCheckNowFindsNewerRelease |
| UPD-031 | P0 | 同版本与旧版本不提示 | Source 返回 1.0.0 或 0.9.9 | CheckNow | 状态 idle，提示当前已是最新版本 | 与预计一致 | Pass | TestCheckNowIgnoresSameOrOlderRelease |
| UPD-032 | P1 | 没有 Release | Source 返回 ErrNoRelease | CheckNow | 视为已是最新，不报错 | 与预计一致 | Pass | TestCheckNowTreatsMissingReleaseAsUpToDate |
| UPD-033 | P0 | 检查失败不弹新版本 | Source 返回网络错误 | CheckNow | 状态 idle，errorMessage 含原因，返回错误 | 与预计一致 | Pass | TestCheckNowReportsSourceFailureWithoutPromptingUpdate |
| UPD-034 | P1 | 重新检查失败不丢已发现的新版本 | 先发现 1.1.0，再检查失败 | CheckNow | 状态仍为 available，StartUpdate 可用 | 与预计一致 | Pass | TestCheckNowKeepsAvailableUpdateWhenRecheckFails |
| UPD-035 | P0 | 缺本平台文件的 Release | Release 只有 SHA256SUMS | CheckNow | 返回 ErrAssetMissing，状态 idle，errorMessage 含 SHA256SUMS | 与预计一致 | Pass | TestCheckNowReportsMissingPlatformAssets |
| UPD-036 | P1 | 开发构建不检查 | 当前版本 0.0.0-dev | CheckNow | 不请求 Source，状态 idle | 与预计一致 | Pass | TestCheckNowSkipsDevelopmentBuilds |
| UPD-037 | P0 | 启动检查一次并每 24 小时检查 | 假定时器 | Start 两次，触发 24 小时定时 | 启动时检查 1 次，重复 Start 无效，触发后再检查 1 次 | 与预计一致 | Pass | TestStartChecksImmediatelyThenEveryInterval |
| UPD-038 | P0 | 关闭自动检查 | 存储里关闭自动检查 | Start、触发定时、CheckNow | 启动与定时都不检查；立即检查仍可用 | 与预计一致 | Pass | TestStartSkipsChecksWhenAutoCheckIsDisabled |
| UPD-039 | P0 | 开关保存并在下次定时生效 | - | SetAutoCheck(false) 后 Start，再 SetAutoCheck(true) 并触发定时 | 关闭时不检查，开启后下一次定时检查 | 与预计一致 | Pass | TestSetAutoCheckPersistsAndTakesEffectOnNextTick |
| UPD-040 | P0 | 无会话时下载并安装 | 发现新版本 | StartUpdate | 下载、写待确认记录、调用安装器、安装成功后退出应用；状态序列为 checking、available、downloading、installing | 与预计一致 | Pass | TestStartUpdateDownloadsAndInstallsWhenNoSession |
| UPD-041 | P0 | 会话中推迟安装 | 探测报告有会话 | StartUpdate，之后会话结束 | 下载已完成；状态 waiting-session，提示会话结束后将自动安装更新；会话结束前不安装不退出；结束后立即安装 | 与预计一致 | Pass | TestInstallWaitsWhileSessionIsActive |
| UPD-042 | P1 | 探测出错按无会话处理 | 探测返回错误 | StartUpdate | 照常安装 | 与预计一致 | Pass | TestInstallTreatsProbeErrorAsNoSession |
| UPD-043 | P1 | 关闭时停止等待 | 处于 waiting-session | Close | 不安装并正常退出 | 与预计一致 | Pass | TestCloseStopsWaitingForSession |
| UPD-044 | P0 | 校验失败不安装 | 下载器返回 ErrChecksumMismatch | StartUpdate | 状态 failed，提示为固定文案，不调用安装器，无待确认记录 | 与预计一致 | Pass | TestChecksumMismatchFailsWithoutInstalling |
| UPD-045 | P0 | 下载失败提示手动下载 | 下载器返回网络错误 | StartUpdate | 状态 failed，message 含 Release 地址 | 与预计一致 | Pass | TestDownloadFailurePointsToReleasesPage |
| UPD-046 | P1 | 失败后可重试 | 第一次下载失败 | 再次 StartUpdate | 重试成功并安装 | 与预计一致 | Pass | TestFailedUpdateCanBeRetried |
| UPD-047 | P0 | 安装失败保留旧版本 | 安装器返回错误 | StartUpdate | 状态 failed，message 含当前版本继续运行与 Release 地址；清除待确认记录；不退出应用；删除安装包 | 与预计一致 | Pass | TestInstallFailureKeepsOldVersionAndClearsPending |
| UPD-048 | P0 | 取消管理员授权回到可更新 | 安装器返回 ErrInstallCanceled | StartUpdate | 状态 available，提示已取消管理员授权；可再次更新；不退出 | 与预计一致 | Pass | TestInstallCancelReturnsToAvailable |
| UPD-049 | P1 | 没有新版本时不能更新 | - | StartUpdate | 返回 ErrNoUpdate | 与预计一致 | Pass | TestStartUpdateRequiresAvailableUpdate |
| UPD-050 | P0 | 同一时刻只有一个流程 | 下载被阻塞 | 重复 StartUpdate、CheckNow | 均返回 ErrBusy，下载器只被调用 1 次 | 与预计一致 | Pass | TestOnlyOneUpdateFlowRunsAtATime |
| UPD-051 | P0 | 启动时确认上次更新成功 | 记录目标 1.1.0，当前 1.1.0 | New | installResultMessage 为已更新到 1.1.0，isInstallResultFailed 为假，记录被清除 | 与预计一致 | Pass | TestStartupReportsSuccessfulPreviousInstall |
| UPD-052 | P0 | 启动时发现上次更新未完成 | 记录目标 1.1.0，当前 1.0.0 | New | installResultMessage 含上次更新没有完成、已保留当前版本与 Releases 地址，isInstallResultFailed 为真；只提示一次 | 与预计一致 | Pass | TestStartupReportsIncompletePreviousInstall |
| UPD-053 | P0 | Windows 静默安装 | - | WindowsInstaller.Install | 以 <安装包> --silent 运行 | 与预计一致 | Pass | TestWindowsInstallerRunsSetupInSilentMode |
| UPD-054 | P0 | Windows 安装器失败 | 安装器退出码非 0（含拒绝 UAC） | WindowsInstaller.Install | 返回含运行安装器失败的错误 | 与预计一致 | Pass | TestWindowsInstallerReportsNonZeroExit |
| UPD-055 | P0 | macOS 替换流程 | 假执行器，DMG 内有 DeskLink.app | MacInstaller.Install | 依次 hdiutil attach、osascript、hdiutil detach；脚本先 pause-watch 再替换并以 trap 登记 resume-watch；最后重新打开应用 | 与预计一致 | Pass | TestMacInstallerReplacesBundleAndRelaunches |
| UPD-056 | P0 | 脚本路径转义 | 路径含空格、单引号、双引号 | buildReplaceScript | shell 单引号转义，AppleScript 字符串转义，整条脚本无换行 | 与预计一致 | Pass | TestMacInstallerQuotesPathsWithSpacesAndQuotes |
| UPD-057 | P0 | 应用包不在已安装位置 | 空路径、/Volumes/、AppTranslocation | Install | 返回 ErrBundleNotInstalled，不执行任何命令 | 与预计一致 | Pass | TestMacInstallerRefusesBundleOutsideApplications |
| UPD-058 | P1 | 映像里没有应用包 | DMG 内无 DeskLink.app | Install | 返回错误并卸载映像，不重新打开 | 与预计一致 | Pass | TestMacInstallerDetachesWhenImageHasNoBundle |
| UPD-059 | P0 | 取消管理员授权 | osascript 输出 -128 | Install | 返回 ErrInstallCanceled，卸载映像，不重新打开 | 与预计一致 | Pass | TestMacInstallerMapsAuthorizationCancel |
| UPD-060 | P0 | 替换失败不重新打开 | osascript 失败 | Install | 返回错误，不是取消，不重新打开 | 与预计一致 | Pass | TestMacInstallerKeepsOldAppWhenReplaceFails |
| UPD-061 | P1 | 卸载映像失败后强制卸载 | 普通 detach 失败 | Install | 追加 detach -force，安装结果不受影响 | 与预计一致 | Pass | TestMacInstallerForcesDetachWhenNormalDetachFails |
| UPD-062 | P1 | 挂载失败 | hdiutil attach 失败 | Install | 返回含挂载的错误，只执行 1 条命令 | 与预计一致 | Pass | TestMacInstallerReportsAttachFailure |
| UPD-063 | P1 | 下载前清理旧版本目录 | 下载目录里有 1.0.0 目录与名为 notes 的无关目录 | Download 1.4.0 | 1.0.0 被删除，notes 保留，1.4.0 存在 | 与预计一致 | Pass | TestDownloadRemovesOldVersionDirsButKeepsUnrelatedEntries |
| UPD-064 | P0 | 退出链路调用 Close 不死锁 | QuitApp 内同步调用 updater.Close | StartUpdate 安装成功 | QuitApp 在独立协程运行，Close 在超时内返回 | 与预计一致 | Pass | TestInstallInvokesQuitAppWhileUpdaterStaysClosable |
| UPD-065 | P0 | 安装结果提示不被首次自动检查清空 | 记录未完成或已成功，检查结果为有新版本或无新版本共 4 组 | New 后 Start 并完成首次检查 | installResultMessage 与 isInstallResultFailed 保持，errorMessage 为空 | 与预计一致 | Pass | TestInstallResultSurvivesStartupCheck |
| UPD-066 | P1 | 安装结果提示的清除时机 | 记录未完成 | DismissInstallResult；另一实例检查后安装成功 | 关闭提示后为空；检查后仍在，安装成功后清除 | 与预计一致 | Pass | TestInstallResultIsClearedByDismissAndSuccessfulInstall |
| UPD-067 | P0 | Windows 风格路径写入脚本时转义反斜杠 | 挂载路径形如 C:\Users\RUNNER~1\...\DeskLink.app | buildReplaceScript | 脚本含转义后的路径，不含原始单反斜杠路径 | 与预计一致 | Pass | TestMacInstallerEscapesBackslashesInWindowsStylePaths |
