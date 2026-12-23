// 验证 DeskLink 按 Moonlight 配对协议与被控端完成配对、写入主机条目并正确判定各类失败
// 创建日期：2026-12-13
// 修改日期：2026-12-13

package moonlight

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testPairingPIN 是测试中被控端提交的配对 PIN。
const testPairingPIN = "4821"

// testServerHostname 是假被控端 serverinfo 返回的主机名，含空格与中文以覆盖字符串写入。
const testServerHostname = "办公室 电脑"

// testOtherServerUUID 是同一地址上另一台被控端的唯一标识。
const testOtherServerUUID = "2E1F0C3B-0000-4000-8000-000000000002"

// testThirdServerUUID 是其他地址上一台无关被控端的唯一标识。
const testThirdServerUUID = "3F2A1D4C-0000-4000-8000-000000000003"

// testRSAKeyPair 是测试生成的 RSA 证书、私钥与解析后的证书。
type testRSAKeyPair struct {
	testKeyPair
	privateKey  *rsa.PrivateKey
	certificate *x509.Certificate
}

// fakePairingOptions 控制假被控端在配对各阶段的行为，启动后不再修改。
type fakePairingOptions struct {
	// pin 是被控端提交的 PIN，为空时使用 testPairingPIN。
	pin string
	// failedStage 为 1 到 5 时该阶段返回 paired=0。
	failedStage int
	// stageOneStatusCode 非空时第 1 阶段返回该 status_code 与 paired=0。
	stageOneStatusCode string
	// isPlainCertEmpty 为 true 时第 1 阶段返回 paired=1 但不带证书。
	isPlainCertEmpty bool
	// isSignatureTampered 为 true 时篡改第 3 阶段被控端对 serverSecret 的签名。
	isSignatureTampered bool
	// isHTTPSCertificateDifferent 为 true 时 HTTPS 出示与第 1 阶段不同的证书。
	isHTTPSCertificateDifferent bool
	// isPinWaitBlocked 为 true 时第 1 阶段一直等待，直到请求被取消。
	isPinWaitBlocked bool
	// isPairingDeniedAfterwards 为 true 时 HTTPS serverinfo 报告 PairStatus 0。
	isPairingDeniedAfterwards bool
}

// fakePairingSunshine 是按配对协议行为的假被控端，HTTP 端口提供 serverinfo、pair 与 unpair，HTTPS 端口提供 pairchallenge 与 serverinfo。
type fakePairingSunshine struct {
	address       string
	options       fakePairingOptions
	serverKeyPair testRSAKeyPair

	mutex              sync.Mutex
	aesKey             []byte
	clientCertificate  *x509.Certificate
	serverSecret       []byte
	serverChallenge    []byte
	clientHash         []byte
	authorizedClients  [][]byte
	requestedUniqueIDs []string
	unpairCount        int
}

// cachedServerKeyPair 与 cachedClientKeyPair 在全部测试间复用，避免每个用例都生成 RSA 2048 私钥。
var cachedServerKeyPair = sync.OnceValue(func() testRSAKeyPair {
	return buildRSAKeyPair("Sunshine Gamestream Host")
})

var cachedClientKeyPair = sync.OnceValue(func() testRSAKeyPair {
	return buildRSAKeyPair(clientCertificateCommonName)
})

var cachedOtherServerKeyPair = sync.OnceValue(func() testRSAKeyPair {
	return buildRSAKeyPair("Other Sunshine Host")
})

// buildRSAKeyPair 生成自签名 RSA 2048 证书与 PKCS#8 私钥，失败时直接中止测试进程。
func buildRSAKeyPair(commonName string) testRSAKeyPair {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)

	if err != nil {
		panic(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)

	if err != nil {
		panic(err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)

	if err != nil {
		panic(err)
	}

	certificate, err := x509.ParseCertificate(certificateDER)

	if err != nil {
		panic(err)
	}

	return testRSAKeyPair{
		testKeyPair: testKeyPair{
			certificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}),
			keyPEM:         pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
			certificateDER: certificateDER,
		},
		privateKey:  privateKey,
		certificate: certificate,
	}
}

