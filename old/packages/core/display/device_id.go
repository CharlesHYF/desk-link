// 按 libdisplaydevice 算法生成 Windows 显示器设备 ID，供 Sunshine output_name 使用
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// 设备 ID 按 RFC 4122 第 5 版 UUID 生成，命名空间为全零。
const (
	uuidByteCount       = 16
	uuidVersionMask     = 0x0F
	uuidVersionSha1     = 0x50
	uuidVariantMask     = 0x3F
	uuidVariantRfc4122  = 0x80
	instanceIDSeparator = '&'
)

// BuildWindowsDeviceID 按 libdisplaydevice 的 WinApiLayer::getDeviceId 生成 {uuid} 形式的设备 ID。
// 有 EDID 且实例 ID 至少含三个 & 时取 EDID 加实例 ID 稳定部分，否则取设备路径，结果为空表示设备路径也为空。
func BuildWindowsDeviceID(edid []byte, instanceID string, devicePath string) string {
	hashInput := buildStableDeviceIDData(edid, instanceID)

	if len(hashInput) == 0 {
		hashInput = encodeUTF16LE(utf16.Encode([]rune(devicePath)))
	}

	if len(hashInput) == 0 {
		return ""
	}

	return formatNameUUID(hashInput)
}

// buildStableDeviceIDData 拼接 EDID、实例 ID 第二个 & 之前与第三个 & 起的部分，不满足条件时返回 nil。
// libdisplaydevice 的实例 ID 缓冲区长度含结尾空字符，因此哈希输入末尾带两个零字节。
func buildStableDeviceIDData(edid []byte, instanceID string) []byte {
	if len(edid) == 0 || instanceID == "" {
		return nil
	}

	instanceUnits := utf16.Encode([]rune(instanceID))
	instanceUnits = append(instanceUnits, 0)

	firstIndex := indexOfUnit(instanceUnits, instanceIDSeparator, 0)
	if firstIndex < 0 {
		return nil
	}

	unstableIndex := indexOfUnit(instanceUnits, instanceIDSeparator, firstIndex+1)
	if unstableIndex < 0 {
		return nil
	}

	semiStableIndex := indexOfUnit(instanceUnits, instanceIDSeparator, unstableIndex+1)
	if semiStableIndex < 0 {
		return nil
	}

	hashInput := make([]byte, 0, len(edid)+len(instanceUnits)*2)
	hashInput = append(hashInput, edid...)
	hashInput = append(hashInput, encodeUTF16LE(instanceUnits[:unstableIndex])...)
	hashInput = append(hashInput, encodeUTF16LE(instanceUnits[semiStableIndex:])...)

	return hashInput
}

// indexOfUnit 从起点开始查找 UTF-16 码元，未找到返回 -1。
func indexOfUnit(units []uint16, target rune, start int) int {
	for index := start; index < len(units); index++ {
		if units[index] == uint16(target) {
			return index
		}
	}

	return -1
}

// encodeUTF16LE 把 UTF-16 码元按小端展开为字节，与 Windows wchar_t 的内存布局一致。
func encodeUTF16LE(units []uint16) []byte {
	encoded := make([]byte, len(units)*2)

	for index, unit := range units {
		binary.LittleEndian.PutUint16(encoded[index*2:], unit)
	}

	return encoded
}

// formatNameUUID 对全零命名空间加输入做 SHA1，取前 16 字节并写入版本与变体位，输出带花括号的小写 UUID。
func formatNameUUID(hashInput []byte) string {
	hasher := sha1.New()
	hasher.Write(make([]byte, uuidByteCount))
	hasher.Write(hashInput)

	digest := hasher.Sum(nil)[:uuidByteCount]
	digest[6] = digest[6]&uuidVersionMask | uuidVersionSha1
	digest[8] = digest[8]&uuidVariantMask | uuidVariantRfc4122

	return fmt.Sprintf("{%x-%x-%x-%x-%x}", digest[0:4], digest[4:6], digest[6:8], digest[8:10], digest[10:16])
}
