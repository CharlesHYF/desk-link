// 用 Moonlight 的客户端身份在 DeskLink 内完成与被控端 Sunshine 的配对，并把被控端证书写入 Moonlight 主机条目
// 创建日期：2026-12-13
// 修改日期：2026-12-13

package moonlight

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// pairDeviceName 是配对请求的 devicename 参数，Moonlight 6.2.0 固定发送 roth。
const pairDeviceName = "roth"

// pairRequestTimeout 是第 2 到第 5 阶段与 unpair 单个请求的上限，与 nvpairingmanager.cpp 的 REQUEST_TIMEOUT_MS 一致。
const pairRequestTimeout = 5 * time.Second

// pairRandomLength 是盐、随机挑战与客户端密钥的字节数。
const pairRandomLength = 16

// pairAESKeyLength 是 AES-128 密钥字节数，取盐加 PIN 哈希的前 16 字节。
const pairAESKeyLength = 16

// pairPaddedHashLength 是第 3 阶段加密前把哈希补齐到的字节数。
const pairPaddedHashLength = 32

// sha256ServerGeneration 是改用 SHA-256 的被控端主版本，更早的版本使用 SHA-1。
const sha256ServerGeneration = 7

// pairStatusOK 是配对响应 root 元素 status_code 表示成功的值。
const pairStatusOK = "200"

// 配对失败原因的中文说明，写入 ErrPairFailed 的错误信息，不含 PIN。
const (
	detailNoResponse          = "配对请求没有得到被控端响应"
	detailIncorrectPIN        = "配对 PIN 与被控端不一致"
	detailSignatureInvalid    = "被控端证书签名校验失败"
	detailAlreadyPairing      = "被控端正在处理另一个配对请求"
	detailCertificateMismatch = "被控端 HTTPS 证书与配对时出示的证书不一致，疑似中间人"
	detailCertificateInvalid  = "被控端出示的证书无法解析"
	detailVersionInvalid      = "被控端版本号无法识别"
	detailNotConfirmed        = "被控端不承认刚完成的配对"
)

// alreadyPairingStatusCodes 是被控端因已有配对会话拒绝新请求时的 status_code：409 为同一客户端已有会话，503 为待配对会话已满。
var alreadyPairingStatusCodes = map[string]bool{
	"409": true,
	"503": true,
}

// pairResponse 是配对各阶段响应中用到的字段，十六进制字段原样保存。
type pairResponse struct {
	StatusCode        string `xml:"status_code,attr"`
	Paired            string `xml:"paired"`
	PlainCert         string `xml:"plaincert"`
	ChallengeResponse string `xml:"challengeresponse"`
	PairingSecret     string `xml:"pairingsecret"`
}

// pairHash 是按被控端主版本选定的配对哈希算法与摘要长度。
type pairHash struct {
	newHash func() hash.Hash
	length  int
}

// Pair 用 Moonlight 的客户端身份完成与 address 上被控端 Sunshine 的配对，并把被控端证书写入 Moonlight 主机条目，全程不启动 Moonlight 进程。
// 配对失败返回 ErrPairFailed，调用方取消返回包装的 ctx 错误；PIN 与客户端私钥不写入日志与错误信息。
func (launcher *Launcher) Pair(ctx context.Context, address string, pin string) error {
	if err := launcher.EnsureConfigDir(); err != nil {
		return err
	}

	// 本机缺少 Moonlight 时配对后也无法串流，按画面组件启动失败提示重新安装，不向被控端发起配对。
	if _, err := exec.LookPath(launcher.options.BinaryPath); err != nil {
		return fmt.Errorf("查找 Moonlight 可执行文件失败: %w: %w", ErrStreamLaunchFailed, err)
	}

	host, port, err := net.SplitHostPort(address)

	if err != nil {
		return fmt.Errorf("解析 Moonlight 地址 %q 失败: %w", address, err)
	}

	identity, err := launcher.ensureClientIdentity()

	if err != nil {
		return err
	}

	info, err := queryServerInfo(ctx, address)

	if err != nil {
		return buildPairRequestError(ctx, err)
	}

	algorithm, err := getPairHash(info.AppVersion)

	if err != nil {
		return err
	}

	serverCertificate, err := runPairingHandshake(ctx, address, identity, pin, algorithm)

	if err != nil {
		return err
	}

	if err := launcher.saveHostEntry(info, host, port, serverCertificate); err != nil {
		return err
	}

	if err := launcher.verifyServerPairing(ctx, address, info.UniqueID); err != nil {
		if _, removeErr := launcher.forgetServerInSettings(info.UniqueID); removeErr != nil {
			slog.Warn("删除未被被控端承认的 Moonlight 主机条目失败", "address", address, "error", removeErr)
		}

		if ctx.Err() != nil {
			return fmt.Errorf("配对被取消: %w", ctx.Err())
		}

		return fmt.Errorf("%w: %s: %w", ErrPairFailed, detailNotConfirmed, err)
	}

	slog.Info("已完成 Moonlight 配对并保存被控端证书", "address", address, "server_uuid", info.UniqueID)

	return nil
}