// startFakePairingSunshine 启动假被控端并返回它，地址为 HTTP 地址，HTTPS 端口比 HTTP 端口小 5。
func startFakePairingSunshine(t *testing.T, options fakePairingOptions) *fakePairingSunshine {
	t.Helper()

	if options.pin == "" {
		options.pin = testPairingPIN
	}

	sunshine := &fakePairingSunshine{
		options:       options,
		serverKeyPair: cachedServerKeyPair(),
	}
	httpsKeyPair := sunshine.serverKeyPair

	if options.isHTTPSCertificateDifferent {
		httpsKeyPair = cachedOtherServerKeyPair()
	}

	httpsCertificate, err := tls.X509KeyPair(httpsKeyPair.certificatePEM, httpsKeyPair.keyPEM)
	require.NoError(t, err)

	httpsListener, httpListener := listenPortPair(t)
	httpServer := &http.Server{
		Handler:           http.HandlerFunc(sunshine.serveHTTP),
		ReadHeaderTimeout: time.Second,
	}
	httpsServer := &http.Server{
		Handler: http.HandlerFunc(sunshine.serveHTTPS),
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{
				httpsCertificate,
			},
			ClientAuth: tls.RequireAnyClientCert,
			MinVersion: tls.VersionTLS12,
		},
		ReadHeaderTimeout: time.Second,
	}

	go func() { _ = httpServer.Serve(httpListener) }()

	go func() { _ = httpsServer.ServeTLS(httpsListener, "", "") }()

	t.Cleanup(func() {
		_ = httpServer.Close()
		_ = httpsServer.Close()
	})

	sunshine.address = httpListener.Addr().String()

	return sunshine
}

