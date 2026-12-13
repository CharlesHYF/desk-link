// 设备 ID 与临时验证码的格式规则，以及挑战-响应校验值的计算，被控端与控制端共用
// 创建日期：2026-12-12
// 修改日期：2026-12-12

// Package authproof 计算临时验证码与固定密码的挑战-响应校验值，算法见 docs/modules/host-service/connect-code.md。
package authproof

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
)

// ProtocolVersion 是挑战-响应凭据协议的版本号。
const ProtocolVersion = 2

// CodeAlphabet 是临时验证码字符集：大写字母与数字去掉易混淆的 0、O、1、I、L。
const CodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// CodeLength 是临时验证码的字符数。
const CodeLength = 8

// DeviceCodeLength 是设备 ID 的位数。
const DeviceCodeLength = 9

// ProofSize 是校验值的字节数。
const ProofSize = sha256.Size

// 校验方式的标签，写入 transcript 区分临时验证码与固定密码。
const (
	MethodTemporaryCode = "temporary-code"
	MethodFixedPassword = "fixed-password"
)

// transcriptPrefix 是 transcript 的协议前缀。
const transcriptPrefix = "desklink-auth-v2"

// codeDigestPrefix 是验证码摘要的域分隔前缀。
const codeDigestPrefix = "desklink-verify-code-v2"

// 控制端接受的 argon2id 参数范围，过低便于离线猜测，过高会耗尽控制端内存。
const (
	minKDFMemoryKiB   = 19 * 1024
	maxKDFMemoryKiB   = 64 * 1024
	minKDFIterations  = 2
	maxKDFIterations  = 4
	minKDFParallelism = 1
	maxKDFParallelism = 4
	kdfKeyLength      = 32
	minKDFSaltLength  = 16
	maxKDFSaltLength  = 64
)

// ErrInvalidKDFParams 表示被控端给出的固定密码哈希参数超出控制端接受的范围。
var ErrInvalidKDFParams = errors.New("固定密码哈希参数超出允许范围")

// KDFParams 是固定密码 argon2id 哈希的盐与参数。
type KDFParams struct {
	Salt        []byte
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	KeyLength   uint32
}

// Transcript 是校验值绑定的质询内容与双方标识。
type Transcript struct {
	ChallengeID    string
	Nonce          []byte
	HostDeviceCode string
	ClientID       string
	// ChannelBinding 局域网路径为被控端证书 SHA-256 指纹的大写十六进制，tailnet 路径为空串。
	ChannelBinding string
}

// NormalizeCode 去掉空格与连字符并转为大写，结果是合法验证码时第二个返回值为 true。
func NormalizeCode(input string) (string, bool) {
	var builder strings.Builder

	for _, character := range input {
		if character == '-' || unicode.IsSpace(character) {
			continue
		}

		builder.WriteRune(unicode.ToUpper(character))
	}

	normalized := builder.String()

	if len(normalized) != CodeLength {
		return normalized, false
	}

	for _, character := range normalized {
		if !strings.ContainsRune(CodeAlphabet, character) {
			return normalized, false
		}
	}

	return normalized, true
}

// NormalizeDeviceCode 去掉空白后校验为 9 位数字且首位不为 0，合法时第二个返回值为 true。
func NormalizeDeviceCode(input string) (string, bool) {
	var builder strings.Builder

	for _, character := range input {
		if unicode.IsSpace(character) {
			continue
		}

		builder.WriteRune(character)
	}

	normalized := builder.String()

	if len(normalized) != DeviceCodeLength || normalized[0] == '0' {
		return normalized, false
	}

	for _, character := range normalized {
		if character < '0' || character > '9' {
			return normalized, false
		}
	}

	return normalized, true
}

// FormatDeviceCode 把 9 位设备 ID 按 3-3-3 分组，长度不符时原样返回。
func FormatDeviceCode(deviceCode string) string {
	if len(deviceCode) != DeviceCodeLength {
		return deviceCode
	}

	return deviceCode[0:3] + " " + deviceCode[3:6] + " " + deviceCode[6:9]
}

