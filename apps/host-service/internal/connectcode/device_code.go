// 首次启动时生成 9 位设备 ID 并保存在数据目录，之后每次启动读取同一个值
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
)

// DeviceCodeFileName 是数据目录下保存设备 ID 的文件名。
const DeviceCodeFileName = "device-id.json"

// corruptSuffix 是损坏的设备 ID 文件改名保留时追加的后缀。
const corruptSuffix = ".corrupt"

// deviceCodeRange 与 deviceCodeBase 让设备 ID 落在 100000000 到 999999999，首位不为 0。
const (
	deviceCodeRange = 900000000
	deviceCodeBase  = 100000000
)

// storedDeviceCode 是设备 ID 文件的内容。
type storedDeviceCode struct {
	DeviceCode string `json:"device_code"`
}

// LoadOrCreateDeviceCode 读取设备 ID，文件不存在时生成并保存；内容损坏时改名保留后重新生成，写入失败时返回错误。
func LoadOrCreateDeviceCode(path string) (string, error) {
	content, err := os.ReadFile(path)

	if err == nil {
		deviceCode, isValid := parseDeviceCodeFile(content)

		if isValid {
			return deviceCode, nil
		}

		slog.Error("设备 ID 文件已损坏，改名保留后重新生成", "path", path)

		if renameErr := os.Rename(path, path+corruptSuffix); renameErr != nil {
			slog.Warn("改名保留损坏的设备 ID 文件失败", "error", renameErr)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("读取设备 ID 失败: %w", err)
	}

	deviceCode, err := generateDeviceCodeFrom(rand.Reader)

	if err != nil {
		return "", err
	}

	if err := saveDeviceCode(path, deviceCode); err != nil {
		return "", err
	}

	return deviceCode, nil
}

// parseDeviceCodeFile 解析设备 ID 文件，内容不是合法的 9 位设备 ID 时第二个返回值为 false。
func parseDeviceCodeFile(content []byte) (string, bool) {
	var stored storedDeviceCode

	if err := json.Unmarshal(content, &stored); err != nil {
		return "", false
	}

	deviceCode, isValid := authproof.NormalizeDeviceCode(stored.DeviceCode)

	if !isValid || deviceCode != stored.DeviceCode {
		return "", false
	}

	return deviceCode, true
}

// generateDeviceCodeFrom 从 reader 均匀生成首位不为 0 的 9 位数字设备 ID。
func generateDeviceCodeFrom(reader io.Reader) (string, error) {
	number, err := rand.Int(reader, big.NewInt(deviceCodeRange))

	if err != nil {
		return "", fmt.Errorf("生成设备 ID 失败: %w", err)
	}

	return fmt.Sprintf("%d", number.Int64()+deviceCodeBase), nil
}

// saveDeviceCode 先写同目录临时文件再改名覆盖，避免中途失败留下半截文件。
func saveDeviceCode(path string, deviceCode string) error {
	content, err := json.Marshal(storedDeviceCode{DeviceCode: deviceCode})

	if err != nil {
		return fmt.Errorf("编码设备 ID 失败: %w", err)
	}

	directory := filepath.Dir(path)

	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("创建设备 ID 目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, ".device-id-*.tmp")

	if err != nil {
		return fmt.Errorf("创建设备 ID 临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()
	_, writeErr := tempFile.Write(content)
	chmodErr := tempFile.Chmod(settingsFileMode)
	closeErr := tempFile.Close()

	if err := errors.Join(writeErr, chmodErr, closeErr); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入设备 ID 失败: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("保存设备 ID 失败: %w", err)
	}

	return nil
}