// serveHTTP 按 Sunshine 的行为处理 HTTP serverinfo、pair 的前四个阶段与 unpair。
func (sunshine *fakePairingSunshine) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()

	switch request.URL.Path {
	case "/serverinfo":
		_, _ = writer.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>` + testServerHostname + `</hostname><uniqueid>` + testServerUUID + `</uniqueid><appversion>7.1.431.-1</appversion><PairStatus>0</PairStatus></root>`))
	case "/unpair":
		sunshine.mutex.Lock()
		sunshine.unpairCount++
		sunshine.mutex.Unlock()
		writer.WriteHeader(http.StatusNotFound)
	case "/pair":
		sunshine.mutex.Lock()
		sunshine.requestedUniqueIDs = append(sunshine.requestedUniqueIDs, query.Get("uniqueid"))
		sunshine.mutex.Unlock()

		if query.Get("phrase") == "getservercert" && sunshine.options.isPinWaitBlocked {
			<-request.Context().Done()

			return
		}

		_, _ = writer.Write([]byte(sunshine.buildPairResponse(query)))
	default:
		http.NotFound(writer, request)
	}
}

// buildPairResponse 按请求参数执行一个配对阶段并返回 XML 响应正文。
func (sunshine *fakePairingSunshine) buildPairResponse(query url.Values) string {
	sunshine.mutex.Lock()
	defer sunshine.mutex.Unlock()

	switch {
	case query.Get("phrase") == "getservercert":
		if sunshine.options.stageOneStatusCode != "" {
			return `<root status_code="` + sunshine.options.stageOneStatusCode + `" status_message="A pairing session with this uniqueid already exists"><paired>0</paired></root>`
		}

		salt, _ := hex.DecodeString(query.Get("salt"))
		clientPEM, _ := hex.DecodeString(query.Get("clientcert"))
		block, _ := pem.Decode(clientPEM)

		if block != nil {
			sunshine.clientCertificate, _ = x509.ParseCertificate(block.Bytes)
		}

		digest := sha256.Sum256(append(append([]byte{}, salt...), []byte(sunshine.options.pin)...))
		sunshine.aesKey = digest[:16]

		if sunshine.options.failedStage == 1 {
			return `<root status_code="200"><paired>0</paired></root>`
		}

		if sunshine.options.isPlainCertEmpty {
			return `<root status_code="200"><paired>1</paired><plaincert></plaincert></root>`
		}

		return `<root status_code="200"><paired>1</paired><plaincert>` + hex.EncodeToString(sunshine.serverKeyPair.certificatePEM) + `</plaincert></root>`
	case query.Get("clientchallenge") != "":
		encrypted, _ := hex.DecodeString(query.Get("clientchallenge"))
		challenge := transformAESECB(sunshine.aesKey, encrypted, false)
		sunshine.serverSecret = make([]byte, 16)
		sunshine.serverChallenge = make([]byte, 16)
		_, _ = rand.Read(sunshine.serverSecret)
		_, _ = rand.Read(sunshine.serverChallenge)
		hashInput := append(append(append([]byte{}, challenge...), sunshine.serverKeyPair.certificate.Signature...), sunshine.serverSecret...)
		digest := sha256.Sum256(hashInput)
		plaintext := append(append([]byte{}, digest[:]...), sunshine.serverChallenge...)

		return `<root status_code="200"><paired>` + sunshine.getStagePaired(2) + `</paired><challengeresponse>` + hex.EncodeToString(transformAESECB(sunshine.aesKey, plaintext, true)) + `</challengeresponse></root>`
	case query.Get("serverchallengeresp") != "":
		encrypted, _ := hex.DecodeString(query.Get("serverchallengeresp"))
		sunshine.clientHash = transformAESECB(sunshine.aesKey, encrypted, false)
		digest := sha256.Sum256(sunshine.serverSecret)
		signature, _ := rsa.SignPKCS1v15(rand.Reader, sunshine.serverKeyPair.privateKey, crypto.SHA256, digest[:])

		if sunshine.options.isSignatureTampered {
			signature[len(signature)-1] ^= 0xFF
		}

		pairingSecret := append(append([]byte{}, sunshine.serverSecret...), signature...)

		return `<root status_code="200"><paired>` + sunshine.getStagePaired(3) + `</paired><pairingsecret>` + hex.EncodeToString(pairingSecret) + `</pairingsecret></root>`
	case query.Get("clientpairingsecret") != "":
		pairingSecret, _ := hex.DecodeString(query.Get("clientpairingsecret"))

		if len(pairingSecret) <= 16 || sunshine.clientCertificate == nil {
			return `<root status_code="200"><paired>0</paired></root>`
		}

		secret := pairingSecret[:16]
		hashInput := append(append(append([]byte{}, sunshine.serverChallenge...), sunshine.clientCertificate.Signature...), secret...)
		digest := sha256.Sum256(hashInput)
		isHashMatched := bytes.Equal(digest[:], sunshine.clientHash)
		isSignatureValid := sunshine.clientCertificate.CheckSignature(x509.SHA256WithRSA, secret, pairingSecret[16:]) == nil

		if !isHashMatched || !isSignatureValid || sunshine.options.failedStage == 4 {
			return `<root status_code="200"><paired>0</paired></root>`
		}

		sunshine.authorizedClients = append(sunshine.authorizedClients, sunshine.clientCertificate.Raw)

		return `<root status_code="200"><paired>1</paired></root>`
	default:
		return `<root status_code="400" status_message="Invalid pairing request"><paired>0</paired></root>`
	}
}

// getStagePaired 返回指定阶段响应中的 paired 值。
func (sunshine *fakePairingSunshine) getStagePaired(stage int) string {
	if sunshine.options.failedStage == stage {
		return "0"
	}

	return "1"
}

// serveHTTPS 只响应已配对的客户端证书，处理第 5 阶段 pairchallenge 与 HTTPS serverinfo。
func (sunshine *fakePairingSunshine) serveHTTPS(writer http.ResponseWriter, request *http.Request) {
	if request.TLS == nil || len(request.TLS.PeerCertificates) == 0 || !sunshine.isAuthorized(request.TLS.PeerCertificates[0].Raw) {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	if request.URL.Path == "/pair" {
		_, _ = writer.Write([]byte(`<root status_code="200"><paired>` + sunshine.getStagePaired(5) + `</paired></root>`))

		return
	}

	pairStatus := "1"

	if sunshine.options.isPairingDeniedAfterwards {
		pairStatus = "0"
	}

	_, _ = writer.Write([]byte(`<root status_code="200"><uniqueid>` + testServerUUID + `</uniqueid><PairStatus>` + pairStatus + `</PairStatus><currentgame>0</currentgame></root>`))
}

// isAuthorized 判断客户端证书是否已在第 4 阶段加入配对列表。
func (sunshine *fakePairingSunshine) isAuthorized(certificateDER []byte) bool {
	sunshine.mutex.Lock()
	defer sunshine.mutex.Unlock()

	for _, authorized := range sunshine.authorizedClients {
		if bytes.Equal(authorized, certificateDER) {
			return true
		}
	}

	return false
}

// getAuthorizedClients 返回已配对的客户端证书副本。
func (sunshine *fakePairingSunshine) getAuthorizedClients() [][]byte {
	sunshine.mutex.Lock()
	defer sunshine.mutex.Unlock()

	return append([][]byte{}, sunshine.authorizedClients...)
}

// getUnpairCount 返回收到的 unpair 请求数。
func (sunshine *fakePairingSunshine) getUnpairCount() int {
	sunshine.mutex.Lock()
	defer sunshine.mutex.Unlock()

	return sunshine.unpairCount
}

// getRequestedUniqueIDs 返回各次 pair 请求携带的 uniqueid。
func (sunshine *fakePairingSunshine) getRequestedUniqueIDs() []string {
	sunshine.mutex.Lock()
	defer sunshine.mutex.Unlock()

	return append([]string{}, sunshine.requestedUniqueIDs...)
}

// transformAESECB 用 AES-128-ECB 不填充加密或解密，供假被控端独立实现协议。
func transformAESECB(key []byte, content []byte, isEncrypt bool) []byte {
	block, err := aes.NewCipher(key)

	if err != nil || len(content)%aes.BlockSize != 0 {
		return nil
	}

	output := make([]byte, len(content))

	for offset := 0; offset < len(content); offset += aes.BlockSize {
		if isEncrypt {
			block.Encrypt(output[offset:offset+aes.BlockSize], content[offset:offset+aes.BlockSize])

			continue
		}

		block.Decrypt(output[offset:offset+aes.BlockSize], content[offset:offset+aes.BlockSize])
	}

	return output
}

// getCurrentSettingsPath 返回当前平台 Moonlight 配置文件路径。
func getCurrentSettingsPath(launcher *Launcher) string {
	return filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
}

// writeSettings 写入当前平台的 Moonlight 配置。
func writeSettings(t *testing.T, launcher *Launcher, content string) {
	t.Helper()

	settingsPath := getCurrentSettingsPath(launcher)
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(content), 0o600))
}

// buildClientGeneralSection 组装已有客户端证书、私钥与 uniqueid 的 [General] 小节。
func buildClientGeneralSection(client testRSAKeyPair) string {
	return "[General]\ncertificate=" + encodeQtByteArray(client.certificatePEM) + "\nkey=" + encodeQtByteArray(client.keyPEM) + "\nuniqueid=" + testClientUniqueID + "\n"
}

// readCurrentHostsFile 读取当前平台配置的主机列表。
func readCurrentHostsFile(t *testing.T, launcher *Launcher) *hostsFile {
	t.Helper()

	file, err := readHostsFile(getCurrentSettingsPath(launcher))
	require.NoError(t, err)
	require.NotNil(t, file)

	return file
}

// requireServerNotPaired 断言配置中没有保存该被控端的有效证书。
func requireServerNotPaired(t *testing.T, launcher *Launcher) {
	t.Helper()

	isPaired, err := launcher.isServerPairedInSettings(testServerUUID)
	require.NoError(t, err)
	assert.False(t, isPaired, "配对失败时不能写入被控端证书")
}

// captureLogs 把全局 slog 输出改写到缓冲区，测试结束后恢复。
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	return &buffer
}

func TestPairSavesServerCertificateWithoutLaunchingMoonlight(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	client := cachedClientKeyPair()
	writeSettings(t, launcher, buildClientGeneralSection(client))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{})

	require.NoError(t, launcher.Pair(context.Background(), sunshine.address, testPairingPIN))

	assert.NoFileExists(t, recordPath, "配对过程不能启动 Moonlight 进程")
	assert.Equal(t, [][]byte{client.certificateDER}, sunshine.getAuthorizedClients(), "被控端记录的应是 Moonlight 已有的客户端证书")

	for _, uniqueID := range sunshine.getRequestedUniqueIDs() {
		assert.Equal(t, testClientUniqueID, uniqueID, "配对请求必须使用 Moonlight 的 uniqueid，被控端据此提交 PIN")
	}

	identity, err := launcher.readPairingIdentity(testServerUUID)
	require.NoError(t, err)
	assert.Equal(t, sunshine.serverKeyPair.certificateDER, identity.serverCertificate)
	assert.Equal(t, testClientUniqueID, identity.clientUniqueID)

	isPaired, err := launcher.isServerPairedInSettings(testServerUUID)
	require.NoError(t, err)
	assert.True(t, isPaired)

	host, port := splitAddress(t, sunshine.address)
	file := readCurrentHostsFile(t, launcher)
	require.Len(t, file.entries, 1)
	assert.Equal(t, host, file.entries[0].values["manualaddress"])
	assert.Equal(t, port, file.entries[0].values["manualport"])
	assert.Equal(t, testServerHostname, file.entries[0].values["hostname"])
	assert.Equal(t, testServerUUID, file.entries[0].values["uuid"])
	assert.Contains(t, file.lines, "size=1")
	assert.NoError(t, launcher.verifyServerPairing(context.Background(), sunshine.address, testServerUUID))
}

func TestPairGeneratesClientIdentityWhenSettingsMissing(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	sunshine := startFakePairingSunshine(t, fakePairingOptions{})

	require.NoError(t, launcher.Pair(context.Background(), sunshine.address, testPairingPIN))
	assert.NoFileExists(t, recordPath)

	content, err := os.ReadFile(getCurrentSettingsPath(launcher))
	require.NoError(t, err)

	lines := strings.Split(string(content), "\n")
	general := readSectionValues(lines, generalSectionHeader)
	assert.True(t, strings.HasPrefix(strings.TrimPrefix(general["certificate"], `"`), `@ByteArray(-----BEGIN CERTIFICATE-----\n`), "证书按 Qt 的 @ByteArray 写法保存")
	assert.Regexp(t, moonlightUniqueIDPattern, general["uniqueid"])

	certificatePEM, isFound := decodeQtByteArray(general["certificate"])
	require.True(t, isFound)
	keyPEM, isFound := decodeQtByteArray(general["key"])
	require.True(t, isFound)

	certificateBlock, _ := pem.Decode(certificatePEM)
	require.NotNil(t, certificateBlock)
	certificate, err := x509.ParseCertificate(certificateBlock.Bytes)
	require.NoError(t, err)
	assert.Equal(t, clientCertificateCommonName, certificate.Subject.CommonName)
	assert.Equal(t, clientCertificateCommonName, certificate.Issuer.CommonName)
	assert.Equal(t, 3, certificate.Version)
	assert.Equal(t, int64(0), certificate.SerialNumber.Int64())
	assert.Equal(t, x509.SHA256WithRSA, certificate.SignatureAlgorithm)
	assert.Equal(t, clientCertificateValidity, certificate.NotAfter.Sub(certificate.NotBefore))
	assert.NoError(t, certificate.CheckSignature(certificate.SignatureAlgorithm, certificate.RawTBSCertificate, certificate.Signature), "客户端证书应为自签名")

	publicKey, isRSA := certificate.PublicKey.(*rsa.PublicKey)
	require.True(t, isRSA)
	assert.Equal(t, clientKeyBits, publicKey.N.BitLen())

	keyBlock, _ := pem.Decode(keyPEM)
	require.NotNil(t, keyBlock)
	assert.Equal(t, "PRIVATE KEY", keyBlock.Type, "私钥与 Moonlight 的 PEM_write_bio_PrivateKey 一样使用 PKCS#8")
	privateKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	require.NoError(t, err)
	assert.True(t, publicKey.Equal(privateKey.(*rsa.PrivateKey).Public()))

	assert.Equal(t, [][]byte{certificate.Raw}, sunshine.getAuthorizedClients())
	assert.Equal(t, general["uniqueid"], sunshine.getRequestedUniqueIDs()[0])

	again, err := launcher.ensureClientIdentity()
	require.NoError(t, err)
	assert.Equal(t, certificatePEM, again.certificatePEM, "已有客户端证书时不重新生成")

	info, err := os.Stat(getCurrentSettingsPath(launcher))
	require.NoError(t, err)

	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "保存私钥的配置文件只允许当前用户读写")
	}
}

