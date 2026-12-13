# 控制端画质服务（desktop / streaming、capability）
> 模块职责：读取控制端能力，向界面提供画质可选项与选择保存，监视被控端变化，并在会话中因中继自动降档
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：本机 desk-link 服务的 `ConnectionService`（GetPeerHostInfo、WatchPeerHostInfo、SwitchPeerDisplay）与 `LocalService.ListPeerLinks`
> 需求来源：docs/prd.md 3.6 控制端能力、预设按名存储、每设备自定义、中继自动降档、多显示器

## 当前状态
Go 侧已完成：`internal/capability`、`internal/streaming`（Wails 服务、存储、中继降档），在 `cmd/desklink/main.go` 注册，绑定名 `github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming.Service`。画质计算全部调用 `quality.Compute`（见 `quality.md`），本模块不重复实现。Wails 界面连接经 `DeskService.runConnect` 调用 `streaming.Service.BuildConnectQuality` 计算生效选择，并以 `connector.WithQuality` 传给 `Connect`，保存的显示器不存在时使用回退后的显示器编号发起连接（`BuildConnectDisplayID`，`quality.json` 里保存的值不改写）；连接成功后 `WatchSession` 以被控端实际串流的显示器（`StreamDisplayID`）登记会话并启动 `RelayMonitor.Watch`，所以会话中 `SwitchDisplay` 与 `RestorePreset` 可用，直连变中继时自动降档。`desklink-connect` 命令行走同一套 `Resolver` 与 `RelayMonitor`。

## 目录结构
```text
apps/desktop/internal/capability/capability.go        GetControllerCapability，主屏能力与解码降级
apps/desktop/internal/capability/decoder_darwin.go    VideoToolbox 硬件解码查询
apps/desktop/internal/capability/decoder_windows.go   Media Foundation 硬件解码枚举
apps/desktop/internal/capability/decoder_other.go     其他系统只认 H.264
apps/desktop/internal/streaming/service.go            Service（Wails 绑定）、Resolver、错误转换
apps/desktop/internal/streaming/response.go           请求与响应结构、计算结果转换
apps/desktop/internal/streaming/store.go              quality.json 读写
apps/desktop/internal/streaming/relay.go              SessionRegistry、RelayMonitor、事件 payload
```

## 总览
```ascii
+--------+  GetQualityOptions   +---------+  GetPeerHostInfo   +------------------+
| 界面   | -------------------> | Service | -----------------> | 本机 desk-link   |
|        | <------------------- |         |  WatchPeerHostInfo | 服务（本地接口） |
+--------+  quality:options     +---------+  ListPeerLinks     +------------------+
                                    |
                                    | Compute
                                    v
                              +-----------+      +------------+
                              | quality   |      | capability |
                              +-----------+      +------------+
```

## 控制端能力
### 功能描述
`capability.GetControllerCapability(ctx) (quality.ControllerCapability, error)` 读取本机能力：显示取 `display.List` 的主屏（Moonlight 窗口默认出现在主屏），宽高取主屏原生分辨率，刷新率取 `MaxRefreshHz`，HDR 取 `IsHDRSupported`；解码格式按下表查询。`GetControllerCapabilityWith` 接收 `Dependencies{ListDisplays, QueryDecoders, Logger}` 以便测试注入。

| 系统 | 解码查询 |
| --- | --- |
| macOS | VideoToolbox `VTIsHardwareDecodeSupported`，依次检查 H.264、HEVC、AV1 |
| Windows | Media Foundation `MFTEnumEx`，类别 `MFT_CATEGORY_VIDEO_DECODER`，标志 `MFT_ENUM_FLAG_HARDWARE`，输入子类型 H264、HEVC、AV01；枚举到的每个 `IMFActivate` 逐个 Release，数组用 `CoTaskMemFree` 释放 |
| 其他 | 只返回 H.264 |

### 异常
| 情况 | 行为 |
| --- | --- |
| 解码查询失败 | 按仅 H.264 处理并记录日志，不返回错误 |
| 三种格式都查不到硬件解码 | 返回仅 H.264（软解） |
| 显示查询失败 | 返回包装了原错误的错误 |
| 没有活动显示器 | 返回 `ErrNoDisplay` |

