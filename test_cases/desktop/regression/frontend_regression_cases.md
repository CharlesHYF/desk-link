# 桌面前端回归用例
> 测试代码：`apps/desktop/frontend/tests/`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FE-R001 | P0 | bundle-not-installed 时启动检查跳转到引导部署步骤 | 部署状态为 bundle-not-installed，后端文案为"请先把 DeskLink 拖进'应用程序'再打开"，初始路由 /devices | 挂载 Shell | 跳转到 /onboarding?step=deploy，部署页显示拖进应用程序提示，不打开"后台服务需要更新"弹窗 | 与预计一致 | Pass | `tests/views/onboarding.test.ts` |
| FE-R002 | P1 | 连接码页接受 IPv6 对方地址 | 连接码页已挂载，连接动作为模拟实现 | 对方 IP 填 fd00::1，连接码 123456 后提交 | 不显示 IP 格式错误，connectByCode 以 address=fd00::1 调用；非法 IP 显示"请输入正确的 IP 地址"且不发起连接 | 与预计一致 | Pass | `tests/views/connectCode.test.ts`、`tests/utils/ipAddress.test.ts` |
