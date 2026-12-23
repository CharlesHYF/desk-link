# 桌面前端单元测试用例
> 测试代码：`apps/desktop/frontend/tests/`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FE-001 | P0 | 分辨率与显示器文案格式化 | - | formatResolution(3840, 2160)、formatDisplayDetail、formatDisplayName | 写成 3840×2160；显示器详情为 `3840×2160 · 144 Hz · HDR`，未开 HDR 不追加；主屏追加（主屏） | 与预计一致 | Pass | `tests/utils/streamQuality.test.ts` |
| FE-002 | P0 | 当前选择摘要 | - | formatSelectionSummary，编码为自动或 HEVC 且开启 HDR | `2560×1440 · 60 fps · 自动编码`；`2560×1440 · 60 fps · HEVC · HDR` | 与预计一致 | Pass | 同上 |
| FE-003 | P1 | 显示器单选项 | - | buildDisplayOptions，含普通显示器、没有分辨率的虚拟显示器、空列表 | 描述为分辨率、刷新率与 HDR；虚拟显示器不写描述；空列表返回空数组 | 与预计一致 | Pass | 同上 |
| FE-004 | P0 | TS 侧不再保留画质计算 | - | 导入 utils/streamQuality | 只导出五个格式化函数与默认显示器常量 DEFAULT_DISPLAY，没有码率与交集计算 | 与预计一致 | Pass | 同上 |
| FE-008 | P0 | 读取界面数据 | 数据源为模拟实现 | 调用 loadDeskData() | deskData 填充设备与账号，连接码与固定密码状态同步到 prototypeState | 与预计一致 | Pass | `tests/store/desk.test.ts` |
| FE-009 | P1 | 界面数据是数据源的副本 | 已读取一次 | 修改 deskData 后再次读取 | 再次读取恢复为数据源原值 | 与预计一致 | Pass | 同上 |
| FE-010 | P0 | 未勾选许可不能下一步 | 安装向导已读取安装信息 | 不勾选，再勾选许可 | 下一步按钮先禁用后可用；页面显示 GPL-3.0 全文与组件清单（名称、版本、许可），步骤栏为四步 | 与预计一致 | Pass | `tests/views/installer.test.ts` |
| FE-011 | P0 | 空间不足禁止下一步 | validateInstallDir 返回 isEnough 为 false | 进入安装位置页 | 下一步（安装）按钮禁用并显示空间不足提示 | 与预计一致 | Pass | 同上 |
| FE-012 | P1 | 目录不可用与默认值 | validateInstallDir 返回 errorMessage；默认安装信息 | 进入安装位置页 | 显示目录错误并禁止下一步；正常时路径为默认目录、创建桌面快捷方式默认勾选并显示所需与可用空间 | 与预计一致 | Pass | 同上 |
| FE-013 | P1 | 浏览与覆盖安装 | browseInstallDir 返回 D:\Apps；另一组 isUpgrade 为 true | 点浏览；覆盖安装时进入安装位置页 | 所选目录写入输入框并重新校验，取消时路径不变；覆盖安装时路径只读、浏览禁用并显示旧版本 | 与预计一致 | Pass | 同上 |
| FE-014 | P0 | 安装进度与失败展示 | 进入安装进度页 | 推送 running、done 进度事件，再推送失败的 finished 事件 | 安装请求带归一化路径与快捷方式选项；步骤按事件更新且同一步骤只一行；失败时显示原因与诊断日志路径，重试再次请求安装 | 与预计一致 | Pass | 同上 |
| FE-015 | P0 | 完成页启动主应用 | 安装成功事件已推送 | 默认点完成；取消勾选后点完成；启动失败 | 默认勾选立即启动，先调用 LaunchDesktop 再退出；取消勾选只退出；启动失败显示原因且不退出 | 与预计一致 | Pass | 同上 |
| FE-016 | P0 | 保留数据默认不勾选 | 卸载向导已读取卸载信息 | 点卸载；勾选保留数据后点卸载 | 保留我的数据（设置、连接记录、配对信息）默认不勾选，请求的 keepData 分别为 false 与 true | 与预计一致 | Pass | `tests/views/uninstaller.test.ts` |
| FE-017 | P0 | 有活动会话需再次确认 | getUninstallInfo 返回 hasActiveSession 为 true | 进入确认页，勾选确认 | 显示"有一个远程会话正在进行，卸载会立即断开它"，卸载按钮先禁用，确认后可用；无活动会话时无警告且可直接卸载 | 与预计一致 | Pass | 同上 |
| FE-018 | P0 | 完成页列出残留项 | 推送带 Leftovers、KeptDataDirs、RebootRequired 的 finished 事件 | 进入完成页 | 列出每项残留的项目、原因与手动处理方法，显示需要重启提示与保留的数据目录；无残留时不显示列表 | 与预计一致 | Pass | 同上 |
| FE-019 | P1 | 卸载进度与失败 | 进入卸载进度页 | 推送 running 进度；推送 isSuccess 为 false 的 finished 事件 | 步骤按事件显示；失败页显示原因与日志路径，关闭按钮调用退出 | 与预计一致 | Pass | 同上 |
| FE-020 | P0 | 数据源选择 | 分别模拟无 Wails 宿主、environment 已注入、宿主存在但模块加载后才注入 environment 并触发 wails:runtime-config-ready | 调用 installerDataSource 的方法与订阅事件 | 非 Wails 环境为模拟实现且不调用 Wails 运行时；已注入时调用真实服务；晚注入时调用等待注入完成后才走真实服务，注入前取消的订阅不再订阅 | 与预计一致 | Pass | `tests/services/installer.test.ts` |
| FE-021 | P0 | Wails 环境按服务方法名调用 | Wails 运行时被替换为桩 | 调用全部服务方法 | Call.ByName 的方法名为 github.com/CharlesHYF/desk-link/apps/installer/internal/app.InstallerService.<方法>，请求对象原样传入；服务返回错误时抛给调用方 | 与预计一致 | Pass | 同上 |
| FE-022 | P0 | Wails 环境订阅事件 | Events.On 被替换为桩 | 订阅安装与卸载的进度与结束事件 | 订阅 installer:progress、installer:finished、uninstaller:progress、uninstaller:finished；进度载荷由 StepID 等字段转为 stepId 等驼峰字段；取消订阅调用运行时返回的函数 | 与预计一致 | Pass | 同上 |
| FE-023 | P1 | 浏览器开发模式的模拟实现 | 非 Wails 环境，使用假定时器 | 读取安装信息、校验目录、安装、卸载 | 目录归一化与按盘符模拟空间不足；安装按步骤推送进度与成功事件，路径含 fail 时在 register-services 失败；卸载保留数据时带数据目录；取消订阅后不再收到事件 | 与预计一致 | Pass | 同上 |
| FE-024 | P0 | 按需加载 Wails 运行时 | Wails 运行时被替换为带加载计数的桩 | 非 Wails 环境导入入口与适配器；Wails 环境导入适配器后多次调用并订阅事件 | 非 Wails 环境不加载运行时；Wails 环境导入时不加载，首次调用才加载，多次调用与订阅共用同一次加载（加载次数为 1） | 与预计一致 | Pass | `tests/services/installer.test.ts` |
| FE-025 | P0 | 部署成功后状态变为 ready | 模拟数据源 deploy 返回 ready | runDeploy() | deployStatus.state 为 ready，isDeploying 为 false，deployError 为空 | 与预计一致 | Pass | `tests/store/setup.test.ts` |
| FE-026 | P0 | 取消管理员授权 | deploy 拒绝并携带取消文案 | runDeploy() | deployError 为"已取消管理员授权"，状态不变，加载结束 | 与预计一致 | Pass | 同上 |
| FE-027 | P1 | 部署重试与重复调用 | 先取消后成功；部署进行中再次调用 | 连续调用 runDeploy() | 重试成功后清除错误；进行中重复调用只发起一次 | 与预计一致 | Pass | 同上 |
| FE-028 | P1 | bundle-not-installed 与查询失败 | deploy 返回 bundle-not-installed；getDeployStatus 拒绝 | runDeploy()、loadDeployStatus() | 保留后端 message 且无错误；查询失败记录 deployError 并保留原状态 | 与预计一致 | Pass | 同上 |
| FE-029 | P0 | isHostReady 判定 | 设置两项权限状态 | granted/granted、not-required/not-required、混合、任一 missing | 前三种为 true，任一 missing 为 false | 与预计一致 | Pass | 同上 |
| FE-030 | P1 | 权限动作的成功与失败 | 模拟数据源成功或拒绝 | refreshPermissionStatus、openPermissionSettings、acknowledgeReauth | 成功时更新状态并以 kind 调用；失败时记录 permissionError 并保留原状态 | 与预计一致 | Pass | 同上 |
| FE-031 | P0 | 数据源选择 | mock window._wails、window.webkit.messageHandlers.external 与 @wailsio/runtime | 有无 window._wails 时导入 services/index.ts；模块加载后才注入 window._wails；仅存在 WebView 消息通道 | 有则调用 Call.ByName 且使用 T4 绑定全名；无则使用模拟实现，不调用 Wails；检测在每次调用时进行 | 与预计一致 | Pass | `tests/services/wails.test.ts` |
| FE-032 | P1 | Wails 实现的绑定调用 | mock Call.ByName | deploy、getPermissionStatus、openPermissionSettings、acknowledgeReauth | 每个方法以对应绑定全名调用，openPermissionSettings 传请求对象，失败原样抛出 | 与预计一致 | Pass | 同上 |
| FE-033 | P1 | 模拟数据源状态流转 | createMockDeskSetupSource | 部署、取消授权、打开系统设置、确认重新授权 | not-deployed 变 ready；取消时抛出取消文案；missing 变 granted；isReauthRequired 变 false | 与预计一致 | Pass | 同上 |
| FE-034 | P0 | 引导步骤顺序 | 部署状态为 not-deployed | 挂载 Onboarding | macOS 步骤为 欢迎、部署、系统权限、登录、允许被控、完成；unsupported 去掉部署 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
| FE-035 | P0 | 部署步骤交互 | step=deploy | 点继续：进行中、取消授权、其他失败、bundle-not-installed、成功、已是 ready | 加载态；"已取消管理员授权，点继续重试"；"部署失败：原因"；显示后端文案且禁用继续；成功自动进入权限页；ready 不再部署 | 与预计一致 | Pass | 同上 |
| FE-036 | P0 | 权限页真实状态 | 进入系统权限步骤 | 读取状态、点去授权、两项通过、缺权限点暂不授权 | 显示已授权/未授权与条目名称；按 kind 打开设置；通过显示"可以被远程控制了"；缺权限可跳过 | 与预计一致 | Pass | 同上 |
| FE-037 | P0 | 权限页自动重新检测 | 进入系统权限步骤 | 触发 window focus、visibilitychange、推进 2 秒计时器、离开页面、卸载 | focus 与切回前台各检测一次，后台不检测；停留期间每 2 秒一次；离开或卸载后不再检测 | 与预计一致 | Pass | 同上 |
| FE-038 | P0 | 启动检查 | 模拟各部署状态 | 挂载 Shell | not-deployed 与 bundle-not-installed 跳转到 /onboarding?step=deploy，bundle-not-installed 同时显示拖进应用程序提示且不弹更新弹窗；outdated 与 stopped 显示更新弹窗，更新后关闭；ready 无弹窗；unsupported 与查询失败不跳转不弹窗 | 与预计一致 | Pass | 同上 |
| FE-039 | P0 | 更新后重新授权弹窗 | isReauthRequired 为 true | 挂载 Shell，点去授权与稍后 | 弹窗含"移除"旧条目说明；去授权打开屏幕录制设置；稍后调用 acknowledgeReauth 并关闭 | 与预计一致 | Pass | 同上 |
| FE-040 | P0 | 本机卡片权限提示 | 设置权限状态 | 挂载 LocalMachineCard | 缺权限显示"缺少权限，不能被控制"，两项通过时不显示 | 与预计一致 | Pass | 同上 |
| FE-041 | P1 | 权限动作失败与错误清除 | 重新授权标记为 true；权限错误已有值 | acknowledgeReauth 拒绝；refreshPermissionStatus 与 openPermissionSettings 成功 | 确认失败时保留 isReauthRequired 并记录 permissionError；后续成功动作清除 permissionError | 与预计一致 | Pass | `tests/store/setup.test.ts` |
| FE-042 | P1 | 查询部署状态的 Wails 绑定调用 | mock Call.ByName 返回 outdated 响应 | wailsDeskSetupSource.getDeployStatus() | 以 setup.Service.GetDeployStatus 全名调用一次且不带参数，原样返回后端字段 | 与预计一致 | Pass | `tests/services/wails.test.ts` |
| FE-043 | P0 | 确认重新授权与 Go 绑定一致 | Call.ByName 对 AcknowledgeReauth 返回 undefined（与 Go 只返回 error 一致） | wailsDeskSetupSource.acknowledgeReauth()；store 的 acknowledgeReauth | 数据源不返回内容；store 确认成功后重新检测，permissionStatus 保持完整字段；确认失败时不重新检测 | 与预计一致 | Pass | `tests/services/wails.test.ts`、`tests/store/setup.test.ts` |
| FE-044 | P0 | 设置页关闭被控开关调用后台 | 开关为开启，数据源 setRemoteControlAllowed 成功 | 点击设置页被控开关 | setRemoteControlAllowed 以 isAllowed 为 false 调用 1 次，prototypeState.isAllowRemote 与 deskStatus.isRemoteControlAllowed 为 false，提示已关闭被控 | 与预计一致 | Pass | `tests/views/hostSection.test.ts` |
| FE-045 | P0 | 设置页打开被控开关调用后台 | 开关为关闭，数据源成功 | 点击设置页被控开关 | 以 isAllowed 为 true 调用 1 次，两处状态为 true，提示已允许本机被远程控制 | 与预计一致 | Pass | 同上 |
| FE-046 | P0 | 设置页保存被控开关失败回滚 | 数据源 reject Error(后台不可用) | 点击设置页被控开关 | 开关 aria-checked、prototypeState.isAllowRemote、deskStatus.isRemoteControlAllowed 回滚为原值，提示 设置失败：后台不可用 | 与预计一致 | Pass | 同上 |
| FE-047 | P1 | 设置页关闭被控后展开区收起 | 开关为开启，数据源成功 | 点击设置页被控开关 | 展开区去掉 is-open | 与预计一致 | Pass | 同上 |
| FE-048 | P0 | 权限页不再提示无法自动检测 | 两项权限为 missing | 进入系统权限步骤；打开系统设置的数据源拒绝 | 不出现"无法自动检测"与"已授权"，显示"未授权"；拒绝时不抛异常，permissionError 与权限页错误区显示原因 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
| FE-049 | P0 | 登录步骤经 store 的 startLogin | 经部署与权限步骤进入登录步骤，使用假定时器 | 点登录并推进 10 秒 | startLogin 调用 1 次，显示"请在浏览器中完成登录"；没有计时器模拟登录成功，nodeState 保持 needs-login；nodeState 为 running 时自动进入允许被控步骤 | 与预计一致 | Pass | 同上 |
| FE-050 | P0 | 引导页被控开关与完成 | 登录完成进入允许被控步骤 | 切换开关（成功与失败）；进入完成页点进入设备列表 | 成功调用 setRemoteControlAllowed；失败 toast 且状态保持；完成页汇总系统权限用 isHostReady，写入完成标记并跳转 /devices | 与预计一致 | Pass | 同上 |
| FE-051 | P0 | Shell 启动检查与本机状态轮询同时生效 | main 与 bare 布局，installer 布局 | 挂载 Shell | main、bare 各执行 1 次部署状态与权限查询并启动本机状态轮询；installer 布局不执行启动检查也不轮询 | 与预计一致 | Pass | `tests/views/shell.test.ts` |
| FE-052 | P0 | 更新数据源的 Wails 绑定与事件 | mock Call.ByName 与 Events.On | getStatus、checkNow、startUpdate、setAutoCheck(false)、onStatusChanged | 分别以 update.Service 的 GetUpdateStatus、CheckUpdate、StartUpdate、SetAutoCheck 全名调用，SetAutoCheck 带开关值；订阅 update:status 并转发 event.data，取消后释放；订阅完成前取消不再注册 | 与预计一致 | Pass | `tests/services/update.test.ts` |
| FE-053 | P0 | 更新数据源选择与模拟实现 | 有无 window._wails.environment | 导入 services/index.ts 调用 updateDataSource；模拟实现检查、开始更新、开关 | 有 environment 走 Wails，无则走模拟且不调用 Wails；模拟检查推送 checking、available；无新版本时开始更新抛"没有可安装的新版本"；下载推进到 installing | 与预计一致 | Pass | 同上 |
| FE-054 | P0 | 更新界面状态 | spy updateDataSource | loadUpdateStatus、startUpdateWatch、hasNewVersion、updateDownloadPercent | 状态写入；重复订阅只订一次、事件更新状态、取消后可重新订阅；五个阶段为 true，idle、checking、无版本号为 false；总大小未知时进度为 0 | 与预计一致 | Pass | `tests/store/update.test.ts` |
| FE-055 | P0 | 更新操作的成功与失败 | spy updateDataSource | checkUpdateNow、startUpdateInstall、changeAutoCheck | 检查成功写状态；失败记录 actionError 并重读状态；检查中重复调用只请求一次；开始更新被拒绝记录错误；开关保存失败时恢复后端实际值 | 与预计一致 | Pass | 同上 |
| FE-056 | P0 | 右上角新版本入口 | 模拟更新状态，挂载 Shell | 无新版本、available、事件推送、点击入口 | 无新版本不显示；显示"有新版本 {版本号}"；收到事件后出现；点击打开弹窗并展示更新说明 | 与预计一致 | Pass | `tests/views/update.test.ts` |
| FE-057 | P0 | 更新弹窗各阶段 | 设置 available、downloading、waiting-session、failed | 打开弹窗，点下载并安装、稍后、重试 | available 显示"下载并安装"与"稍后"，点下载调用 StartUpdate，点稍后只关闭；下载中显示百分比且无开始按钮；waiting-session 显示"会话结束后将自动安装更新"；failed 显示校验失败文案并可重试；StartUpdate 被拒绝时显示错误 | 与预计一致 | Pass | 同上 |
| FE-058 | P0 | 设置页更新区 | 挂载 UpdateSection | 空闲、立即检查、检查失败、切换自动检查、发现新版本 | 显示当前版本与"尚未检查"；立即检查调用 CheckUpdate 并显示"查看更新"；失败显示后端原因；没有检查错误时显示 installResultMessage；开关反映后端值并调用 SetAutoCheck；不显示组件版本区块（2026-12-11 去掉） | 与预计一致 | Pass | 同上 |
| FE-059 | P0 | 画质数据源的 Wails 绑定调用 | mock Call.ByName | 调用 getQualityOptions、stopWatchingHostInfo、saveQualitySelection、getDefaultPreset、setDefaultPreset、switchDisplay、restorePreset | 绑定全名为 `github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming.Service.<方法>`，请求对象原样传入，GetDefaultPreset 不带参数；后端返回错误时抛给调用方 | 与预计一致 | Pass | `tests/services/quality.test.ts` |
| FE-060 | P0 | 画质事件订阅与取消 | mock Events.On | 订阅 quality:options、quality:relay-downgraded、quality:direct-restored；订阅完成前取消 | 事件名正确并转发 event.data，取消后释放订阅；订阅完成前取消不再注册 | 与预计一致 | Pass | 同上 |
| FE-061 | P0 | 画质数据源选择 | 有无 window._wails.environment | 导入 services/index.ts 调用 qualityDataSource | 有 environment 走 Wails 并订阅 Wails 事件，无则走模拟实现且不调用 Wails | 与预计一致 | Pass | 同上 |
| FE-062 | P1 | 画质模拟数据覆盖 PRD 3.6 三组硬件 | 模拟数据源 | 读取 render-box、office-pc、meeting-room | 4K 144 Hz 被控端的帧率 144 置灰并写原因、高清为 4K 120 fps 113 Mbps；1440p 60 Hz 被控端 HDR 置灰；1080p 被控端为中继、流畅档、码率上限 10；保存与切换显示器只回填请求值 | 与预计一致 | Pass | 同上 |
| FE-063 | P0 | 读取画质选项 | spy 数据源 | loadQualityOptions；失败后重试；再次读取 | 请求只带设备编号与显示器（不再带防窥标记）并保存选项；失败记录错误文案不抛出，重试成功清除；再次读取沿用上次显示器 | 与预计一致 | Pass | `tests/store/quality.test.ts` |
| FE-064 | P0 | quality:options 事件替换选项 | 两台设备已读取选项 | 推送其中一台的事件 | 只有对应设备的选项被替换并清除错误，没有记录的设备创建记录 | 与预计一致 | Pass | 同上 |
| FE-065 | P0 | 中继降档与恢复状态 | startQualityWatch 已订阅 | 推送 relay-downgraded、direct-restored，再调用 restoreQualityPreset（成功与失败） | 降档后锁定为流畅、记录提示并重新读取选项，选项中当前档位为流畅；恢复直连后重新读取选项、解除锁定并出现恢复按钮状态；恢复成功清除按钮并重读选项，失败保留按钮并记录错误；再次降档清除按钮 | 与预计一致 | Pass | 同上 |
| FE-066 | P0 | 保存选择与切换显示器 | spy 数据源 | saveQualitySelection、switchQualityDisplay，成功与失败 | 请求带完整选择与当前显示器并用返回值刷新；失败保留原选项并记录错误（含会话中切换虚拟显示器被拒绝） | 与预计一致 | Pass | 同上 |
| FE-067 | P0 | 订阅引用计数 | spy 数据源 | 多次 startQualityWatch、acquireQualityDevice 与重复释放 | 多个调用方共用一组事件订阅，全部取消后才取消；设备订阅在最后一个使用方释放后才调用 StopWatchingHostInfo；取消失败不抛出 | 与预计一致 | Pass | 同上 |
| FE-068 | P1 | 默认档位读取与保存 | spy 数据源 | loadDefaultPreset、changeDefaultPreset，成功与失败 | 读取写入状态；保存只传档位名；失败保留原值并记录错误 | 与预计一致 | Pass | 同上 |
| FE-069 | P0 | 画质选择器渲染服务返回的选项 | 模拟画质数据 | 挂载 DeskQualityPicker | 预设下拉框显示当前档位，展开后三档预设名称原样显示并追加自定义，当前档位高亮；分辨率、帧率、编码按服务顺序渲染；目标与本机能力文案取自服务；读取中显示加载状态 | 与预计一致 | Pass | `tests/components/DeskQualityPicker.test.ts` |
| FE-070 | P0 | 置灰选项与原因提示 | 服务返回置灰的帧率、编码、HDR、分辨率 | 挂载并点击置灰分辨率 | 置灰项带 disabled，提示内容为服务返回的 reason，可选项提示被禁用；点击置灰项不保存 | 与预计一致 | Pass | 同上 |
| FE-071 | P0 | 码率提示与调整说明 | bitrate.isHigh 为 true；adjustments 两条 | 挂载 | 显示"码率明显高于推荐值，可能超出网络带宽"与推荐码率；isHigh 为 false 时不显示；两条调整说明逐条展示；滑块范围与步长取自服务；松开滑块以自定义档位保存 | 与预计一致 | Pass | 同上 |
| FE-072 | P0 | 选择变更调用保存 | 模拟画质数据 | 点击预设、分辨率、帧率、编码、HDR 开关 | 分别以对应字段调用 saveQualitySelection（非预设改动为 custom，沿用其他数值）并用返回值刷新；保存失败显示错误态且不抛出未处理拒绝 | 与预计一致 | Pass | 同上 |
| FE-073 | P0 | 中继锁定与恢复按钮 | 服务返回 isRelay；推送 relay-downgraded、direct-restored | 挂载并点击高清 | 高清、均衡、自定义与详情选项不可选，流畅高亮，显示"已切换到中继，画质降为流畅"；relay-downgraded 到达后重新读取选项，流畅变为当前档位且均衡不再高亮；恢复直连后显示"恢复为 高清"，点击调用 restorePreset 并清除按钮；恢复失败保留按钮并显示错误 | 与预计一致 | Pass | 同上 |
| FE-074 | P1 | 虚拟显示器说明 | isVirtualDisplay 为 true | 挂载 | 目标显示为"虚拟显示器（防窥）"并展开说明；否则说明容器收起 | 与预计一致 | Pass | 同上 |
| FE-075 | P0 | 加载失败与重试 | getQualityOptions 先失败后成功 | 挂载并点击重试 | 显示错误消息与重试按钮、不渲染选项；重试后恢复并再次读取 | 与预计一致 | Pass | 同上 |
| FE-076 | P0 | 订阅生命周期与设备切换 | spy 订阅 | 挂载、卸载、改变 deviceId | 挂载订阅三个事件，卸载全部取消并取消设备订阅；设备变化读取新设备并取消旧设备订阅 | 与预计一致 | Pass | 同上 |
| FE-077 | P1 | 画质详情与中继提示的收起动画 | compact 模式；中继解除 | 自定义与预设之间切换；中继变直连 | 详情行容器随档位切换 is-open 且内容节点保留；提示区外层与中继容器收起并更新 aria-hidden，提示文字保留 | 与预计一致 | Pass | 同上 |
| FE-078 | P0 | 设备卡片更多菜单 | 在线与离线设备 | 点击更多，选择显示器、画质 | 菜单只有显示器与画质；离线设备没有更多按钮；显示器对话框列出名称、分辨率、刷新率、HDR、主屏，选择调用 switchDisplay；读取失败显示错误与重试；关闭对话框取消订阅；选择画质打开画质选择器 | 与预计一致 | Pass | `tests/components/DeskQualityPicker.test.ts` |
| FE-079 | P0 | 串流页显示器列表为空时回退默认显示器 | 真实设备 displays 为空，画质数据源不可用 | 挂载串流页，打开画质面板与显示器面板 | qualityMonitorId 为 DEFAULT_DISPLAY 编号，画质面板显示当前显示器"主屏"，显示器面板列出默认显示器；画质事件订阅失败时不抛错 | 与预计一致 | Pass | `tests/views/stream.test.ts` |
| FE-080 | P1 | 设置页显示器列表为空时回退默认显示器 | 真实设备 displays 为空，画质数据源不可用 | 挂载 QualitySection | 显示器标签列出默认显示器，折叠行保持收起，不抛错 | 与预计一致 | Pass | `tests/views/qualitySection.test.ts` |
| FE-081 | P1 | 中继事件后重新读取失败与多设备隔离 | startQualityWatch 已订阅；getQualityOptions 拒绝 | 推送 relay-downgraded、direct-restored；两台设备分别推送 | 重新读取失败时锁定状态、提示与恢复按钮保持并记录错误、加载状态结束且不抛出未处理的拒绝；一台设备的降档不改变另一台设备的锁定与恢复按钮 | 与预计一致 | Pass | `tests/store/quality.test.ts` |
| FE-082 | P0 | 保存失败后画质选择器控件回到实际生效的选择 | 保存画质选择的调用被拒绝 | 在预设下拉框中选择高清、点击 HDR 开关，拖动码率滑块并松开 | 预设下拉框仍显示原档位，HDR 开关回到原状态，滑块与码率数值回到原值，并显示错误态 | 与预计一致 | Pass | `tests/components/DeskQualityPicker.test.ts` |
| FE-083 | P0 | 切换显示器失败后单选回到实际生效的显示器 | switchDisplay 被拒绝（含会话中切换虚拟显示器的错误） | 在设备卡片显示器对话框与串流页显示器面板选择另一块显示器 | 单选仍停在服务返回的显示器，面板显示错误原因 | 与预计一致 | Pass | `tests/components/DeskQualityPicker.test.ts` |
| FE-084 | P0 | 保存默认档位失败后档位标签回到已保存的档位 | setDefaultPreset 被拒绝 | 在设置页点击另一个默认档位 | 标签仍高亮原默认档位，显示保存失败的错误 | 与预计一致 | Pass | `tests/components/DeskQualityPicker.test.ts` |
| FE-085 | P0 | （作废）防窥开关切换后画质选项重新读取 | 防窥推迟到后续版本（2026-12-08 负责人决定，decisions.md 31），开关与 `prototypeState.isPrivacyOn` 已移除 | 无 | 用例作废，对应测试已删除 | 不适用 | 作废 | `tests/store/quality.test.ts`、`tests/components/DeskQualityPicker.test.ts` |
| FE-086 | P0 | 设置页侧栏不含唤醒与防窥 | 读取 `SETTINGS_NAV_GROUPS` 与 `prototypeState` | 收集全部入口值；读取原型状态的键 | 入口依次为 general、network、host、quality、clipboard、update、diagnostics、about，不含 wake 与 privacy；原型状态没有 `isPrivacyOn` | 与预计一致 | Pass | `tests/constants/settingsNav.test.ts` |
| FE-087 | P0 | 串流页工具栏不含防窥 | 一台真实设备，挂载串流页 | 查找工具按钮与防窥开关 | 只有 quality、monitor、files 三个工具，没有 privacy 工具与 `privacy-switch`，页面不出现"防窥"字样 | 与预计一致 | Pass | `tests/views/stream.test.ts` |
| FE-088 | P0 | 设备对象不含唤醒字段 | 对端链路转换为设备 | buildDeskDevice | 系统、显示器与编码器取默认值，`DeskDevice` 没有 `canWake` 与 `wakeRelayName`；离线卡片没有任何按钮（DC-005） | 与预计一致 | Pass | `tests/utils/deskDevice.test.ts`、`tests/views/deviceCard.test.ts` |
| FE-089 | P0 | 本机服务连接记录接口 | 假 fetch | listConnectionRecords 传 direction=controlled、result=success；传 all；响应含 int64 字符串、缺省字段与六种结果 | 请求体枚举为 CONNECTION_DIRECTION_CONTROLLED、CONNECTION_RESULT_SUCCESS，全部时不带字段；响应转为 ConnectionRecordRespVO，缺省字段取默认值，没有记录返回空数组；clear 与 SetLANConnectAllowed 调用对应方法，失败抛服务返回的文案 | 与预计一致 | Pass | `tests/services/local.test.ts` |
| FE-090 | P0 | 设置数据源 | Wails 运行时替换为桩 | getSettings、saveSettings、chooseFileReceiveDir；环境选择 | Call.ByName 的方法名为 internal/settings.SettingsService.<方法>，保存请求原样传入，错误原样抛出；非 Wails 环境用模拟实现且不调用 Wails | 与预计一致 | Pass | `tests/services/settings.test.ts` |
| FE-091 | P0 | 设置状态读取与保存 | 设置数据源为假实现 | loadSettings；saveSettings 成功、保存中、失败；chooseFileReceiveDir 选择、取消、失败 | 保存合并为全量请求并以返回值为准，保存期间先显示新值；失败回滚界面值并 toast.error 错误原文；选择目录后保存，取消不保存不提示，失败提示原文 | 与预计一致 | Pass | `tests/store/settings.test.ts` |
| FE-092 | P0 | 权限引导状态 | setup 与 desk 数据源为假实现，假定时器 | requestRemoteControlAllowed 的关闭、已授权、不需要、缺权限；轮询、焦点、暂不授权、只打开引导 | 缺权限不调用后台并打开引导；轮询与焦点检测通过后自动允许并关闭；暂不授权后停止检测；只打开引导时授权后不改开关；检测未返回时不叠加 | 与预计一致 | Pass | `tests/store/permissionGuide.test.ts` |
| FE-093 | P0 | 通用设置页 | 设置数据源为假实现 | 挂载；切换开机自动启动；选择退出；选择语言；保存失败 | 读取后反映设置值，没有启动时最小化与 English；本机设备名只读；关闭窗口选项按系统显示菜单栏或托盘；保存为全量请求，失败回滚并提示原文 | 与预计一致 | Pass | `tests/views/generalSection.test.ts` |
| FE-094 | P0 | 被控设置页其他设置项 | 设置、连接码、连接记录数据源为假实现 | 文件接收目录更改；局域网连接码开关；临时码确认；固定密码设置与清除；检查连接记录卡片 | 更改经目录选择框保存，取消不保存；局域网开关调用 setLanConnectAllowed，失败回滚并提示；固定密码校验强度与一致性后保存，清除按钮只在已设置时出现；连接记录卡片已移出 | 与预计一致 | Pass | `tests/views/hostSection.test.ts` |
| FE-095 | P0 | 诊断导出 | deskDataSource.exportDiagnostics 为假实现 | 点导出诊断包：成功、取消、失败、导出中再次点击 | 没有内容勾选项并说明只保存在本机；导出中显示进度且不重复调用；成功显示返回的 filePath；取消不提示；失败提示错误原文并可重试 | 与预计一致 | Pass | `tests/views/diagnosticsSection.test.ts` |
| FE-096 | P0 | 连接记录页 | 连接记录数据源为假实现 | 挂载；失败与进行中记录；按方向与结果筛选；清空确认与取消；清空失败；空列表与读取失败 | 列依次为时间（精确到秒）、方向、对端、方式、链路、时长、结果、断开原因；失败记录时长为空，进行中显示进行中；筛选以对应参数调用 ListConnectionRecords；确认后才调用清空，失败提示原文；空列表用 DeskStatePane | 与预计一致 | Pass | `tests/views/records.test.ts` |
| FE-097 | P1 | 连接码页最近连接 | 连接记录数据源返回控制成功的记录 | 挂载连接码页，点击最近连接 | 以 direction=control、result=success 读取，只列出对端为 IP 的记录并按 IP 去重，点击填入 IP 输入框 | 与预计一致 | Pass | `tests/views/records.test.ts` |
| FE-098 | P0 | 提示条页面 | desk:active-session 订阅与 endActiveSession 为假实现 | 挂载；推送新的控制端；点断开；断开失败；卸载 | 显示正在被 <控制端名称> 远程控制；订阅事件后名称随之变化，卸载时取消订阅；点断开调用 endActiveSession 一次并在进行中禁用；失败提示原文；整条为 drag，断开按钮为 no-drag | 与预计一致 | Pass | `tests/views/controlBanner.test.ts` |
| FE-099 | P0 | Shell 提示条布局 | 路由 layout 为 banner | 挂载 Shell | 不渲染导航、被控横幅与任何对话框，不执行启动检查与确认请求订阅，仍启动本机状态轮询；main 布局渲染全部对话框含权限引导 | 与预计一致 | Pass | `tests/views/shell.test.ts` |
| FE-100 | P1 | 连接记录与提示条路由 | 真实路由表 | 导航到 /records、/control-banner | /records 为 main 布局、/control-banner 为 banner 布局且不被引导守卫重定向；侧边导航含连接记录项 | 与预计一致 | Pass | `tests/router/index.test.ts` |
| FE-101 | P0 | 被控会话事件与连接记录状态 | desk 数据源为假实现 | startActiveSessionWatch；loadConnectionRecords；loadRecentConnectionRecords；clearConnectionRecords；saveLanConnectAllowed；exportDiagnostics | 事件写入控制端名称并可取消；按筛选读取，晚返回的旧请求被丢弃，失败保留原列表；清空成功后列表为空，失败保留；局域网开关失败回滚；诊断导出原样返回结果 | 与预计一致 | Pass | `tests/store/desk.test.ts` |
| FE-102 | P1 | 浏览器模拟的连接记录、局域网开关与诊断导出 | 非 Wails 环境 | 调用 mockConnectionRecordDataSource、mockDeskDataSource.exportDiagnostics | 按方向与结果筛选，清空后为空；局域网开关写入连接码状态；诊断导出返回保存路径；结束被控会话推送无会话事件 | 与预计一致 | Pass | `tests/services/desk.test.ts` |
| FE-103 | P0 | （作废）被控分区不含防窥开关 | 2026-12-12 需求变更恢复防窥模式（decisions.md 68），被控分区新增"防窥模式"开关，本用例改为 FE-113 | 无 | 用例作废，对应测试改为 FE-113 | 不适用 | 作废 | `tests/views/hostSection.test.ts` |
| FE-104 | P0 | （作废）被控时自动开启防窥开关保存与回滚 | 原 FE-094 中的防窥开关两个用例（保存到设置、失败回滚），决策 31 删除入口 | 无 | 用例作废，对应测试已删除 | 不适用 | 作废 | `tests/views/hostSection.test.ts` |
| FE-105 | P1 | 设置页关于区不含卸载区块 | 挂载 AboutSection | 无 | 显示 DeskLink 与开源组件许可，不出现"卸载"文字与 macOS 卸载说明（2026-12-11 去掉卸载区块） | 与预计一致 | Pass | `tests/views/aboutSection.test.ts` |
| FE-106 | P0 | 覆盖安装加载状态 | 安装信息 isUpgrade 为 true | 点安装，依次推送 stop-services running、done，copy-files running，再推送成功结束事件 | 标题"正在覆盖安装"；主按钮禁用并显示"安装中…"；progress-caption 带旋转图标，依次为"正在准备安装…""正在停止已有服务""正在复制程序文件"；成功后进入完成页，caption 消失 | 与预计一致 | Pass | `tests/views/installer.test.ts` |
| FE-107 | P0 | 全新安装失败结束加载状态 | 全新安装 | 推送 register-services running，再推送失败结束事件 | 标题"正在安装"，caption 为"正在注册后台服务"；失败后 caption 消失，标题"安装没有完成"，按钮变为可用的"重试" | 与预计一致 | Pass | 同上 |
| FE-108 | P0 | 卸载加载状态 | 卸载向导已读取卸载信息 | 点卸载，推送 stop-processes running、done，remove-program-files running，再推送成功结束事件 | 卸载中按钮禁用，caption 依次为"正在准备卸载…""正在结束相关进程""正在删除程序文件"并带旋转图标；结束后 caption 与禁用按钮消失，关闭按钮可用 | 与预计一致 | Pass | `tests/views/uninstaller.test.ts` |
| FE-109 | P1 | 开始卸载请求失败结束加载状态 | 卸载请求返回错误"服务忙" | 点卸载 | caption 与卸载中按钮消失，完成页显示"无法开始卸载：服务忙" | 与预计一致 | Pass | 同上 |
| FE-110 | P0 | macOS 覆盖安装后更新后台服务的加载状态 | 部署状态 outdated，部署请求挂起 | 点立即更新，按 Escape，再让部署成功 | 进行中显示 service-update-progress"正在更新后台服务"与旋转图标，稍后按钮禁用，Escape 不关闭弹窗；完成后加载状态结束并关闭弹窗 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
| FE-111 | P1 | 更新后台服务失败结束加载状态 | 部署请求返回"已取消管理员授权" | 点立即更新 | 加载文案消失，弹窗保持打开并显示原因，稍后按钮可用 | 与预计一致 | Pass | 同上 |
| FE-112 | P1 | 首次部署加载状态 | 引导页部署步骤，部署请求挂起 | 点继续，再让部署成功或失败 | 进行中继续按钮加载、上一步禁用、deploy-progress 显示"正在部署后台服务"；结束后 deploy-progress 消失，失败时上一步恢复可用 | 与预计一致 | Pass | 同上 |
| FE-113 | P0 | 被控分区显示默认关闭的防窥模式开关 | 设置数据源为假实现，deskStatus.isPrivacyModeEnabled 为 false | 挂载被控分区 | 显示"防窥模式"与说明"被控时本机屏幕显示黑屏，远程画面不受影响"，`host-privacy-mode` 未选中，找不到 `host-privacy-auto-on` | 与预计一致 | Pass | `tests/views/hostSection.test.ts` |
| FE-114 | P0 | 防窥开关跟随本机服务 | deskStatus.isPrivacyModeEnabled 为 true | 挂载被控分区 | `host-privacy-mode` 为选中 | 与预计一致 | Pass | 同上 |
| FE-115 | P0 | 打开防窥开关 | 数据源 setPrivacyModeEnabled 成功 | 点击 `host-privacy-mode` | 以 true 调用 1 次，deskStatus 与开关为开启 | 与预计一致 | Pass | 同上 |
| FE-116 | P0 | 防窥开关保存失败回滚 | 数据源 setPrivacyModeEnabled 失败"本机服务未启动" | 点击 `host-privacy-mode` | toast 提示"本机服务未启动"，deskStatus 与开关回到关闭 | 与预计一致 | Pass | 同上，异常 |
| FE-117 | P0 | 本机状态同步防窥设置 | 假 getLocalStatus | 返回不含 isPrivacyModeEnabled；返回 true | 不含时为 false，返回 true 时为 true | 与预计一致 | Pass | `tests/store/desk.test.ts`，边界 |
| FE-118 | P0 | store 保存防窥设置 | 假数据源成功与失败 | savePrivacyModeEnabled(true) | 成功后为 true；失败时抛出错误并回到 false | 与预计一致 | Pass | `tests/store/desk.test.ts`，异常 |
| FE-119 | P1 | Wails 数据源调用 | 假 Wails 运行时 | setPrivacyModeEnabled(true) | 调用 `DeskService.SetPrivacyModeEnabled`，参数 [true] | 与预计一致 | Pass | `tests/services/desk.test.ts` |