## Wails 方法
所有结构体 JSON 字段为 camelCase。设备编号为空返回"缺少设备编号"。

| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| `GetQualityOptions(ctx, QualityOptionsRequest)` | `{deviceId, displayId, isPrivacyMode}`（前端 1.0 不再传 `isPrivacyMode`，取默认值 false） | `QualityOptionsResponse` | 读取被控端能力并计算；同一设备首次调用时开始订阅 `WatchPeerHostInfo` |
| `StopWatchingHostInfo(DeviceRequest)` | `{deviceId}` | error | 取消该设备订阅，没有订阅时也成功 |
| `SaveQualitySelection(ctx, SaveQualitySelectionRequest)` | `{deviceId, displayId, isPrivacyMode（前端不传，默认 false）, preset, width, height, fps, bitrateMbps, codec, isHdr}` | `QualityOptionsResponse` | preset 取 hd、balanced、smooth、custom，custom 时才保存并使用宽高、帧率、码率、编码、HDR；保存后返回重算结果，有活动会话时按新档位重新串流 |
| `GetDefaultPreset()` | 无 | string | 默认档位，没有保存时为 balanced |
| `SetDefaultPreset(DefaultPresetRequest)` | `{preset}` | error | 只接受 hd、balanced、smooth，其他返回"不支持的档位" |
| `SwitchDisplay(ctx, SwitchDisplayRequest)` | `{deviceId, displayId}` | `QualityOptionsResponse` | 有活动会话时先按目标显示器重算画质，再调用会话的 `RestreamWithSwitch`：停止 Moonlight、调用 `SwitchPeerDisplay`、用新画质重新启动，无论画质是否变化都重新串流；成功后写 `quality.json`、更新设备状态与会话状态（`DisplayID`、`Selection`），后续恢复原档位也按新显示器计算；`SwitchPeerDisplay` 失败时会话以原画质恢复，会话状态与 `quality.json` 保持旧显示器，返回"切换显示器失败"错误；没有会话时只记住该设备选中的显示器，不写入档位；没有会话时选择 `virtual-privacy` 只记住并按防窥虚拟显示器计算，有会话时选择 `virtual-privacy` 返回错误"会话中无法切换到虚拟显示器，请使用防窥开关"，不调用接口、不改会话状态、不重新串流 |
| `RestorePreset(ctx, DeviceRequest)` | `{deviceId}` | error | 链路仍为中继返回"当前仍为中继连接"，否则以降档前的档位重新串流；没有活动会话返回"当前没有活动会话"，会话没有被降档返回"当前没有需要恢复的画质" |

### QualityOptionsResponse
```json
{
  "deviceId": "node-b",
  "host": {
    "deviceName": "办公室电脑",
    "os": "windows",
    "activeDisplayId": "display-1",
    "displays": [
      {"id": "display-1", "name": "主显示器", "isPrimary": true, "width": 3840, "height": 2160, "maxRefreshHz": 144, "isHdrEnabled": false}
    ]
  },
  "controller": {"width": 3024, "height": 1964, "refreshHz": 120, "isHdrSupported": true, "decoderCodecs": ["H.264", "HEVC"]},
  "selectedDisplayId": "display-1",
  "isVirtualDisplay": false,
  "isRelay": false,
  "resolutions": [{"width": 3840, "height": 2160, "label": "4K", "isDisabled": false, "reason": ""}],
  "frameRates": [{"value": 60, "label": "60 fps", "isDisabled": false, "reason": ""}],
  "codecs": [{"value": "auto", "label": "自动", "isDisabled": false, "reason": ""}],
  "hdr": {"isDisabled": true, "reason": "被控端显示器未开启 HDR"},
  "bitrate": {"minMbps": 1, "maxMbps": 150, "stepMbps": 0.5, "recommendedMbps": 30, "isHigh": false},
  "presets": [{"value": "hd", "label": "高清 · 3840x2160 · 60 fps · 50 Mbps", "width": 3840, "height": 2160, "fps": 60, "bitrateMbps": 50}],
  "selection": {"preset": "balanced", "width": 2560, "height": 1440, "fps": 60, "bitrateMbps": 30, "codec": "auto", "isHdr": false},
  "adjustments": []
}
```
- 示例数值仅说明字段形状，实际取值由 `quality.Compute` 决定。
- `host.os` 取 `windows`、`macos`、`unknown`。
- 虚拟显示器（Windows 被控端开启防窥）时 `displays` 末尾追加 `{id: "virtual-privacy", name: "虚拟显示器（防窥）"}`，`selectedDisplayId` 为 `virtual-privacy`，`isVirtualDisplay` 为 true。
- 链路为中继时 `isRelay` 为 true，`selection` 为流畅档，`bitrate.maxMbps` 为 10。
- `adjustments`、`resolutions` 等列表没有内容时为 `[]` 而不是 null。

