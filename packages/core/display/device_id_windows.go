// 在 Windows 上通过 SetupAPI 读取显示器 EDID 与实例 ID 并生成 libdisplaydevice 设备 ID
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SetupAPI 取值，来自 setupapi.h 与 winerror.h。
const (
	errorNoMoreItems      = 259
	registryReadAccess    = 0x20019
	edidValueName         = "EDID"
	interfaceDetailHeader = 4
	detailCbSize64        = 8
	detailCbSize32        = 6
)

// monitorInterfaceGUID 是监视器设备接口类 GUID_DEVINTERFACE_MONITOR。
var monitorInterfaceGUID = windows.GUID{
	Data1: 0xe6f07b5f,
	Data2: 0xee97,
	Data3: 0x4a90,
	Data4: [8]byte{0xb0, 0x76, 0x33, 0xf5, 0x7b, 0xf4, 0xea, 0xa7},
}

// deviceInterfaceData 对应 SP_DEVICE_INTERFACE_DATA。
type deviceInterfaceData struct {
	Size      uint32
	ClassGUID windows.GUID
	Flags     uint32
	Reserved  uintptr
}

// deviceInfoData 对应 SP_DEVINFO_DATA，布局与 windows.DevInfoData 相同，用于填写 x/sys 未导出的 Size。
type deviceInfoData struct {
	Size      uint32
	ClassGUID windows.GUID
	DevInst   uint32
	Reserved  uintptr
}

// 编译期校验结构体大小与 Windows SDK 一致，大小不符时无法编译。
var (
	_ [unsafe.Sizeof(deviceInfoData{}) - unsafe.Sizeof(windows.DevInfoData{})]byte
	_ [unsafe.Sizeof(windows.DevInfoData{}) - unsafe.Sizeof(deviceInfoData{})]byte
)

var (
	setupapi                         = windows.NewLazySystemDLL("setupapi.dll")
	procSetupDiEnumDeviceInterfaces  = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetInterfaceDetailW   = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	errMonitorLookupFinished         = errors.New("监视器枚举结束")
	errMonitorLookupDeviceDataFailed = errors.New("读取监视器设备数据失败")
)

// queryDeviceID 生成显示器路径目标对应的 libdisplaydevice 设备 ID，设备路径查询失败时返回空串。
func queryDeviceID(target pathTargetInfo) string {
	devicePath := queryMonitorDevicePath(target)
	if devicePath == "" {
		return ""
	}

	instanceID, edid, err := lookupMonitorInstance(devicePath)
	if err != nil {
		return BuildWindowsDeviceID(nil, "", devicePath)
	}

	return BuildWindowsDeviceID(edid, instanceID, devicePath)
}

// queryMonitorDevicePath 查询显示器目标的设备路径，失败时返回空串。
func queryMonitorDevicePath(target pathTargetInfo) string {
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

	return windows.UTF16ToString(request.MonitorDevicePath[:])
}

// lookupMonitorInstance 枚举监视器设备接口，找到设备路径相同的接口后返回实例 ID 与 EDID。
func lookupMonitorInstance(devicePath string) (string, []byte, error) {
	deviceInfoSet, err := windows.SetupDiGetClassDevsEx(&monitorInterfaceGUID, "", 0, windows.DIGCF_DEVICEINTERFACE, 0, "")
	if err != nil {
		return "", nil, err
	}

	defer windows.SetupDiDestroyDeviceInfoList(deviceInfoSet)

	for memberIndex := uint32(0); ; memberIndex++ {
		instanceID, edid, isMatched, err := readMonitorInterface(deviceInfoSet, memberIndex, devicePath)

		if errors.Is(err, errMonitorLookupFinished) || errors.Is(err, errMonitorLookupDeviceDataFailed) {
			return "", nil, err
		}

		if err != nil || !isMatched {
			continue
		}

		return instanceID, edid, nil
	}
}

