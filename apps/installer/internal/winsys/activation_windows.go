// 配置 Windows 后台服务的命名管道启动触发器
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package winsys

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
)

type serviceTriggerInfo struct {
	count    uint32
	triggers *serviceTrigger
	reserved *byte
}

type serviceTrigger struct {
	eventType uint32
	action    uint32
	subtype   *windows.GUID
	itemCount uint32
	items     *serviceTriggerItem
}

type serviceTriggerItem struct {
	valueType uint32
	byteCount uint32
	value     *byte
}

const (
	serviceTriggerNetworkEndpoint = 6
	serviceTriggerStart           = 1
	serviceTriggerString          = 2
	maxServiceTriggerBuffer       = 8192
	maxServiceTriggerItemBytes    = 1024
)

// namedPipeEventGUID 是 Windows SDK 定义的 NAMED_PIPE_EVENT_GUID。
var namedPipeEventGUID = windows.GUID{
	Data1: 0x1f81d131,
	Data2: 0x3fac,
	Data3: 0x4537,
	Data4: [8]byte{0x9e, 0x0c, 0x7e, 0x7b, 0x0c, 0x2f, 0x4b, 0x55},
}

// EnableRuntimeActivation 确保指定服务注册后台启动触发器。
func (serviceController) EnableRuntimeActivation(name string) (bool, error) {
	return setNamedPipeTrigger(name, localapi.RuntimeActivationPipeName, true)
}

// DisableRuntimeActivation 删除后台启动触发器并保留服务的其它触发器。
func (serviceController) DisableRuntimeActivation(name string) error {
	_, err := setNamedPipeTrigger(name, localapi.RuntimeActivationPipeName, false)
	return err
}

func setNamedPipeTrigger(name string, path string, shouldEnable bool) (hasChanged bool, changeErr error) {
	pipeName, hasLocalPrefix := strings.CutPrefix(path, `\\.\pipe\`)
	if !hasLocalPrefix || pipeName == "" {
		return false, errors.New("后台激活管道缺少本机路径")
	}

	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, err
	}

	defer func() { changeErr = errors.Join(changeErr, manager.Disconnect()) }()
	service, err := openService(manager, name, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_CHANGE_CONFIG)
	if err != nil {
		return false, fmt.Errorf("打开服务 %s 的触发器配置失败: %w", name, mapAccessDenied(err))
	}

	defer func() { changeErr = errors.Join(changeErr, service.Close()) }()
	triggers, buffer, err := queryServiceTriggers(service)
	if err != nil {
		return false, err
	}

	defer runtime.KeepAlive(buffer)
	for index, trigger := range triggers {
		if !isNamedPipeTrigger(trigger, pipeName) {
			continue
		}

		if shouldEnable {
			return false, nil
		}

		err := updateServiceTriggers(service, append(triggers[:index], triggers[index+1:]...))
		return err == nil, err
	}

	if !shouldEnable {
		return false, nil
	}

	trigger, err := buildNamedPipeTrigger(pipeName)
	if err != nil {
		return false, err
	}

	err = updateServiceTriggers(service, append(triggers, trigger))
	return err == nil, err
}

func queryServiceTriggers(service *mgr.Service) ([]serviceTrigger, []byte, error) {
	buffer := make([]byte, maxServiceTriggerBuffer)
	var requiredBytes uint32
	if err := windows.QueryServiceConfig2(service.Handle, windows.SERVICE_CONFIG_TRIGGER_INFO, &buffer[0],
		uint32(len(buffer)), &requiredBytes); err != nil {
		return nil, nil, fmt.Errorf("查询服务 %s 的触发器失败: %w", service.Name, err)
	}

	info := (*serviceTriggerInfo)(unsafe.Pointer(&buffer[0]))
	return unsafe.Slice(info.triggers, info.count), buffer, nil
}

func isNamedPipeTrigger(trigger serviceTrigger, pipeName string) bool {
	if trigger.eventType != serviceTriggerNetworkEndpoint || trigger.action != serviceTriggerStart ||
		trigger.subtype == nil || *trigger.subtype != namedPipeEventGUID || trigger.itemCount != 1 || trigger.items == nil {
		return false
	}

	item := trigger.items
	if item.valueType != serviceTriggerString || item.value == nil || item.byteCount < 2 ||
		item.byteCount%2 != 0 || item.byteCount > maxServiceTriggerItemBytes {
		return false
	}

	value := unsafe.Slice((*uint16)(unsafe.Pointer(item.value)), item.byteCount/2)
	return windows.UTF16ToString(value) == pipeName
}

func buildNamedPipeTrigger(pipeName string) (serviceTrigger, error) {
	value, err := windows.UTF16FromString(pipeName)
	if err != nil {
		return serviceTrigger{}, fmt.Errorf("编码后台激活管道名失败: %w", err)
	}

	return serviceTrigger{
		eventType: serviceTriggerNetworkEndpoint,
		action:    serviceTriggerStart,
		subtype:   &namedPipeEventGUID,
		itemCount: 1,
		items: &serviceTriggerItem{
			valueType: serviceTriggerString,
			byteCount: uint32(len(value)) * uint32(unsafe.Sizeof(value[0])),
			value:     (*byte)(unsafe.Pointer(&value[0])),
		},
	}, nil
}

func updateServiceTriggers(service *mgr.Service, triggers []serviceTrigger) error {
	info := serviceTriggerInfo{count: uint32(len(triggers))}
	if len(triggers) != 0 {
		info.triggers = &triggers[0]
	}
	if err := windows.ChangeServiceConfig2(service.Handle, windows.SERVICE_CONFIG_TRIGGER_INFO,
		(*byte)(unsafe.Pointer(&info))); err != nil {
		return fmt.Errorf("更新服务 %s 的触发器失败: %w", service.Name, mapAccessDenied(err))
	}

	return nil
}
