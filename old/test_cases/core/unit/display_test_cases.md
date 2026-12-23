# 显示器查询单元测试用例
> 被测代码：`packages/core/display/`，测试代码：同目录 `*_test.go`
> 执行命令：`cd packages/core && go test ./display -v`
> 平台说明：macOS 实机用例需要活动显示器，无显示器时 Skip；Windows 用例通过 `GOOS=windows go vet ./display/...` 与 `GOOS=windows go test -c` 验证可编译，实机运行见模块文档待实测；Linux 用例通过 `GOOS=linux go test -c` 验证可编译

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DISP-001 | P0 | 模式降序去重 | - | 乱序、含重复与宽度为 0 的模式 | 按宽、高、刷新率降序，重复与无效模式被去掉 | 与预计一致 | Pass | TestNormalizeSortsAndDeduplicatesModes |
| DISP-002 | P0 | 刷新率 0 按 60 | - | 模式与原生模式刷新率为 0 | 记为 60 并与已有的 60 Hz 模式去重 | 与预计一致 | Pass | TestNormalizeTreatsZeroRefreshAsSixty |
| DISP-003 | P0 | 浮点刷新率取整 | - | 59.94、119.88、143.5、0、0.4、-1 | 60、120、144、60、60、60 | 与预计一致 | Pass | TestRoundRefreshHz |
| DISP-004 | P0 | 缺失原生模式 | 原生模式为零值 | 多个分辨率的模式 | 取像素最大的模式，像素相同取刷新率高者 | 与预计一致 | Pass | TestNormalizePicksLargestModeWhenNativeMissing |
| DISP-005 | P1 | 保留已给原生模式 | 原生模式 2560x1440 | 另有更大分辨率的模式 | 原生模式不变 | 与预计一致 | Pass | TestNormalizeKeepsProvidedNativeMode |
| DISP-006 | P0 | 最高刷新率只看原生分辨率 | 原生 3840x2160 | 原生分辨率最高 120，1080p 有 240 | MaxRefreshHz 为 120 | 与预计一致 | Pass | TestNormalizeMaxRefreshHzOnlyConsidersNativeResolution |
| DISP-007 | P1 | 镜像显示器去重 | - | 两块 ID 相同的显示器 | 只保留第一条 | 与预计一致 | Pass | TestNormalizeKeepsOnlyFirstDisplayForSameID |
| DISP-008 | P1 | 空输入 | - | nil 与无模式的显示器 | 空切片；最高刷新率为 0 | 与预计一致 | Pass | TestNormalizeHandlesEmptyInput |
| DISP-009 | P1 | 不修改入参 | - | 含刷新率 0 的模式 | 入参的模式与原生模式保持原值 | 与预计一致 | Pass | TestNormalizeDoesNotModifyInput |
| DISP-010 | P0 | Equal 三种情况 | - | 相同、字段不同(HDR、模式)、数量不同、一边为空 | 相同为 true，其余为 false；nil 与空切片相等 | 与预计一致 | Pass | TestEqual |
| DISP-011 | P1 | Equal 顺序敏感 | - | 同样两块显示器顺序对调 | false | 与预计一致 | Pass | TestEqualRespectsOrder |
| DISP-012 | P0 | ctx 已取消 | ctx 已取消 | List | 返回 context.Canceled | 与预计一致 | Pass | TestListReturnsContextErrorWhenCanceled |
| DISP-013 | P0 | 其他系统不支持 | GOOS 不是 windows 与 darwin | List | 返回 ErrUnsupported | 在 macOS 上 Skip，Linux 仅验证可编译 | Pass | TestListReturnsUnsupportedOnOtherSystems |
| DISP-014 | P0 | 主屏排第一且按 ID 排序 | - | 三块显示器，主屏 ID 为 2 | 顺序 2、1、3 | 与预计一致 | Pass | TestSortDisplaysPutsPrimaryFirstThenByID |
| DISP-015 | P0 | macOS 实机查询 | macOS 有活动显示器 | List | 至少一块显示器，主屏第一，模式与原生分辨率非空 | 与预计一致 | Pass | TestListQueriesRealDisplaysOnDarwin，无显示器时 Skip |
| DISP-016 | P1 | macOS 文本解析 | - | 两块显示器的返回文本 | 解析出 ID、名称、主屏、HDR、模式与原生模式，59.94 取整为 60 | 与预计一致 | Pass | TestParseDisplayTextBuildsDisplays |
| DISP-017 | P1 | macOS 文本异常 | - | 模式行在前、字段不足、数值无效、未知行 | 返回 ErrQueryFailed | 与预计一致 | Pass | TestParseDisplayTextRejectsMalformedLines |
| DISP-018 | P2 | macOS 无显示器 | - | 空文本 | 空结果与 nil | 与预计一致 | Pass | TestParseDisplayTextReturnsEmptyForNoDisplays |
| DISP-019 | P1 | macOS 镜像从属显示器跳过 | 两块显示器开启镜像 | List | 只返回主镜像一块 | 本机仅一块屏无法复现 | 未验证 | 需带外接屏的真机手工核对，实现见 display_darwin.m 的 CGDisplayMirrorsDisplay 判断 |
| DISP-019 | P0 | Windows 编译与静态检查 | - | `GOOS=windows go vet`、`go test -c` | 通过，结构体大小编译期校验通过 | 与预计一致 | Pass | 实机用例见 display_windows_test.go，未在 Windows 上运行 |
