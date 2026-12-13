# 画质可选项计算（desktop / quality）
> 模块职责：按被控端显示器与编码器、控制端显示与解码能力，计算画质各项可选项、三档预设与生效选择，并生成 Moonlight 参数
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：读取 `desklink.v1.HostInfo`（见 `docs/modules/proto/host-info.md`），结果供界面与 `moonlight` 包使用
> 需求来源：docs/prd.md 3.6 可选项的计算、预设档位、默认码率公式、中继自动降档（3.10 防窥已推迟到后续版本，防窥分支保留但 1.0 界面不触发）

## 当前状态
Go 包 `apps/desktop/internal/quality` 已实现，纯计算、无 IO、无全局状态，是画质可选项的唯一计算来源，前端不再自行计算。`Compute` 由 `internal/streaming` 的 `Resolver` 调用，Wails 服务、界面连接与命令行 `desklink-connect` 共用。

## 目录结构
```text
apps/desktop/internal/quality/quality.go      类型、常量、Compute、显示器选择与串流源
apps/desktop/internal/quality/resolution.go   编码器能力、分辨率与帧率候选
apps/desktop/internal/quality/bitrate.go      SuggestBitrate、码率取整与文案
apps/desktop/internal/quality/preset.go       高清、均衡、流畅三档预设
apps/desktop/internal/quality/selection.go    编码格式与 HDR、生效选择降级、BuildMoonlightArgs
```

## 计算流程
```ascii
+-----------+     +-----------+     +-----------+     +-----------+
| 选显示器  | --> | 候选与置灰| --> | 三档预设  | --> | 生效选择  |
+-----------+     +-----------+     +-----------+     +-----------+
                                                            |
                                                            | IsRelay
                                                            v
                                                      +-----------+
                                                      | 强制流畅档|
                                                      +-----------+
```

## Compute
### 功能描述
`Compute(input Input) (Options, error)` 按一次连接的实际能力现算全部可选项，做不到的项也返回但置灰并写明原因。

### 入参要求
| 字段 | 说明 |
| --- | --- |
| Host | 被控端 `HostInfo`，为 nil 或没有显示器返回 `ErrNoDisplay` |
| DisplayID | 要串流的显示器编号，为空时取 `Host.ActiveDisplayId`，再取主屏、第一块 |
| Controller | 控制端原生分辨率、刷新率、是否支持 HDR、硬件解码格式 |
| IsPrivacyMode | 是否开启防窥 |
| IsRelay | 链路是否为中继 |
| Selection | 用户请求的选择，`Preset` 为档位名或 `custom` |

### 返回
`Options` 含所选显示器 `Display`、是否虚拟显示器 `IsVirtualDisplay`、分辨率 `Resolutions`、帧率 `FrameRates`（针对生效分辨率）、编码格式 `Codecs`、`HDR`、三档预设 `Presets`、生效选择 `Selection`、推荐码率 `RecommendedMbps`、码率偏高标记 `IsBitrateHigh`、调整说明 `Adjustments`、`IsRelay`。每个 `Choice` 含 `Value`、`Label`、`IsDisabled`、`Reason`。