// getPairHash 按 serverinfo 的 appversion 主版本选择哈希算法，见 nvpairingmanager.cpp 的 pair 开头。
func getPairHash(appVersion string) (pairHash, error) {
	majorText, _, _ := strings.Cut(appVersion, ".")
	major, err := strconv.Atoi(strings.TrimSpace(majorText))

	if err != nil {
		return pairHash{}, fmt.Errorf("%w: %s: %q", ErrPairFailed, detailVersionInvalid, appVersion)
	}

	if major >= sha256ServerGeneration {
		return pairHash{newHash: sha256.New, length: sha256.Size}, nil
	}

	return pairHash{newHash: sha1.New, length: sha1.Size}, nil
}

// runPairingHandshake 按 Moonlight 的五个阶段完成配对，成功时返回被控端证书的 DER，失败时按 Moonlight 的规则发送 unpair。
func runPairingHandshake(ctx context.Context, address string, identity clientIdentity, pin string, algorithm pairHash) ([]byte, error) {
	salt, err := generateRandomBytes()

	if err != nil {
		return nil, err
	}

	aesKey := computeHash(algorithm, salt, []byte(pin))[:pairAESKeyLength]

	// 第 1 阶段等待被控端提交 PIN，Moonlight 不设单个请求的期限，总时长由调用方的 ctx 限制。
	getCertArguments := "phrase=getservercert&salt=" + hex.EncodeToString(salt) + "&clientcert=" + hex.EncodeToString(identity.certificatePEM)
	response, err := requestPairStage(ctx, address, identity.uniqueID, getCertArguments, 0)

	if err != nil {
		return nil, buildPairRequestError(ctx, err)
	}

	if err := checkPairResponse(response, 1); err != nil {
		return nil, err
	}

	serverCertificatePEM, err := hex.DecodeString(response.PlainCert)

	if err != nil || len(serverCertificatePEM) == 0 {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: %s", ErrPairFailed, detailAlreadyPairing)
	}

	serverCertificate, err := parseCertificatePEM(serverCertificatePEM)

	if err != nil {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: %s: %w", ErrPairFailed, detailCertificateInvalid, err)
	}

	randomChallenge, err := generateRandomBytes()

	if err != nil {
		return nil, err
	}

	encryptedChallenge, err := encryptAESECB(aesKey, randomChallenge)

	if err != nil {
		return nil, err
	}

	response, err = requestPairStage(ctx, address, identity.uniqueID, "clientchallenge="+hex.EncodeToString(encryptedChallenge), pairRequestTimeout)

	if err != nil {
		return nil, buildPairRequestError(ctx, err)
	}

	if err := checkPairStageResponse(ctx, address, identity.uniqueID, response, 2); err != nil {
		return nil, err
	}

	challengeResponseData, err := decodeAndDecrypt(aesKey, response.ChallengeResponse)

	if err != nil || len(challengeResponseData) < algorithm.length+pairRandomLength {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: 第 2 阶段 challengeresponse 无效", ErrPairFailed)
	}

	clientSecret, err := generateRandomBytes()

	if err != nil {
		return nil, err
	}

	serverResponse := challengeResponseData[:algorithm.length]
	serverChallenge := challengeResponseData[algorithm.length : algorithm.length+pairRandomLength]
	paddedHash := make([]byte, pairPaddedHashLength)
	copy(paddedHash, computeHash(algorithm, serverChallenge, identity.certificate.Signature, clientSecret))
	encryptedResponseHash, err := encryptAESECB(aesKey, paddedHash)

	if err != nil {
		return nil, err
	}

	response, err = requestPairStage(ctx, address, identity.uniqueID, "serverchallengeresp="+hex.EncodeToString(encryptedResponseHash), pairRequestTimeout)

	if err != nil {
		return nil, buildPairRequestError(ctx, err)
	}

	if err := checkPairStageResponse(ctx, address, identity.uniqueID, response, 3); err != nil {
		return nil, err
	}

	pairingSecret, err := hex.DecodeString(response.PairingSecret)

	if err != nil || len(pairingSecret) <= pairRandomLength {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: 第 3 阶段 pairingsecret 无效", ErrPairFailed)
	}

	serverSecret := pairingSecret[:pairRandomLength]

	if err := verifyServerSignature(serverCertificate, serverSecret, pairingSecret[pairRandomLength:]); err != nil {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: %s", ErrPairFailed, detailSignatureInvalid)
	}

	// PIN 不一致时双方的 AES 密钥不同，解出的服务端响应与本地按随机挑战计算的哈希对不上。
	if !bytes.Equal(computeHash(algorithm, randomChallenge, serverCertificate.Signature, serverSecret), serverResponse) {
		sendUnpair(ctx, address, identity.uniqueID)

		return nil, fmt.Errorf("%w: %s", ErrPairFailed, detailIncorrectPIN)
	}

	clientSignature, err := signSHA256(identity.signer, clientSecret)

	if err != nil {
		return nil, err
	}

	clientPairingSecret := append(append([]byte{}, clientSecret...), clientSignature...)
	response, err = requestPairStage(ctx, address, identity.uniqueID, "clientpairingsecret="+hex.EncodeToString(clientPairingSecret), pairRequestTimeout)

	if err != nil {
		return nil, buildPairRequestError(ctx, err)
	}

	if err := checkPairStageResponse(ctx, address, identity.uniqueID, response, 4); err != nil {
		return nil, err
	}

	if err := requestPairChallenge(ctx, address, identity, serverCertificate.Raw); err != nil {
		return nil, err
	}

	return serverCertificate.Raw, nil
}

