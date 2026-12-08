# 桌面前端数据层单元测试用例
> 测试代码：`apps/desktop/frontend/tests/utils/deskDevice.test.ts`、`tests/services/desk.test.ts`、`tests/store/desk.test.ts`
> 执行命令：`cd apps/desktop/frontend && npm test`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DD-001 | P0 | 五种 kind 转换 | 无 | offline、direct、relay、peer-relay、unknown 的对端链路 | isOnline、linkMode、regionName、isLinkKnown 与设计一致，os 为 unknown，displays 为空，canWake 为 false | 与预计一致 | Pass | `deskDevice.test.ts` buildDeskDevice |
| DD-002 | P1 | 默认编码器互相独立 | 无 | 两次转换后修改其一的 codecs | 另一个设备不受影响 | 与预计一致 | Pass | `deskDevice.test.ts` |
| DD-003 | P0 | 链路文案 | 无 | 直连、中继、中继无区域、未知、离线设备 | 直连 12 ms、中继·香港 86 ms、中继 86 ms、检测中、离线 | 与预计一致 | Pass | `deskDevice.test.ts` buildLinkText |
| DD-004 | P0 | 在线优先排序 | 无 | 在线与离线混合设备 | 在线在前，同组按名称排序，不修改原数组 | 与预计一致 | Pass | `deskDevice.test.ts` sortDeskDevices |
| DD-005 | P1 | 按名称与 dnsName 过滤 | 无 | 大小写不同的关键字、空白关键字、无匹配关键字 | 名称与 dnsName 均不区分大小写匹配，空白返回全部，无匹配返回空数组 | 与预计一致 | Pass | `deskDevice.test.ts` filterDeskDevices |
| DD-006 | P0 | 每个方法按 T1 绑定名与参数调用 | 假 @wailsio/runtime | 十七个方法（含剪贴板与文件传输七个） | Call.ByName 名称为 `deskservice.DeskService.<方法>`，位置参数一致；pickFilesToSend 传 isDirectory，sendFiles 传 deviceId 与路径数组 | 与预计一致 | Pass | `desk.test.ts` Wails 数据源方法调用 |
| DD-007 | P1 | 返回值空值处理 | 假运行时返回 null | listPeerLinks、getLocalStatus | 空数组替代 null，tailscaleIps 补为空数组 | 与预计一致 | Pass | `desk.test.ts` |
| DD-008 | P0 | 十一个 desk:* 事件订阅与取消订阅 | 假运行时 | 十一个 onXxx（含 clipboard-state、clipboard-synced、clipboard-skipped、transfer-started、transfer-progress、transfer-finished） | 订阅对应事件名，载荷交给处理函数，取消订阅调用运行时返回的取消函数；运行时加载前取消则不订阅 | 与预计一致 | Pass | `desk.test.ts` Wails 数据源事件订阅 |
| DD-009 | P0 | 数据源选择 | 无 Wails、已注入、宿主存在但未注入 | 读取本机状态 | 无 Wails 用模拟实现，已注入用真实服务，未注入时等待 wails:runtime-config-ready | 与预计一致 | Pass | `desk.test.ts` 桌面数据源选择与快照合并 |
| DD-010 | P0 | 快照只含真实字段 | Wails 环境，真实服务返回运行中状态与设备 | loadSnapshot | 账号、本机名称/系统/tailnet IP、设备来自真实服务；局域网 IP、连接码、固定密码、证书指纹、控制端、连接记录、传输、组件版本、更新说明、安装/卸载任务为空值或安全默认值，串流统计为空；不合并模拟数据 | 与预计一致 | Pass | `desk.test.ts` Wails 窗口内快照只含真实服务字段，没有真实来源的字段为空值或安全默认值 |
| DD-011 | P1 | 快照边界 | 节点未运行；真实服务失败 | loadSnapshot | 未运行不请求设备；失败时账号、设备、连接记录为空，连接码为空 | 与预计一致 | Pass | `desk.test.ts` 真实服务读取失败时快照退回空账号、空设备与空连接记录 |
| DD-012 | P0 | 模拟登录 | 浏览器模式，假定时器 | startLogin、等待 3 秒 | 先推送 needs-login 与登录链接，3 秒后推送 isLoginFinished；期间退出账号则不再自动完成 | 与预计一致 | Pass | `desk.test.ts` 浏览器模拟实现 |
| DD-013 | P0 | 模拟连接四步 | 浏览器模式，假定时器 | connectDevice | 依次推送 network、identity、pairing、streaming，最后推送成功 | 与预计一致 | Pass | `desk.test.ts` |
| DD-014 | P0 | 每种失败原因有演示设备 | 浏览器模式 | 连接八台失败演示设备 | 各自推送一次失败，reason 与设备一致，message 非空 | 与预计一致 | Pass | `desk.test.ts` |
| DD-015 | P1 | 模拟连接的取消、占用与结束会话 | 浏览器模式 | 连接中再次连接、取消、会话中结束 | 再次连接被拒绝；取消推送 cancelled 且不再推送进度；结束会话推送 session-ended，无会话不推送 | 与预计一致 | Pass | `desk.test.ts` |
| DD-016 | P0 | loadDeskData 用真实状态覆盖账号与本机信息 | 假数据源，loadSnapshot 返回模拟快照 | loadDeskData | 账号与本机信息取真实状态，其余字段(连接码、连接记录等)保留数据源快照中的值(假数据源为模拟快照) | 与预计一致 | Pass | `store/desk.test.ts` 真实本机状态覆盖账号与本机信息 |
| DD-017 | P0 | 登录态与被控状态同步 | 假数据源 | running、needs-login、有控制端的状态 | isSignedIn 与 nodeState 一致，isAllowRemote、isBeingControlled、controllerName 同步 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-018 | P1 | 读取本机状态失败 | getLocalStatus 拒绝 | loadDeskData | 不抛出，isServiceAvailable 为 false 并记录原因 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-019 | P1 | 事件订阅数量与重复读取 | 无 | loadDeskData 两次 | 订阅十一类事件，第二次先取消第一次的订阅 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-020 | P0 | 登录完成后刷新 | startLogin 之后 | isLoginFinished 事件 | isLoginPending 为 false，刷新本机状态与设备；仅 isLoginFinished 也结束等待 | 与预计一致 | Pass | `store/desk.test.ts` 登录 |
| DD-021 | P1 | 登录失败与重开登录页 | 数据源拒绝 | startLogin、reopenLoginPage | 结束等待并写入 loginError，成功后清除 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-022 | P1 | 退出账号 | 数据源成功或拒绝 | logout | 成功清空设备并刷新为未登录；失败抛出并保留设备 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-023 | P0 | 设备刷新失败保留列表 | 先成功后失败 | refreshDevices | 保留上次列表，写入 devicesError，再次成功后清除 | 与预计一致 | Pass | `store/desk.test.ts` refreshDevices |
| DD-024 | P1 | 设备刷新转换与能力保留 | 假数据源 | 混合设备；已知显示器的设备 | 在线优先排序；上一轮的显示器与系统信息被保留 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-025 | P0 | 设备轮询 | 假定时器 | startDevicePolling、重复开始、停止 | 每 5 秒请求一次，不叠加，停止后不再请求 | 与预计一致 | Pass | `store/desk.test.ts` 设备轮询 |
| DD-026 | P0 | 未登录时轮询不请求 | needs-login | 推进 15 秒 | 不调用 listPeerLinks | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-027 | P0 | 被控开关回滚 | 数据源拒绝 | setRemoteControlAllowed(false) | 开关回到原值并抛出错误；成功时同步 deskStatus 与 prototypeState | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-028 | P1 | 作废：权限设置已从 DeskDataSource 与 DeskService 删除，统一经 setup.Service，见 FE-030 | 数据源成功或拒绝 | openPermissionSettings | 权限类型原样转交，失败抛出 | - | 作废 | `store/desk.test.ts` |
| DD-029 | P0 | 连接进度、失败、成功写入状态 | 假数据源 | connectDevice 后推送进度与结束事件 | connect 的 stage、status、reason、message 与事件一致 | 与预计一致 | Pass | `store/desk.test.ts` 连接 |
| DD-030 | P1 | 取消与发起失败 | 假数据源 | cancelled 结束事件；connectDevice 拒绝 | 取消回到 idle 并保留 cancelled；发起失败标记 failed、reason 为 unknown | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-031 | P0 | 重试连接 | 上次连接失败 | retryConnect | 重用上次 deviceId，状态回到 running 并清除失败原因 | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-032 | P0 | 会话结束 | 会话中 | desk:session-ended | connectionLostNonce 加 1，connect.status 回到 idle | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-033 | P1 | 取消连接与结束会话动作 | 数据源成功或拒绝 | cancelConnect、endConnection | 转交数据源，失败抛出；结束会话后回到 idle | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-034 | P1 | 服务可用性事件 | 无 | desk:service-status | 写入 isServiceAvailable 与 serviceMessage | 与预计一致 | Pass | `store/desk.test.ts` |
| DD-035 | P1 | 浏览器预览快照仍为模拟数据 | 无 Wails 环境 | loadSnapshot | 返回模拟的连接记录与串流统计 | 与预计一致 | Pass | `desk.test.ts` 浏览器预览的快照仍返回模拟的连接记录与串流统计 |
| DD-036 | P0 | 真实实现的 null 与返回值处理 | 假运行时 | pickFilesToSend 返回 null；sendFiles、getReceiveDirectory、getClipboardState 返回值 | null 转为空数组；批次编号、目录文本与三个剪贴板字段原样返回 | 与预计一致 | Pass | `desk.test.ts` Wails 数据源方法调用 |
| DD-037 | P0 | 入口转交剪贴板与传输方法 | Wails 环境已注入 | sendFiles、cancelTransfer、setClipboardSyncEnabled | 经入口调用 Call.ByName 的 SendFiles、CancelTransfer、SetClipboardSyncEnabled，参数一致 | 与预计一致 | Pass | `desk.test.ts` 桌面数据源选择与快照合并 |
| DD-038 | P0 | 模拟剪贴板 | 浏览器模式 | getClipboardState、setClipboardSyncEnabled(false) | 默认开启；切换后状态为关闭并推送一次 clipboard-state | 与预计一致 | Pass | `desk.test.ts` 浏览器模拟剪贴板与文件传输 |
| DD-039 | P0 | 模拟发送进度推进 | 浏览器模式，假定时器 | sendFiles 一个文件，推进 20 秒 | 推送 started，进度从 running 推进到 done 且已发送字节等于文件大小，推送 finished(done) | 与预计一致 | Pass | 同上 |
| DD-040 | P0 | 模拟文件夹展开与取消 | 浏览器模式，假定时器 | 发送文件夹 `项目资料`；发送两个文件后取消 | 文件夹展开为 3 个带相对路径的文件、fileId 为 f1 起；取消推送 cancelled 与 `已取消发送`，之后不再推进；取消不存在的批次不推送 | 与预计一致 | Pass | 同上 |
| DD-041 | P0 | 模拟拒绝与占用 | 浏览器模式 | 路径含 mock-too-many；路径含 mock-disk-full；批次进行中再发送；空路径 | 超过 1000 个报 `单次最多发送 1000 个文件，请分批发送` 且不推送 started；磁盘不足以 local 批次推送 started 与 rejected 并不占用批次；进行中再发送报 `正在传输文件，请等待完成或取消后再发送`；空路径报 `没有可发送的文件` | 与预计一致 | Pass | 同上 |
| DD-042 | P1 | 模拟会话结束中断传输 | 浏览器模式，会话中有进行中的批次 | endConnection | 推送 cancelled 与 `会话已结束，传输中断` | 与预计一致 | Pass | 同上 |
| DD-043 | P1 | 模拟接收目录与剪贴板活动 | 浏览器模式，假定时器 | pickReceiveDirectory；会话中推进 35 秒 | 更改后读取到新目录；每 5 秒推送一次 clipboard-synced、每第三次推送 clipboard-skipped，关闭同步或会话结束后停止 | 与预计一致 | Pass | 同上 |
| DD-044 | P0 | 剪贴板状态读取与事件 | 假数据源 | loadDeskData；clipboard-state；clipboard-synced；clipboard-skipped（有文案与无文案） | 状态与 prototypeState.isClipboardSync 一致，读取失败保留当前状态；synced 与 skipped 计数各加 1，skipped 无文案时提示为 `剪贴板内容过大，未同步` | 与预计一致 | Pass | `store/desk.test.ts` 剪贴板同步状态 |
| DD-045 | P0 | 剪贴板开关回滚 | 数据源拒绝 | setClipboardSyncEnabled(false) | deskClipboard.isEnabled 与 prototypeState.isClipboardSync 回到原值并抛出原错误；成功时保持新值 | 与预计一致 | Pass | 同上 |
| DD-046 | P0 | 传输 started、progress、finished 依次更新 | 假数据源 | started 两个文件；running 25%；done；finished | 建批次与 queued 行；百分比、速度、剩余时间与状态逐步更新；done 的百分比为 100；找不到文件行的 progress 被忽略；finished 汇总批次结果并递增结束提示计数 | 与预计一致 | Pass | `store/desk.test.ts` 文件传输事件 |
| DD-047 | P0 | 取消、拒绝与失败的收尾 | 假数据源 | finished(cancelled)；finished(rejected)；finished(failed) | 未完成的行：cancelled 收尾为已取消，其余为失败，速度与剩余时间为 0，message 取后台文案，已有 message 的行保留 | 与预计一致 | Pass | 同上 |
| DD-048 | P1 | 批次排序与历史上限 | 假数据源 | 连续 22 个批次 | 新批次在最前，最多 20 个，删除最旧的已结束批次，进行中的批次保留，文件行随之删除 | 与预计一致 | Pass | 同上 |
| DD-049 | P1 | 传输动作转交 | 假数据源 | pickFilesToSend、sendFiles、cancelTransfer、getReceiveDirectory、pickReceiveDirectory | 原样转交数据源并返回结果 | 与预计一致 | Pass | 同上 |