func TestPairRegeneratesUnreadableClientIdentity(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, "[General]\ncertificate=@ByteArray(invalid)\nkey=@ByteArray(invalid)\nuniqueid="+testClientUniqueID+"\n")
	sunshine := startFakePairingSunshine(t, fakePairingOptions{})

	require.NoError(t, launcher.Pair(context.Background(), sunshine.address, testPairingPIN))

	identity, err := launcher.readPairingIdentity(testServerUUID)
	require.NoError(t, err)
	assert.Equal(t, testClientUniqueID, identity.clientUniqueID, "重新生成证书时保留已有 uniqueid")
	assert.Equal(t, [][]byte{identity.clientCertificate.Certificate[0]}, sunshine.getAuthorizedClients())
}

func TestPairReportsIncorrectPin(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{pin: "1357"})

	err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), detailIncorrectPIN)
	assert.NotContains(t, err.Error(), testPairingPIN)
	assert.NotContains(t, err.Error(), "1357")
	assert.Equal(t, 1, sunshine.getUnpairCount(), "PIN 错误时与 Moonlight 一样发送 unpair")
	assert.Empty(t, sunshine.getAuthorizedClients())
	assert.NoFileExists(t, recordPath)
	requireServerNotPaired(t, launcher)
}

func TestPairRejectsTamperedServerSignature(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{isSignatureTampered: true})

	err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), detailSignatureInvalid)
	assert.Equal(t, 1, sunshine.getUnpairCount())
	assert.Empty(t, sunshine.getAuthorizedClients(), "签名校验失败时不能继续发送客户端密钥")
	requireServerNotPaired(t, launcher)
}