// requestPairChallenge 执行第 5 阶段：用客户端证书经 HTTPS 发送 pairchallenge，只接受第 1 阶段出示的被控端证书。
func requestPairChallenge(ctx context.Context, address string, identity clientIdentity, serverCertificateDER []byte) error {
	pinnedIdentity := pairingIdentity{
		clientCertificate: identity.tlsCertificate,
		clientUniqueID:    identity.uniqueID,
		serverCertificate: serverCertificateDER,
	}
	body, err := requestWithPairing(ctx, address, pinnedIdentity, "/pair", "devicename="+pairDeviceName+"&updateState=1&phrase=pairchallenge")

	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("配对被取消: %w", ctx.Err())
		}

		if errors.Is(err, errCertificateMismatch) {
			return fmt.Errorf("%w: %s", ErrPairFailed, detailCertificateMismatch)
		}

		if errors.Is(err, errPairingRejected) {
			return fmt.Errorf("%w: 配对在第 5 阶段失败: %w", ErrPairFailed, err)
		}

		return fmt.Errorf("%w: %s: %w", ErrPairFailed, detailNoResponse, err)
	}

	var response pairResponse

	if err := xml.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("%w: 解析第 5 阶段响应失败: %w", ErrPairFailed, err)
	}

	return checkPairStageResponse(ctx, address, identity.uniqueID, response, 5)
}

// checkPairResponse 校验响应的 status_code 与 paired，被控端已有配对会话时返回对应说明，不发送 unpair。
func checkPairResponse(response pairResponse, stage int) error {
	statusCode := strings.TrimSpace(response.StatusCode)

	if statusCode != pairStatusOK {
		if alreadyPairingStatusCodes[statusCode] {
			return fmt.Errorf("%w: %s", ErrPairFailed, detailAlreadyPairing)
		}

		return fmt.Errorf("%w: 被控端拒绝第 %d 阶段请求（状态码 %s）", ErrPairFailed, stage, statusCode)
	}

	if strings.TrimSpace(response.Paired) != "1" {
		return fmt.Errorf("%w: 配对在第 %d 阶段失败", ErrPairFailed, stage)
	}

	return nil
}

// checkPairStageResponse 校验第 2 到第 5 阶段的响应，paired 不为 1 时像 Moonlight 一样发送 unpair。
func checkPairStageResponse(ctx context.Context, address string, uniqueID string, response pairResponse, stage int) error {
	err := checkPairResponse(response, stage)

	if err != nil && strings.TrimSpace(response.StatusCode) == pairStatusOK {
		sendUnpair(ctx, address, uniqueID)
	}

	return err
}

