// 在 Windows 上通过 user32 的显示配置接口查询活动显示器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"context"
	"encoding/binary"
	"fmt"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 显示配置接口的取值，来自 wingdi.h。
const (
	qdcOnlyActivePaths            = 0x00000002
	errorInsufficientBuffer       = 122
	maxQueryRetryCount            = 5
	pathSupportVirtualMode        = 0x00000008
	modeInfoTypeSource            = 1
	invalidModeIndex              = 0xFFFFFFFF
	invalidVirtualModeIndex       = 0xFFFF
	deviceInfoGetSourceName       = 1
	deviceInfoGetTargetName       = 2
	deviceInfoGetTargetPreferred  = 3
	deviceInfoGetAdvancedColor    = 9
	advancedColorSupportedBit     = 0x1
	advancedColorEnabledBit       = 0x2
	dmFieldsPelsWidthHeight       = 0x00080000 | 0x00100000
	hardwareDefaultRefreshHzLimit = 1
)

// 结构体字节偏移，来自 wingdi.h 的内存布局。
const (
	sourceModePositionXOffset  = 12
	sourceModePositionYOffset  = 16
	targetModeVSyncOffset      = 16
	modeInfoUnionSize          = 48
	targetNameFriendlyNameSize = 64
	gdiDeviceNameSize          = 32
	devModeSize                = 220
)

// luid 是适配器的本地唯一标识。
type luid struct {
	LowPart  uint32
	HighPart int32
}

// deviceInfoHeader 是 DisplayConfigGetDeviceInfo 全部请求共用的头部。
type deviceInfoHeader struct {
	Type      uint32
	Size      uint32
	AdapterID luid
	ID        uint32
}

// pathSourceInfo 对应 DISPLAYCONFIG_PATH_SOURCE_INFO。
type pathSourceInfo struct {
	AdapterID   luid
	ID          uint32
	ModeInfoIdx uint32
	StatusFlags uint32
}

// pathTargetInfo 对应 DISPLAYCONFIG_PATH_TARGET_INFO。
type pathTargetInfo struct {
	AdapterID        luid
	ID               uint32
	ModeInfoIdx      uint32
	OutputTechnology uint32
	Rotation         uint32
	Scaling          uint32
	RefreshRate      [2]uint32
	ScanLineOrdering uint32
	TargetAvailable  int32
	StatusFlags      uint32
}

// pathInfo 对应 DISPLAYCONFIG_PATH_INFO。
type pathInfo struct {
	Source pathSourceInfo
	Target pathTargetInfo
	Flags  uint32
}

// modeInfo 对应 DISPLAYCONFIG_MODE_INFO，联合体部分按字节保存。
type modeInfo struct {
	InfoType  uint32
	ID        uint32
	AdapterID luid
	Union     [modeInfoUnionSize]byte
}

// sourceDeviceName 对应 DISPLAYCONFIG_SOURCE_DEVICE_NAME。
type sourceDeviceName struct {
	Header            deviceInfoHeader
	ViewGdiDeviceName [gdiDeviceNameSize]uint16
}

// targetDeviceName 对应 DISPLAYCONFIG_TARGET_DEVICE_NAME。
type targetDeviceName struct {
	Header              deviceInfoHeader
	Flags               uint32
	OutputTechnology    uint32
	EdidManufactureID   uint16
	EdidProductCodeID   uint16
	ConnectorInstance   uint32
	MonitorFriendlyName [targetNameFriendlyNameSize]uint16
	MonitorDevicePath   [128]uint16
}

// targetPreferredMode 对应 DISPLAYCONFIG_TARGET_PREFERRED_MODE。
type targetPreferredMode struct {
	Header     deviceInfoHeader
	Width      uint32
	Height     uint32
	Padding    uint32
	TargetMode [modeInfoUnionSize]byte
}

// advancedColorInfo 对应 DISPLAYCONFIG_GET_ADVANCED_COLOR_INFO。
type advancedColorInfo struct {
	Header              deviceInfoHeader
	Value               uint32
	ColorEncoding       uint32
	BitsPerColorChannel uint32
}

