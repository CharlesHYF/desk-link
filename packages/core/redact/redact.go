// 日志与诊断文本的敏感信息脱敏
// 创建日期：2026-12-08
// 修改日期：2026-12-12

// Package redact 提供邮箱、IP、私钥、凭据字段与配对参数的脱敏函数，被控端服务与桌面端导出诊断包时共用。
package redact

import (
	"net/netip"
	"regexp"
	"strings"
)

// PrivateKeyPlaceholder 是 PEM 私钥块被替换后的文本。
const PrivateKeyPlaceholder = "[已移除私钥]"

// SecretKeyPlaceholder 是 tskey- 与 nodekey: 等密钥串被替换后的文本。
const SecretKeyPlaceholder = "[已移除密钥]"

// maskedValue 是凭据字段值被替换后的文本。
const maskedValue = "***"

var (
	pemBlockPattern        = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
	pemUnfinishedPattern   = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*$`)
	pemTruncatedPattern    = regexp.MustCompile(`(?m)(?:^[A-Za-z0-9+/=]{40,}\r?\n)+-----END [A-Z ]*PRIVATE KEY-----`)
	secretKeyPattern       = regexp.MustCompile(`(?i)\btskey-[A-Za-z0-9_-]+|\b(?:nodekey|privkey|mkey|discokey|machinekey):[0-9A-Fa-f]{8,}`)
	emailPattern           = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	ipv4Pattern            = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b`)
	credentialFieldPattern = regexp.MustCompile(`(?i)((?:code|password|pin|token|credential|secret)\b"?\s*[:=]\s*)("(?:[^"\\]|\\.)*"|[^\s,;&}\]]+)`)
	pairingParamPattern    = regexp.MustCompile(`(?i)\b(` + pairingParamNames + `)(=| -- )[^\s&"'<]+`)
	pairingElementPattern  = regexp.MustCompile(`(?i)<(` + pairingParamNames + `)>[^<]+</`)
)

// pairingParamNames 是 Moonlight 配对与启动请求中可用于离线穷举 PIN 或解密串流输入的参数名，长名排在前缀相同的短名之前。
const pairingParamNames = `serverchallengeresp|serverchallenge|clientchallenge|clientpairingsecret|clientcert|challengeresponse|pairingsecret|plaincert|salt|rikey`

// MaskEmail 保留邮箱首字符与域名，其余替换为 ***，例如 alice@example.com 变为 a***@example.com。
func MaskEmail(email string) string {
	atIndex := strings.LastIndex(email, "@")

	if atIndex < 0 {
		if email == "" {
			return ""
		}

		return maskedValue
	}

	localPart := []rune(email[:atIndex])
	domain := email[atIndex:]

	if len(localPart) == 0 {
		return maskedValue + domain
	}

	return string(localPart[:1]) + maskedValue + domain
}

// MaskIP 把 IPv4 末段与 IPv6 末组替换为 x，无法解析时原样返回。
func MaskIP(address string) string {
	parsed, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}

	if parsed.Is4() || parsed.Is4In6() {
		return maskIPv4Text(address)
	}

	return maskIPv6Text(address)
}

// RedactText 依次脱敏文本中的 PEM 私钥、密钥串、邮箱、IP、配对参数与凭据字段，设备名、回环地址与端口号保持原样。
func RedactText(text string) string {
	if text == "" {
		return text
	}

	if strings.Contains(text, "PRIVATE KEY") {
		text = pemBlockPattern.ReplaceAllString(text, PrivateKeyPlaceholder)
		text = pemUnfinishedPattern.ReplaceAllString(text, PrivateKeyPlaceholder)
		text = pemTruncatedPattern.ReplaceAllString(text, PrivateKeyPlaceholder)
	}

	if strings.Contains(text, "key") || strings.Contains(text, "KEY") || strings.Contains(text, "Key") {
		text = secretKeyPattern.ReplaceAllString(text, SecretKeyPlaceholder)
	}

	if strings.Contains(text, "@") {
		text = emailPattern.ReplaceAllStringFunc(text, MaskEmail)
	}

	text = ipv4Pattern.ReplaceAllStringFunc(text, redactIPv4Match)
	text = replaceIPv6Candidates(text)
	text = pairingParamPattern.ReplaceAllString(text, "${1}${2}"+maskedValue)
	text = pairingElementPattern.ReplaceAllString(text, "<${1}>"+maskedValue+"</")
	text = credentialFieldPattern.ReplaceAllStringFunc(text, redactCredentialField)

	return text
}