// requestPairStage 经 HTTP 发送一次 pair 请求并解析响应，timeout 为 0 时只受 ctx 限制。
func requestPairStage(ctx context.Context, address string, uniqueID string, arguments string, timeout time.Duration) (pairResponse, error) {
	body, err := requestNvHTTP(ctx, address, "pair", uniqueID, "devicename="+pairDeviceName+"&updateState=1&"+arguments, timeout)

	if err != nil {
		return pairResponse{}, err
	}

	var response pairResponse

	if err := xml.Unmarshal(body, &response); err != nil {
		return pairResponse{}, fmt.Errorf("解析被控端配对响应失败: %w", err)
	}

	return response, nil
}

// sendUnpair 按 Moonlight 的做法在配对失败后经 HTTP 发送 unpair，结果只记录日志。
func sendUnpair(ctx context.Context, address string, uniqueID string) {
	if _, err := requestNvHTTP(ctx, address, "unpair", uniqueID, "", pairRequestTimeout); err != nil {
		slog.Debug("配对失败后发送 unpair 未成功", "address", address, "error", err)
	}
}

// requestNvHTTP 经 HTTP 请求被控端 command，查询参数与 nvhttp.cpp 的 openConnection 一致；错误信息不含请求地址，避免带出配对参数。
func requestNvHTTP(ctx context.Context, address string, command string, uniqueID string, arguments string, timeout time.Duration) ([]byte, error) {
	requestCtx := ctx

	if timeout > 0 {
		var cancel context.CancelFunc
		requestCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	nonce, err := generateRandomBytes()

	if err != nil {
		return nil, err
	}

	requestURL := "http://" + address + "/" + command + "?uniqueid=" + uniqueID + "&uuid=" + hex.EncodeToString(nonce)

	if arguments != "" {
		requestURL += "&" + arguments
	}

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, requestURL, nil)

	if err != nil {
		return nil, fmt.Errorf("创建 %s 请求失败", command)
	}

	response, err := http.DefaultClient.Do(request)

	if err != nil {
		var urlError *url.Error

		if errors.As(err, &urlError) {
			err = urlError.Err
		}

		return nil, fmt.Errorf("%s 请求失败: %w", command, err)
	}

	defer func() {
		_ = response.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxServerInfoBytes))

	if err != nil {
		return nil, fmt.Errorf("读取 %s 响应失败: %w", command, err)
	}

	return body, nil
}

// buildPairRequestError 把请求失败转换为调用方取消或 ErrPairFailed。
func buildPairRequestError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("配对被取消: %w", ctx.Err())
	}

	return fmt.Errorf("%w: %s: %w", ErrPairFailed, detailNoResponse, err)
}

// generateRandomBytes 生成 pairRandomLength 字节的随机数。
func generateRandomBytes() ([]byte, error) {
	content := make([]byte, pairRandomLength)

	if _, err := rand.Read(content); err != nil {
		return nil, fmt.Errorf("生成配对随机数失败: %w", err)
	}

	return content, nil
}

// computeHash 依次写入 parts 并返回摘要。
func computeHash(algorithm pairHash, parts ...[]byte) []byte {
	digest := algorithm.newHash()

	for _, part := range parts {
		digest.Write(part)
	}

	return digest.Sum(nil)
}

// encryptAESECB 用 AES-128-ECB 不填充加密，明文长度必须是 16 的倍数。
func encryptAESECB(key []byte, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)

	if err != nil {
		return nil, fmt.Errorf("创建配对加密器失败: %w", err)
	}

	if len(plaintext)%aes.BlockSize != 0 {
		return nil, errors.New("配对加密内容长度不是 16 的倍数")
	}

	ciphertext := make([]byte, len(plaintext))

	for offset := 0; offset < len(plaintext); offset += aes.BlockSize {
		block.Encrypt(ciphertext[offset:offset+aes.BlockSize], plaintext[offset:offset+aes.BlockSize])
	}

	return ciphertext, nil
}

// decodeAndDecrypt 解析十六进制密文并用 AES-128-ECB 不填充解密，长度不是 16 的倍数时返回错误。
func decodeAndDecrypt(key []byte, hexText string) ([]byte, error) {
	ciphertext, err := hex.DecodeString(strings.TrimSpace(hexText))

	if err != nil {
		return nil, err
	}

	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errors.New("配对密文长度不是 16 的倍数")
	}

	block, err := aes.NewCipher(key)

	if err != nil {
		return nil, err
	}

	plaintext := make([]byte, len(ciphertext))

	for offset := 0; offset < len(ciphertext); offset += aes.BlockSize {
		block.Decrypt(plaintext[offset:offset+aes.BlockSize], ciphertext[offset:offset+aes.BlockSize])
	}

	return plaintext, nil
}

