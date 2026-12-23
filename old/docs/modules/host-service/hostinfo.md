# 被控端设备信息提供者（hostinfo）
> 模块职责：被控端 HostInfoService 的数据来源，缓存并推送本机显示器与 Sunshine 编码能力，维护当前串流显示器并执行会话内切换显示器
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无，被控开关与防窥设置保存在数据目录的 `remote-control.json`（防窥见 docs/modules/host-service/privacy-mode.md）
> 关联服务：`remoteapi.HostInfoSource`、`remoteapi.SessionOperator`（接口见 docs/modules/proto/host-info.md 与 remote-api.md），显示器查询见 docs/modules/core/display.md，Sunshine 见 docs/modules/core/sunshine.md
> 需求来源：docs/prd.md 3.6 能力上报与多显示器、3.15 GetHostInfo 与 WatchHostInfo

## 总览
```ascii
+-------------+  List 每 1 秒   +-----------+  GetHostInfo 只读缓存  +--------------+
| 系统显示器  | --------------> |           | ---------------------> | HostInfo     |
+-------------+                 | Provider  |  NotifyChanged         | Service      |
+-------------+  每 30 秒       |  缓存     | ---------------------> | WatchHostInfo|
| Sunshine    | --------------> |           |                        +--------------+
| serverinfo  |  与能力文件     +-----------+
+-------------+                       ^
                                      | SwitchDisplay
                               +-----------+  SetOutputName  +-------------------+
                               | Switcher  | --------------> | sunshine.Manager  |
                               +-----------+                 +-------------------+
```

### 目录结构
```text
apps/host-service/internal/hostinfo/provider.go    设备名、系统、被控开关、防窥设置、订阅通知与构造选项
apps/host-service/internal/hostinfo/displays.go    显示器轮询缓存、当前显示器计算、转换为接口结构
apps/host-service/internal/hostinfo/console_displays*.go  Windows 服务在会话 0 时以控制台用户身份运行 list-displays 子命令查询显示器
apps/host-service/internal/hostinfo/encoder.go     编码能力来源、降级结果与刷新
apps/host-service/internal/hostinfo/switcher.go    会话内切换显示器、显示器被拔掉后切回主屏
apps/host-service/internal/daemon/apiservers.go    装配提供者、编码能力来源与切换器
```

## 能力采集
### 功能描述
`Provider` 在内存中缓存显示器列表与编码器，`GetHostInfo` 只读缓存，不在请求路径上调用系统接口或 Sunshine。`daemon` 创建提供者后先调用一次 `Refresh`，再启动 `Run`，`Run` 随服务 ctx 停止。

| 数据 | 来源 | 刷新 | 失败时 |
| --- | --- | --- | --- |
| displays | `DisplayLister`（默认 `display.List`） | 每 1 秒，用 `display.Equal` 比较，有变化才更新缓存并通知 | 记录日志并保留上一次结果，同一错误只记录一次 |
| codecs | `EncoderSource.QueryCodecModes`：Sunshine `/serverinfo` 的 `ServerCodecModeSupport` 经 `sunshine.ParseCodecModeSupport` 解析 | 启动时与每 30 秒；上一次降级时每 5 秒重试 | serverinfo 不可达时只上报 H.264、无 10 位 |
| limits | `EncoderSource.QueryEncodeLimits`：配置目录的 `desklink-encoder-capabilities.json` | 同 codecs | 文件不可用时为 `[{3840, 2160, 60}]` |

Windows 服务以 LocalSystem 运行在会话 0，这个会话没有显示器，`QueryDisplayConfig` 返回 0 条活动路径且不报错，控制端因此报"被控端没有可用的显示器"。`daemon.buildDefaultOptions` 调用 `hostinfo.SelectDisplayLister`：当前进程在会话 0 时，改为用 `WTSQueryUserToken` 取控制台登录用户令牌，以该用户身份运行 `desk-link.exe list-displays`，解析它输出的 JSON；结果复用 3 秒，避免每秒启动查询进程。没有控制台登录用户时查询失败，按上表保留上一次结果。其他系统与非会话 0 的进程仍直接调用 `display.List`。

编码器结果与上一次不同才通知。没有配置 Sunshine 时不接入编码能力来源，编码器固定为仅 H.264、4K 60 fps。

### 入参要求
| 构造选项 | 默认 | 说明 |
| --- | --- | --- |
| `WithDisplayLister` | `display.List` | 替换显示器查询函数，测试注入假实现 |
| `WithEncoderSource` | 无 | 编码能力来源，为空时不刷新编码器 |
| `WithSessionChecker` | 无 | 判断是否有活动会话，为空时始终按会话中上报串流显示器 |
| `WithPollIntervals` | 1 秒、30 秒、5 秒 | 显示器轮询、编码器刷新、编码器降级重试间隔 |
| `WithLogger` | 丢弃日志 | 日志输出 |

