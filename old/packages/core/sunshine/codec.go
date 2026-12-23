// 解析 Sunshine serverinfo 的 ServerCodecModeSupport 位掩码为视频格式列表
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

// 位定义取自 moonlight-common-c 的 SCM_* 常量，4:4:4 相关位不参与解析。
const (
	codecMaskH264       = 0x1
	codecMaskHEVC       = 0x100
	codecMaskHEVCMain10 = 0x200
	codecMaskAV1Main8   = 0x10000
	codecMaskAV1Main10  = 0x20000
)

// 视频格式名称，与 proto VideoCodec 的映射在调用方完成。
const (
	CodecNameH264 = "H.264"
	CodecNameHEVC = "HEVC"
	CodecNameAV1  = "AV1"
)

// CodecMode 是一种视频格式及其是否支持 10 位。
type CodecMode struct {
	Codec         string
	Supports10Bit bool
}

// ParseCodecModeSupport 把位掩码解析为按 H.264、HEVC、AV1 排列的格式列表，mask 为 0 返回空。
// 只有 MAIN10 位时也视为支持该格式。
func ParseCodecModeSupport(mask int) []CodecMode {
	modes := make([]CodecMode, 0, 3)

	if mask&codecMaskH264 != 0 {
		modes = append(modes, CodecMode{Codec: CodecNameH264})
	}

	if mask&(codecMaskHEVC|codecMaskHEVCMain10) != 0 {
		modes = append(modes, CodecMode{
			Codec:         CodecNameHEVC,
			Supports10Bit: mask&codecMaskHEVCMain10 != 0,
		})
	}

	if mask&(codecMaskAV1Main8|codecMaskAV1Main10) != 0 {
		modes = append(modes, CodecMode{
			Codec:         CodecNameAV1,
			Supports10Bit: mask&codecMaskAV1Main10 != 0,
		})
	}

	return modes
}
