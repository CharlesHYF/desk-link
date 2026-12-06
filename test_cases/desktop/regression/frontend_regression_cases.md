# 桌面前端回归用例
> 测试代码：`apps/desktop/frontend/tests/`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FE-R001 | P0 | bundle-not-installed 时启动检查跳转到引导部署步骤 | 部署状态为 bundle-not-installed，后端文案为"请先把 DeskLink 拖进'应用程序'再打开"，初始路由 /devices | 挂载 Shell | 跳转到 /onboarding?step=deploy，部署页显示拖进应用程序提示，不打开"后台服务需要更新"弹窗 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