### 返回
`GetHostInfo` 返回 `HostInfo`：`displays` 由缓存转换（显示模式、原生模式、最高刷新率、HDR 状态），`encoder` 为缓存副本，`active_display_id` 规则如下。

| 情况 | active_display_id |
| --- | --- |
| 没有显示器 | 空串 |
| 没有活动会话 | 主屏 ID |
| 会话中且已切换过显示器 | 当前串流显示器 ID |
| 会话中但没有切换过，或串流显示器已不在列表 | 主屏 ID |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 显示器查询失败 | 系统接口报错或当前系统不支持 | 保留上一次缓存，首次出现时记录告警 |
| serverinfo 读取失败 | Sunshine 未启动或不可达 | codecs 降级为仅 H.264，5 秒后重试 |
| `sunshine.ErrCapabilityUnavailable` | 能力文件不存在、损坏、版本不是 1、limits 为空或含 0 值 | limits 降级为 4K 60 fps |

## 切换显示器
### 功能描述
`Switcher` 实现 `remoteapi.SessionOperator`，`daemon` 在配置了 Sunshine 时传入 `remoteapi.Dependencies.Operator`；没有配置 Sunshine 时不传，`SwitchDisplay` 与 `SetPrivacyMode` 保持未实现。

### 业务流程
```ascii
SwitchDisplay(displayID)
        |
        v
  ID 在缓存列表中? --- 否 --> ErrDisplayNotFound (remoteapi 映射为 NotFound)
        |
        | 是
        v
  与当前串流显示器相同? --- 是 --> 直接成功，不重启
        |
        | 否
        v
  SetOutputName(displayID) --- 失败 --> 返回错误 (remoteapi 映射为 Unavailable)，状态不变
        |
        | 成功
        v
  记录当前串流显示器 -> NotifyChanged
```