// readMonitorInterface 读取第 memberIndex 个监视器接口，路径与目标不同时 isMatched 为 false。
// 枚举失败按结束处理，避免系统持续报错时无限循环。
func readMonitorInterface(deviceInfoSet windows.DevInfo, memberIndex uint32, devicePath string) (string, []byte, bool, error) {
	interfaceData := deviceInterfaceData{Size: uint32(unsafe.Sizeof(deviceInterfaceData{}))}

	isFound, _, callErr := procSetupDiEnumDeviceInterfaces.Call(
		uintptr(deviceInfoSet),
		0,
		uintptr(unsafe.Pointer(&monitorInterfaceGUID)),
		uintptr(memberIndex),
		uintptr(unsafe.Pointer(&interfaceData)),
	)
	if isFound == 0 {
		if errors.Is(callErr, syscall.Errno(errorNoMoreItems)) {
			return "", nil, false, errMonitorLookupFinished
		}

		return "", nil, false, errors.Join(errMonitorLookupFinished, callErr)
	}

	infoData := deviceInfoData{Size: uint32(unsafe.Sizeof(deviceInfoData{}))}

	interfacePath, err := readInterfacePath(deviceInfoSet, &interfaceData, &infoData)
	if err != nil {
		return "", nil, false, err
	}

	if !strings.EqualFold(interfacePath, devicePath) {
		return "", nil, false, nil
	}

	infoDataPointer := (*windows.DevInfoData)(unsafe.Pointer(&infoData))

	instanceID, err := windows.SetupDiGetDeviceInstanceId(deviceInfoSet, infoDataPointer)
	if err != nil || instanceID == "" {
		return "", nil, false, errMonitorLookupDeviceDataFailed
	}

	edid, err := readDeviceEdid(deviceInfoSet, infoDataPointer)
	if err != nil {
		return "", nil, false, errMonitorLookupDeviceDataFailed
	}

	return instanceID, edid, true, nil
}

// readInterfacePath 读取设备接口路径，并把对应的设备信息写入 infoData。
func readInterfacePath(deviceInfoSet windows.DevInfo, interfaceData *deviceInterfaceData, infoData *deviceInfoData) (string, error) {
	var requiredSize uint32

	procSetupDiGetInterfaceDetailW.Call(
		uintptr(deviceInfoSet),
		uintptr(unsafe.Pointer(interfaceData)),
		0,
		0,
		uintptr(unsafe.Pointer(&requiredSize)),
		0,
	)
	if requiredSize <= interfaceDetailHeader {
		return "", errMonitorLookupDeviceDataFailed
	}

	buffer := make([]uint32, (requiredSize+3)/4)
	buffer[0] = detailCbSize32

	if unsafe.Sizeof(uintptr(0)) == 8 {
		buffer[0] = detailCbSize64
	}

	isRead, _, callErr := procSetupDiGetInterfaceDetailW.Call(
		uintptr(deviceInfoSet),
		uintptr(unsafe.Pointer(interfaceData)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(requiredSize),
		0,
		uintptr(unsafe.Pointer(infoData)),
	)
	if isRead == 0 {
		return "", callErr
	}

	pathStart := (*uint16)(unsafe.Add(unsafe.Pointer(&buffer[0]), interfaceDetailHeader))

	return windows.UTF16PtrToString(pathStart), nil
}

// readDeviceEdid 读取设备注册表键下的 EDID 值。
func readDeviceEdid(deviceInfoSet windows.DevInfo, infoData *windows.DevInfoData) ([]byte, error) {
	registryKey, err := windows.SetupDiOpenDevRegKey(deviceInfoSet, infoData, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DEV, registryReadAccess)
	if err != nil {
		return nil, err
	}

	defer windows.RegCloseKey(registryKey)

	valueName, err := windows.UTF16PtrFromString(edidValueName)
	if err != nil {
		return nil, err
	}

	var requiredSize uint32

	if err := windows.RegQueryValueEx(registryKey, valueName, nil, nil, nil, &requiredSize); err != nil {
		return nil, err
	}

	if requiredSize == 0 {
		return nil, errMonitorLookupDeviceDataFailed
	}

	edid := make([]byte, requiredSize)

	if err := windows.RegQueryValueEx(registryKey, valueName, nil, nil, &edid[0], &requiredSize); err != nil {
		return nil, err
	}

	return edid[:requiredSize], nil
}