// parseCertificatePEM 解析被控端在第 1 阶段出示的 PEM 证书。
func parseCertificatePEM(certificatePEM []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(certificatePEM)

	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("不是 PEM 证书")
	}

	return x509.ParseCertificate(block.Bytes)
}

// verifyServerSignature 用被控端证书公钥按 SHA-256 校验 serverSecret 的签名，与 nvpairingmanager.cpp 的 verifySignature 一致。
func verifyServerSignature(certificate *x509.Certificate, content []byte, signature []byte) error {
	switch certificate.PublicKey.(type) {
	case *rsa.PublicKey:
		return certificate.CheckSignature(x509.SHA256WithRSA, content, signature)
	case *ecdsa.PublicKey:
		return certificate.CheckSignature(x509.ECDSAWithSHA256, content, signature)
	default:
		return errors.New("不支持的被控端证书公钥类型")
	}
}

// signSHA256 用客户端私钥按 SHA-256 签名，RSA 私钥使用 PKCS#1 v1.5，与 OpenSSL EVP_DigestSign 的默认方式一致。
func signSHA256(signer crypto.Signer, content []byte) ([]byte, error) {
	digest := sha256.Sum256(content)
	signature, err := signer.Sign(rand.Reader, digest[:], crypto.SHA256)

	if err != nil {
		return nil, fmt.Errorf("签名配对密钥失败: %w", err)
	}

	return signature, nil
}

// saveHostEntry 删除各配置文件中同一被控端的旧条目，再在当前平台配置的 [hosts] 末尾写入新条目，并删除同一地址上其他被控端的条目。
// 键名与编码见 nvcomputer.cpp 的 serialize，缺失的键 Moonlight 加载时取默认值。
func (launcher *Launcher) saveHostEntry(info serverInfoResponse, host string, port string, serverCertificateDER []byte) error {
	if _, err := launcher.forgetServerInSettings(info.UniqueID); err != nil {
		return err
	}

	settingsPath := filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
	file, err := readHostsFile(settingsPath)

	if err != nil {
		return err
	}

	if file == nil {
		file = &hostsFile{lineEnding: "\n", sectionStart: -1}
	}

	hostname := info.Hostname

	// Moonlight 在 serverinfo 没有主机名时使用 UNKNOWN，见 nvcomputer.cpp。
	if hostname == "" {
		hostname = "UNKNOWN"
	}

	entry := &hostEntry{values: map[string]string{}}
	entry.set("hostname", encodeQtStringValue(hostname))
	entry.set("manualaddress", encodeQtStringValue(host))
	entry.set("manualport", port)
	entry.set("srvcert", encodeQtByteArrayValue(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverCertificateDER})))
	entry.set("uuid", encodeQtStringValue(info.UniqueID))

	keptEntries := make([]*hostEntry, 0, len(file.entries)+1)

	for _, existing := range file.entries {
		// Moonlight 按地址查找主机，同一地址上的其他被控端条目会让 stream 找错主机。
		if existing.hasAddress(host, port) {
			continue
		}

		keptEntries = append(keptEntries, existing)
	}

	keptEntries = append(keptEntries, entry)
	sectionLines := buildHostsSection(keptEntries, file.otherLines)

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	return writeFileAtomically(settingsPath, []byte(strings.Join(buildLinesWithHostsSection(file, sectionLines), file.lineEnding)))
}

// buildLinesWithHostsSection 用 sectionLines 替换配置中的 [hosts] 小节，没有该小节时追加在文件末尾。
func buildLinesWithHostsSection(file *hostsFile, sectionLines []string) []string {
	if file.sectionStart >= 0 {
		updatedLines := make([]string, 0, len(file.lines)+len(sectionLines))
		updatedLines = append(updatedLines, file.lines[:file.sectionStart+1]...)
		updatedLines = append(updatedLines, sectionLines...)

		return append(updatedLines, file.lines[file.sectionEnd:]...)
	}

	contentEnd := len(file.lines)

	for contentEnd > 0 && strings.TrimSpace(file.lines[contentEnd-1]) == "" {
		contentEnd--
	}

	updatedLines := make([]string, 0, contentEnd+len(sectionLines)+3)
	updatedLines = append(updatedLines, file.lines[:contentEnd]...)

	if contentEnd > 0 {
		updatedLines = append(updatedLines, "")
	}

	updatedLines = append(updatedLines, hostsSectionHeader)
	updatedLines = append(updatedLines, sectionLines...)

	return append(updatedLines, "")
}