func TestPairRejectsHTTPSCertificateDifferentFromPlainCert(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{isHTTPSCertificateDifferent: true})

	err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), detailCertificateMismatch)
	requireServerNotPaired(t, launcher)
}

func TestPairReportsStageFailureWhenServerReturnsUnpaired(t *testing.T) {
	cases := []struct {
		stage       int
		unpairCount int
	}{
		{stage: 1, unpairCount: 0},
		{stage: 2, unpairCount: 1},
		{stage: 3, unpairCount: 1},
		{stage: 4, unpairCount: 1},
		{stage: 5, unpairCount: 1},
	}

	for _, testCase := range cases {
		t.Run("stage-"+strconv.Itoa(testCase.stage), func(t *testing.T) {
			launcher, _ := newTestLauncher(t)
			writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
			sunshine := startFakePairingSunshine(t, fakePairingOptions{failedStage: testCase.stage})

			err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

			require.ErrorIs(t, err, ErrPairFailed)
			assert.Contains(t, err.Error(), "配对在第 "+strconv.Itoa(testCase.stage)+" 阶段失败")
			assert.Equal(t, testCase.unpairCount, sunshine.getUnpairCount(), "第 1 阶段 paired=0 时 Moonlight 不发送 unpair")
			requireServerNotPaired(t, launcher)
		})
	}
}

