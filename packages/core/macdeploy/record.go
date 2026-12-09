// 读写 macOS 部署时保存的安装记录
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package macdeploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var ErrRecordUntrusted = errors.New("安装记录的路径、归属或权限无法核验")

// InstallRecord 是部署时写入的安装记录，服务据此监视应用包。
type InstallRecord struct {
	AppBundlePath string    `json:"appBundlePath"`
	Version       string    `json:"version"`
	InstalledAt   time.Time `json:"installedAt"`
	// IsSunshineSkipped 为 true 表示部署时有意跳过 Sunshine，状态查询不再要求其 plist 与服务。
	IsSunshineSkipped  bool         `json:"isSunshineSkipped,omitempty"`
	SunshineUser       *ConsoleUser `json:"sunshineUser,omitempty"`
	SunshineSignature  string       `json:"sunshineSignature,omitempty"`
	SunshineExecutable string       `json:"sunshineExecutable,omitempty"`
}

// ReadInstallRecord 读取安装记录，文件不存在返回 ErrRecordMissing。
func ReadInstallRecord(layout Layout) (InstallRecord, error) {
	content, err := os.ReadFile(layout.InstallRecordFile())

	return parseInstallRecord(layout, content, err)
}

// ReadTrustedInstallRecord 从特权部署目录读取可作为运行身份依据的安装记录。
func ReadTrustedInstallRecord(layout Layout) (InstallRecord, error) {
	content, err := readTrustedInstallRecordFile(layout)

	return parseInstallRecord(layout, content, err)
}

// ReadSunshineInstallRecord 核验已部署 Sunshine 的安装记录及用户会话归属。
func ReadSunshineInstallRecord(layout Layout) (InstallRecord, error) {
	record, err := ReadTrustedInstallRecord(layout)
	if err != nil && !errors.Is(err, ErrRecordMissing) {
		return InstallRecord{}, err
	}

	if record.SunshineUser != nil {
		if !record.SunshineUser.IsValid() {
			return InstallRecord{}, fmt.Errorf("无法核验已登记的 Sunshine 运行用户: %w", ErrNoConsoleUser)
		}

		return record, nil
	}

	_, statErr := os.Lstat(layout.SunshineAgentPlist())
	if errors.Is(statErr, os.ErrNotExist) {
		return record, nil
	}

	if statErr != nil {
		return InstallRecord{}, fmt.Errorf("无法读取 Sunshine 用户服务文件: %w", statErr)
	}

	return InstallRecord{}, fmt.Errorf("无法核验现有 Sunshine 用户服务的归属: %w", ErrNoConsoleUser)
}

func parseInstallRecord(layout Layout, content []byte, err error) (InstallRecord, error) {
	if errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrRecordUntrusted) {
		return InstallRecord{}, fmt.Errorf("读取安装记录 %s: %w", layout.InstallRecordFile(), ErrRecordMissing)
	}

	if err != nil {
		return InstallRecord{}, fmt.Errorf("读取安装记录失败: %w", err)
	}

	var record InstallRecord

	err = json.Unmarshal(content, &record)
	if err != nil {
		return InstallRecord{}, fmt.Errorf("解析安装记录失败: %w", err)
	}

	return record, nil
}

// WriteInstallRecord 保存安装记录，先写临时文件再重命名，权限 0644。
func WriteInstallRecord(layout Layout, record InstallRecord) error {
	content, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("编码安装记录失败: %w", err)
	}

	return writeFileAtomic(layout.InstallRecordFile(), content)
}

// writeFileAtomic 先写同目录临时文件再重命名为目标文件，权限 0644。
func writeFileAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)

	err := os.MkdirAll(dir, 0o755)
	if err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
	}

	tempFile, err := os.CreateTemp(dir, filepath.Base(path)+".*.part")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	_, err = tempFile.Write(content)
	if err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入临时文件失败: %w", err)
	}

	err = tempFile.Close()
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("关闭临时文件失败: %w", err)
	}

	err = os.Chmod(tempPath, 0o644)
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置文件权限失败: %w", err)
	}

	err = os.Rename(tempPath, path)
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("重命名临时文件失败: %w", err)
	}

	return nil
}
