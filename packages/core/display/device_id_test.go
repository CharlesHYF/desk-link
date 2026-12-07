// Windows 显示器设备 ID 生成算法的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	testInstanceID  = `DISPLAY\ACI27EC\5&4FD2DE4&5&UID4352`
	testDevicePath  = `\\?\DISPLAY#ACI27EC#5&4fd2de4&5&uid4352#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`
	testEdidByteNum = 128
)

var deviceIDPattern = regexp.MustCompile(`^\{[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\}$`)

func buildTestEdid() []byte {
	edid := make([]byte, testEdidByteNum)

	for index := range edid {
		edid[index] = byte(index)
	}

	return edid
}

func TestBuildWindowsDeviceIDUsesEdidAndStableInstanceIDPart(t *testing.T) {
	deviceID := BuildWindowsDeviceID(buildTestEdid(), testInstanceID, testDevicePath)

	assert.Equal(t, "{21fcc300-cc06-599f-bda6-d571761763c1}", deviceID)
	assert.Regexp(t, deviceIDPattern, deviceID)
}

func TestBuildWindowsDeviceIDIgnoresRotatingCounterPart(t *testing.T) {
	rebootedInstanceID := `DISPLAY\ACI27EC\5&4FD2DE4&9&UID4352`

	deviceID := BuildWindowsDeviceID(buildTestEdid(), testInstanceID, testDevicePath)
	rebootedDeviceID := BuildWindowsDeviceID(buildTestEdid(), rebootedInstanceID, testDevicePath)

	assert.Equal(t, deviceID, rebootedDeviceID)
}

func TestBuildWindowsDeviceIDChangesWithGpuPortPart(t *testing.T) {
	movedPortInstanceID := `DISPLAY\ACI27EC\5&4FD2DE4&5&UID4353`

	deviceID := BuildWindowsDeviceID(buildTestEdid(), testInstanceID, testDevicePath)
	movedDeviceID := BuildWindowsDeviceID(buildTestEdid(), movedPortInstanceID, testDevicePath)

	assert.NotEqual(t, deviceID, movedDeviceID)
}

func TestBuildWindowsDeviceIDFallsBackToDevicePath(t *testing.T) {
	tests := []struct {
		name       string
		edid       []byte
		instanceID string
	}{
		{name: "没有 EDID", edid: nil, instanceID: testInstanceID},
		{name: "没有实例 ID", edid: buildTestEdid(), instanceID: ""},
		{name: "实例 ID 只有两个分隔符", edid: buildTestEdid(), instanceID: `DISPLAY\ACI27EC\5&4FD2DE4&5`},
		{name: "实例 ID 没有分隔符", edid: buildTestEdid(), instanceID: `DISPLAY\ACI27EC\UID4352`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deviceID := BuildWindowsDeviceID(test.edid, test.instanceID, testDevicePath)

			assert.Equal(t, "{5e7248be-2ebe-5299-b1f3-134cbe3b3741}", deviceID)
		})
	}
}

func TestBuildWindowsDeviceIDReturnsEmptyWithoutAnyInput(t *testing.T) {
	assert.Empty(t, BuildWindowsDeviceID(nil, "", ""))
}