// devMode 对应 DEVMODEW 的显示器字段，其余字段保持原有布局。
type devMode struct {
	DeviceName       [32]uint16
	SpecVersion      uint16
	DriverVersion    uint16
	Size             uint16
	DriverExtra      uint16
	Fields           uint32
	PositionX        int32
	PositionY        int32
	DisplayOrient    uint32
	DisplayFixedOut  uint32
	Color            int16
	Duplex           int16
	YResolution      int16
	TTOption         int16
	Collate          int16
	FormName         [32]uint16
	LogPixels        uint16
	BitsPerPel       uint32
	PelsWidth        uint32
	PelsHeight       uint32
	DisplayFlags     uint32
	DisplayFrequency uint32
	Reserved         [8]uint32
}

// 编译期校验结构体大小与 Windows SDK 一致，大小不符时无法编译。
var (
	_ [unsafe.Sizeof(pathInfo{}) - 72]byte
	_ [72 - unsafe.Sizeof(pathInfo{})]byte
	_ [unsafe.Sizeof(modeInfo{}) - 64]byte
	_ [64 - unsafe.Sizeof(modeInfo{})]byte
	_ [unsafe.Sizeof(sourceDeviceName{}) - 84]byte
	_ [84 - unsafe.Sizeof(sourceDeviceName{})]byte
	_ [unsafe.Sizeof(targetDeviceName{}) - 420]byte
	_ [420 - unsafe.Sizeof(targetDeviceName{})]byte
	_ [unsafe.Sizeof(targetPreferredMode{}) - 80]byte
	_ [80 - unsafe.Sizeof(targetPreferredMode{})]byte
	_ [unsafe.Sizeof(advancedColorInfo{}) - 32]byte
	_ [32 - unsafe.Sizeof(advancedColorInfo{})]byte
	_ [unsafe.Sizeof(devMode{}) - devModeSize]byte
	_ [devModeSize - unsafe.Sizeof(devMode{})]byte
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procGetDisplayConfigBufSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig       = user32.NewProc("QueryDisplayConfig")
	procDisplayConfigGetInfo     = user32.NewProc("DisplayConfigGetDeviceInfo")
	procEnumDisplaySettingsExW   = user32.NewProc("EnumDisplaySettingsExW")
)

// queryDisplays 取活动显示路径，逐条组装显示器，同一源的镜像路径只保留第一条。
func queryDisplays(ctx context.Context) ([]Display, error) {
	paths, modes, err := queryActivePaths()
	if err != nil {
		return nil, err
	}

	displays := make([]Display, 0, len(paths))
	seenNames := make(map[string]bool, len(paths))

	for index, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		gdiName, err := queryGdiDeviceName(path.Source)
		if err != nil {
			return nil, err
		}

		if seenNames[gdiName] {
			continue
		}

		seenNames[gdiName] = true

		display, err := buildDisplay(ctx, path, modes, gdiName, index)
		if err != nil {
			return nil, err
		}

		displays = append(displays, display)
	}

	return displays, nil
}

// queryActivePaths 查询活动显示路径与模式表，缓冲区不足时重试。
func queryActivePaths() ([]pathInfo, []modeInfo, error) {
	for attempt := 0; attempt < maxQueryRetryCount; attempt++ {
		var pathCount, modeCount uint32

		rawCode, _, _ := procGetDisplayConfigBufSizes.Call(
			uintptr(qdcOnlyActivePaths),
			uintptr(unsafe.Pointer(&pathCount)),
			uintptr(unsafe.Pointer(&modeCount)),
		)
		code := uint32(rawCode)
		if code != 0 {
			return nil, nil, wrapSystemError("GetDisplayConfigBufferSizes", code)
		}

		if pathCount == 0 {
			return nil, nil, nil
		}

		paths := make([]pathInfo, pathCount)
		modes := make([]modeInfo, modeCount+1)

		rawCode, _, _ = procQueryDisplayConfig.Call(
			uintptr(qdcOnlyActivePaths),
			uintptr(unsafe.Pointer(&pathCount)),
			uintptr(unsafe.Pointer(&paths[0])),
			uintptr(unsafe.Pointer(&modeCount)),
			uintptr(unsafe.Pointer(&modes[0])),
			0,
		)
		code = uint32(rawCode)
		if code == errorInsufficientBuffer {
			continue
		}

		if code != 0 {
			return nil, nil, wrapSystemError("QueryDisplayConfig", code)
		}

		return paths[:pathCount], modes[:modeCount], nil
	}

	return nil, nil, fmt.Errorf("%w: QueryDisplayConfig 缓冲区重试 %d 次仍不足", ErrQueryFailed, maxQueryRetryCount)
}

