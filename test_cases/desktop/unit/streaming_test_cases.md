# 控制端画质服务单元测试用例
> 测试代码：`apps/desktop/internal/capability/`、`apps/desktop/internal/streaming/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/capability/... ./internal/streaming/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CP-001 | P0 | 主屏能力转换 | 假显示列表含副屏与主屏，假解码返回 H.264、HEVC、AV1 | GetControllerCapabilityWith | 宽高、刷新率、HDR 取主屏，解码格式原样返回 | 与预计一致 | Pass | TestGetControllerCapabilityConvertsPrimaryDisplay（`capability_test.go`） |
| CP-002 | P1 | 没有主屏标记时取第一块 | 列表里没有 IsPrimary | GetControllerCapabilityWith | 取第一块显示器 | 与预计一致 | Pass | TestGetControllerCapabilityFallsBackToFirstDisplayWithoutPrimaryFlag（`capability_test.go`） |
| CP-003 | P0 | 解码查询失败回退 H.264 | 假解码查询返回错误 | GetControllerCapabilityWith | 不报错，DecoderCodecs 为 H.264，显示能力正常 | 与预计一致 | Pass | TestGetControllerCapabilityFallsBackToH264WhenDecoderQueryFails（`capability_test.go`） |
| CP-004 | P0 | 显示查询失败返回错误 | 假显示查询返回错误 | GetControllerCapabilityWith | 返回错误且包装原错误 | 与预计一致 | Pass | TestGetControllerCapabilityReturnsErrorWhenDisplayQueryFails（`capability_test.go`） |
| CP-005 | P1 | 没有显示器返回 ErrNoDisplay | 假显示查询返回空列表 | GetControllerCapabilityWith | 返回 ErrNoDisplay | 与预计一致 | Pass | TestGetControllerCapabilityReturnsErrorWhenNoDisplay（`capability_test.go`） |
| CP-006 | P1 | macOS 真实查询 | 本机为 macOS 且能查询到显示器，否则跳过并写明原因 | GetControllerCapability | 宽高大于 0，解码格式含 H.264 | 与预计一致 | Pass | TestGetControllerCapabilityOnRealMacOS（`capability_test.go`） |
| ST-001 | P0 | 文件不存在用默认均衡 | 临时目录无 quality.json | GetDefaultPreset、GetDevice | 默认 balanced，不创建文件 | 与预计一致 | Pass | TestStoreUsesBalancedWhenFileMissing（`store_test.go`） |
| ST-002 | P0 | 文件损坏备份并继续 | quality.json 内容不是合法 JSON | GetDefaultPreset 后 SetDefaultPreset | 原文件重命名为 .corrupt，用默认值继续，之后可正常保存 | 与预计一致 | Pass | TestStoreBacksUpCorruptFileAndContinuesWithDefaults（`store_test.go`） |
| ST-003 | P1 | 默认档位跨实例保留 | 保存 hd 后重新创建存储 | GetDefaultPreset | 为 hd | 与预计一致 | Pass | TestStoreSetDefaultPresetPersistsAcrossInstances（`store_test.go`） |
| ST-004 | P0 | 非法默认档位被拒绝 | - | SetDefaultPreset(custom、ultra) | 返回 ErrUnsupportedPreset，原值不变 | 与预计一致 | Pass | TestStoreRejectsUnsupportedDefaultPreset（`store_test.go`） |
| ST-005 | P0 | 每设备独立保存 | 保存两台设备的设置 | 重新创建存储后读取三台设备 | 各自设置互不影响，未保存设备用默认档位 | 与预计一致 | Pass | TestStoreSavesEachDeviceIndependently（`store_test.go`） |
| ST-008 | P0 | 只记显示器不改档位 | 设备没有保存档位 | SetDeviceDisplay 后 SetDefaultPreset(smooth) | 设备档位随默认变为 smooth，显示器保留；已保存 hd 的设备改显示器后仍为 hd | 与预计一致 | Pass | TestStoreSetDeviceDisplayKeepsFollowingDefaultPreset（`store_test.go`） |
| ST-006 | P0 | 原子写入 | 连续保存两次 | 读取目录与文件内容 | 目录里只有 quality.json，没有临时文件，内容含 version 1 | 与预计一致 | Pass | TestStoreWritesAtomicallyWithoutLeavingTemporaryFiles（`store_test.go`） |
| ST-007 | P2 | 文件里默认档位非法时修正 | 文件 defaultPreset 为 weird | GetDefaultPreset | 为 balanced | 与预计一致 | Pass | TestStoreFixesInvalidDefaultPresetInFile（`store_test.go`） |
| SV-001 | P0 | 响应 JSON 字段与契约一致 | 假被控端、假控制端能力 | GetQualityOptions 后序列化 | 顶层与嵌套对象包含约定的全部 camelCase 字段，值正确 | 与预计一致 | Pass | TestGetQualityOptionsReturnsContractJSON（`service_test.go`） |
| SV-002 | P0 | 防窥追加虚拟显示器 | Windows 被控端，isPrivacyMode 为 true | GetQualityOptions | isVirtualDisplay 为 true，selectedDisplayId 为 virtual-privacy，displays 末尾为虚拟显示器 | 与预计一致 | Pass | TestGetQualityOptionsAppendsVirtualDisplayInPrivacyMode（`service_test.go`） |
| SV-003 | P0 | 中继链路使用流畅档 | 假链路为 RELAY | GetQualityOptions | isRelay 为 true，档位 smooth，码率不超过 10 | 与预计一致 | Pass | TestGetQualityOptionsMarksRelayLink（`service_test.go`） |
| SV-004 | P0 | 被控端变化推送事件 | 已订阅，假流推送新快照 | 等待事件 | 发出 quality:options，payload 为重算后的 QualityOptionsResponse | 与预计一致 | Pass | TestGetQualityOptionsEmitsEventWhenHostChanges（`service_test.go`） |
| SV-005 | P0 | 同一设备只订阅一次 | 连续调用三次 GetQualityOptions | 统计 WatchPeerHostInfo 调用 | 只调用 1 次 | 与预计一致 | Pass | TestGetQualityOptionsSubscribesOnlyOncePerDevice（`service_test.go`） |
| SV-006 | P1 | 停止订阅后可重新订阅 | 已订阅 | StopWatchingHostInfo 后再 GetQualityOptions | 订阅共 2 次，未订阅设备停止不报错 | 与预计一致 | Pass | TestStopWatchingHostInfoAllowsResubscribe（`service_test.go`） |
| SV-007 | P0 | 保存自定义选择返回重算结果 | 假被控端支持 1080p 120 fps | SaveQualitySelection(custom) | 返回的 selection 为请求值，帧率含 120 且可选，推荐码率大于 0，已写入存储，再次读取仍为 custom | 与预计一致 | Pass | TestSaveQualitySelectionReturnsRecomputedResult（`service_test.go`） |
| SV-008 | P0 | 保存未知档位被拒绝 | - | SaveQualitySelection(ultra) | 返回 ErrUnsupportedPreset | 与预计一致 | Pass | TestSaveQualitySelectionRejectsUnknownPreset（`service_test.go`） |
| SV-009 | P1 | 保存预设档位 | - | SaveQualitySelection(hd) | selection 为 hd，宽度 3840 | 与预计一致 | Pass | TestSaveQualitySelectionKeepsPresetSelection（`service_test.go`） |
| SV-010 | P0 | 默认档位只接受三档 | - | SetDefaultPreset(smooth、custom、ultra、空) | smooth 成功；其余返回错误消息 不支持的档位，原值不变 | 与预计一致 | Pass | TestDefaultPresetAcceptsOnlyThreePresets（`service_test.go`） |
| SV-011 | P1 | 新设备使用默认档位 | 默认档位设为 hd | GetQualityOptions | selection 为 hd | 与预计一致 | Pass | TestNewDeviceUsesDefaultPreset（`service_test.go`） |
| SV-012 | P0 | 有会话时切换显示器调用接口 | 登记了活动会话 | SwitchDisplay(display-2) | 调用 SwitchPeerDisplay 一次，参数正确，selectedDisplayId 为 display-2，已保存 | 与预计一致 | Pass | TestSwitchDisplayCallsPeerWhenSessionActive（`service_test.go`） |
| SV-013 | P0 | 无会话时只记住显示器 | 没有活动会话 | SwitchDisplay 后再 GetQualityOptions | 不调用 SwitchPeerDisplay，下次读取仍选中 display-2 | 与预计一致 | Pass | TestSwitchDisplayOnlyRemembersWithoutSession（`service_test.go`） |
| SV-014 | P1 | 切换显示器接口失败 | 有会话，SwitchPeerDisplay 返回错误 | SwitchDisplay | 返回错误 | 与预计一致 | Pass | TestSwitchDisplayReturnsPeerError（`service_test.go`） |
| SV-019 | P0 | 只切换显示器不固化默认档位 | 设备没有单独保存档位 | SwitchDisplay(display-2) 后 SetDefaultPreset(hd) 再 GetQualityOptions | selection.preset 为 hd，selectedDisplayId 为 display-2 | 与预计一致 | Pass | TestSwitchDisplayKeepsFollowingDefaultPreset（`service_test.go`） |
| SV-020 | P0 | 会话中切换显示器同步会话并按新屏重新串流 | 会话在 4K 屏使用高清档 | SwitchDisplay(display-2 为 1080p) | 会话 DisplayID 为 display-2，Restream 一次且宽度 1920，会话选择同步更新 | 与预计一致 | Pass | TestSwitchDisplayUpdatesSessionDisplayAndRestreamsOnNewScreen（`service_test.go`） |
| SV-021 | P0 | 切换显示器后恢复原档位按新屏计算 | 会话已降档，原档位高清 | SwitchDisplay 到 1080p 屏后 RestorePreset | 最后一次 Restream 为 hd 且宽度 1920 | 与预计一致 | Pass | TestRestorePresetAfterSwitchDisplayUsesNewDisplay（`service_test.go`） |
| SV-022 | P0 | 会话中拒绝切换到虚拟显示器 | 有活动会话 | SwitchDisplay(virtual-privacy) | 返回 ErrPrivacyDisplayInSession，不调用 SwitchPeerDisplay，不重新串流，会话与存储的显示器不变 | 与预计一致 | Pass | TestSwitchDisplayRejectsVirtualDisplayWhenSessionActive（`service_test.go`） |
| SV-023 | P1 | 无会话时记住虚拟显示器 | 没有活动会话 | SwitchDisplay(virtual-privacy) | 不调用 SwitchPeerDisplay，存储记住 virtual-privacy | 与预计一致 | Pass | TestSwitchDisplayRemembersVirtualDisplayWithoutSession（`service_test.go`） |
| SV-015 | P0 | 错误使用中文消息 | 对端离线详情；本机服务不可达 | GetQualityOptions | 消息分别为 对方设备不在线、无法连接本机 DeskLink 服务，不 panic | 与预计一致 | Pass | TestErrorsUseChineseMessages（`service_test.go`） |
| SV-016 | P1 | 设备编号为空 | - | GetQualityOptions(空) | 返回 ErrDeviceIDRequired | 与预计一致 | Pass | TestGetQualityOptionsRejectsEmptyDeviceID（`service_test.go`） |
| SV-017 | P1 | 本机显示能力读取失败 | 假能力返回错误 | GetQualityOptions | 返回含 读取本机显示能力失败 的错误 | 与预计一致 | Pass | TestGetQualityOptionsFailsWhenCapabilityUnavailable（`service_test.go`） |
| SV-018 | P2 | 没有中继监视时恢复档位 | Service 未配置 Relay | RestorePreset | 返回 ErrNoActiveSession | 与预计一致 | Pass | TestRestorePresetWithoutRelayMonitorReturnsNoSession（`service_test.go`） |
| RL-001 | P0 | 发起时为中继用流畅档 | 假链路 RELAY | ResolveForConnect(hd) | isRelay 为 true，档位 smooth，码率不超过 10 | 与预计一致 | Pass | TestResolveForConnectUsesSmoothPresetWhenRelay（`relay_test.go`） |
| RL-002 | P1 | 发起时直连保持请求档位 | 假链路 DIRECT | ResolveForConnect(hd) | 档位 hd | 与预计一致 | Pass | TestResolveForConnectKeepsRequestedPresetWhenDirect（`relay_test.go`） |
| RL-003 | P1 | 链路读取失败按直连 | ListPeerLinks 返回错误 | ResolveForConnect | 不报错，isRelay 为 false | 与预计一致 | Pass | TestResolveForConnectTreatsLinkFailureAsDirect（`relay_test.go`） |
| RL-004 | P0 | 直连变中继触发一次降档 | 假时钟，初始直连、高清档 | 一次直连 tick，改为 RELAY 后多次 tick | Restream 只调用 1 次且为流畅档、码率不超过 10；发出一次 quality:relay-downgraded，payload 含 deviceId、previousPreset hd、固定文案 | 与预计一致 | Pass | TestWatchRestreamsOnceAndEmitsEventWhenDirectBecomesRelay（`relay_test.go`） |
| RL-005 | P0 | 中继变直连只通知不升档 | 初始中继，原档位 hd | 链路改为 DIRECT 后 tick | 不调用 Restream；发出 quality:direct-restored，previousPreset 为 hd；只发一次 | 与预计一致 | Pass | TestWatchEmitsDirectRestoredWithoutRestream（`relay_test.go`） |
| RL-006 | P1 | 原档位本就是流畅时不发恢复事件 | 初始中继，原档位 smooth | 链路改为 DIRECT 后 tick | 不发任何事件 | 与预计一致 | Pass | TestWatchDoesNotEmitDirectRestoredWhenRequestedPresetWasSmooth（`relay_test.go`） |
| RL-007 | P1 | 降档重新串流失败后重试 | Restream 先失败后成功 | 链路 RELAY，连续 tick | 失败期间不发事件，成功后发出事件 | 与预计一致 | Pass | TestWatchRetriesDowngradeAfterRestreamFailure（`relay_test.go`） |
| RL-008 | P1 | 链路读取失败时跳过 | ListPeerLinks 返回错误 | 连续 tick | 不 Restream、不发事件 | 与预计一致 | Pass | TestWatchSkipsTickWhenLinkQueryFails（`relay_test.go`） |
| RL-009 | P1 | ctx 取消后删除会话登记 | 正在监视 | 取消 ctx | Watch 返回，会话登记已删除 | 与预计一致 | Pass | TestWatchRemovesSessionWhenCanceled（`relay_test.go`） |
| RL-010 | P0 | 中继时恢复原档位报错 | 已降档，链路仍为 RELAY | RestorePreset | 错误消息为 当前仍为中继连接，不再 Restream | 与预计一致 | Pass | TestRestorePresetFailsWhileStillRelay（`relay_test.go`） |
| RL-011 | P0 | 直连时以原档位恢复 | 已降档，链路改为 DIRECT | RestorePreset | 以 hd 档 Restream，降档标记清除；再次恢复返回 ErrNothingToRestore | 与预计一致 | Pass | TestRestorePresetRestreamsWithOriginalPresetWhenDirect（`relay_test.go`） |
| RL-012 | P1 | 没有会话时恢复 | 没有登记会话 | RestorePreset | 返回 ErrNoActiveSession；设备编号为空返回 ErrDeviceIDRequired | 与预计一致 | Pass | TestRestorePresetFailsWithoutSession（`relay_test.go`） |
| SV-024 | P0 | 连接画质计划保留自定义选择 | 已保存自定义档位（1920x1080、120 帧、22 Mbps、HEVC） | BuildConnectQuality | Requested 为保存的自定义选择，Selection 档位为 custom，IsRelay 为 false | 与预计一致 | Pass | TestBuildConnectQualityReturnsSavedCustomSelection（`service_test.go`） |
| SV-025 | P0 | 中继链路连接画质降为流畅 | 假链路 RELAY，已保存高清档 | BuildConnectQuality | IsRelay 为 true，Selection.Preset 为 smooth，Requested 保留 hd | 与预计一致 | Pass | TestBuildConnectQualityUsesRelaySmoothAndKeepsRequested（`service_test.go`） |
| SV-026 | P1 | 连接画质计划的显示器取值与边界 | 内存无状态且已保存 display-2；内存状态为 display-1 加防窥；链路读取失败；设备编号为空；被控端读取失败 | BuildConnectQuality | 内存无状态时取已保存显示器，有状态时优先内存并带防窥；链路失败按直连；不创建内存设备状态；空编号返回 ErrDeviceIDRequired；被控端失败返回错误 | 与预计一致 | Pass | TestBuildConnectQualityReadsDisplayFromMemoryThenStore、TestBuildConnectQualityDoesNotChangeDeviceState、TestBuildConnectQualityFallsBackToDirectWhenLinkUnavailable、TestBuildConnectQualityRejectsEmptyDeviceID、TestBuildConnectQualityReturnsHostError（`service_test.go`） |
| SV-027 | P0 | WatchSession 期间可切换显示器，结束后登记删除 | 假 PeerClient，WatchSession 运行中 | SwitchDisplay(display-2)，取消 ctx 后再 SwitchDisplay | 运行中调用 SwitchPeerDisplay 一次；ctx 取消后 WatchSession 返回，sessions.Get 未找到，再次切换不调用 SwitchPeerDisplay | 与预计一致 | Pass | TestWatchSessionEnablesSwitchDisplayAndRemovesAfterCancel（`service_test.go`） |
| SV-028 | P1 | 没有中继监视时仍登记会话 | Service 未配置 Relay，计划含显示器、防窥与流畅档 | WatchSession | 会话登记含计划的显示器、防窥与选择；取消 ctx 后登记删除 | 与预计一致 | Pass | TestWatchSessionWithoutRelayMonitorStillRegistersSession（`service_test.go`） |
| SV-029 | P0 | 中继发起的会话可恢复档位 | 计划为中继发起，选择流畅、原档位高清，链路 RELAY | WatchSession 后 RestorePreset | 会话标记为已降档且保留原选择；RestorePreset 能找到会话并返回 ErrStillRelay，不再返回 ErrNoActiveSession | 与预计一致 | Pass | TestWatchSessionMarksRelayDowngradeSoRestorePresetWorks（`service_test.go`） |
| SV-030 | P0 | 虚拟显示器编号不进入连接画质计划 | 无会话时 SwitchDisplay(virtual-privacy) 或已保存 virtual-privacy | BuildConnectQuality | DisplayID 为空、IsPrivacyMode 为 true | 与预计一致 | Pass | TestBuildConnectQualityConvertsVirtualDisplayToPrivacyMode、TestBuildConnectQualityConvertsSavedVirtualDisplayToPrivacyMode（`service_test.go`） |
| SV-031 | P0 | 会话中保存档位立即按新档位重新串流 | 会话登记为 balanced，链路直连 | SaveQualitySelection(smooth) | Restream 调用 1 次且 Preset 为 smooth；响应与会话登记的 Selection.Preset 均为 smooth；降档标记清除；quality.json 已保存 smooth | 与预计一致 | Pass | TestSaveQualitySelectionDuringSessionRestreams（`service_test.go`） |
| SV-032 | P1 | 会话中保存的档位与当前结果相同时不重新串流 | 会话登记的选择等于 smooth 的计算结果，链路直连 | SaveQualitySelection(smooth) | 不调用 Restream | 与预计一致 | Pass | TestSaveQualitySelectionDuringSessionSkipsRestreamWhenUnchanged（`service_test.go`） |
| SV-033 | P0 | 会话中读取选项返回会话实际档位 | 会话登记为 balanced，quality.json 直接写入 hd | GetQualityOptions，再删除会话登记后重新读取 | 会话中 Selection.Preset 为 balanced，会话结束后回到已保存的 hd | 与预计一致 | Pass | TestGetQualityOptionsReturnsSessionSelectionInsteadOfSaved（`service_test.go`） |
| SV-034 | P0 | 降档会话恢复直连后读取选项仍为流畅 | 会话登记为降档后的 smooth（IsDowngraded、PreviousSelection 为 hd），链路直连，quality.json 为 hd | GetQualityOptions | isRelay 为 false，Selection.Preset 为 smooth | 与预计一致 | Pass | TestGetQualityOptionsReturnsDowngradedSessionSelectionAfterDirectRestored（`service_test.go`） |
| SV-035 | P0 | 中继期间保存档位只更新恢复目标 | 链路 RELAY，会话已降档为 smooth | SaveQualitySelection(hd)，再把链路改为 DIRECT 后 RestorePreset | 保存时不调用 Restream，PreviousSelection.Preset 为 hd 且 IsDowngraded 为 true，会话 Selection 仍为 smooth；恢复时以 hd 重新串流 1 次 | 与预计一致 | Pass | TestSaveQualitySelectionDuringRelayUpdatesRestoreTarget（`service_test.go`） |
| SV-036 | P1 | 中继期间保存流畅档清除降档标记 | 链路 RELAY，会话已降档为 smooth，原档位 hd | SaveQualitySelection(smooth) | 不调用 Restream，IsDowngraded 为 false，PreviousSelection.Preset 为 smooth | 与预计一致 | Pass | TestSaveQualitySelectionDuringRelayWithSmoothClearsDowngrade（`service_test.go`） |
| SV-037 | P0 | 重新串流失败时返回错误且下次连接生效 | 会话登记为 balanced，Restream 返回错误 | SaveQualitySelection(smooth) | 返回含 按新档位重新串流失败 的错误且包含原错误；会话登记 Selection 不变；quality.json 已保存 smooth | 与预计一致 | Pass | TestSaveQualitySelectionReturnsErrorWhenRestreamFails（`service_test.go`） |
| SV-038 | P0 | 没有会话时保存不重新串流 | 没有登记会话 | SaveQualitySelection(smooth) | 响应 Selection.Preset 为 smooth，不创建会话登记，行为与修改前一致 | 与预计一致 | Pass | TestSaveQualitySelectionWithoutSessionDoesNotRestream（`service_test.go`） |
| SV-039 | P1 | 登记里没有会话对象时只保存 | 登记了会话状态但 Session 为空 | SaveQualitySelection(smooth) | 不报错，会话登记的 Selection 不变 | 与预计一致 | Pass | TestSaveQualitySelectionWithNilSessionOnlySaves（`service_test.go`） |
| SV-040 | P0 | 保存的显示器不存在时连接计划使用回退编号 | 被控端只有 display-1（ActiveDisplayId）与 display-2，quality.json 保存 display-9 | BuildConnectQuality | plan.DisplayID 为 display-1；quality.json 里保存的显示器仍为 display-9 | 与预计一致 | Pass | TestBuildConnectQualityFallsBackWhenSavedDisplayMissing（`service_test.go`） |
| SV-041 | P0 | 内存状态里的显示器不存在时连接计划使用回退编号 | 内存状态里的显示器为 display-9 | BuildConnectQuality | plan.DisplayID 为 display-1 | 与预计一致 | Pass | TestBuildConnectQualityFallsBackWhenMemoryDisplayMissing（`service_test.go`） |
| SV-042 | P0 | 连接显示器编号的取值 | 请求为空、请求存在、请求不存在 | BuildConnectDisplayID | 请求为空返回空，请求存在返回原值，请求不存在返回 options.Display 的编号 | 与预计一致 | Pass | TestBuildConnectDisplayID（`service_test.go`） |