### 错误
| 情况 | 消息 |
| --- | --- |
| 读不到发现文件或连不上本机服务 | 无法连接本机 DeskLink 服务 |
| 本机服务返回 `ConnectFailure` 原因为对端离线 | 对方设备不在线 |
| 读取本机显示能力失败 | 读取本机显示能力失败: 底层原因 |
| 其他接口错误 | 读取被控端信息失败: 底层原因 |

## 事件
| 事件名 | payload | 触发 |
| --- | --- | --- |
| `quality:options` | `QualityOptionsResponse` | 被控端设备信息变化，每次推送都重算；订阅成功后对端先推送一次当前快照，所以订阅后马上会收到一次 |
| `quality:relay-downgraded` | `{deviceId, previousPreset, message}`，message 固定为"已切换到中继，画质降为流畅" | 会话中直连变中继，已重新串流为流畅档 |
| `quality:direct-restored` | `{deviceId, previousPreset}` | 会话中中继变直连，且该会话因中继被降过档；界面据此显示"恢复为 {原档位}"按钮 |

## 存储
文件位置 `<用户配置目录>/DeskLink/quality.json`，目录权限 0700。

```json
{
  "version": 1,
  "defaultPreset": "balanced",
  "devices": {
    "node-b": {
      "preset": "custom",
      "displayId": "display-2",
      "custom": {"width": 2560, "height": 1440, "fps": 90, "bitrateMbps": 40, "codec": "HEVC", "isHdr": true}
    }
  }
}
```
- 文件不存在按默认均衡，不创建文件，首次保存时才写入。
- 写入先写同目录临时文件，再重命名覆盖，失败时删除临时文件。
- 文件损坏（JSON 无法解析）时记录日志，重命名为 `quality.json.corrupt`，按默认值继续，下次保存生成新文件。
- `defaultPreset` 不是 hd、balanced、smooth 时按 balanced 处理。
- 设备没有保存设置或没有单独保存档位时使用 `defaultPreset`，修改默认档位后这些设备随之变化；只切换显示器时设备记录只写 `displayId`，`preset` 省略。
- `custom` 只在 preset 为 custom 时保存。
- 保存的是用户请求的值而不是降级后的值，被控端能力变化后重新计算时仍按原请求降级，能力恢复后自动回到原请求。

## 中继降档流程
```ascii
发起连接
  |
  +-- ListPeerLinks 为中继 --> Compute(IsRelay) 取流畅档, 码率 <= 10 Mbps --> 启动串流
  |
会话中, 每 2 秒 ListPeerLinks
  |
  +-- 直连 --> 中继 : Restream(流畅档, 码率 <= 10) --> 事件 quality:relay-downgraded
  |                    失败时记录日志, 下个周期重试, 不发事件
  +-- 中继 --> 直连 : 只发 quality:direct-restored, 不自动升档
  |                    界面调用 RestorePreset --> 非中继时以原档位 Restream
```
- `RelayMonitor.Watch(ctx, WatchParams)` 阻塞到 ctx 取消，同时在 `SessionRegistry` 登记会话；`connector.ActiveConnection` 满足 `Session` 接口。
- 链路类型 `RELAY` 与 `PEER_RELAY` 都算中继；读取失败、设备不在列表或离线时本周期不判断。
- 发起时为中继且用户请求的档位不是流畅档，会话记为已降档，之后中继变直连会发 `quality:direct-restored`。
- 会话已降档时再次降档保留最早的原档位；恢复成功后清除降档标记。
- 原档位为 custom 时 `previousPreset` 为 custom，恢复使用保存的自定义参数，并按当前被控端能力重新降级。

