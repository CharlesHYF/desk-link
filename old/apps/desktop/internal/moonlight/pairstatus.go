// 用 Moonlight 保存的客户端证书经 HTTPS 访问被控端 Sunshine，核验其是否仍承认本机配对
// 创建日期：2026-12-10
// 修改日期：2026-12-13

package moonlight

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

// httpsPortOffset 是 Sunshine HTTPS 端口相对 HTTP 基准端口的偏移，47989 对应 47984。
const httpsPortOffset = 5

// generalSectionHeader 是 Moonlight 配置中保存客户端证书与私钥的小节。
const generalSectionHeader = "[General]"

// errPairingRejected 表示被控端拒绝了 Moonlight 的客户端证书或证书与保存的被控端证书不一致。
var errPairingRejected = errors.New("被控端不承认 Moonlight 保存的配对")

// errCertificateMismatch 表示被控端出示的证书与 Moonlight 保存的不一致。
var errCertificateMismatch = errors.New("被控端证书与 Moonlight 保存的证书不一致")

// pairingIdentity 是核验配对需要的 Moonlight 客户端证书、私钥、客户端标识与被控端证书。
type pairingIdentity struct {
	clientCertificate tls.Certificate
	clientUniqueID    string
	serverCertificate []byte
}

// pairStatusResponse 是 HTTPS serverinfo 响应中用到的字段。
type pairStatusResponse struct {
	PairStatus string `xml:"PairStatus"`
}

// verifyServerPairing 经 HTTPS 读取 serverinfo，被控端承认配对返回 nil，明确拒绝返回 errPairingRejected，网络等原因无法判断时返回其他错误。
func (launcher *Launcher) verifyServerPairing(ctx context.Context, address string, serverUUID string) error {
	identity, err := launcher.readPairingIdentity(serverUUID)

	if err != nil {
		return err
	}

	body, err := requestWithPairing(ctx, address, identity, "/serverinfo", "")

	if err != nil {
		return err
	}

	var status pairStatusResponse

	if err := xml.Unmarshal(body, &status); err != nil {
		return fmt.Errorf("解析被控端 serverinfo 失败: %w", err)
	}

	if strings.TrimSpace(status.PairStatus) != "1" {
		return fmt.Errorf("%w: PairStatus=%s", errPairingRejected, strings.TrimSpace(status.PairStatus))
	}

	return nil
}

// requestWithPairing 用 Moonlight 客户端证书经 HTTPS 请求被控端 path 并返回响应正文，arguments 非空时追加在查询参数末尾。
// 被控端拒绝客户端证书、证书不一致或返回 401/403 时返回 errPairingRejected。
func requestWithPairing(ctx context.Context, address string, identity pairingIdentity, path string, arguments string) ([]byte, error) {
	host, port, err := net.SplitHostPort(address)

	if err != nil {
		return nil, fmt.Errorf("解析 Moonlight 地址 %q 失败: %w", address, err)
	}

	httpPort, err := strconv.Atoi(port)

	if err != nil || httpPort <= httpsPortOffset {
		return nil, fmt.Errorf("地址 %q 的端口无效", address)
	}

	requestCtx, cancel := context.WithTimeout(ctx, serverInfoTimeout)
	defer cancel()

	nonce := make([]byte, 16)

	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("生成 %s 请求标识失败: %w", path, err)
	}

	url := "https://" + net.JoinHostPort(host, strconv.Itoa(httpPort-httpsPortOffset)) + path + "?uniqueid=" + identity.clientUniqueID + "&uuid=" + hex.EncodeToString(nonce)

	if arguments != "" {
		url += "&" + arguments
	}

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)

	if err != nil {
		return nil, fmt.Errorf("创建 %s 请求失败: %w", path, err)
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: buildPinnedTLSConfig(identity)}}
	defer client.CloseIdleConnections()

	response, err := client.Do(request)

	if err != nil {
		if isTLSRejection(err) {
			return nil, fmt.Errorf("%w: %w", errPairingRejected, err)
		}

		return nil, fmt.Errorf("经 HTTPS 读取被控端 %s 失败: %w", path, err)
	}

	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w: HTTP %d", errPairingRejected, response.StatusCode)
	}

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("经 HTTPS 读取被控端 %s 失败: HTTP %d", path, response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxServerInfoBytes))

	if err != nil {
		return nil, fmt.Errorf("经 HTTPS 读取被控端 %s 失败: %w", path, err)
	}

	return body, nil
}

