# 首次启动引导与账号登录单元测试用例
> 测试代码：`apps/desktop/frontend/tests/views/onboarding.test.ts`、`tests/views/networkSection.test.ts`、`tests/router/index.test.ts`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| OL-001 | P0 | 点击登录发起登录并显示等待 | mock store，登录步骤 | 点击"登录 Tailscale"，再点"重新打开登录页" | 调用 startLogin 一次，显示"请在浏览器中完成登录"与"重新打开登录页"，后者调用 reopenLoginPage | 与预计一致 | Pass | `onboarding.test.ts` 引导页登录步骤 |
| OL-002 | P1 | 状态尚未推送也进入等待 | startLogin 不修改 deskStatus | 点击登录 | 显示"请在浏览器中完成登录" | 与预计一致 | Pass | 同上 |
| OL-003 | P0 | 登录完成自动进入下一步 | 已点击登录 | nodeState 变为 running | 无需点击进入允许被控步骤（步骤顺序为欢迎、部署、系统权限、登录、允许被控、完成） | 与预计一致 | Pass | 同上 |
| OL-004 | P1 | 已登录回到登录步骤 | nodeState 为 running | 在允许被控步骤点"上一步" | 显示"已登录"邮箱与 tailnet 名称，不再自动前进 | 与预计一致 | Pass | 同上 |
| OL-005 | P0 | 登录出错可重试 | 登录步骤 | deskStatus.loginError 有值；点击"重试" | 显示 loginError，重试再次调用 startLogin | 与预计一致 | Pass | 同上 |
| OL-006 | P0 | startLogin 抛出异常 | startLogin 拒绝一次 | 点击登录，再点"重试" | 显示异常消息，重试后错误消失并进入等待 | 与预计一致 | Pass | 同上 |
| OL-007 | P0 | 等待 tailnet 管理员批准 | 登录步骤 | nodeState 为 needs-machine-auth | 显示"等待 tailnet 管理员批准本设备" | 与预计一致 | Pass | 同上 |
| OL-008 | P0 | 后台服务不可用 | isServiceAvailable 为 false，serviceMessage 有值 | 进入登录步骤 | 登录按钮 disabled，显示 serviceMessage | 与预计一致 | Pass | 同上 |
| OL-009 | P0 | 不登录用连接码连接 | 登录步骤 | 点击"不登录，用连接码连接" | 跳转 /connect-code，写入 desklink.onboarding.completed | 与预计一致 | Pass | 同上 |
| OL-010 | P0 | 作废：权限步骤不伪造授权状态，已由 setup 真实检测取代，见 FE-036、FE-048 | macOS，登录完成 | 进入权限步骤 | 不出现"已授权"，显示"无法自动检测，请在系统设置中确认"与条目名称 DeskLink | - | 作废 | `onboarding.test.ts` 引导页系统权限步骤 |
| OL-011 | P0 | 作废：去授权改经 setup store 的 openPermissionSettings，调用参数见 FE-030、FE-036 | 权限步骤 | 点击两项"去授权" | openPermissionSettings 依次以 screen-recording、accessibility 调用，调用后仍不显示"已授权" | - | 作废 | 同上 |
| OL-012 | P1 | 作废：打开系统设置失败不再 toast，改为 permissionError 显示，见 FE-048 | openPermissionSettings 拒绝 | 点击"去授权" | toast 提示"无法打开系统设置：原因" | - | 作废 | 同上 |
| OL-013 | P0 | 暂不授权 | 权限步骤，缺少权限 | 点击"暂不授权" | 进入登录步骤，不写入完成标记 | 与预计一致 | Pass | 同上 |
| OL-014 | P0 | 作废：Windows 不再跳过权限步骤，改为只去掉部署步骤并显示无需授权说明，见 FE-034、FE-036 | localMachine.os 为 windows | 登录完成后前进与"上一步" | 直接进入被控步骤，不显示屏幕录制；上一步回到登录步骤 | - | 作废 | 同上 |
| OL-015 | P0 | 被控开关调用 setRemoteControlAllowed | 被控步骤 | 开关切换为开 | 以 true 调用 setRemoteControlAllowed | 与预计一致 | Pass | `onboarding.test.ts` 引导页被控设置与完成 |
| OL-016 | P0 | 被控开关失败提示 | setRemoteControlAllowed 拒绝 | 开关切换为开 | toast 提示失败，开关保持原值（回滚由 store 完成，见 DD-027） | 与预计一致 | Pass | 同上 |
| OL-017 | P1 | 完成页与完成标记 | 走完全部步骤 | 点击"进入设备列表" | 汇总不含"已授权"，写入完成标记并跳转 /devices | 与预计一致 | Pass | 同上 |
| OL-018 | P0 | 设置页已登录显示账号 | nodeState 为 running | 渲染 NetworkSection | 显示邮箱与 tailnet 名称 | 与预计一致 | Pass | `networkSection.test.ts` |
| OL-019 | P0 | 退出登录确认文案与调用 | 已登录 | 点退出登录，再确认 | 确认框显示 PRD 原文，确认前不调用 logout，确认后调用一次并关闭确认框 | 与预计一致 | Pass | 同上 |
| OL-020 | P0 | 退出登录失败 | logout 拒绝 | 确认退出 | toast 提示"退出登录失败：原因"，确认框保留 | 与预计一致 | Pass | 同上 |
| OL-021 | P0 | 设置页未登录发起登录 | nodeState 为 needs-login | 点击"登录 Tailscale" | 调用 startLogin，提示"请在浏览器中完成登录" | 与预计一致 | Pass | 同上 |
| OL-022 | P1 | 设置页登录失败与服务不可用 | loginError 有值；isServiceAvailable 为 false | 点击登录；渲染 | toast 提示登录失败原因；服务不可用时按钮 disabled | 与预计一致 | Pass | 同上 |
| OL-023 | P0 | 未完成引导且未登录 | 无完成标记，nodeState 为 needs-login | 访问 / 与 /devices | 重定向到 /onboarding | 与预计一致 | Pass | `tests/router/index.test.ts` |
| OL-024 | P0 | 已登录或已完成引导 | nodeState 为 running，或已写入完成标记 | 访问 / | 进入 /devices | 与预计一致 | Pass | 同上 |
| OL-025 | P0 | 不受影响的路由 | 未完成引导且未登录 | 访问 /installer、/uninstaller、/onboarding、/connect-code | 不重定向 | 与预计一致 | Pass | 同上 |
| OL-026 | P1 | 本地存储不可用 | localStorage.getItem 抛出异常 | 访问 /devices | 不重定向，避免循环跳转引导页 | 与预计一致 | Pass | 同上 |