## 调研依据
| 项 | 依据 |
| --- | --- |
| macOS 硬件解码 | Apple VideoToolbox `VTIsHardwareDecodeSupported(CMVideoCodecType)`，返回该编码是否有硬件解码器；AV1 的 FourCC 用字面值 `av01`，避免依赖较新的 SDK 常量。本机 macOS 实跑返回 H.264、HEVC、AV1 |
| Windows 硬件解码 | Microsoft Media Foundation `MFTEnumEx(MFT_CATEGORY_VIDEO_DECODER, MFT_ENUM_FLAG_HARDWARE, 输入类型)`，输出 `IMFActivate**` 与个数，调用方负责逐个 Release 并 `CoTaskMemFree` 数组；子类型 GUID 为 `MFVideoFormat_H264`、`MFVideoFormat_HEVC`、`MFVideoFormat_AV1`。本机无 Windows，仅用 `GOOS=windows go vet` 验证可编译，未在真机实测 |
| 主屏刷新率与 HDR | `packages/core/display.List` 返回主屏排第一，字段见 `docs/modules/core/` 的显示器说明 |
| Moonlight 参数 | 见 `moonlight.md` 的"串流参数" |
| 链路类型 | `desklink.v1.LinkKind` 与 `ListPeerLinksResponse.PeerLink.device_id`，`device_id` 与 `ConnectionService` 的设备编号一致 |

## 被控端自动切回主屏的恢复
- `WatchSession` 给 `ActiveConnection` 注入退出检查钩子 `checkSessionExit`：Moonlight 自行退出时以 `require_active_session` 读取被控端最新信息（独立于会话 ctx，超时 3 秒）：控制端后台先发一次心跳核验会话仍有效，被控端已结束会话或读取失败都按会话结束处理并记录日志。被控端结束会话后设备信息改报主屏，不核验会话会把主动断开误判为切换显示器而重新启动 Moonlight。
- 会话登记的是被控端实际串流的显示器（`ConnectQuality.StreamDisplayID`，即 `quality.Compute` 的 `Options.Display`），默认会话与 `virtual-privacy` 会话也登记物理主屏编号；`DisplayID` 仍保持为空发给被控端由其选主屏，`StreamDisplayID` 只用于会话登记，`WatchSession` 优先登记它，为空时回退 `DisplayID`。
- 会话登记的 `DisplayID` 非空，且不在 `host.Displays` 中或与 `host.ActiveDisplayId` 不同，说明被控端切换了显示器（含主屏被拔掉后被控端重启 Sunshine 到新主屏）：按 `ActiveDisplayId` 与会话当前档位重算画质，更新会话的 `DisplayID` 与 `Selection`，返回给连接用新画质在 5 秒期限内重新启动 Moonlight，细节见 `moonlight.md`。
- 显示器没有变化（用户关闭窗口）、`ActiveDisplayId` 为空，或会话没有登记显示器（只有画质计划构建失败时才会出现）时钩子返回未变化，会话立即结束，不增加延迟。
- 该恢复流程只更新会话登记，不改写 `quality.json` 里保存的显示器。
- 2026-12-12 起：被控端重启 Sunshine 时 Moonlight 记录 `Connection terminated` 后停在错误对话框上，`moonlight.StreamProcess` 的日志监视随即结束进程，钩子不必等用户点击对话框就开始检查；判定为切换显示器时日志监视的失败文案被丢弃，否则作为会话结束原因显示。重新启动前同样经过串流前预检，被控端 Sunshine 尚未就绪时预检失败，按重试间隔在 5 秒期限内重试。见 `moonlight.md` 的"串流前预检与日志监视"。