func TestPairReportsAlreadyPairingWhenServerBusy(t *testing.T) {
	cases := []struct {
		name        string
		options     fakePairingOptions
		unpairCount int
	}{
		{name: "same-client-session", options: fakePairingOptions{stageOneStatusCode: "409"}},
		{name: "sessions-full", options: fakePairingOptions{stageOneStatusCode: "503"}},
		{name: "empty-plaincert", options: fakePairingOptions{isPlainCertEmpty: true}, unpairCount: 1},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			launcher, _ := newTestLauncher(t)
			writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
			sunshine := startFakePairingSunshine(t, testCase.options)

			err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

			require.ErrorIs(t, err, ErrPairFailed)
			assert.Contains(t, err.Error(), detailAlreadyPairing)
			assert.Equal(t, testCase.unpairCount, sunshine.getUnpairCount())
			requireServerNotPaired(t, launcher)
		})
	}
}

func TestPairStopsWhenContextCanceled(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{isPinWaitBlocked: true})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	startedAt := time.Now()
	err := launcher.Pair(ctx, sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, ErrPairFailed, "调用方取消不能当作配对失败")
	assert.Less(t, time.Since(startedAt), testWait)
	requireServerNotPaired(t, launcher)
}

func TestPairRemovesEntryWhenServerDoesNotConfirmPairing(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	sunshine := startFakePairingSunshine(t, fakePairingOptions{isPairingDeniedAfterwards: true})

	err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), detailNotConfirmed)

	content, readErr := os.ReadFile(getCurrentSettingsPath(launcher))
	require.NoError(t, readErr)
	assert.NotContains(t, string(content), testServerUUID, "被控端不承认时必须删除刚写入的主机条目")
}

