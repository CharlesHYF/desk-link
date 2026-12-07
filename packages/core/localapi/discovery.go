// 本地接口发现文件的生成、写入与读取
// 创建日期：2026-12-04
// 修改日期：2026-12-08

// Package localapi 提供桌面界面与本机 desk-link 服务之间本地接口的令牌、发现文件、请求校验与客户端。
package localapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"time"
)

// DiscoveryFileName 是数据目录下保存本地接口地址与令牌的文件名。
const DiscoveryFileName = "local-api.json"

// fileBusyRetryTimeout 是读取或替换发现文件的最长重试时间，Windows 上另一方打开文件时会暂时被拒绝。
const fileBusyRetryTimeout = 2 * time.Second

// fileBusyRetryInterval 是读取或替换失败后再次尝试前的等待时间。
const fileBusyRetryInterval = 10 * time.Millisecond

// tokenByteLength 是访问令牌的随机字节数，十六进制编码后为 64 个字符。
const tokenByteLength = 32

// discoveryFileMode 限制发现文件只有所有者可读写。
const discoveryFileMode = 0o600

// DiscoveryAccess 是发现文件写入后的权限与属组，服务以系统账户运行而界面以普通用户运行时用它开放读取。
type DiscoveryAccess struct {
	// Mode 是文件权限，为 0 时使用 0600。
	Mode os.FileMode
	// GroupName 是文件属组名，为空时保持创建者的默认属组，Windows 不支持。
	GroupName string
}

// ErrInvalidDiscovery 表示发现文件内容缺少地址或令牌。
var ErrInvalidDiscovery = errors.New("本地接口发现文件无效")

// Discovery 是本地接口的访问信息，由服务启动时写入，界面启动时读取。
type Discovery struct {
	// Address 是服务监听的回环地址，形如 127.0.0.1:50321。
	Address string `json:"address"`
	// Token 是访问令牌，每次服务启动重新生成。
	Token string `json:"token"`
}

// GenerateToken 生成随机访问令牌。
func GenerateToken() (string, error) {
	buffer := make([]byte, tokenByteLength)

	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成访问令牌失败: %w", err)
	}

	return hex.EncodeToString(buffer), nil
}

// WriteDiscovery 原子写入发现文件，权限 0600，写入失败时不留下半个文件。
func WriteDiscovery(path string, discovery Discovery) error {
	return WriteDiscoveryWithAccess(path, discovery, DiscoveryAccess{})
}

// WriteDiscoveryWithAccess 原子写入发现文件，并在替换前把权限与属组设为 access 指定的值。
// 每次写入都重新设置，因为替换会产生新文件，之前的权限与属组不会保留。
func WriteDiscoveryWithAccess(path string, discovery Discovery, access DiscoveryAccess) error {
	if discovery.Address == "" || discovery.Token == "" {
		return fmt.Errorf("地址与令牌不能为空: %w", ErrInvalidDiscovery)
	}

	content, err := json.Marshal(discovery)

	if err != nil {
		return fmt.Errorf("序列化发现文件失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建发现文件目录失败: %w", err)
	}

	temporaryPath := path + ".new"

	if err := os.WriteFile(temporaryPath, content, discoveryFileMode); err != nil {
		return fmt.Errorf("写入发现文件失败: %w", err)
	}

	if err := applyAccess(temporaryPath, access); err != nil {
		_ = os.Remove(temporaryPath)

		return err
	}

	if err := retryWhileFileBusy(func() error { return os.Rename(temporaryPath, path) }); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("替换发现文件失败: %w", err)
	}

	return nil
}

// applyAccess 设置文件权限与属组，权限先按 access 或默认值设置，再改属组。
func applyAccess(path string, access DiscoveryAccess) error {
	mode := access.Mode

	if mode == 0 {
		mode = discoveryFileMode
	}

	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("设置发现文件权限失败: %w", err)
	}

	if access.GroupName == "" {
		return nil
	}

	group, err := user.LookupGroup(access.GroupName)

	if err != nil {
		return fmt.Errorf("查找属组 %s 失败: %w", access.GroupName, err)
	}

	groupID, err := strconv.Atoi(group.Gid)

	if err != nil {
		return fmt.Errorf("属组 %s 的编号无效: %w", access.GroupName, err)
	}

	if err := os.Chown(path, -1, groupID); err != nil {
		return fmt.Errorf("设置发现文件属组失败: %w", err)
	}

	return nil
}

// ReadDiscovery 读取并校验发现文件。
func ReadDiscovery(path string) (Discovery, error) {
	var content []byte

	err := retryWhileFileBusy(func() error {
		var readErr error
		content, readErr = os.ReadFile(path)

		return readErr
	})

	if err != nil {
		return Discovery{}, fmt.Errorf("读取发现文件失败: %w", err)
	}

	var discovery Discovery

	if err := json.Unmarshal(content, &discovery); err != nil {
		return Discovery{}, fmt.Errorf("解析发现文件失败: %w", ErrInvalidDiscovery)
	}

	if discovery.Address == "" || discovery.Token == "" {
		return Discovery{}, fmt.Errorf("缺少地址或令牌: %w", ErrInvalidDiscovery)
	}

	return discovery, nil
}

// retryWhileFileBusy 在限定时间内重试文件操作，文件不存在时立即返回，跳过另一方短暂打开文件导致的失败。
func retryWhileFileBusy(operation func() error) error {
	deadline := time.Now().Add(fileBusyRetryTimeout)

	for {
		err := operation()

		if err == nil || errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			return err
		}

		time.Sleep(fileBusyRetryInterval)
	}
}

// RemoveDiscovery 删除发现文件，文件不存在时不报错。
func RemoveDiscovery(path string) error {
	err := os.Remove(path)

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除发现文件失败: %w", err)
	}

	return nil
}
