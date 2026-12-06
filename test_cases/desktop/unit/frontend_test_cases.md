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
| FE-010 | P0 | 部署成功后状态变为 ready | 模拟数据源 deploy 返回 ready | runDeploy() | deployStatus.state 为 ready，isDeploying 为 false，deployError 为空 | 与预计一致 | Pass | `tests/store/setup.test.ts` |
| FE-011 | P0 | 取消管理员授权 | deploy 拒绝并携带取消文案 | runDeploy() | deployError 为"已取消管理员授权"，状态不变，加载结束 | 与预计一致 | Pass | 同上 |
| FE-012 | P1 | 部署重试与重复调用 | 先取消后成功；部署进行中再次调用 | 连续调用 runDeploy() | 重试成功后清除错误；进行中重复调用只发起一次 | 与预计一致 | Pass | 同上 |
| FE-013 | P1 | bundle-not-installed 与查询失败 | deploy 返回 bundle-not-installed；getDeployStatus 拒绝 | runDeploy()、loadDeployStatus() | 保留后端 message 且无错误；查询失败记录 deployError 并保留原状态 | 与预计一致 | Pass | 同上 |
| FE-014 | P0 | isHostReady 判定 | 设置两项权限状态 | granted/granted、not-required/not-required、混合、任一 missing | 前三种为 true，任一 missing 为 false | 与预计一致 | Pass | 同上 |
| FE-015 | P1 | 权限动作的成功与失败 | 模拟数据源成功或拒绝 | refreshPermissionStatus、openPermissionSettings、acknowledgeReauth | 成功时更新状态并以 kind 调用；失败时记录 permissionError 并保留原状态 | 与预计一致 | Pass | 同上 |
| FE-016 | P0 | 数据源选择 | mock window._wails、window.webkit.messageHandlers.external 与 @wailsio/runtime | 有无 window._wails 时导入 services/index.ts；模块加载后才注入 window._wails；仅存在 WebView 消息通道 | 有则调用 Call.ByName 且使用 T4 绑定全名；无则使用模拟实现，不调用 Wails；检测在每次调用时进行 | 与预计一致 | Pass | `tests/services/wails.test.ts` |
| FE-017 | P1 | Wails 实现的绑定调用 | mock Call.ByName | deploy、getPermissionStatus、openPermissionSettings、acknowledgeReauth | 每个方法以对应绑定全名调用，openPermissionSettings 传请求对象，失败原样抛出 | 与预计一致 | Pass | 同上 |
| FE-018 | P1 | 模拟数据源状态流转 | createMockDeskSetupSource | 部署、取消授权、打开系统设置、确认重新授权 | not-deployed 变 ready；取消时抛出取消文案；missing 变 granted；isReauthRequired 变 false | 与预计一致 | Pass | 同上 |
| FE-019 | P0 | 引导步骤顺序 | 部署状态为 not-deployed | 挂载 Onboarding | macOS 步骤为 欢迎、部署、系统权限、登录、允许被控、完成；unsupported 去掉部署 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
| FE-020 | P0 | 部署步骤交互 | step=deploy | 点继续：进行中、取消授权、其他失败、bundle-not-installed、成功、已是 ready | 加载态；"已取消管理员授权，点继续重试"；"部署失败：原因"；显示后端文案且禁用继续；成功自动进入权限页；ready 不再部署 | 与预计一致 | Pass | 同上 |
| FE-021 | P0 | 权限页真实状态 | 进入系统权限步骤 | 读取状态、点去授权、两项通过、缺权限点暂不授权 | 显示已授权/未授权与条目名称；按 kind 打开设置；通过显示"可以被远程控制了"；缺权限可跳过 | 与预计一致 | Pass | 同上 |
| FE-022 | P0 | 权限页自动重新检测 | 进入系统权限步骤 | 触发 window focus、visibilitychange、推进 2 秒计时器、离开页面、卸载 | focus 与切回前台各检测一次，后台不检测；停留期间每 2 秒一次；离开或卸载后不再检测 | 与预计一致 | Pass | 同上 |
| FE-023 | P0 | 启动检查 | 模拟各部署状态 | 挂载 Shell | not-deployed 与 bundle-not-installed 跳转到 /onboarding?step=deploy，bundle-not-installed 同时显示拖进应用程序提示且不弹更新弹窗；outdated 与 stopped 显示更新弹窗，更新后关闭；ready 无弹窗；unsupported 与查询失败不跳转不弹窗 | 与预计一致 | Pass | 同上 |
| FE-024 | P0 | 更新后重新授权弹窗 | isReauthRequired 为 true | 挂载 Shell，点去授权与稍后 | 弹窗含"移除"旧条目说明；去授权打开屏幕录制设置；稍后调用 acknowledgeReauth 并关闭 | 与预计一致 | Pass | 同上 |
| FE-025 | P0 | 本机卡片权限提示 | 设置权限状态 | 挂载 LocalMachineCard | 缺权限显示"缺少权限，不能被控制"，两项通过时不显示 | 与预计一致 | Pass | 同上 |
| FE-026 | P1 | 权限动作失败与错误清除 | 重新授权标记为 true；权限错误已有值 | acknowledgeReauth 拒绝；refreshPermissionStatus 与 openPermissionSettings 成功 | 确认失败时保留 isReauthRequired 并记录 permissionError；后续成功动作清除 permissionError | 与预计一致 | Pass | `tests/store/setup.test.ts` |
| FE-027 | P1 | 查询部署状态的 Wails 绑定调用 | mock Call.ByName 返回 outdated 响应 | wailsDeskSetupSource.getDeployStatus() | 以 setup.Service.GetDeployStatus 全名调用一次且不带参数，原样返回后端字段 | 与预计一致 | Pass | `tests/services/wails.test.ts` |
| FE-028 | P0 | 确认重新授权与 Go 绑定一致 | Call.ByName 对 AcknowledgeReauth 返回 undefined（与 Go 只返回 error 一致） | wailsDeskSetupSource.acknowledgeReauth()；store 的 acknowledgeReauth | 数据源不返回内容；store 确认成功后重新检测，permissionStatus 保持完整字段；确认失败时不重新检测 | 与预计一致 | Pass | `tests/services/wails.test.ts`、`tests/store/setup.test.ts` |
