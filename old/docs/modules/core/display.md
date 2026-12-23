# 显示器查询（display）
> 模块职责：直接向操作系统查询本机活动显示器、显示模式、原生分辨率与 HDR 状态
> 所属库：packages/core/display
> 关联应用：apps/host-service（被控端上报 `GetHostInfo`）、apps/desktop（控制端判断本机屏幕）
> 需求来源：docs/prd.md 3.6 能力上报、docs/notes.md T20、T22

## 功能描述
| 功能 | 说明 |
| --- | --- |
| 查询显示器 | 返回当前活动显示器，主屏排第一，其余按 ID 升序；镜像显示器只返回一条 |
| 归一化 | 模式按宽、高、刷新率降序去重；刷新率四舍五入为整数，0 按 60；缺失原生模式时取像素最大的模式；最高刷新率只看原生分辨率下的模式 |
| 变化比较 | `Equal` 按顺序逐字段比较两次查询结果，供调用方轮询判断显示器是否变化 |

## 接口信息
### 包 `display`
| 对象 | 说明 |
| --- | --- |
| `type Mode struct{ Width, Height, RefreshHz uint32 }` | 显示模式，宽高为像素，刷新率为整数 Hz |
| `type Display struct` | 字段：`ID`、`Name`、`IsPrimary`、`NativeMode`、`Modes`、`MaxRefreshHz`、`IsHDREnabled`、`IsHDRSupported` |
| `func List(ctx context.Context) ([]Display, error)` | 查询并归一化当前活动显示器 |
| `func Normalize(raw []Display) []Display` | 纯 Go 归一化，不修改入参，全平台可测 |
| `func Equal(left, right []Display) bool` | 比较两次查询结果 |
| `func BuildWindowsDeviceID(edid []byte, instanceID, devicePath string) string` | 纯 Go 生成 Windows 设备 ID，全平台可测 |
| `ErrUnsupported` | 当前系统没有查询实现（Windows 与 macOS 之外） |
| `ErrQueryFailed` | 系统接口调用失败，用 `errors.Is` 判断，底层错误一并包装 |

### 字段说明
| 字段 | 说明 |
| --- | --- |
| ID | Windows 为 GDI 设备名（`\\.\DISPLAY1`），macOS 为 CGDirectDisplayID 的十进制字符串 |
| DeviceID | 仅 Windows 填写：按 libdisplaydevice 算法生成的 `{uuid}` 设备 ID，Sunshine 的 `output_name` 只认它；其他系统为空 |
| Name | 系统给出的显示器名称；Windows 取不到友好名称时为"显示器 n" |
| NativeMode | 原生模式；Windows 取首选模式，macOS 取带原生标记的模式 |
| Modes | 去重后的全部模式；macOS 含高分屏缩放用的大于原生像素的模式，选择可用档位时由调用方按原生分辨率过滤 |
| MaxRefreshHz | 与原生分辨率相同的模式中的最高刷新率，原生模式自身也参与比较 |
| IsHDRSupported、IsHDREnabled | Windows 取高级色彩的支持与开启位；macOS 屏幕最大潜在扩展动态范围分量大于 1 时二者都为 true |

### 入参与返回
`List` 的 ctx 用于取消，调用前与系统调用返回后各检查一次。没有任何活动显示器时返回空切片与 nil。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrUnsupported` | Windows 与 macOS 之外的系统 | 调用方上报"无法获取显示器信息" |
| `ErrQueryFailed` | 系统接口返回错误码 | 调用方记录日志并沿用上一次结果 |
| `ctx.Err()` | ctx 取消或超时 | 原样返回 |

## 平台实现
```ascii
+------+     +---------------+     +-----------+     +----------+
| List | --> | queryDisplays | --> | Normalize | --> | 主屏排序 |
+------+     +---------------+     +-----------+     +----------+
                     |
        .------------+-----------.
        |                        |
        v                        v