// DigestCode 计算规范化验证码的摘要，被控端只保存摘要用于核验与区分已过期验证码。
func DigestCode(normalizedCode string) [sha256.Size]byte {
	content := make([]byte, 0, len(codeDigestPrefix)+1+len(normalizedCode))
	content = append(content, codeDigestPrefix...)
	content = append(content, 0)
	content = append(content, normalizedCode...)

	return sha256.Sum256(content)
}

// ComputeCodeProof 用验证码摘要与质询盐派生密钥，对 transcript 计算临时验证码校验值。
func ComputeCodeProof(codeDigest [sha256.Size]byte, challengeSalt []byte, transcript Transcript) []byte {
	key := computeHMAC(codeDigest[:], challengeSalt)

	return computeHMAC(key, transcript.build(MethodTemporaryCode))
}

// ComputePasswordProof 用 argon2id 哈希输出与质询盐派生密钥，对 transcript 计算固定密码校验值。
func ComputePasswordProof(passwordHash []byte, challengeSalt []byte, transcript Transcript) []byte {
	key := computeHMAC(passwordHash, challengeSalt)

	return computeHMAC(key, transcript.build(MethodFixedPassword))
}

// IsProofEqual 用常量时间比较两个校验值。
func IsProofEqual(expected []byte, actual []byte) bool {
	return len(actual) == ProofSize && hmac.Equal(expected, actual)
}

// ValidateKDFParams 校验被控端给出的 argon2id 参数在控制端接受的范围内。
func ValidateKDFParams(params KDFParams) error {
	switch {
	case len(params.Salt) < minKDFSaltLength || len(params.Salt) > maxKDFSaltLength:
		return fmt.Errorf("盐长度 %d: %w", len(params.Salt), ErrInvalidKDFParams)
	case params.MemoryKiB < minKDFMemoryKiB || params.MemoryKiB > maxKDFMemoryKiB:
		return fmt.Errorf("内存 %d KiB: %w", params.MemoryKiB, ErrInvalidKDFParams)
	case params.Iterations < minKDFIterations || params.Iterations > maxKDFIterations:
		return fmt.Errorf("迭代次数 %d: %w", params.Iterations, ErrInvalidKDFParams)
	case params.Parallelism < minKDFParallelism || params.Parallelism > maxKDFParallelism:
		return fmt.Errorf("并行度 %d: %w", params.Parallelism, ErrInvalidKDFParams)
	case params.KeyLength != kdfKeyLength:
		return fmt.Errorf("输出长度 %d: %w", params.KeyLength, ErrInvalidKDFParams)
	}

	return nil
}

// DerivePasswordHash 校验参数后用 argon2id 计算固定密码的哈希输出，与被控端保存的哈希一致。
func DerivePasswordHash(password string, params KDFParams) ([]byte, error) {
	if err := ValidateKDFParams(params); err != nil {
		return nil, err
	}

	return argon2.IDKey([]byte(password), params.Salt, params.Iterations, params.MemoryKiB, params.Parallelism, params.KeyLength), nil
}

// build 按协议前缀与长度前缀字段组装 transcript 字节串。
func (transcript Transcript) build(method string) []byte {
	content := []byte(transcriptPrefix)
	fields := [][]byte{
		[]byte(transcript.ChallengeID),
		transcript.Nonce,
		[]byte(transcript.HostDeviceCode),
		[]byte(transcript.ClientID),
		[]byte(method),
		[]byte(transcript.ChannelBinding),
	}

	for _, field := range fields {
		content = binary.BigEndian.AppendUint32(content, uint32(len(field)))
		content = append(content, field...)
	}

	return content
}

// computeHMAC 计算 HMAC-SHA256。
func computeHMAC(key []byte, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)

	return mac.Sum(nil)
}