1. 申请会话时 `RequestSession` 带 `display_id`：先确认没有被其他控制端占用，再调用 `SwitchDisplay`，显示器不存在返回 `InvalidArgument`，会话不建立；`display_id` 为空时调用 `SwitchToPrimaryDisplay` 切回主屏，保证上一次会话留下的显示器不会带到新会话。
2. 轮询发现当前串流显示器已不在列表时，`Switcher.recoverMissingDisplay` 调用 `SetOutputName(主屏)`，更新当前显示器，与缓存变化合并为一次通知，控制端 `checkSessionExit` 据 `active_display_id` 变化重新拉起 Moonlight，串流页监听画质选项 `selectedDisplayId` 的非用户切换变化并提示"被控端显示器已断开，已切换到 <显示器名>"，见 `docs/modules/desktop/overview.md`。切回失败只记录告警，下一次轮询重试。
3. `SetOutputName` 的实现是 `sunshine.Manager.SetOutputName`：改写 `output_name`，Sunshine 运行中时重启使其生效，未运行时只改配置。重启期间正在进行的串流会中断，控制端由 `ActiveConnection.Wait` 的退出检查恢复：读取最新 `active_display_id`，变化时在 5 秒内用新显示器的画质重新启动 Moonlight，见 `docs/modules/desktop/moonlight.md` 与 `streaming.md`。
4. 重启使用脱离调用方取消的 ctx，只受停止与启动超时之和限制：RPC 请求超时或被取消不会让 Sunshine 停在停止状态，切换完成后仍更新 `active_display_id` 并通知。新显示器启动失败时回滚为原显示器并再次启动，两次都失败才返回组合错误。
5. 重启时 `Manager.Start` 会重新选端口组，原端口被占用会换到另一组。`daemon.streamOutputController` 在 `SetOutputName` 返回后（成功或失败都）读取 `PortSet`，变化时更新 `hostStream.actualSet`、同时关闭旧 tailnet 转发与旧局域网转发，再由转发判定按新端口重建，端口组不变时不动任何转发。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrDisplayNotFound` | ID 不在当前列表 | `SwitchDisplay` 映射为 `NotFound`，`RequestSession` 映射为 `InvalidArgument` |
| `ErrPrivacyModeUnimplemented` | 调用 `SetPrivacyMode` | 映射为 `Unimplemented`，行为与未接入操作器时一致 |
| `ErrOutputNameUnsupported` | 显示器无法转换为当前系统 Sunshine 接受的格式（Windows 没有生成设备 ID、macOS 的 ID 非数字） | 不改写 Sunshine 配置，当前显示器保持不变，映射为 `Unavailable` |
| Sunshine 未创建 | `daemon` 的 `streamOutputController` 取不到实例 | 返回 `errSunshineNotRunning`，映射为 `Unavailable` |

## 调研依据
- ParseCodecModeSupport 的位定义取自 moonlight-common-c 的 `SCM_*` 常量：H264 为 0x1，HEVC 为 0x100，HEVC_MAIN10 为 0x200，AV1_MAIN8 为 0x10000，AV1_MAIN10 为 0x20000，4:4:4 位忽略。
- Sunshine `output_name` 取值格式，依据 desk-link-sunshine 分支源码（本机 `/Library/CodeProject/desk-link-sunshine`，提交 89be477e）与其依赖 libdisplaydevice 源码：
  - 入口：`src/video.cpp:1725`、`3417` 等处先调用 `display_device::map_output_name(config::video.output_name)`，再把结果交给平台捕获；`src/display_device.cpp:932-948` 的 `map_output_name` 调用 `getDisplayName(device_id)`。
  - Windows 接受什么：`libdisplaydevice/src/windows/win_display_device_general.cpp:86-110` 的 `getDisplayName` 只在活动路径的 `m_device_id` 等于入参时返回 GDI 名称，否则返回空串。入参传 `\\.\DISPLAYn` 时没有任何路径的设备 ID 与之相等，映射为空，`src/platform/windows/display_base.cpp:502-523` 在空名称下取第一个可用输出，等于静默回落默认显示器。因此 Windows 必须传 libdisplaydevice 的设备 ID，不能直接传 GDI 名称。
  - Windows 设备 ID 算法（libdisplaydevice 标签 v2026.1008.124543，取自 desk-link-sunshine 构建缓存 `cmake-build-ci/_deps/libdisplaydevice-src`，`src/windows/win_api_layer.cpp`）：
    - `564-602` `WinApiLayer::getDeviceId`：先取路径目标的 `monitorDevicePath`（`DisplayConfigGetDeviceInfo` 的 TARGET_NAME，`169-181`）；在监视器设备接口类 GUID `e6f07b5f-ee97-4a90-b076-33f57bf4eaa7` 下枚举接口，`319` 用不区分大小写的路径比较找到目标，取其实例 ID 与注册表 `EDID` 值（`345-380`、`243-287`）。
    - `405-431` `appendStableDeviceIdData`：实例 ID 形如 `DISPLAY\ACI27EC\5&4FD2DE4&5&UID4352`，丢弃第二个与第三个 `&` 之间的轮换计数，哈希输入为 `EDID + 实例ID[0:第二个&] + 实例ID[第三个&:]`。`229` 行 `instance_id.resize(required_size_in_characters)` 的长度含结尾空字符，所以哈希输入末尾多两个零字节。
    - `585-600`：没有 EDID、实例 ID 不足三个 `&` 或枚举不到接口时，哈希输入退回为设备路径的 UTF-16LE 字节；最后对全零命名空间做 `boost::uuids::name_generator_sha1`（RFC 4122 第 5 版 UUID），格式为 `{小写uuid}`。
  - `packages/core/display` 在 Windows 上按同一算法生成 `Display.DeviceID`（`device_id.go` 的 `BuildWindowsDeviceID` 为跨平台纯函数，`device_id_windows.go` 用 SetupAPI 读取 EDID 与实例 ID），测试向量由独立的 Python `hashlib.sha1` 实现算出，不是自己实现的回显。
  - macOS：`src/display_device.cpp:944-946` 在映射为空且入参是无符号整数时原样返回；`src/platform/macos/display.mm:45-58`、`519-524` 用 `std::from_chars` 把字符串解析为 `CGDirectDisplayID`，解析失败回落主屏。十进制 CGDirectDisplayID 与 T2 的 `Display.ID` 一致。
- 转换结论：macOS 的 `Display.ID` 直接作为 `output_name`；Windows 的 `Display.ID` 仍是 GDI 名称（对外上报与 `active_display_id` 不变），`Switcher.resolveOutputName` 按 ID 找到显示器后改传其 `DeviceID`。`DeviceID` 缺失或不符合 `{uuid}` 格式时返回 `ErrOutputNameUnsupported`，不改写 Sunshine 配置，也不透传 GDI 名称。
- 能力文件由 Sunshine 分支在启动时探测写入，本任务只定义读取格式与降级，写入方不在本仓库。

## 未解决事项
- 未确认：Windows 设备 ID 算法来自源码阅读与跨平台单元测试，没有在 Windows 真机上与 Sunshine 实际生成的 ID 对比。确认方法：真机以 verbose 日志启动 Sunshine，对比日志 `Created device id: ... -> {uuid}` 与 `display.List` 返回的 `DeviceID`，再向 `output_name` 写入非主屏的 `DeviceID` 后查看 `sunshine.log` 选中的显示器。
- 未确认：libdisplaydevice 版本随 Sunshine 分支升级可能改算法，升级后需重新对照 `win_api_layer.cpp` 的 `getDeviceId`。

## 设计取舍
- Windows 在 `display` 包生成设备 ID，而不是改 Sunshine 分支接受 GDI 名称：不需要维护分支补丁，设备 ID 在重启与端口变化后更稳定；代价是需要复刻 libdisplaydevice 的算法。
- 无法转换时报错而不是透传：透传 GDI 名称会让 Sunshine 静默回落默认显示器，控制端提示已切换但画面没变，报错更容易定位。
- 重启与调用方 ctx 解耦：控制端对切换与申请会话的超时是 80 秒，覆盖 Sunshine 停止 10 秒加一次正常启动，不覆盖启动上限 90 秒下回滚再启动的最坏耗时，因此被控端的重启与请求 ctx 解耦，沿用请求 ctx 会在超时后留下停止状态的 Sunshine，且 daemon 没有监督重启。
- 轮询缓存而不是请求时查询：`GetHostInfo` 与 `WatchHostInfo` 频率不可控，系统显示器接口在 macOS 上会触发 CoreGraphics 调用，缓存让请求成本固定。
- 显示器比较用 `display.Equal` 而不是系统事件：两个平台的显示器热插拔事件接口差异大，1 秒轮询足以满足提示延迟，成本是每秒一次系统调用。
- 编码器降级后每 5 秒重试：被控端启动时 Sunshine 晚于接口服务启动，只等 30 秒会让控制端长时间看到仅 H.264。
- 会话外上报主屏而不是 Sunshine 当前输出：Sunshine 配置可能还停在上一次会话的显示器，对外语义统一为"将要串流的显示器"，新会话开始时按申请的显示器或主屏重新应用。
- 申请会话时先判断占用再切换：避免第二个控制端的申请被拒绝前就把当前会话的显示器切走。
- 切换器复用 Provider 的缓存列表判断显示器是否存在，不再次调用系统接口，存在到切换之间的 1 秒窗口内显示器被拔掉时，由下一次轮询切回主屏。

## 测试
单元测试在 `apps/host-service/internal/hostinfo/*_test.go`，用假 `DisplayLister`、假 `EncoderSource` 与假 `OutputController`，用例清单见 `test_cases/host-service/unit/hostinfo_test_cases.md`。执行：`cd apps/host-service && go test -race ./internal/hostinfo/...`。

涉及显示器切换的用例必须用 `WithSwitcherGOOS` 显式固定 GOOS，不依赖运行平台；非 Windows 用例固定 `darwin`，Windows 设备 ID 用例固定 `windows`。回归说明见 `test_cases/host-service/regression/display_switch_test_goos_test_cases.md`。

## 能力采集与推送时序图
```ascii
     系统显示器           Provider            HostInfo            本地代理            桌面服务              界面
      Sunshine             被控端              Service             控制端              控制端
      能力文件
          |                   |                   |                   |                   |                   |
          | display.List 1 秒 |                   |                   |                   |                   |
          |<------------------|                   |                   |                   |                   |
          | 返回显示器列表    |                   |                   |                   |                   |
          |------------------>|                   |                   |                   |                   |
          | serverinfo 30 秒  |                   |                   |                   |                   |
          |<------------------|                   |                   |                   |                   |
          | 返回编码位        |                   |                   |                   |                   |
          |------------------>|                   |                   |                   |                   |
          | 读能力文件 30 秒  |                   |                   |                   |                   |
          |<------------------|                   |                   |                   |                   |
          | 返回 limits       |                   |                   |                   |                   |
          |------------------>|                   |                   |                   |                   |
          |                   | Equal 比较有变化  |                   |                   |                   |
          |                   | NotifyChanged     |                   |                   |                   |
          |                   |------------------>|                   |                   |                   |
          |                   |                   | WatchHostInfo 推送|                   |                   |
          |                   |                   |------------------>|                   |                   |
          |                   |                   |                   | WatchPeerHostInfo |                   |
          |                   |                   |                   |------------------>|                   |
          |                   |                   |                   |                   | quality.Compute   |
          |                   |                   |                   |                   | quality:options   |
          |                   |                   |                   |                   |------------------>|
```
- 箭头方向即消息方向，Provider 向系统、Sunshine 与能力文件发起查询并接收返回；三类来源各自轮询，只有 `display.Equal` 或 `proto.Equal` 判定有变化才调用 `NotifyChanged`。
- `HostInfoService.WatchHostInfo` 经 tailnet 到达控制端 desk-link 服务的 `ConnectionService.WatchPeerHostInfo`，订阅成功后先推送一次当前快照，之后每次变化推送完整 `HostInfo`。
- 桌面服务的 `streaming.Service` 对每条快照重新调用 `quality.Compute`，再由 Wails 事件 `quality:options` 通知界面，界面不自行计算。

## 切换显示器时序图
```ascii
        界面              桌面服务            本地代理            remoteapi           Switcher            Sunshine
                           控制端              控制端              被控端              被控端              Manager
          |                   |                   |                   |                   |                   |
          | SwitchDisplay     |                   |                   |                   |                   |
          |------------------>|                   |                   |                   |                   |
          |                   | 按目标显示器      |                   |                   |                   |
          |                   | 算出新选择        |                   |                   |                   |
          |                   | 停止 Moonlight    |                   |                   |                   |
          |                   | SwitchPeerDisplay |                   |                   |                   |
          |                   |------------------>|                   |                   |                   |
          |                   |                   | SwitchDisplay     |                   |                   |
          |                   |                   |------------------>|                   |                   |
          |                   |                   |                   | SwitchDisplay     |                   |
          |                   |                   |                   |------------------>|                   |
          |                   |                   |                   |                   | 转换 output_name  |
          |                   |                   |                   |                   | SetOutputName     |
          |                   |                   |                   |                   |------------------>|
          |                   |                   |                   |                   |                   | 重启 Sunshine
          |                   |                   |                   |                   | 返回成功或失败    |
          |                   |                   |                   |                   |<------------------|
          |                   |                   |                   |                   | 成功时记录显示器  |
          |                   |                   |                   | NotifyChanged     |                   |
          |                   |                   |                   |<------------------|                   |
          |                   |                   | WatchHostInfo 推送|                   |                   |
          |                   |                   |<------------------|                   |                   |
          |                   | WatchPeerHostInfo |                   |                   |                   |
          |                   |<------------------|                   |                   |                   |
          | quality:options   |                   |                   |                   |                   |
          |<------------------|                   |                   |                   |                   |
          |                   |                   |                   | 返回成功或失败    |                   |
          |                   |                   |                   |<------------------|                   |
          |                   |                   | 返回成功或失败    |                   |                   |
          |                   |                   |<------------------|                   |                   |
          |                   | 返回成功或失败    |                   |                   |                   |
          |                   |<------------------|                   |                   |                   |
          |                   | 成功时:新选择     |                   |                   |                   |
          |                   | 重启 Moonlight    |                   |                   |                   |
          |                   | 保存新显示器      |                   |                   |                   |
          |                   | 失败时:原画质     |                   |                   |                   |
          |                   | 重启 Moonlight    |                   |                   |                   |
          |                   | 不保存新显示器    |                   |                   |                   |
          | 返回新选项或错误  |                   |                   |                   |                   |
          |<------------------|                   |                   |                   |                   |
```
- 箭头方向即消息方向，标注 `返回` 的是调用的结果；`quality:options` 推送由 `NotifyChanged` 触发，与 `SwitchDisplay` 调用链逐层返回并行，两者先后不固定。
- 桌面服务先按目标显示器算出新画质选择（`streaming.Service.switchSessionDisplay`，`streaming/service.go:591` 起），再调用会话的 `RestreamWithSwitch`：先停止 Moonlight（`connector.go:498`），再调用 `SwitchPeerDisplay`（`connector.go:502`），最后重新启动 Moonlight。无论画质选择是否变化都重新串流，因为被控端重启 Sunshine 会中断串流。
- `SwitchPeerDisplay` 成功时用新选择重启 Moonlight，桌面服务保存新显示器并更新会话状态；失败时用原画质重启 Moonlight，不保存新显示器，向界面返回错误（`connector.go:502-510`、`streaming/service.go:641-646`）。重启 Moonlight 本身失败时同样返回错误且不保存新显示器。
- `NotifyChanged` 由 `Provider` 发出，`remoteapi` 的 `hostInfoService` 经 `WatchChanges` 收到后推送新的 `active_display_id`。
- `SetOutputName` 失败时 `Switcher` 返回错误，当前显示器不变，也不发送 `NotifyChanged`，`remoteapi` 映射为 `Unavailable`。
- 桌面服务只有在活动会话中才调用 `SwitchPeerDisplay`；没有会话时只记住所选显示器，下次申请会话带 `display_id`。
