// 解析 SHA256SUMS 校验文件并计算文件的 SHA-256
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// sha256HexLength 是 SHA-256 十六进制文本的长度。
const sha256HexLength = 64

// ErrChecksumMismatch 表示下载的文件大小或 SHA-256 与 Release 记录不一致，文案直接展示给用户。
var ErrChecksumMismatch = errors.New("下载的更新文件校验失败，已删除，请稍后重试")

// ParseChecksums 解析 sha256sum 格式的内容，返回文件名到小写十六进制摘要的映射。
func ParseChecksums(reader io.Reader) (map[string]string, error) {
	checksums := make(map[string]string)
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("校验文件行格式无效: %q", line)
		}

		digest := strings.ToLower(fields[0])
		if !isHexDigest(digest) {
			return nil, fmt.Errorf("校验文件摘要不是 64 位十六进制: %q", fields[0])
		}

		fileName := strings.TrimPrefix(fields[1], "*")
		checksums[fileName] = digest
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取校验文件失败: %w", err)
	}

	return checksums, nil
}

// isHexDigest 判断文本是否为 64 位十六进制摘要。
func isHexDigest(text string) bool {
	if len(text) != sha256HexLength {
		return false
	}

	_, err := hex.DecodeString(text)

	return err == nil
}

// ComputeSHA256 计算文件内容的 SHA-256，返回小写十六进制。
func ComputeSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开文件 %s 失败: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("读取文件 %s 失败: %w", path, err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}
