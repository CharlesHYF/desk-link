// 查询本机显示器与显示模式，供被控端上报能力与控制端判断本机屏幕
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"context"
	"errors"
	"sort"
)

// ErrUnsupported 表示当前操作系统没有显示器查询实现。
var ErrUnsupported = errors.New("当前系统不支持查询显示器")

// ErrQueryFailed 表示调用系统接口查询显示器失败，底层错误被一并包装。
var ErrQueryFailed = errors.New("查询显示器失败")

// Mode 是一个显示模式，宽高为像素，刷新率为整数 Hz。
type Mode struct {
	Width     uint32
	Height    uint32
	RefreshHz uint32
}

// Display 是一块活动显示器及其能力。
type Display struct {
	ID string

	// DeviceID 仅 Windows 填写，是 libdisplaydevice 的 {uuid} 设备 ID，Sunshine 的 output_name 只认它。
	DeviceID       string
	Name           string
	IsPrimary      bool
	NativeMode     Mode
	Modes          []Mode
	MaxRefreshHz   uint32
	IsHDREnabled   bool
	IsHDRSupported bool
}

// List 返回当前活动显示器，主屏排第一，其余按 ID 排序。
// 没有活动显示器时返回空切片与 nil，ctx 取消时返回 ctx.Err()。
func List(ctx context.Context) ([]Display, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rawDisplays, err := queryDisplays(ctx)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	displays := Normalize(rawDisplays)
	sortDisplays(displays)

	return displays, nil
}

// sortDisplays 把主屏排到最前，其余显示器按 ID 升序排列。
func sortDisplays(displays []Display) {
	sort.SliceStable(displays, func(left int, right int) bool {
		if displays[left].IsPrimary != displays[right].IsPrimary {
			return displays[left].IsPrimary
		}

		return displays[left].ID < displays[right].ID
	})
}
