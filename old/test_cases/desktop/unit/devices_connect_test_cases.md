# 设备列表与连接进度单元测试用例
> 测试代码：`apps/desktop/frontend/tests/views/devices.test.ts`、`deviceCard.test.ts`、`connectOverlay.test.ts`
> 执行命令：`cd apps/desktop/frontend && npm test`
> 需求来源：`docs/prd.md` 3.3 设备列表、3.4 连接进度

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DV-001 | P0 | 挂载开始轮询、卸载停止轮询 | 已登录，`startDevicePolling` 与 `stopDevicePolling` 为桩 | 挂载后卸载设备页 | 挂载时 `startDevicePolling` 调用 1 次，卸载时 `stopDevicePolling` 调用 1 次 | 与预计一致 | Pass | `devices.test.ts` |
| DV-002 | P0 | 展示 `deskData.devices` | deskData 含 3 台设备 | 挂载设备页 | 3 张设备卡片，搜索框占位为"搜索设备名" | 与预计一致 | Pass | 同上 |
| DV-003 | P0 | 关键字过滤 | 同上 | 输入"nuc"；再输入不存在的名称 | 只剩"家里 NUC"；无匹配时显示"没有匹配的设备"且不显示空列表文案 | 与预计一致 | Pass | 同上 |
| DV-004 | P1 | 在线与离线筛选标签 | 同上 | 点击"离线"标签 | 只剩离线设备"旧笔记本" | 与预计一致 | Pass | 同上 |
| DV-005 | P0 | 空列表文案 | 已登录，设备列表为空且无错误 | 挂载设备页 | 显示 PRD 原文"同一账号下还没有其他设备。在另一台电脑上安装 DeskLink 并登录同一个 Tailscale 账号，它会自动出现在这里。"，不显示"没有匹配的设备" | 与预计一致 | Pass | 同上 |
| DV-006 | P0 | 列表错误保留旧列表 | `deskStatus.devicesError` 非空，列表有 3 台设备 | 挂载设备页 | 列表上方显示"无法连接 Tailscale 服务器，设备列表可能不是最新的"与原始错误，3 张卡片保留；错误为空时无警告 | 与预计一致 | Pass | 同上 |
| DV-007 | P1 | 服务不可用提示 | `isServiceAvailable` 为 false，`serviceMessage` 非空 | 挂载设备页 | 显示 `serviceMessage`；服务可用时不显示 | 与预计一致 | Pass | 同上 |
| DV-008 | P1 | 本机卡片位置与内容 | 已登录 | 挂载设备页 | 本机卡片在设备网格之前，标"本机"，名称与 tailnet IP 取自 `deskData.localMachine` | 与预计一致 | Pass | 同上 |
| DV-009 | P0 | 允许被远程控制开关 | 开关为开，数据源 `setRemoteControlAllowed` 成功 | 点击开关 | 以 `{isAllowed:false}` 调用数据源，开关变为关，toast 提示已关闭被控 | 与预计一致 | Pass | 同上 |
| DV-010 | P0 | 开关保存失败回滚 | 数据源 `setRemoteControlAllowed` 抛出"服务未响应" | 点击开关 | `prototypeState.isAllowRemote` 与 `deskStatus.isRemoteControlAllowed` 回到 true，开关 `aria-checked` 为 true，toast.error 为"设置失败：服务未响应" | 与预计一致 | Pass | 同上 |
| DV-011 | P1 | 刷新按钮位置与提示 | 已登录 | 挂载设备页 | 标题栏工具区有刷新按钮，位于搜索框之前，悬停提示内容为"刷新"，初始不旋转、不禁用 | 与预计一致 | Pass | `devices.test.ts` |
| DV-012 | P0 | 最短旋转时长 | 使用 fake timers，`listPeerLinks` 立即返回 1 台设备 | 点击刷新，推进 499 ms，再推进 1 ms | 点击后 `listPeerLinks` 调用 1 次，列表更新为 1 台，图标带 `desk-spin`、按钮禁用、"刷新中"出现；499 ms 时仍旋转且禁用；满 500 ms 后停止旋转、按钮恢复、"刷新中"消失 | 与预计一致 | Pass | 同上 |
| DV-013 | P0 | 读取较慢时旋转到读取完成 | 使用 fake timers，`listPeerLinks` 挂起 | 点击刷新，推进 1500 ms，再让读取返回 | 读取返回前一直旋转且禁用；返回后停止旋转并恢复按钮 | 与预计一致 | Pass | 同上 |
| DV-014 | P0 | 防重复点击 | 使用 fake timers | 同一时刻连点两次，按钮禁用后再点一次；推进 500 ms 后再点一次 | 刷新期间只调用 1 次 `listPeerLinks`；刷新结束后再点调用第 2 次 | 与预计一致 | Pass | 同上 |
| DV-015 | P0 | 刷新失败保留原列表并提示 | 列表有 3 台设备，`listPeerLinks` 抛出"dial tcp: connection refused" | 点击刷新，推进 500 ms | 最短时长内不提示；结束后仍显示 3 台设备，停止旋转，`toast.error` 调用 1 次且文案为"刷新失败，请稍后重试"，列表上方警告显示原始错误 | 与预计一致 | Pass | 同上 |
| DV-016 | P1 | 刷新成功不提示 | `listPeerLinks` 返回空列表 | 点击刷新，推进 500 ms | 不调用 `toast.error`，停止旋转 | 与预计一致 | Pass | 同上 |
| DC-001 | P0 | 直连卡片 | 直连设备，延迟 12 ms | 挂载卡片 | 徽标"直连 12 ms"，状态"在线"，无 `is-relay` 与悬停提示 | 与预计一致 | Pass | `deviceCard.test.ts` |
| DC-002 | P0 | 中继卡片 | 中继设备，区域香港，延迟 86 ms | 挂载卡片 | 徽标"中继·香港 86 ms"，卡片带 `is-relay`，状态点 `is-warn`，标签为警告色，悬停提示为 PRD 原文"无法直连，正在通过 Tailscale 中继服务器转发，延迟较高，画质会自动降到流畅档" | 与预计一致 | Pass | 同上 |
| DC-003 | P1 | 对等中继卡片 | `peer-relay` 设备 | 挂载卡片 | 徽标"中继·对等中继 40 ms"，带 `is-relay` | 与预计一致 | Pass | 同上 |
| DC-004 | P0 | 链路未知 | `unknown` 设备 | 挂载卡片 | 徽标"检测中"，不带 `is-relay`，仍有"连接"按钮 | 与预计一致 | Pass | 同上 |
| DC-005 | P0 | 离线卡片 | `offline` 设备 | 挂载卡片 | 徽标与状态均为"离线"，带 `is-offline`，卡片内没有任何按钮，无"唤醒" | 与预计一致 | Pass | 同上 |
| DC-006 | P1 | 系统未知 | `os` 为 `unknown` | 挂载卡片 | 显示通用设备图标，不渲染系统文字行，不出现 macOS 或 Windows | 与预计一致 | Pass | 同上 |
| DC-007 | P1 | 系统已知 | `os` 为 `macos`，版本 14.5，IP 100.64.0.2 | 挂载卡片 | 显示苹果图标与"macOS 14.5 · 100.64.0.2" | 与预计一致 | Pass | 同上 |
| DC-008 | P0 | 点击连接 | 在线设备 | 点击"连接" | 调用 `connectDevice("office-pc")` 1 次，并向页面发出 `connect` 事件 | 与预计一致 | Pass | 同上 |
| CO-001 | P0 | 四步顺序 | 遮罩已打开 | 挂载遮罩 | 依次显示检查网络、验证身份、配对、启动画面 | 与预计一致 | Pass | `connectOverlay.test.ts` |
| CO-002 | P0 | 步骤随 stage 推进 | `status` 为 `running` | stage 依次推送 network、identity、pairing、streaming | 已过步骤为 done，当前为 active，其后为 pending | 与预计一致 | Pass | 同上 |
| CO-003 | P1 | 网络步骤完成文案 | 中继设备 | stage 推进到 identity | 检查网络步骤显示"中继·香港 86 ms" | 与预计一致 | Pass | 同上 |
| CO-004 | P2 | 无设备不渲染 | `device` 为 null | 挂载遮罩 | 不渲染遮罩 | 与预计一致 | Pass | 同上 |
| CO-005 | P0 | 失败显示后台原因 | 遮罩打开 | 推送 pairing 阶段 failed，message 为后台原文 | 配对步骤 failed，其前两步 done，失败提示展开并显示后台原文，按钮文字为"关闭" | 与预计一致 | Pass | 同上 |
| CO-006 | P1 | 无原因时默认文案 | 同上 | identity 阶段 failed，message 为空 | 显示"身份验证失败"默认文案 | 与预计一致 | Pass | 同上 |
| CO-007 | P1 | 原因晚于状态写入 | 同上 | 先写 failed，再写 message | 提示更新为后台原文 | 与预计一致 | Pass | 同上 |
| CO-008 | P0 | 重试 | 失败状态 | 点击"重试" | 调用 `retryConnect` 1 次 | 与预计一致 | Pass | 同上 |
| CO-009 | P1 | 重试后收起失败提示 | 失败后状态回到 running | 推送 running | 失败提示不再 `is-open`，步骤回到 network active，重试按钮消失 | 与预计一致 | Pass | 同上 |
| CO-010 | P0 | 失败时关闭 | 失败状态 | 点击"关闭" | 发出 `close`，不调用 `cancelConnect` | 与预计一致 | Pass | 同上 |
| CO-011 | P0 | 进行中取消 | `status` 为 `running` | 点击"取消" | 调用 `cancelConnect` 1 次并发出 `close` | 与预计一致 | Pass | 同上 |
| CO-012 | P1 | 取消请求失败 | `cancelConnect` 抛出错误 | 点击"取消" | 仍发出 `close` | 与预计一致 | Pass | 同上 |
| CO-013 | P0 | 后台推送 cancelled | `status` 回到 `idle` 且 `reason` 为 `cancelled` | 推送 | 直接发出 `close`，失败提示不展开，没有步骤标红 | 与预计一致 | Pass | 同上 |
| CO-014 | P0 | 成功通知页面 | 遮罩打开 | 推送 `success` | 四步全部 done，发出 1 次 `connected` 并带设备 | 与预计一致 | Pass | 同上 |
| CO-015 | P0 | 成功跳转串流页 | 设备页、中继设备 | 点击"连接"，再推送 `success` | 路由变为 `/stream/home-nuc`，`prototypeState.streamLinkMode` 为 `relay` | 与预计一致 | Pass | 同上 |
| CO-016 | P1 | 各阶段默认失败文案 | 后台 message 为空 | 依次让 network、identity、pairing、streaming 阶段失败 | 对应步骤标红，提示显示该步骤的默认失败文案 | 与预计一致 | Pass | 同上 |
| CO-017 | P2 | 无设备时失败不展开 | `device` 为 null | 推送 pairing 阶段 failed | 不渲染遮罩，不发出 `close` | 与预计一致 | Pass | 同上 |
| CO-018 | P1 | 非取消的空闲状态 | 遮罩打开 | 推送 `idle`，原因为 `offline` | 遮罩保持打开，不发出 `close` 与 `connected`，失败提示不展开 | 与预计一致 | Pass | 同上 |
| CO-019 | P2 | 无设备时 cancelled | `device` 为 null | 推送 `idle` 与 `cancelled` | 不发出 `close` | 与预计一致 | Pass | 同上 |
| CO-020 | P2 | 无设备时成功 | `device` 为 null | 推送 `success` | 不发出 `connected` | 与预计一致 | Pass | 同上 |

## 手工确认项
- jsdom 不执行 CSS 过渡，失败提示的展开收起动画、中继卡片的警告边框颜色与悬停提示的位置需在浏览器开发模式（`make frontend-dev`）人工确认。
- 设备页未登录引导的"去登录"跳转 `/onboarding` 与"用连接码连接"跳转 `/connect-code` 的路由级行为已由 `devices.test.ts` 覆盖，真机窗口内的页面切换未验证。
- 刷新按钮的旋转动画与"减少动态效果"下改为显示"刷新中"依赖 CSS（jsdom 不计算媒体查询），需在 `make frontend-dev` 中人工确认：正常模式点击刷新图标旋转约 0.5 秒后停止；系统开启"减少动态效果"后点击刷新，图标不旋转，按钮左侧显示"刷新中"约 0.5 秒。