### 计算规则
1. 显示器：按 DisplayID 查找；找不到依次取 `ActiveDisplayId`、主屏、第一块，DisplayID 非空时追加"所选显示器已断开，已切换到 {名称}"。
2. 编码器：limits 为空按 3840×2160 最高 60 fps；编码最高分辨率取像素数最大的 limit；某分辨率下的最高帧率取像素数不小于它的 limit 中像素数最小那条，超过全部 limit 视为 0。codecs 为空按仅 H.264、无 10 位。
3. 虚拟显示器：仅 `IsPrivacyMode` 且 `Host.Os` 为 WINDOWS 时成立，源分辨率取控制端原生分辨率，刷新率取控制端刷新率，HDR 置灰（原因"防窥虚拟显示器不支持 HDR"）；macOS 防窥路线未定，按物理显示器计算。
4. 分辨率：候选为源原生，加高度 2160、1440、1080、720 中低于原生高度的项，宽度按宽高比换算后向下取偶数，按像素数降序去重；超过编码器最高分辨率的置灰，原因"被控端编码器最高 {宽×高}"。
5. 帧率：30、60、90、120、144 针对生效分辨率计算，上限为 min(显示器最高刷新率, 控制端刷新率, 编码器在该分辨率下最高帧率)；原因顺序"被控端显示器最高 {n} Hz"、"本机显示器最高 {n} Hz"、"被控端编码器在 {宽×高} 下最高 {n} fps"；30 fps 始终可选。虚拟显示器不检查被控端显示器刷新率。
6. 编码格式：自动始终可选；H.264、HEVC、AV1 原因顺序"被控端不支持 {格式} 编码"、"本机不支持 {格式} 硬件解码"。
7. HDR：显示器已开启 HDR、编码器有支持 10 位的 HEVC 或 AV1、控制端支持 HDR 三者同时满足才可选，原因顺序"被控端显示器未开启 HDR"、"被控端编码器不支持 10 位"、"本机显示器不支持 HDR"。
8. 码率：moonlight-qt 公式，分辨率系数按像素数在 360p=1、480p=2、720p=5、1080p=10、1440p=20、4K=40 之间线性插值，两端取端点；帧率系数 fps 不超过 60 时为 fps÷30，否则 √(fps÷60)×60÷30；乘积四舍五入后限制在 1 到 150。码率大于推荐值 2 倍时 `IsBitrateHigh` 为 true。
9. 预设：高清为最高可选分辨率加该分辨率下最高可选帧率；均衡为比高清低一级且高度不低于 1080 的候选，高清高度不高于 1080 时保持高清分辨率，帧率 min(60, 可选最高)；流畅为比均衡低一级且高度不高于 1080 的候选，没有时取 720p，帧率 min(60, 可选最高)。均衡与高清同分辨率时码率为公式值×0.6 后按 0.5 取整。名称形如"高清 · 2560×1440 · 120 fps · 57 Mbps"。
10. 生效选择：`Preset` 为 hd、balanced、smooth 时取对应预设数值，编码自动，HDR 关；为空或未知档位按 balanced。custom 时逐项校验，不可选的降到最接近可选值（分辨率取不超过原值的最高可选，没有则取最低可选；帧率取不超过原值的最高可选，没有则 30；编码改为自动；HDR 关；码率限制在 1 到 150 并按 0.5 取整），每项追加"{项} 已调整为 {值}：{原因}"。
11. 中继：`IsRelay` 为 true 时无论 Selection 为何都强制流畅档，码率取 min(流畅档码率, 10)，不追加调整说明。

### 异常
| 条件 | 行为 |
| --- | --- |
| Host 为 nil 或 displays 为空 | 返回 `ErrNoDisplay` |
| 控制端或显示器刷新率为 0 | 按 60 Hz 处理，不报错 |
| 显示器缺少原生模式 | 取最大显示模式，仍缺失按 1920×1080 |
| 虚拟显示器时控制端原生分辨率为 0 | 用被控端显示器的原生分辨率 |
| custom 的分辨率、帧率、码率未填 | 取均衡档的分辨率与帧率、推荐码率，不追加调整说明 |
| 控制端解码格式为空 | 只认 H.264 |

## SuggestBitrate
`SuggestBitrate(resolution Resolution, fps uint32) float64` 返回推荐码率（Mbps），结果为 1 到 150 的整数，规则见上文第 8 条。

## BuildMoonlightArgs
`BuildMoonlightArgs(selection Selection) []string` 返回 `--resolution WxH --fps N --bitrate <Kbps> --video-codec <auto|H.264|HEVC|AV1> --hdr|--no-hdr --packet-size 1024`，Kbps 为 Mbps×1000 取整；编码为空按 auto。

`--packet-size` 固定为 1024 字节：Moonlight 连接 `[::1]` 时按本地网络使用 1392 字节分包，加上 RTP 头、加密前缀与 UDP/IP 头后超过 tailnet MTU 1280，被控端 netstack 会把每个视频包拆成两个 IP 分片，任一分片丢失整包作废。1024 是 Moonlight 允许的最小值，也是 Moonlight 判定远程网络时自己使用的值，加上最多 96 字节开销不超过 1280。