func TestPairReplacesStaleEntriesOfSameServerAndAddress(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	sunshine := startFakePairingSunshine(t, fakePairingOptions{})
	host, port := splitAddress(t, sunshine.address)
	staleServer := cachedOtherServerKeyPair()
	staleCertificate := encodeQtByteArray(staleServer.certificatePEM)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair())+"\n[hosts]\n"+
		"1\\hostname=Old\n1\\manualaddress=10.0.0.8\n1\\manualport=47989\n1\\srvcert="+staleCertificate+"\n1\\uuid="+testServerUUID+"\n"+
		"2\\hostname=Other\n2\\manualaddress="+host+"\n2\\manualport="+port+"\n2\\srvcert="+staleCertificate+"\n2\\uuid="+testOtherServerUUID+"\n"+
		"3\\hostname=Third\n3\\manualaddress=10.0.0.9\n3\\manualport=47989\n3\\uuid="+testThirdServerUUID+"\n"+
		"size=3\n")
	otherLayoutPath := filepath.Join(launcher.options.ConfigDir, settingsRelativePaths[1])

	if getSettingsRelativePath(runtime.GOOS) == settingsRelativePaths[1] {
		otherLayoutPath = filepath.Join(launcher.options.ConfigDir, settingsRelativePaths[0])
	}

	require.NoError(t, os.MkdirAll(filepath.Dir(otherLayoutPath), 0o700))
	require.NoError(t, os.WriteFile(otherLayoutPath, []byte("[hosts]\n1\\srvcert="+staleCertificate+"\n1\\uuid="+testServerUUID+"\nsize=1\n"), 0o600))

	require.NoError(t, launcher.Pair(context.Background(), sunshine.address, testPairingPIN))
	assert.NoFileExists(t, recordPath)

	file := readCurrentHostsFile(t, launcher)
	require.Len(t, file.entries, 2, "同一被控端的旧条目与同一地址上其他被控端的条目都应删除")
	assert.Equal(t, testThirdServerUUID, file.entries[0].values["uuid"], "无关被控端的条目保留")
	assert.Equal(t, testServerUUID, file.entries[1].values["uuid"])
	assert.Contains(t, file.lines, "size=2")

	identity, err := launcher.readPairingIdentity(testServerUUID)
	require.NoError(t, err)
	assert.Equal(t, sunshine.serverKeyPair.certificateDER, identity.serverCertificate, "旧证书必须被本次配对的证书替换")

	otherContent, err := os.ReadFile(otherLayoutPath)
	require.NoError(t, err)
	assert.NotContains(t, string(otherContent), testServerUUID, "另一种布局的配置里同一被控端的旧条目也要删除")
}

