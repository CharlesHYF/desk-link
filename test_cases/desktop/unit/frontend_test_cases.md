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
| FE-025 | P0 | 设置页关闭被控开关调用后台 | 开关为开启，数据源 setRemoteControlAllowed 成功 | 点击设置页被控开关 | setRemoteControlAllowed 以 isAllowed 为 false 调用 1 次，prototypeState.isAllowRemote 与 deskStatus.isRemoteControlAllowed 为 false，提示已关闭被控 | 与预计一致 | Pass | `tests/views/hostSection.test.ts` |
| FE-026 | P0 | 设置页打开被控开关调用后台 | 开关为关闭，数据源成功 | 点击设置页被控开关 | 以 isAllowed 为 true 调用 1 次，两处状态为 true，提示已允许本机被远程控制 | 与预计一致 | Pass | 同上 |
| FE-027 | P0 | 设置页保存被控开关失败回滚 | 数据源 reject Error(后台不可用) | 点击设置页被控开关 | 开关 aria-checked、prototypeState.isAllowRemote、deskStatus.isRemoteControlAllowed 回滚为原值，提示 设置失败：后台不可用 | 与预计一致 | Pass | 同上 |
| FE-028 | P1 | 设置页关闭被控后展开区收起 | 开关为开启，数据源成功 | 点击设置页被控开关 | 展开区去掉 is-open | 与预计一致 | Pass | 同上 |