// buildPinnedTLSConfig 使用 Moonlight 的客户端证书，并像 Moonlight 一样只接受保存过的被控端证书。
func buildPinnedTLSConfig(identity pairingIdentity) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{
			identity.clientCertificate,
		},
		MinVersion: tls.VersionTLS12,
		// Sunshine 使用自签名证书，按 Moonlight 保存的证书逐字节比对代替证书链校验。
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCertificates [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCertificates) == 0 || !bytes.Equal(rawCertificates[0], identity.serverCertificate) {
				return errCertificateMismatch
			}

			return nil
		},
	}
}

// isTLSRejection 判断 HTTPS 请求失败是否由被控端拒绝客户端证书或证书不一致引起。
func isTLSRejection(err error) bool {
	if errors.Is(err, errCertificateMismatch) {
		return true
	}

	var alertError tls.AlertError

	if errors.As(err, &alertError) {
		return true
	}

	return strings.Contains(err.Error(), "remote error: tls:")
}

// readPairingIdentity 从 Moonlight 配置读取客户端证书、私钥、客户端标识与指定被控端的证书。
func (launcher *Launcher) readPairingIdentity(serverUUID string) (pairingIdentity, error) {
	for _, relativePath := range settingsRelativePaths {
		file, err := readHostsFile(filepath.Join(launcher.options.ConfigDir, relativePath))

		if err != nil {
			return pairingIdentity{}, err
		}

		if file == nil {
			continue
		}

		for _, entry := range file.entries {
			if !strings.EqualFold(entry.values["uuid"], serverUUID) || !entry.isPaired() {
				continue
			}

			return buildPairingIdentity(file.lines, entry.values["srvcert"])
		}
	}

	return pairingIdentity{}, errors.New("配置中没有该被控端的 Moonlight 配对证书")
}

// buildPairingIdentity 解析 [General] 小节的客户端证书与私钥，以及主机条目中的被控端证书。
func buildPairingIdentity(lines []string, serverCertificateValue string) (pairingIdentity, error) {
	general := readSectionValues(lines, generalSectionHeader)
	certificatePEM, isCertificateFound := decodeQtByteArray(general["certificate"])
	keyPEM, isKeyFound := decodeQtByteArray(general["key"])

	if !isCertificateFound || !isKeyFound {
		return pairingIdentity{}, errors.New("配置中没有 Moonlight 客户端证书或私钥")
	}

	clientCertificate, err := tls.X509KeyPair(certificatePEM, keyPEM)

	if err != nil {
		return pairingIdentity{}, fmt.Errorf("解析 Moonlight 客户端证书失败: %w", err)
	}

	serverPEM, isServerFound := decodeQtByteArray(serverCertificateValue)
	block, _ := pem.Decode(serverPEM)

	if !isServerFound || block == nil {
		return pairingIdentity{}, errors.New("解析 Moonlight 保存的被控端证书失败")
	}

	return pairingIdentity{
		clientCertificate: clientCertificate,
		clientUniqueID:    strings.TrimSpace(general["uniqueid"]),
		serverCertificate: block.Bytes,
	}, nil
}

// readSectionValues 读取 INI 指定小节下的键值，遇到下一个小节结束。
func readSectionValues(lines []string, header string) map[string]string {
	values := map[string]string{}
	isInSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "[") {
			isInSection = trimmed == header

			continue
		}

		if !isInSection {
			continue
		}

		key, value, isFound := strings.Cut(line, "=")

		if isFound {
			values[strings.TrimSpace(key)] = value
		}
	}

	return values
}

