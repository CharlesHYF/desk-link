# 桌面前端单元测试用例
> 测试代码：`apps/desktop/frontend/tests/`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FE-001 | P0 | 默认码率与 moonlight-qt 一致 | - | 1080p60、1440p60、4K60、4K120 | 20、40、80、113 Mbps | 与预计一致 | Pass | `tests/utils/streamQuality.test.ts` |
| FE-002 | P0 | 4K 60Hz HDR 显示器的三档预设 | 模拟数据 office-pc 的 m1 | 本机 1440p 120Hz | 高清 4K 60、均衡 2K 60、流畅 1080p 60，90 帧不可选 | 与预计一致 | Pass | 同上 |
| FE-003 | P1 | 2K 165Hz 显示器的上限 | 模拟数据 m2 | 本机 120Hz | 4K 不可选，帧率受本机 120Hz 与编码器限制 | 与预计一致 | Pass | 同上 |
| FE-004 | P1 | 1080p 60 笔记本 | 模拟数据 1080p 设备 | - | 均衡与高清同分辨率时码率取 60%，流畅降到 720p | 与预计一致 | Pass | 同上 |
| FE-005 | P1 | Windows 防窥开启 | 防窥开启 | - | 按本机屏幕分辨率提供虚拟显示器 | 与预计一致 | Pass | 同上 |
| FE-006 | P1 | 编码选项取交集 | - | 被控端与本机编码能力 | 只保留双方都支持的格式，并提供自动 | 与预计一致 | Pass | 同上 |
| FE-007 | P2 | 被控端能力摘要 | 多显示器设备 | - | 按显示器分别列出画质，编码格式只列一次 | 与预计一致 | Pass | 同上 |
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
| FE-058 | P0 | 设置页更新区 | 挂载 UpdateSection | 空闲、立即检查、检查失败、切换自动检查、发现新版本 | 显示当前版本与"尚未检查"；立即检查调用 CheckUpdate 并显示"查看更新"；失败显示后端原因；没有检查错误时显示 installResultMessage；开关反映后端值并调用 SetAutoCheck；组件版本标注"随 DeskLink {版本} 更新" | 与预计一致 | Pass | 同上 |
