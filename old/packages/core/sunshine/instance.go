// 读取与保存 DeskLink 访问本机 Sunshine 管理接口的凭据与上次基准端口
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package sunshine

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// passwordByteCount 是随机密码的字节数，十六进制编码后为 32 位。
const passwordByteCount = 16

// Instance 是 DeskLink 自己保存的实例信息。
type Instance struct {
	Username string `json:"username"`
	Password string `json:"password"`
	LastBase int    `json:"lastBase"`
}

// LoadOrCreateInstance 读取实例信息，文件不存在时生成凭据并保存。
func (layout Layout) LoadOrCreateInstance() (Instance, error) {
	content, err := os.ReadFile(layout.InstanceFile())

	if errors.Is(err, os.ErrNotExist) {
		return layout.createInstance()
	}

	if err != nil {
		return Instance{}, fmt.Errorf("读取实例信息失败: %w", err)
	}

	var instance Instance

	if err := json.Unmarshal(content, &instance); err != nil {
		return Instance{}, fmt.Errorf("解析实例信息失败: %w", err)
	}

	if instance.Username == "" || instance.Password == "" {
		return Instance{}, fmt.Errorf("实例信息缺少用户名或密码: %w", ErrCredentialsFailed)
	}

	return instance, nil
}

// SaveInstance 原子保存实例信息。
func (layout Layout) SaveInstance(instance Instance) error {
	content, err := json.Marshal(instance)

	if err != nil {
		return fmt.Errorf("序列化实例信息失败: %w", err)
	}

	if err := layout.EnsureDirs(); err != nil {
		return err
	}

	return writeFileAtomic(layout.InstanceFile(), content, filePermission)
}

// createInstance 生成随机密码并保存新的实例信息。
func (layout Layout) createInstance() (Instance, error) {
	password, err := generatePassword()

	if err != nil {
		return Instance{}, err
	}

	instance := Instance{
		Username: InstanceUsername,
		Password: password,
	}

	if err := layout.SaveInstance(instance); err != nil {
		return Instance{}, err
	}

	return instance, nil
}

// generatePassword 用系统随机数生成十六进制密码。
func generatePassword() (string, error) {
	randomBytes := make([]byte, passwordByteCount)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("生成随机密码失败: %w", err)
	}

	return hex.EncodeToString(randomBytes), nil
}