// decodeQtByteArray 解析 Qt 写入 INI 的 @ByteArray(...) 值，处理外层引号与反斜杠转义。
func decodeQtByteArray(value string) ([]byte, bool) {
	text := strings.TrimSpace(value)

	if len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`) {
		text = text[1 : len(text)-1]
	}

	if !strings.HasPrefix(text, "@ByteArray(") || !strings.HasSuffix(text, ")") {
		return nil, false
	}

	text = strings.TrimSuffix(strings.TrimPrefix(text, "@ByteArray("), ")")
	decoded := make([]byte, 0, len(text))

	for index := 0; index < len(text); index++ {
		character := text[index]

		if character != '\\' || index+1 >= len(text) {
			decoded = append(decoded, character)

			continue
		}

		index++

		switch text[index] {
		case 'a':
			decoded = append(decoded, '\a')
		case 'b':
			decoded = append(decoded, '\b')
		case 'f':
			decoded = append(decoded, '\f')
		case 'v':
			decoded = append(decoded, '\v')
		case 'n':
			decoded = append(decoded, '\n')
		case 'r':
			decoded = append(decoded, '\r')
		case 't':
			decoded = append(decoded, '\t')
		case '0':
			decoded = append(decoded, 0)
		case 'x':
			hexEnd := index + 1

			for hexEnd < len(text) && hexEnd < index+3 && isHexDigit(text[hexEnd]) {
				hexEnd++
			}

			number, err := strconv.ParseUint(text[index+1:hexEnd], 16, 8)

			if err != nil {
				return nil, false
			}

			decoded = append(decoded, byte(number))
			index = hexEnd - 1
		default:
			decoded = append(decoded, text[index])
		}
	}

	return decoded, true
}

// encodeQtByteArrayValue 按 Qt 写入 INI 的规则把字节写成 @ByteArray(...) 值，与 decodeQtByteArray 对称。
func encodeQtByteArrayValue(content []byte) string {
	return encodeQtIniValue("@ByteArray("+string(content)+")", true)
}

// encodeQtStringValue 按 Qt 写入 INI 的规则转义字符串值，以 @ 开头时再补一个 @，避免被读成特殊类型。
func encodeQtStringValue(text string) string {
	if strings.HasPrefix(text, "@") {
		text = "@" + text
	}

	return encodeQtIniValue(text, false)
}

// encodeQtIniValue 按 qsettings.cpp 的 iniEscapedString 转义值，isByteArray 为 true 时 0x7F 及以上的字节也写成十六进制转义。
func encodeQtIniValue(text string, isByteArray bool) string {
	var builder strings.Builder
	isQuoted := false
	isNextDigitEscaped := false

	for index := 0; index < len(text); index++ {
		character := text[index]

		if character == ';' || character == ',' || character == '=' {
			isQuoted = true
		}

		// 十六进制转义后紧跟的十六进制数字也要转义，否则 Qt 读取时会把它并入前一个转义值。
		if isNextDigitEscaped && isHexDigit(character) {
			builder.WriteString(`\x` + strconv.FormatUint(uint64(character), 16))

			continue
		}

		isNextDigitEscaped = false
		namedEscape, isNamed := qtNamedEscapes[character]

		switch {
		case character == 0:
			builder.WriteString(`\0`)
			isNextDigitEscaped = true
		case isNamed:
			builder.WriteString(namedEscape)
		case character == '"' || character == '\\':
			builder.WriteByte('\\')
			builder.WriteByte(character)
		case character <= 0x1F || (character >= 0x7F && isByteArray):
			builder.WriteString(`\x` + strconv.FormatUint(uint64(character), 16))
			isNextDigitEscaped = true
		default:
			builder.WriteByte(character)
		}
	}

	encoded := builder.String()

	if isQuoted || strings.HasPrefix(encoded, " ") || strings.HasSuffix(encoded, " ") {
		return `"` + encoded + `"`
	}

	return encoded
}

// qtNamedEscapes 是 Qt 写入 INI 时用字母表示的控制字符转义。
var qtNamedEscapes = map[byte]string{
	'\a': `\a`,
	'\b': `\b`,
	'\f': `\f`,
	'\n': `\n`,
	'\r': `\r`,
	'\t': `\t`,
	'\v': `\v`,
}

// isHexDigit 判断字符是否为十六进制数字。
func isHexDigit(character byte) bool {
	return (character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')
}
