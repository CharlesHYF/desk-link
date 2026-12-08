// 读取 DeskLink 编码能力探测文件，给出各分辨率下编码器可达的最高帧率
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// capabilityFileName 是配置目录下编码能力文件名。
const capabilityFileName = "desklink-encoder-capabilities.json"

// capabilityFileVersion 是当前支持的能力文件版本。
const capabilityFileVersion = 1

// ErrCapabilityUnavailable 表示能力文件不存在、损坏、版本不符或内容无效，调用方按 4K 60 fps 兜底。
var ErrCapabilityUnavailable = errors.New("编码能力文件不可用")

// EncodeLimit 是编码器在某个分辨率下的最高帧率。
type EncodeLimit struct {
	Width  uint32 `json:"width"`
	Height uint32 `json:"height"`
	MaxFPS uint32 `json:"max_fps"`
}

// capabilityDocument 是能力文件的 JSON 结构。
type capabilityDocument struct {
	Version  int           `json:"version"`
	ProbedAt string        `json:"probed_at"`
	Limits   []EncodeLimit `json:"limits"`
}

// EncoderCapabilityFile 返回编码能力文件路径。
func (layout Layout) EncoderCapabilityFile() string {
	return filepath.Join(layout.configDir, capabilityFileName)
}

// ReadEncoderLimits 读取能力文件中的分辨率帧率上限，任何不可用情形都返回 ErrCapabilityUnavailable。
func ReadEncoderLimits(path string) ([]EncodeLimit, error) {
	content, err := os.ReadFile(path)

	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w: %w", path, err, ErrCapabilityUnavailable)
	}

	var document capabilityDocument

	if err := json.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w: %w", path, err, ErrCapabilityUnavailable)
	}

	if document.Version != capabilityFileVersion {
		return nil, fmt.Errorf("版本 %d 不受支持: %w", document.Version, ErrCapabilityUnavailable)
	}

	if len(document.Limits) == 0 {
		return nil, fmt.Errorf("limits 为空: %w", ErrCapabilityUnavailable)
	}

	for _, limit := range document.Limits {
		if limit.Width == 0 || limit.Height == 0 || limit.MaxFPS == 0 {
			return nil, fmt.Errorf("limits 含 0 值: %w", ErrCapabilityUnavailable)
		}
	}

	return document.Limits, nil
}
