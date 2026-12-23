# 设备 ID 与验证码界面单元测试用例
> 测试代码：`apps/desktop/frontend/tests/`（`views/connectCode.test.ts`、`views/localMachineCard.test.ts`、`utils/deviceCode.test.ts`、`store/connectByDeviceCode.test.ts`、`store/connectCode.test.ts`、`services/local.test.ts`）
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FE-120 | P0 | 设备 ID 校验与 3-3-3 分组 | 无 | `541 995 352`、`041995352`、8 位数字、含字母 | 去掉空白后首位非 0 的 9 位数字才算完整；完整时显示为 `541 995 352`，不完整原样返回 | 与预计一致 | Pass | `tests/utils/deviceCode.test.ts` |
| FE-121 | P0 | 复制并分享文案 | 无 | 三种验证方式 | 含临时验证码的方式为"DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT"，仅使用固定密码时为"DeskLink 设备 ID：541 995 352" | 与预计一致 | Pass | `tests/utils/deviceCode.test.ts`、`tests/views/localMachineCard.test.ts` 复制用例 |
| FE-122 | P0 | 本机卡片显示设备 ID 与验证码 | 模拟数据 | 打开设备页 | 设备 ID 分组显示，验证码默认明文 | 与预计一致 | Pass | `tests/views/localMachineCard.test.ts` |
| FE-123 | P0 | 眼睛图标切换验证码显示 | 模拟数据 | 点击两次眼睛图标 | 第一次改为圆点并把按钮名称改为"显示验证码"，第二次恢复明文 | 与预计一致 | Pass | 同上 |
| FE-124 | P1 | 手动刷新验证码 | 模拟数据 | 点击刷新 | 显示新的验证码 | 与预计一致 | Pass | 同上 |
| FE-125 | P0 | 仅使用固定密码时隐藏验证码 | 验证方式为仅使用固定密码 | 打开设备页 | 不显示验证码与眼睛图标，提示"当前仅使用固定密码验证" | 与预计一致 | Pass | 同上 |
| FE-126 | P0 | 验证方式选择 | 无固定密码、有固定密码 | 打开验证方式弹窗并保存 | 没有固定密码时只能选仅使用临时验证码；设置后可切换为仅使用固定密码或两者均可；保存失败提示原因并保留原方式 | 与预计一致 | Pass | 同上；`tests/store/connectCode.test.ts` 保存验证方式用例 |
| FE-127 | P0 | 连接页设备 ID 输入 | 连接页 | 输入带空格的设备 ID、不足 9 位 | 允许空格；输满 9 位才能点连接；不足 9 位提交表单不打开弹窗 | 与预计一致 | Pass | `tests/views/connectCode.test.ts` |
| FE-128 | P0 | 验证码弹窗提交 | 输满设备 ID | 弹窗输入验证码；空验证码 | 提交去掉空格的设备 ID 与验证码；空验证码在弹窗内提示且不发起连接 | 与预计一致 | Pass | 同上 |
| FE-129 | P0 | 连接进度与成功跳转 | 假数据源 | 发起连接、连接成功 | 进行中在弹窗内显示等待进度，成功后关闭弹窗并进入 `/stream/<设备 ID>` | 与预计一致 | Pass | 同上 |
| FE-130 | P0 | 五种失败各自提示 | 假数据源返回各失败原因 | 验证码错误、验证码过期、设备 ID 不存在、对方离线、未开启远程协助、版本不兼容 | 验证码错误与过期时弹窗保持打开并显示各自提示；其余关闭弹窗在页面显示各自文案 | 与预计一致 | Pass | 同上 |
| FE-131 | P0 | 证书变化警告 | 假数据源返回证书变化 | 确认后重试、取消后重试 | 确认后带新指纹重新提交；取消后再次连接不带新指纹 | 与预计一致 | Pass | 同上 |
| FE-132 | P1 | 连接页常驻提示 | 连接页 | 打开页面、连接失败 | 始终显示 Tailscale 提示与锁定规则 | 与预计一致 | Pass | 同上 |
| FE-133 | P0 | 设备 ID 连接动作 | 假数据源 | connectByDeviceCode 成功、抛错、重试 | 去掉空格后交给数据源并进入连接中；串流页设备以设备 ID 为标识、分组设备 ID 为名称；抛错标记失败；重试不走同账号设备连接 | 与预计一致 | Pass | `tests/store/connectByDeviceCode.test.ts` |
| FE-134 | P0 | 本地接口字段转换 | 假 fetch | 读取验证码状态、设置验证方式 | 设备 ID 与验证方式按枚举名转换；没有验证方式按仅临时验证码处理；设置时把界面取值转换为枚举名 | 与预计一致 | Pass | `tests/services/local.test.ts` |