+----------------+     +-------------------+
| Windows user32 |     | macOS Objective-C |
+----------------+     +-------------------+
```

### Windows
不使用 cgo，经 `golang.org/x/sys/windows` 的 LazyDLL 调用 user32。
1. `GetDisplayConfigBufferSizes` 与 `QueryDisplayConfig(QDC_ONLY_ACTIVE_PATHS)` 取活动路径与模式表，缓冲区不足时重试。
2. `DisplayConfigGetDeviceInfo`：`SOURCE_NAME` 取 GDI 设备名作为 ID，`TARGET_NAME` 取友好名称，`TARGET_PREFERRED_MODE` 取原生模式，`GET_ADVANCED_COLOR_INFO` 取 HDR 状态。
3. 同一 GDI 设备名出现在多条路径上时视为镜像，只保留第一条。
4. `EnumDisplaySettingsExW` 从 0 递增序号列出模式，`dmDisplayFrequency` 为 0 或 1（硬件默认）时记为 0，由归一化按 60 处理。
5. 主屏按源模式位置 (0,0) 判断。
6. 结构体大小在编译期与 Windows SDK 比对，不符无法编译。
7. 设备 ID：`TARGET_NAME` 取设备路径，SetupAPI 在监视器接口类下找到同路径接口，读实例 ID 与注册表 `EDID`，交给 `BuildWindowsDeviceID` 生成 `DeviceID`；读取失败时按设备路径生成。算法与依据见 docs/modules/host-service/hostinfo.md 的调研依据。

### macOS
cgo 加 Objective-C（`display_darwin.m`），链接 CoreGraphics、AppKit、Foundation。
1. `CGGetActiveDisplayList` 取活动显示器，活动列表可能包含镜像组成员；对 `CGDisplayMirrorsDisplay` 不为 `kCGNullDirectDisplay` 的从属镜像显示器跳过，镜像组只保留主镜像一块。
2. `CGDisplayCopyAllDisplayModes` 带 `kCGDisplayShowDuplicateLowResolutionModes`，用 `CGDisplayModeGetPixelWidth/Height` 取像素宽高，刷新率四舍五入。
3. 原生模式取 `kDisplayModeNativeFlag` 标记的模式，没有则由归一化取像素最大的模式。
4. 名称取 `NSScreen.localizedName`；`maximumPotentialExtendedDynamicRangeColorComponentValue > 1` 视为 HDR 支持且已开启。
5. Objective-C 返回按行制表符文本，Go 侧解析，避免在 cgo 边界传递结构体与指针数组。

### 其他系统
返回 `ErrUnsupported`。

## 调研依据
| 项 | 来源 | 取舍 |
| --- | --- | --- |
| 活动显示路径 | https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-querydisplayconfig | 用 `QDC_ONLY_ACTIVE_PATHS` 只取活动路径，镜像显示器会产生共享同一源的多条路径，按 GDI 名去重 |
| 设备信息 | https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-displayconfiggetdeviceinfo | 请求类型 1、2、3、9 分别对应源名称、目标名称、首选模式、高级色彩信息 |
| 高级色彩 | https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-displayconfig_get_advanced_color_info | `advancedColorSupported` 含 HDR 与宽色域，按需求直接映射为 HDR 支持；新版 `GET_ADVANCED_COLOR_INFO_2` 区分更细，需 Windows 11 24H2，暂不采用 |
| 模式枚举 | https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-enumdisplaysettingsexw | 不加 `EDS_RAWMODE`，只列显示器直接支持的模式；序号从 0 递增至返回 0 |
| 设备 ID | libdisplaydevice `src/windows/win_api_layer.cpp:564-602`、`405-431` | 与 Sunshine 的 `getDeviceId` 同一算法：EDID 加实例 ID 稳定部分做 SHA1 UUID，实例 ID 末尾含空字符，取不到时退回设备路径 |
| 不用 cgo | https://pkg.go.dev/golang.org/x/sys/windows | LazyDLL 延迟加载 user32，Windows 构建不需要 C 工具链 |
| macOS 显示列表 | https://developer.apple.com/documentation/coregraphics/cgdisplaycopyalldisplaymodes(_:_:) | 带重复低分辨率选项才能列出高分屏的全部缩放模式；Apple 文档页面抓取只拿到标题，接口行为以本机实测为准 |
| macOS HDR | https://developer.apple.com/documentation/appkit/nsscreen/maximumpotentialextendeddynamicrangecolorcomponentvalue | 只能得到"潜在"动态范围，无法区分支持与当前开启，所以支持与开启取同一值 |
| 刷新率取整 | 本机实测与接口文档 | macOS 刷新率为浮点（如 59.94），四舍五入为整数；系统给 0 表示不可得，按 60 处理 |

### 待实测
| 项 | 说明 |
| --- | --- |
| 守护进程下 CoreGraphics 是否可用 | 被控端 host-service 以 LaunchAgent 或 LaunchDaemon 运行时，没有登录会话可能取不到显示器或 NSScreen 名称与 HDR，需在真机无人登录与锁屏状态下实测；取不到时返回空切片 |
| macOS ProMotion 屏刷新率 | 内置 120 Hz 屏的模式刷新率在本机查询里报告为 60，需确认可变刷新率下 `CGDisplayModeGetRefreshRate` 的取值 |
| Windows 真机 | 本库的 Windows 实现只通过交叉编译与 vet，需在真机核对多显示器、镜像、HDR 开关、虚拟显示器下的结果 |
| macOS HDR 开启状态 | 需对比系统设置里 HDR 开关切换前后的取值，确认是否需要改用 `NSScreen.maximumExtendedDynamicRangeColorComponentValue` 判断当前开启 |
