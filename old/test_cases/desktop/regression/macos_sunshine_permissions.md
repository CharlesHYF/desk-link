# macOS 被控权限主体回归

旧桌面绑定读取 DeskLink 自身的屏幕录制和辅助功能权限，应用即使没有访问实际 Sunshine 也会显示两项通过。部署时旧 plist 没有 Aqua 会话限制。修复由受本机令牌保护的接口查询实际 Sunshine，并让曾有正确权限的签名状态作为原权限基线。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MSP-01 | P0 | 无实际 Sunshine 时不显示已授权 | 模拟桌面绑定 | 无权限客户端；旧行为使用 DeskLink 的已授权状态 | 两项未确认且不可被控 | 旧绑定输出两项 granted；修复后的绑定测试通过 | Pass | `TestGetPermissionStatusCannotUseDeskLinkAuthorizationWithoutSunshine` |
| MSP-02 | P0 | 分开显示键鼠与录屏 | 启动模拟权限服务 | 当前 Sunshine 录屏通过、键鼠未授权 | Sunshine 键鼠项显示未授权，保持被控未就绪；独立通过的 Sunshine 能完成检查 | 绑定断言通过 | Pass | `TestGetPermissionStatusMapsSunshineResults` |
| MSP-03 | P0 | 旧版本和服务中断 | 既有授权基线 | 管理接口 HTTP 404 或本机未部署 | 显示更新提示或未确认，保留基线 | 解析及桌面基线测试通过 | Pass | 禁止读取 DeskLink 自身权限作为替代 |
| MSP-04 | P0 | 限时检查及进程复核 | 已认证且被控开关关闭 | START、发起录屏申请、状态变为 granted、RESTART | 同一代次显示需要重启，新代次复核前不允许被控；检查期间未启动远端转发 | 四阶段的能力与转发断言通过 | Pass | `TestTemporarySunshineCheckNeverOpensRemoteAdmission` |
| MSP-05 | P0 | 检查过期后的停止失败与重试 | 临时 Sunshine 检查已运行 | 超时，第一次 Stop 返回失败，第二次成功 | 第一次保留实例，第二次核实退出，显示检查已结束 | 实例保留、失效查询与重试断言通过 | Pass | `TestExpiredSunshineCheckStopsAndRetainsInstanceForRetryOnFailure` |
| MSP-06 | P0 | 实体设备授权与串流 | 维护版 Sunshine 开发包、当前 Mac Aqua 会话和控制端 | 录屏和键鼠分项授权、授予后重启、实际串流 | 系统条目身份为 Sunshine，真实首帧、键盘、鼠标与滚轮均有效 | 待实机验收 | 待填写 | 还需覆盖禁用托盘时的原生请求、切换用户、注销、取消与明确退出 |
| MSP-07 | P0 | 临时检查切换为正式被控 | 存在上次连接码会话的待撤销配对 | 先令 Sunshine 撤销失败，再恢复并复查 | 失败时关闭接入并保留记录，成功后只撤销待撤销的 UUID，正式接入沿用同一采集实例 | 按旧版/修复后重放 | Pass | `TestSunshinePromotionRevokesLeftoverTemporaryPairingsBeforeAdmission` |
| MSP-08 | P0 | 普通设备变化保留检查 | 临时 Sunshine 检查已运行 | 显示器或编码刷新信号，无被控开关变化，再切换开关 | 检查期限不变，开关开启后取消引导不会停止正式实例，关闭开关才停止 | 按旧版/修复后重放 | Pass | `TestSunshinePermissionCheckSurvivesUnrelatedHostInfoChange` |
| MSP-09 | P0 | 导出当前用户会话日志 | 同时存在旧日志及用户运行日志 | 导出，然后分别把固定日志文件和运行目录换成链接再导出 | 只导出经脱敏的当前日志，拒绝链接并记入 manifest | 按旧版/修复后重放 | Pass | `TestExportDiagnosticsUsesFixedSunshineRuntimeLog` |
| MSP-10 | P0 | 核验进程和作业已停止 | 自有进程仍运行或作业查询不可靠 | 移走程序、查询返回 I/O 错误、bootout 后仍查到作业 | 停止返回待重试错误，进程真正退出后才能成功 | 按旧版/修复后重放 | Pass | `TestMissingSunshineBinaryDoesNotProveKnownProcessExited` 和两项 LaunchAgent 用例 |
| MSP-11 | P0 | 拒绝不可信安装记录 | 已登记用户 | 记录换成链接或设置其他用户可写 | 安装拒绝变更旧服务或数据 | 按旧版/修复后重放 | Pass | `TestInstallRejectsUntrustedSunshineUserRecordBeforeMutatingService` |
| MSP-12 | P0 | macOS 不区分大小写卷识别自有程序 | 盘上文件名 Sunshine，启动时使用 sunshine | 按原 UID、程序路径、配置与代次查询存活进程 | 确认路径指向同一个磁盘文件，找到实际进程 | 本机隔离原生程序复现旧版失败和修复后通过 | Pass | `TestSunshineProcessMatchesExecutableSpellingOnCaseInsensitiveVolume` |
| MSP-13 | P0 | 旧 system 程序路径丢失 | 有旧版安装记录及系统 plist | 移除程序包后触发清理 | 报告无法核验并保留旧 plist、数据与服务 | 旧版复现删除，修复后保留 | Pass | `TestRunPreservesLegacySunshineWhenBundleWasRemoved` |
| MSP-14 | P0 | 核实旧 system 作业卸载 | 旧程序仍可定位 | bootout 返回 I/O 错误，print 分别无法确认和明确不存在 | 无法确认时保留数据。明确不存在且进程核验通过时继续 | 假命令实跑通过 | Pass | `TestRunRequiresProofAfterLegacySunshineBootoutIOError` 及确认缺失的正向用例 |
| MSP-15 | P0 | 旧用户会话缺少登记记录 | 现有用户会话 plist，安装记录缺失 | 管理员尝试升级 | 在选择新用户或替换文件前终止，保留现有 plist | 旧版复现替换，修复后保留 | Pass | `TestInstallPreservesUnregisteredSunshineAgentBeforeChoosingUser` |
| MSP-16 | P0 | 被控开关连续操作 | 权限查询或开关写入尚未完成 | 开启后关闭并延迟返回旧结果，或在关闭保存等待时手动打开引导 | 旧查询不再开启或打开引导，写入顺序保证最终关闭 | 异步顺序用例复现旧版失败和修复后通过 | Pass | `permissionGuide.test.ts` 连续操作组 |
| MSP-17 | P0 | 旧格式正向迁移 | 旧 system plist、旧应用包与旧安装记录均存在 | 用已签名的新版安装包升级 | 先核验旧作业和进程退出，再替换程序。新记录含登记用户，保留配对状态 | 隔离部署流程断言通过 | Pass | `TestInstallMigratesLegacySunshineWithTrustedOldRecordAndBundle` |

真实设备用例在隔离构建并由设备主人进行授权后执行。只读取实际系统状态，保留已有账户、证书、长期配对与其他应用。