## 设计取舍
- 分辨率系数表的 480p 用 moonlight-qt 的 854×480 像素数。
- 预设码率保持公式值，不受中继上限影响；只有生效选择在中继时取 min(流畅档码率, 10)。
- 中继不追加调整说明，由 `Options.IsRelay` 让界面显示"已切换到中继，画质降为流畅"。
- 码率只在超出 1 到 150 时追加调整说明，按 0.5 取整的差异不提示。
- 编码器某分辨率下的最高帧率按像素数匹配 limit，不比较宽高比。
- 防窥虚拟显示器的 HDR 一律置灰，原因文案为本包新增，PRD 未规定。
- 控制端解码格式为空时只认 H.264，与被控端 codecs 为空的处理一致，避免未上报时误认为全部支持。
- 编码格式选择 H.264 时仍允许同时开启 HDR，本包不校验两者组合。
- 流畅档没有更低候选时取 720p，但 720p 超过源原生时取最低候选，避免超过原生分辨率。
- 3.10 防窥例外只用于连接前预览：被控端防窥尚未实现，连接计划与会话按物理显示器计算（`IsPrivacyMode` 恒为 false），预览中虚拟显示器按控制端分辨率展示的取值不会用于实际串流，详见 `streaming.md` 设计取舍。

## 测试
测试代码与源码同目录，用例见 `test_cases/desktop/unit/quality_test_cases.md`。执行命令：`cd apps/desktop && go test ./internal/quality/...`。

## 画质服务接入
控制端画质的读取、保存、被控端变化推送与中继降档由 `internal/streaming` 调用 `Compute` 实现，Wails 方法、事件与存储格式见 `streaming.md`。

设备 ID 直连（`ConnectByDeviceCode`，2026-12-12 起取代按 IP 的 `ConnectByCode`）与 `Connect` 一样接收 `WithQuality`：`deskservice` 对两条路径都用 `BuildConnectQuality` 的结果，把 `display_id` 与档位写入请求、画质参数追加到 Moonlight 命令。连接标识是 9 位设备 ID 或 IP 地址（直连）时，会话建立前本机服务按 tailnet 设备查不到对端显示器与解码能力，`BuildConnectQuality` 不查询对端，直接返回 `deskservice.ErrConnectQualityUnavailable`，`deskservice` 记录一条 INFO"局域网直连按默认画质连接"并按默认画质连接；其他构建失败仍记录 WARN（2026-12-10 起，原先 IP 直连也查询对端并记 WARN）。

## 前端接入
界面不再自行计算可选项：`DeskQualityPicker`、设备卡片"更多"菜单、串流页会话面板与设置页画质区只渲染 `QualityOptionsResponse`，数据源、状态与界面规则见 [overview.md](overview.md) 的"画质数据源"一节，前端的 TS 版码率与交集计算已删除，`utils/streamQuality.ts` 只保留展示格式化。

## 可选项计算流程图
S 为被控端所选显示器，E 为被控端编码器能力，C 为控制端能力，顺序与 `Compute` 的调用顺序一致。

```ascii
+--------------------+   +--------------------+   +--------------------+
| S 被控端显示器     |   | E 被控端编码器     |   | C 控制端能力       |
| 原生分辨率         |   | codecs             |   | 分辨率与刷新率     |
| 最高刷新率、HDR    |   | limits             |   | HDR、硬件解码      |
+--------------------+   +--------------------+   +--------------------+
           |                        |                        |
           v                        v                        v
+--------------------------------------------------------------------------+
| 输入整理: 防窥且被控端为 Windows 时 S 取 C 的分辨率与刷新率，HDR 置灰    |
+--------------------------------------------------------------------------+
           |                        |                        |
           v                        v                        v
+--------------------+   +--------------------+   +--------------------+
| 分辨率候选         |   | 编码格式候选       |   | HDR 候选           |
| 超过 E 上限置灰    |   | 缺 E 或 C 置灰     |   | S、E、C 全满足     |
+--------------------+   +--------------------+   +--------------------+
           |                        |                        |
           v                        |                        |
+----------------------+            |                        |
| 三档预设             |            |                        |
| 高清、均衡、流畅     |            |                        |
+----------------------+            |                        |
           |                        |                        |
           v                        v                        v
+--------------------------------------------------------------------------+
| 生效选择: 档位取预设，custom 逐项降级，编码与 HDR 取各自候选             |
+--------------------------------------------------------------------------+
           |  非中继                          IsRelay 为 true    |
           v                                                     v
+----------------------------------------+          +--------------------------+
| 帧率候选（生效分辨率）                 |          | 强制流畅档               |
| 推荐码率与偏高标记                     |  <-------| 码率取 min(流畅档, 10)   |
+----------------------------------------+          +--------------------------+
           |
           v
+----------------------------------------+
| Options 返回界面                       |
+----------------------------------------+
           |
           v
+----------------------------------------+
| BuildMoonlightArgs                     |
| --resolution --fps                     |
| --bitrate --video-codec                |
| --hdr 或 --no-hdr                      |
| --packet-size 1024                     |
+----------------------------------------+
```