// buildDisplay 组装一块显示器的名称、原生模式、模式列表与 HDR 状态。
func buildDisplay(ctx context.Context, path pathInfo, modes []modeInfo, gdiName string, index int) (Display, error) {
	friendlyName := queryFriendlyName(path.Target)

	display := Display{
		ID:         gdiName,
		DeviceID:   queryDeviceID(path.Target),
		Name:       buildDisplayName(friendlyName, gdiName, index),
		IsPrimary:  isPrimaryPath(path, modes),
		NativeMode: queryPreferredMode(path.Target),
	}
	display.IsHDRSupported, display.IsHDREnabled = queryAdvancedColor(path.Target)

	enumerated, err := enumerateModes(ctx, gdiName)
	if err != nil {
		return Display{}, err
	}

	display.Modes = enumerated

	return display, nil
}

// queryGdiDeviceName 查询源的 GDI 设备名，形如 \\.\DISPLAY1。
func queryGdiDeviceName(source pathSourceInfo) (string, error) {
	var request sourceDeviceName
	request.Header = deviceInfoHeader{
		Type:      deviceInfoGetSourceName,
		Size:      uint32(unsafe.Sizeof(request)),
		AdapterID: source.AdapterID,
		ID:        source.ID,
	}

	if code := getDeviceInfo(&request.Header); code != 0 {
		return "", wrapSystemError("DisplayConfigGetDeviceInfo(SOURCE_NAME)", code)
	}

	return windows.UTF16ToString(request.ViewGdiDeviceName[:]), nil
}

// queryFriendlyName 查询显示器友好名称，失败时返回空串由调用方降级。
func queryFriendlyName(target pathTargetInfo) string {
	var request targetDeviceName
	request.Header = deviceInfoHeader{
		Type:      deviceInfoGetTargetName,
		Size:      uint32(unsafe.Sizeof(request)),
		AdapterID: target.AdapterID,
		ID:        target.ID,
	}

	if code := getDeviceInfo(&request.Header); code != 0 {
		return ""
	}

	return windows.UTF16ToString(request.MonitorFriendlyName[:])
}

// queryPreferredMode 查询显示器首选(原生)模式，失败时返回零值由 Normalize 取像素最大的模式。
func queryPreferredMode(target pathTargetInfo) Mode {
	var request targetPreferredMode
	request.Header = deviceInfoHeader{
		Type:      deviceInfoGetTargetPreferred,
		Size:      uint32(unsafe.Sizeof(request)),
		AdapterID: target.AdapterID,
		ID:        target.ID,
	}

	if code := getDeviceInfo(&request.Header); code != 0 {
		return Mode{}
	}

	numerator := binary.LittleEndian.Uint32(request.TargetMode[targetModeVSyncOffset:])
	denominator := binary.LittleEndian.Uint32(request.TargetMode[targetModeVSyncOffset+4:])

	return Mode{
		Width:     request.Width,
		Height:    request.Height,
		RefreshHz: rationalToRefreshHz(numerator, denominator),
	}
}

// queryAdvancedColor 查询高级色彩状态，依次返回是否支持与是否开启，失败时都为 false。
func queryAdvancedColor(target pathTargetInfo) (bool, bool) {
	var request advancedColorInfo
	request.Header = deviceInfoHeader{
		Type:      deviceInfoGetAdvancedColor,
		Size:      uint32(unsafe.Sizeof(request)),
		AdapterID: target.AdapterID,
		ID:        target.ID,
	}

	if code := getDeviceInfo(&request.Header); code != 0 {
		return false, false
	}

	isSupported := request.Value&advancedColorSupportedBit != 0
	isEnabled := request.Value&advancedColorEnabledBit != 0

	return isSupported, isEnabled
}

