# 串流页剪贴板与文件传输单元测试用例
> 测试代码：`apps/desktop/frontend/tests/views/stream.test.ts`、`tests/views/transferPanel.test.ts`、`tests/views/clipboardSection.test.ts`、`tests/utils/transfer.test.ts`
> 执行命令：`cd apps/desktop/frontend && npm test`
> 需求来源：`docs/prd.md` 3.8 剪贴板同步、3.15 文件传输

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| ST-001 | P0 | 收到 clipboard-synced 图标闪烁 | 假数据源，串流页已挂载，假定时器 | 推送 clipboard-synced；推进 900 毫秒 | 图标带 is-flash，900 毫秒后恢复 | 与预计一致 | Pass | `stream.test.ts` 串流页剪贴板同步 |
| ST-002 | P0 | 不再有 5 秒模拟闪烁 | 同上 | 没有任何事件，推进 15 秒 | 图标始终不带 is-flash | 与预计一致 | Pass | 同上 |
| ST-003 | P0 | 收到 clipboard-skipped 提示 | 同上 | 推送 clipboard-skipped | toast.warning 调用一次，文案为 `剪贴板内容过大，未同步` | 与预计一致 | Pass | 同上 |
| ST-004 | P1 | 开关文案状态 | 同上 | 推送 clipboard-state(isEnabled=false) | 图标带 is-off，开启时不带 is-off；悬停文案源码按状态取 `剪贴板同步中` 或 `剪贴板同步已关闭`，测试不校验悬停浮层 | 与预计一致 | Pass | 同上 |
| ST-005 | P0 | 传输结束提示 | 串流页已挂载 | finished 状态 done、cancelled、rejected | 分别 toast.success `已发送 2 个文件`、toast.info 取消原因、toast.error 后台文案 | 与预计一致 | Pass | `stream.test.ts` 串流页文件传输提示 |
| ST-006 | P1 | 传输面板拖放目标 | 串流页已挂载 | 点击文件传输工具 | 面板带 data-file-drop-target 元素，显示 `拖到这里发送到对方的 下载/DeskLink 文件夹` | 与预计一致 | Pass | 同上 |
| ST-007 | P0 | 发送文件 | 假数据源 pickFilesToSend 返回两个路径 | 点击发送文件 | 先 pickFilesToSend(false)，再 sendFiles(当前设备, 两个路径) | 与预计一致 | Pass | `transferPanel.test.ts` 发送文件与文件夹 |
| ST-008 | P0 | 发送文件夹与取消选择 | 同上 | 点击发送文件夹；选择对话框返回空数组 | 文件夹调用 pickFilesToSend(true) 后发送；返回空数组时不调用 sendFiles | 与预计一致 | Pass | 同上 |
| ST-009 | P1 | 发送失败与按钮禁用 | sendFiles 拒绝；已有进行中批次 | 点击发送文件 | 提示 `发送失败：<原因>`；有进行中批次时两个按钮禁用 | 与预计一致 | Pass | 同上 |
| ST-010 | P0 | 不再渲染浏览器上传与模拟收到文件 | 面板已挂载 | 查找文本与元素 | 没有 `模拟收到文件`、receive-file 按钮与文件输入框 | 与预计一致 | Pass | 同上 |
| ST-011 | P0 | 进行中文件显示完整信息 | 一个 running 行：2 MB、50%、512 KB/s、剩余 2 秒 | 挂载面板 | 显示名称、2.0 MB、50%、512.0 KB/s、剩余 2 秒、传输中 | 与预计一致 | Pass | `transferPanel.test.ts` 传输列表 |
| ST-012 | P0 | 进行中批次的取消按钮 | 进行中批次 t-9 | 点击取消 | 按钮文字为 `取消`，调用 cancelTransfer(`t-9`)；已结束批次不显示取消按钮；取消失败提示 `取消失败：<原因>` | 与预计一致 | Pass | 同上 |
| ST-013 | P0 | rejected 与失败显示后台文案 | rejected 批次含磁盘不足文案；失败文件含 message | 挂载面板 | 批次状态为 `已拒绝`，显示 `对方磁盘剩余空间不足，已取消发送`，无取消按钮；失败文件显示后台 message 与批次文案 | 与预计一致 | Pass | 同上 |
| ST-014 | P1 | 超过显示上限 | 一批 60 个文件，状态均为排队中 | 挂载面板 | 只显示 50 个文件，显示 `另有 10 个文件未显示`；超过上限时按进行中、失败或取消、排队、已完成的优先级挑选并按批内原始顺序显示，见 `test_cases/desktop/regression/transfer_panel_visible_running_row_test_cases.md` | 与预计一致 | Pass | 同上 |
| ST-015 | P0 | 中继提示 | streamLinkMode 为 relay 或 direct | 挂载面板 | relay 显示 `当前为中继连接，传输速度可能较慢`，direct 不显示 | 与预计一致 | Pass | `transferPanel.test.ts` 中继提示 |
| ST-016 | P0 | 设置页同步开关 | 假数据源 | 点击开关；setClipboardSyncEnabled 拒绝；当前系统不支持 | 成功时调用数据源、prototypeState 与 deskClipboard 同为关闭并提示已关闭；失败回滚并提示 `设置失败：<原因>`；不支持时开关禁用并显示说明 | 与预计一致 | Pass | `clipboardSection.test.ts` 同步开关 |
| ST-017 | P0 | 描述与图片行 | 设置页挂载 | 读取文本 | 描述为 `串流时双向同步复制的文字与 PNG 图片`，没有 `同时同步图片` 与 `20 MB` | 与预计一致 | Pass | 同上 |
| ST-018 | P0 | 接收目录显示与更改 | getReceiveDirectory 返回目录 | 挂载；点击更改 | 显示 getReceiveDirectory 的目录，未设置显示 `尚未设置`；更改调用 pickReceiveDirectory 后重新读取并显示新目录；读取失败时显示选择结果；对话框失败提示并保留原目录 | 与预计一致 | Pass | `clipboardSection.test.ts` 接收目录 |
| ST-019 | P0 | formatBytes 边界 | 无 | 0、负数、NaN、1023、1024、1.5 KB、1 MB、1 GB、TB | 0 与非法值为 `0 B`，小于 1 KB 为整数字节，其余保留一位小数 | 与预计一致 | Pass | `tests/utils/transfer.test.ts` |
| ST-020 | P0 | formatSpeed 与 formatRemainingTime 边界 | 无 | 速度 0、负数、NaN、512 B/s、2 MB/s；剩余 -1、NaN、0、0.2、59、60、125、3599、3600、5400 | 速度未知为 `--`；剩余未知为 `--`，0 为 `0 秒`，不足 1 秒向上取整为 `1 秒`，按秒、分秒、小时分钟显示 | 与预计一致 | Pass | 同上 |
| ST-021 | P1 | calculatePercent 边界 | 无 | 已发送 0、总字节 0、1/3、等于总数、超过总数、负数、NaN | 分别为 0、0、33、100、100、0、0 | 与预计一致 | Pass | 同上 |
| ST-022 | P0 | 串流工具栏有剪贴板同步开关 | 假数据源 getClipboardState 返回 isEnabled 与 isSupported 均为 true | 挂载串流页 | 存在 `stream-clipboard-switch`，role 为 switch，`aria-label` 为 `剪贴板同步`，初始为开启且未禁用 | 与预计一致 | Pass | `stream.test.ts` 串流页剪贴板同步 |
| ST-023 | P0 | 串流页开关切换同步 | 同上 | 连续点击开关两次 | 第一次调用 setClipboardSyncEnabled(false)，prototypeState 与 deskClipboard 为关闭，图标带 `is-off`，提示文案为 `剪贴板同步已关闭`，`toast.info('已关闭剪贴板同步')`；第二次调用 setClipboardSyncEnabled(true)，图标去掉 `is-off`，`toast.success('已开启剪贴板同步')` | 与预计一致 | Pass | 同上 |
| ST-024 | P0 | 串流页开关设置失败回滚 | setClipboardSyncEnabled 拒绝 | 点击开关 | 开关与图标回到原值，`toast.error('设置失败：<原因>')` | 与预计一致 | Pass | 同上 |
| ST-025 | P0 | 不支持时开关禁用 | 挂载后推送 clipboardState 且 isSupported 为 false | 读取开关并点击 | 开关 disabled，点击不调用 setClipboardSyncEnabled | 与预计一致 | Pass | 同上 |