func TestPairDoesNotTreatStaleCertificateAsSuccess(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	sunshine := startFakePairingSunshine(t, fakePairingOptions{pin: "1357"})
	staleCertificate := encodeQtByteArray(cachedOtherServerKeyPair().certificatePEM)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair())+"\n[hosts]\n1\\srvcert="+staleCertificate+"\n1\\uuid="+testServerUUID+"\nsize=1\n")

	err := launcher.Pair(context.Background(), sunshine.address, testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed, "配置里已有的旧证书不能被当作本次配对成功")
}

func TestPairReportsFailureWhenServerInfoUnavailable(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	writeSettings(t, launcher, buildClientGeneralSection(cachedClientKeyPair()))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	err := launcher.Pair(context.Background(), strings.TrimPrefix(server.URL, "http://"), testPairingPIN)

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), detailNoResponse)
}

func TestPairDoesNotLogPinOrPrivateKey(t *testing.T) {
	logs := captureLogs(t)
	launcher, _ := newTestLauncher(t)
	sunshine := startFakePairingSunshine(t, fakePairingOptions{})

	require.NoError(t, launcher.Pair(context.Background(), sunshine.address, testPairingPIN))

	wrongPinServer := startFakePairingSunshine(t, fakePairingOptions{pin: "1357"})
	err := launcher.Pair(context.Background(), wrongPinServer.address, testPairingPIN)
	require.ErrorIs(t, err, ErrPairFailed)

	content, readErr := os.ReadFile(getCurrentSettingsPath(launcher))
	require.NoError(t, readErr)
	keyPEM, isFound := decodeQtByteArray(readSectionValues(strings.Split(string(content), "\n"), generalSectionHeader)["key"])
	require.True(t, isFound)
	keyBlock, _ := pem.Decode(keyPEM)
	require.NotNil(t, keyBlock)
	keyFragment := hex.EncodeToString(keyBlock.Bytes[len(keyBlock.Bytes)-32:])

	for _, text := range []string{logs.String(), err.Error()} {
		assert.NotContains(t, text, testPairingPIN)
		assert.NotContains(t, text, "PRIVATE KEY")
		assert.NotContains(t, text, keyFragment)
		assert.NotContains(t, text, string(keyPEM[len("-----BEGIN PRIVATE KEY-----\n"):len("-----BEGIN PRIVATE KEY-----\n")+40]))
	}
}

func TestEncodeQtByteArrayValueMatchesQtAndRoundTrips(t *testing.T) {
	assert.Equal(t, `@ByteArray(a\0\x31\xff\x62\a\t\"\\)`, encodeQtByteArrayValue([]byte("a\x001\xffb\a\t\"\\")))

	assert.Equal(t, `"@ByteArray(YWJj\n-----END-----\n==)"`, encodeQtByteArrayValue([]byte("YWJj\n-----END-----\n==")), "值含 = 时 Qt 给整个值加引号")
	assert.Equal(t, `@ByteArray(YWJj\n)`, encodeQtByteArrayValue([]byte("YWJj\n")))

	certificatePEM := cachedServerKeyPair().certificatePEM

	for _, content := range [][]byte{certificatePEM, []byte("a\x001\xffb\a\b\f\v\r\n\t\"\\;,= x\x7f\x1f9")} {
		decoded, isFound := decodeQtByteArray(encodeQtByteArrayValue(content))

		require.True(t, isFound)
		assert.Equal(t, content, decoded)
	}
}

func TestEncodeQtStringValueFollowsQtRules(t *testing.T) {
	assert.Equal(t, "DESKTOP-01", encodeQtStringValue("DESKTOP-01"))
	assert.Equal(t, "办公室 电脑", encodeQtStringValue("办公室 电脑"))
	assert.Equal(t, `"a,b"`, encodeQtStringValue("a,b"))
	assert.Equal(t, `" padded "`, encodeQtStringValue(" padded "))
	assert.Equal(t, "@@host", encodeQtStringValue("@host"))
	assert.Equal(t, `say \"hi\"`, encodeQtStringValue(`say "hi"`))
}