// getDeviceInfo 调用 DisplayConfigGetDeviceInfo，返回系统错误码，0 表示成功。
func getDeviceInfo(header *deviceInfoHeader) uint32 {
	code, _, _ := procDisplayConfigGetInfo.Call(uintptr(unsafe.Pointer(header)))

	return uint32(code)
}

// enumerateModes 用 EnumDisplaySettingsExW 逐个列出指定 GDI 设备的显示模式。
func enumerateModes(ctx context.Context, gdiName string) ([]Mode, error) {
	deviceName, err := windows.UTF16PtrFromString(gdiName)
	if err != nil {
		return nil, fmt.Errorf("%w: 设备名无效: %w", ErrQueryFailed, err)
	}

	modes := make([]Mode, 0)

	for modeNumber := uint32(0); ; modeNumber++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		var current devMode
		current.Size = uint16(unsafe.Sizeof(current))

		isFound, _, _ := procEnumDisplaySettingsExW.Call(
			uintptr(unsafe.Pointer(deviceName)),
			uintptr(modeNumber),
			uintptr(unsafe.Pointer(&current)),
			0,
		)
		if isFound == 0 {
			break
		}

		if current.Fields&dmFieldsPelsWidthHeight != dmFieldsPelsWidthHeight {
			continue
		}

		refreshHz := current.DisplayFrequency
		if refreshHz <= hardwareDefaultRefreshHzLimit {
			refreshHz = 0
		}

		modes = append(modes, Mode{
			Width:     current.PelsWidth,
			Height:    current.PelsHeight,
			RefreshHz: refreshHz,
		})
	}

	return modes, nil
}

// isPrimaryPath 按源模式位置是否为 (0,0) 判断主屏。
func isPrimaryPath(path pathInfo, modes []modeInfo) bool {
	modeIndex, isValid := resolveSourceModeIndex(path)
	if !isValid || int(modeIndex) >= len(modes) {
		return false
	}

	mode := modes[modeIndex]
	if mode.InfoType != modeInfoTypeSource {
		return false
	}

	positionX := int32(binary.LittleEndian.Uint32(mode.Union[sourceModePositionXOffset:]))
	positionY := int32(binary.LittleEndian.Uint32(mode.Union[sourceModePositionYOffset:]))

	return positionX == 0 && positionY == 0
}

// resolveSourceModeIndex 解析路径源在模式表中的下标，支持虚拟模式下的拆分下标。
func resolveSourceModeIndex(path pathInfo) (uint32, bool) {
	modeIndex := path.Source.ModeInfoIdx

	if path.Flags&pathSupportVirtualMode != 0 {
		modeIndex >>= 16
		if modeIndex == invalidVirtualModeIndex {
			return 0, false
		}

		return modeIndex, true
	}

	if modeIndex == invalidModeIndex {
		return 0, false
	}

	return modeIndex, true
}

// rationalToRefreshHz 把分数形式的刷新率四舍五入为整数 Hz，分母为 0 时返回 0。
func rationalToRefreshHz(numerator uint32, denominator uint32) uint32 {
	if denominator == 0 {
		return 0
	}

	return uint32((uint64(numerator)*2 + uint64(denominator)) / (uint64(denominator) * 2))
}

// buildDisplayName 优先用友好名称，为空时按 GDI 设备名末尾的编号生成"显示器 n"。
func buildDisplayName(friendlyName string, gdiName string, index int) string {
	if friendlyName != "" {
		return friendlyName
	}

	digitStart := len(gdiName)
	for digitStart > 0 && gdiName[digitStart-1] >= '0' && gdiName[digitStart-1] <= '9' {
		digitStart--
	}

	number := index + 1
	if parsed, err := strconv.Atoi(gdiName[digitStart:]); err == nil {
		number = parsed
	}

	return fmt.Sprintf("显示器 %d", number)
}

// wrapSystemError 把系统返回的错误码包装为 ErrQueryFailed。
func wrapSystemError(apiName string, code uint32) error {
	return fmt.Errorf("%w: %s 返回错误码 %w", ErrQueryFailed, apiName, syscall.Errno(code))
}