## 设计取舍
- `GetPeerHostInfo`、`WatchPeerHostInfo`、`SwitchPeerDisplay` 属于 `ConnectionService`，`ListPeerLinks` 属于 `LocalService`，所以 `Clients` 同时持有两个客户端；每次调用都重新读取发现文件，令牌变化后无需重启，代价是每次多读一个小文件。
- `Connector.Connect` 用可变参数选项 `WithQuality` 保持原签名兼容；`deskservice` 经 `SessionQuality` 接口调用 `streaming`，避免两个包互相引用造成循环依赖；`BuildConnectQuality` 失败时不带画质参数连接并记录日志。画质串流通过 `QualityRunner` 可选接口，不改动 `MoonlightRunner`。
- 订阅断开后不自动重连，下次 `GetQualityOptions` 会重新订阅；被控端离线时界面本来就会重新读取。
- 保存画质选择时，如果该设备有活动会话，`SaveQualitySelection` 经 `applySelectionToSession` 立即按新档位 `Restream`：直连下结果与会话当前选择不同才重新串流，成功后清除降档标记；中继期间只把新选择记为恢复目标（`PreviousSelection`）并保持流畅档，不升档；重新串流失败时返回"按新档位重新串流失败"错误，`quality.json` 已保存，新选择在下次连接时经 `BuildConnectQuality` 生效；没有会话时只保存，同样下次连接生效。
- `buildResponse` 有活动会话且会话选择的档位不为空时，请求档位取会话实际使用的档位，没有会话时取已保存设置；因此 `GetQualityOptions`、`SaveQualitySelection`、`SwitchDisplay` 与 `quality:options` 推送在会话中显示实际档位，中继降档后恢复直连也不会回显已保存的原档位。
- `RelayMonitor` 的计时器可注入，测试用假时钟逐次触发；默认 2 秒。
- 读取链路失败时 `GetQualityOptions` 与发起连接都按直连处理，避免链路查询异常让画质页不可用；会话中本周期跳过。
- 被控端防窥尚未实现：`ConnectDeviceRequest` 没有防窥字段，被控端 `SetPrivacyMode` 固定返回未实现，实际串流的是物理主屏。因此 `BuildConnectQuality` 不读取内存中的防窥标记，保存或内存中的显示器为 `virtual-privacy` 时取空由被控端使用主屏，连接计划的 `IsPrivacyMode` 恒为 false；`WatchSession`、会话中保存档位（`SaveQualitySelection` 经 `applySelectionToSession`）、恢复档位（`RelayMonitor.Restore`）、中继监视与会话中重算都以会话状态的 `IsPrivacyMode`（恒为 false）为准，`applyDisplayToSession` 不再写入防窥标记。没有活动会话时 `GetQualityOptions` 在防窥开关打开时仍列出虚拟显示器并按控制端分辨率展示，该预览取值不会用于实际串流，被控端与协议实现防窥后再取消这条限制；有活动会话时 `GetQualityOptions`、`SaveQualitySelection` 的响应和 `quality:options` 推送由 `buildResponse` 按会话状态的显示器与防窥标记计算，忽略界面传入的 `DisplayID` 与 `IsPrivacyMode`，与 Moonlight 实际使用的档位一致。

## 统计显示
串流页顶部工具栏的延迟与码率读取 `deskData.streamStats`（类型 `StreamStats`，含 `latencyMs`、`bitrateMbps`、`bitrateHistory`），视图不再生成随机波动值。
- `streamStats` 为 null 时只显示"暂无数据"，不显示 ms、Mbps 数值与码率曲线。
- Wails 环境后台暂无串流统计，快照里恒为 null；浏览器预览由模拟数据源提供一组固定值。
- 统计随快照一次读取，不再每秒刷新，后台提供统计接口后再接入事件刷新。
用例见 `test_cases/desktop/regression/real_env_no_mock_data_test_cases.md`。

## 测试
测试代码与源码同目录（Go 约定），用例见 `test_cases/desktop/unit/streaming_test_cases.md` 与 `moonlight_test_cases.md`。执行：`cd apps/desktop && go test -race ./internal/capability/... ./internal/streaming/... ./internal/connector/... ./internal/moonlight/...`。