// redactIPv4Match 脱敏一个 IPv4 文本，回环地址与不合法的数字串保持原样。
func redactIPv4Match(match string) string {
	parsed, err := netip.ParseAddr(match)
	if err != nil || !parsed.Is4() || parsed.IsLoopback() {
		return match
	}

	return maskIPv4Text(match)
}

// replaceIPv6Candidates 逐个扫描由十六进制数字与冒号组成的连续片段，对含两个以上冒号的片段按 IPv6 脱敏。
func replaceIPv6Candidates(text string) string {
	var builder strings.Builder

	builder.Grow(len(text))

	runStart := -1

	for index := 0; index <= len(text); index++ {
		isCandidateByte := index < len(text) && isIPv6Byte(text[index])

		if isCandidateByte && runStart < 0 {
			runStart = index
		}

		if isCandidateByte {
			continue
		}

		if runStart < 0 {
			if index < len(text) {
				builder.WriteByte(text[index])
			}

			continue
		}

		runEnd := index

		if index < len(text) && text[index] == 'x' {
			runEnd = index + 1
		}

		builder.WriteString(redactIPv6Candidate(text[runStart:runEnd]))
		runStart = -1

		if runEnd > index {
			index = runEnd - 1

			continue
		}

		if index < len(text) {
			builder.WriteByte(text[index])
		}
	}

	return builder.String()
}

// isIPv6Byte 判断字节是否为十六进制数字或冒号。
func isIPv6Byte(char byte) bool {
	return char == ':' || (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')
}

// redactIPv6Candidate 脱敏候选串中的 IPv6 地址，不是 IPv6 或是回环地址时保持原样。
func redactIPv6Candidate(candidate string) string {
	if strings.Count(candidate, ":") < 2 {
		return candidate
	}

	prefix := ""
	suffix := ""
	core := candidate

	if strings.HasPrefix(core, ":") && !strings.HasPrefix(core, "::") {
		prefix = ":"
		core = core[1:]
	}

	if strings.HasSuffix(core, ":") && !strings.HasSuffix(core, "::") {
		suffix = ":"
		core = core[:len(core)-1]
	}

	parsed, err := netip.ParseAddr(core)
	if err != nil || !parsed.Is6() || parsed.IsLoopback() || parsed.IsUnspecified() {
		return candidate
	}

	return prefix + maskIPv6Text(core) + suffix
}

// redactCredentialField 把 code=、password=、"token":"..." 等字段的值替换为 ***，保留字段名与引号。
func redactCredentialField(match string) string {
	groups := credentialFieldPattern.FindStringSubmatch(match)
	if len(groups) != 3 {
		return match
	}

	if strings.HasPrefix(groups[2], `"`) {
		return groups[1] + `"` + maskedValue + `"`
	}

	return groups[1] + maskedValue
}

// maskIPv4Text 把 IPv4 文本的末段替换为 x。
func maskIPv4Text(address string) string {
	lastDot := strings.LastIndex(address, ".")
	if lastDot < 0 {
		return address
	}

	return address[:lastDot+1] + "x"
}

// maskIPv6Text 把 IPv6 文本的末组替换为 x。
func maskIPv6Text(address string) string {
	lastColon := strings.LastIndex(address, ":")
	if lastColon < 0 {
		return address
	}

	return address[:lastColon+1] + "x"
}
