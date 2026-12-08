# 画质可选项计算单元测试用例
> 测试代码：`apps/desktop/internal/quality/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test ./internal/quality/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| QL-001 | P0 | PRD 3.6 示例表三行 | 4K144 被控端加 1440p120 控制端（编码器 4K 最高 120 fps）；1440p60 加 1080p60；1080p60 | Compute | 高清、均衡、流畅依次为 4K 120 fps 113 Mbps、1440p 60 fps 40、1080p 60 fps 20；40、20、10；20、12、10 | 与预计一致 | Pass | TestPresetsMatchPRDExampleTable（`preset_test.go`） |
| QL-002 | P1 | 预设名称带具体数值 | 1440p120 被控端 | Compute | 名称为"高清 · 2560×1440 · 120 fps · 57 Mbps"等 | 与预计一致 | Pass | TestPresetLabels（`preset_test.go`） |
| QL-003 | P1 | 均衡与高清同分辨率时码率按 0.5 取整 | 1080p30 被控端 | Compute | 高清 10 Mbps，均衡 6 Mbps | 与预计一致 | Pass | TestPresetBalancedSameResolutionRoundsToHalfStep（`preset_test.go`） |
| QL-004 | P2 | 原生高度低于 720 | 1024×600 被控端 | Compute | 三档都取原生分辨率，不超过原生 | 与预计一致 | Pass | TestPresetSmoothFallsBackToLowestWhenNativeBelow720（`preset_test.go`） |
| QL-005 | P0 | 档位名生效选择 | 任意能力 | Preset 为 hd、balanced、smooth、空 | 取对应预设数值，编码自动，HDR 关，无调整说明；空按均衡 | 与预计一致 | Pass | TestPresetSelectionsUseAutoCodecAndNoHDR（`preset_test.go`） |
| QL-006 | P0 | 被控端 60 Hz 帧率置灰（验收 17b） | 被控端 60 Hz，控制端 120 Hz | Compute | 90、120、144 置灰，原因"被控端显示器最高 60 Hz" | 与预计一致 | Pass | TestFrameRateDisabledByHostRefresh（`resolution_test.go`） |
| QL-007 | P1 | 帧率原因顺序与 30 fps 始终可选 | 编码器与两端刷新率各不相同；刷新率为 0 | Compute | 依次取显示器、本机、编码器原因；30 fps 不置灰 | 与预计一致 | Pass | TestFrameRateReasonOrder、TestFrameRateAlwaysAllowsThirty（`resolution_test.go`） |
| QL-008 | P0 | 非 16:9 原生分辨率候选 | 2880×1800、3440×1440、4K、720p | Compute | 宽度按宽高比换算并向下取偶数，如 2304×1440、2580×1080，按像素数降序 | 与预计一致 | Pass | TestResolutionCandidatesKeepAspectRatioWithEvenWidth（`resolution_test.go`） |
| QL-009 | P0 | 编码器最高分辨率置灰 | 编码器最高 2560×1440，被控端 4K | Compute | 4K 置灰，原因"被控端编码器最高 2560×1440"，高清取 1440p | 与预计一致 | Pass | TestResolutionDisabledByEncoderMaximum（`resolution_test.go`） |
| QL-010 | P1 | 编码器最高帧率按最小覆盖 limit | 多条 limit 乱序 | getEncodeMaxFPS | 取像素数不小于该分辨率的最小 limit；超过全部为 0 | 与预计一致 | Pass | TestEncoderMaxFPSUsesSmallestCoveringLimit（`resolution_test.go`） |
| QL-011 | P0 | 非防窥不超过原生（验收 17c） | 被控端 1440p，控制端 4K | Compute | 所有候选不超过 2560×1440，IsVirtualDisplay 为 false | 与预计一致 | Pass | TestComputeNeverExceedsNativeWithoutPrivacy（`quality_test.go`） |
| QL-012 | P0 | Windows 防窥虚拟显示器 | Windows 被控端，防窥开启 | 控制端 4K；控制端 5K 加编码器最高 4K | IsVirtualDisplay 为 true，上限为 min(控制端原生, 编码器最高)，HDR 置灰 | 与预计一致 | Pass | TestComputeWindowsPrivacyUsesVirtualDisplay（`quality_test.go`） |
| QL-013 | P0 | macOS 防窥不放开 | macOS 被控端，防窥开启 | Compute | IsVirtualDisplay 为 false，上限为被控端原生 | 与预计一致 | Pass | TestComputeMacOSPrivacyDoesNotUseVirtualDisplay（`quality_test.go`） |
| QL-014 | P0 | 中继强制流畅档 | IsRelay 为 true | 三档、自定义高参数、空选择 | 生效选择为流畅档数值，编码自动，HDR 关，码率不超过 10 Mbps | 与预计一致 | Pass | TestComputeRelayForcesSmoothPreset（`quality_test.go`） |
| QL-015 | P1 | 中继码率上限 | 1080p60 被控端 | IsRelay | 码率为 10 Mbps | 与预计一致 | Pass | TestComputeRelayCapsBitrateAtTen（`quality_test.go`） |
| QL-016 | P0 | 所选显示器不存在 | 两块显示器 | DisplayID 不存在 | 依次回退 ActiveDisplayId、主屏、第一块，提示"所选显示器已断开，已切换到 {名称}"；DisplayID 为空不提示 | 与预计一致 | Pass | TestComputeFallsBackWhenDisplayMissing 等（`quality_test.go`） |
| QL-017 | P0 | 无显示器 | Host 为 nil 或 displays 为空 | Compute | 返回 ErrNoDisplay | 与预计一致 | Pass | TestComputeReturnsErrNoDisplay（`quality_test.go`） |
| QL-018 | P1 | 能力缺失降级 | 无编码器信息，刷新率与原生模式缺失 | Compute | 按 4K60、仅 H.264、60 Hz、1080p 处理，不报错 | 与预计一致 | Pass | TestComputeFallsBackWhenCapabilityMissing、TestComputeFallsBackWhenNativeModeMissing（`quality_test.go`） |
| QL-019 | P0 | 编码格式置灰 | 被控端不支持 AV1，控制端不支持 HEVC 解码 | Compute | AV1 原因"被控端不支持 AV1 编码"，HEVC 原因"本机不支持 HEVC 硬件解码"，自动可选；被控端原因优先 | 与预计一致 | Pass | TestCodecDisabledReasons、TestCodecHostReasonWinsOverControllerReason（`selection_test.go`） |
| QL-020 | P0 | HDR 三种置灰原因 | 显示器未开 HDR、编码器无 10 位、控制端不支持，及全满足 | Compute | 原因依次为"被控端显示器未开启 HDR"、"被控端编码器不支持 10 位"、"本机显示器不支持 HDR"，全满足可选，多项不满足取第一个 | 与预计一致 | Pass | TestHDRChoiceReasons（`selection_test.go`） |
| QL-021 | P0 | 自定义选择全部可选 | 能力充足 | custom 合法值 | 不调整，码率按 0.5 取整 | 与预计一致 | Pass | TestCustomSelectionKeepsValidValues（`selection_test.go`） |
| QL-022 | P0 | 自定义逐项降级 | 能力不足 | 超出的分辨率、帧率、AV1、HDR、200 Mbps | 分别降到可选值，Adjustments 为"{项} 已调整为 {值}：{原因}"，码率为 150 | 与预计一致 | Pass | TestCustomSelectionDegradesUnsupportedValues（`selection_test.go`） |
| QL-023 | P1 | 自定义分辨率降级边界 | 非候选或超过原生的分辨率 | custom | 取不超过原值的最高可选，没有则取最低可选，原因分别为"被控端显示器最高 ..."与"不是可选分辨率" | 与预计一致 | Pass | TestCustomSelectionDegradesUnknownResolutionToHighestNotExceeding、TestCustomSelectionPicksLowestWhenAllCandidatesExceed（`selection_test.go`） |
| QL-024 | P1 | 自定义未填项与虚拟显示器 | custom 全部为零值；防窥超过控制端原生 | Compute | 未填取均衡与推荐值且无调整说明；虚拟显示器原因为"本机显示器最高 ..." | 与预计一致 | Pass | TestCustomSelectionFillsUnsetFieldsWithoutAdjustments、TestCustomSelectionDegradesVirtualDisplayResolutionToControllerNative（`selection_test.go`） |
| QL-025 | P0 | 码率公式锚点与端点 | 无 | 360p 到 4K、4K120、4K144、低于 360p、高于 4K、240 fps | 与 moonlight-qt 公式一致，结果限制在 1 到 150 | 与预计一致 | Pass | TestSuggestBitrateAnchors、TestSuggestBitrateClampsEndpoints、TestSuggestBitrateInterpolatesBetweenAnchors（`bitrate_test.go`） |
| QL-026 | P0 | 码率偏高判定 | 推荐 20 Mbps | 码率 40、40.5、20 | 仅 40.5 为偏高 | 与预计一致 | Pass | TestBitrateHighJudgedAgainstDoubleRecommended（`bitrate_test.go`） |
| QL-027 | P0 | Moonlight 参数顺序与 Kbps | 无 | 57.5 Mbps HEVC HDR；20 Mbps auto；编码为空 | 参数顺序固定，码率为 Mbps×1000，编码为空按 auto | 与预计一致 | Pass | TestBuildMoonlightArgs（`selection_test.go`） |
