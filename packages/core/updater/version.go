// 解析与比较 DeskLink 的语义化版本号
// 创建日期：2026-12-07
// 修改日期：2026-12-07

// Package updater 实现 DeskLink 的自动更新：检查 Release、下载校验、会话结束后按平台替换应用。
package updater

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// DevVersion 是开发构建的版本号，开发构建不检查更新。
const DevVersion = "0.0.0-dev"

// versionCorePartCount 是版本号核心部分的段数，即 主.次.修订。
const versionCorePartCount = 3

// ErrVersionInvalid 表示版本号不是 主.次.修订 格式。
var ErrVersionInvalid = errors.New("版本号格式无效")

// Version 是解析后的语义化版本号，Prerelease 为空表示正式版。
type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

// ParseVersion 解析版本号，允许前缀 v 与 + 之后的构建信息。
func ParseVersion(text string) (Version, error) {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")

	buildIndex := strings.Index(trimmed, "+")
	if buildIndex >= 0 {
		trimmed = trimmed[:buildIndex]
	}

	core := trimmed
	prerelease := ""

	prereleaseIndex := strings.Index(trimmed, "-")
	if prereleaseIndex >= 0 {
		core = trimmed[:prereleaseIndex]
		prerelease = trimmed[prereleaseIndex+1:]

		if prerelease == "" {
			return Version{}, fmt.Errorf("%w: %q", ErrVersionInvalid, text)
		}
	}

	parts := strings.Split(core, ".")
	if len(parts) != versionCorePartCount {
		return Version{}, fmt.Errorf("%w: %q", ErrVersionInvalid, text)
	}

	numbers := make([]int, 0, versionCorePartCount)

	for _, part := range parts {
		number, err := parseVersionNumber(part)
		if err != nil {
			return Version{}, fmt.Errorf("%w: %q", ErrVersionInvalid, text)
		}

		numbers = append(numbers, number)
	}

	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Prerelease: prerelease}, nil
}

// parseVersionNumber 解析版本号的一段，必须是不带符号的十进制数字。
func parseVersionNumber(part string) (int, error) {
	if part == "" {
		return 0, ErrVersionInvalid
	}

	for _, character := range part {
		if character < '0' || character > '9' {
			return 0, ErrVersionInvalid
		}
	}

	return strconv.Atoi(part)
}

// String 返回不带前缀 v 的版本号文本。
func (version Version) String() string {
	text := fmt.Sprintf("%d.%d.%d", version.Major, version.Minor, version.Patch)
	if version.Prerelease != "" {
		text += "-" + version.Prerelease
	}

	return text
}

// IsStable 判断是否为正式版，即没有预发布后缀。
func (version Version) IsStable() bool {
	return version.Prerelease == ""
}

// CompareVersions 比较两个版本，返回 -1、0、1，预发布版低于同号正式版。
func CompareVersions(left Version, right Version) int {
	if result := compareInts(left.Major, right.Major); result != 0 {
		return result
	}

	if result := compareInts(left.Minor, right.Minor); result != 0 {
		return result
	}

	if result := compareInts(left.Patch, right.Patch); result != 0 {
		return result
	}

	return comparePrerelease(left.Prerelease, right.Prerelease)
}

// compareInts 比较两个整数。
func compareInts(left int, right int) int {
	if left < right {
		return -1
	}

	if left > right {
		return 1
	}

	return 0
}

// comparePrerelease 按语义化版本规则比较预发布标识：空串最大，数字段小于字母段，逐段比较。
func comparePrerelease(left string, right string) int {
	if left == right {
		return 0
	}

	if left == "" {
		return 1
	}

	if right == "" {
		return -1
	}

	leftParts := strings.Split(left, ".")
	rightParts := strings.Split(right, ".")

	for index := 0; index < len(leftParts) && index < len(rightParts); index++ {
		if result := comparePrereleasePart(leftParts[index], rightParts[index]); result != 0 {
			return result
		}
	}

	return compareInts(len(leftParts), len(rightParts))
}

// comparePrereleasePart 比较预发布的一段：都是数字按数值，数字小于非数字，其余按字典序。
func comparePrereleasePart(left string, right string) int {
	leftNumber, leftErr := parseVersionNumber(left)
	rightNumber, rightErr := parseVersionNumber(right)

	switch {
	case leftErr == nil && rightErr == nil:
		return compareInts(leftNumber, rightNumber)
	case leftErr == nil:
		return -1
	case rightErr == nil:
		return 1
	}

	return strings.Compare(left, right)
}
