// 固定密码的格式校验、argon2id 哈希生成与哈希串解析
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package connectcode

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
)

// MinPasswordLength 与 MaxPasswordLength 是固定密码允许的字符数范围。
const (
	MinPasswordLength = 8
	MaxPasswordLength = 64
)

// argon2id 参数采用 OWASP 推荐的 19 MiB 内存、2 次迭代、单线程。
const (
	argonTime    uint32 = 2
	argonMemory  uint32 = 19 * 1024
	argonThreads uint8  = 1
	argonKeySize uint32 = 32
	argonSaltLen        = 16
)

// ErrInvalidPassword 表示固定密码不满足长度或字符要求。
var ErrInvalidPassword = errors.New("固定密码需 8 到 64 位，且至少包含字母和数字")

// validatePassword 校验固定密码的长度与字符组成。
func validatePassword(password string) error {
	length := len([]rune(password))

	if length < MinPasswordLength || length > MaxPasswordLength {
		return ErrInvalidPassword
	}

	hasLetter := false
	hasDigit := false

	for _, character := range password {
		if unicode.IsLetter(character) {
			hasLetter = true
		}

		if unicode.IsDigit(character) {
			hasDigit = true
		}
	}

	if !hasLetter || !hasDigit {
		return ErrInvalidPassword
	}

	return nil
}

// hashPassword 生成 PHC 格式的 argon2id 哈希串。
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)

	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成密码盐失败: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeySize)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// parsedPasswordHash 是从 PHC 串解析出的盐、参数与哈希输出。
type parsedPasswordHash struct {
	params authproof.KDFParams
	key    []byte
}

// parsePasswordHash 解析 PHC 格式的 argon2id 哈希串，格式不合法时返回 false。
func parsePasswordHash(encodedHash string) (parsedPasswordHash, bool) {
	parts := strings.Split(encodedHash, "$")

	if len(parts) != 6 || parts[1] != "argon2id" {
		return parsedPasswordHash{}, false
	}

	var version int
	var memory uint32
	var iterations uint32
	var threads uint8

	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return parsedPasswordHash{}, false
	}

	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return parsedPasswordHash{}, false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])

	if err != nil {
		return parsedPasswordHash{}, false
	}

	key, err := base64.RawStdEncoding.DecodeString(parts[5])

	if err != nil || len(key) == 0 {
		return parsedPasswordHash{}, false
	}

	return parsedPasswordHash{
		params: authproof.KDFParams{
			Salt:        salt,
			MemoryKiB:   memory,
			Iterations:  iterations,
			Parallelism: threads,
			KeyLength:   uint32(len(key)),
		},
		key: key,
	}, true
}

// verifyPassword 核验密码与哈希串是否一致，哈希串格式不合法时返回 false，测试用它核对保存的哈希。
func verifyPassword(password string, encodedHash string) bool {
	parsed, isValid := parsePasswordHash(encodedHash)

	if !isValid {
		return false
	}

	params := parsed.params
	actual := argon2.IDKey([]byte(password), params.Salt, params.Iterations, params.MemoryKiB, params.Parallelism, params.KeyLength)

	return subtle.ConstantTimeCompare(actual, parsed.key) == 1
}
