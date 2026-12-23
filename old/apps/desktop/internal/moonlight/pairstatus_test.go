// 验证用 Moonlight 客户端证书核验被控端是否仍承认配对
// 创建日期：2026-12-10
// 修改日期：2026-12-13

package moonlight

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testClientUniqueID 是测试中 Moonlight 保存的客户端标识。
const testClientUniqueID = "79d9c06cec74833d"

// testKeyPair 是测试生成的证书与私钥。
type testKeyPair struct {
	certificatePEM []byte
	keyPEM         []byte
	certificateDER []byte
}

// fakeSunshine 是同时提供 HTTP 与 HTTPS serverinfo 的假被控端，address 为 HTTP 地址。
type fakeSunshine struct {
	address         string
	serverKeyPair   testKeyPair
	acceptedClients [][]byte
}

// buildTestKeyPair 生成自签名 ECDSA 证书。
func buildTestKeyPair(t *testing.T, commonName string) testKeyPair {
	t.Helper()

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)

	keyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)

	return testKeyPair{
		certificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}),
		keyPEM:         pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
		certificateDER: certificateDER,
	}
}

// encodeQtByteArray 按 Qt 写入 INI 的格式转义 PEM。
func encodeQtByteArray(content []byte) string {
	return "@ByteArray(" + strings.ReplaceAll(string(content), "\n", `\n`) + ")"
}

// listenPortPair 返回 HTTPS 与 HTTP 两个监听，HTTP 端口比 HTTPS 端口大 5，与 Sunshine 端口组一致。
func listenPortPair(t *testing.T) (net.Listener, net.Listener) {
	t.Helper()

	for attempt := 0; attempt < 50; attempt++ {
		httpsListener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		httpsPort := httpsListener.Addr().(*net.TCPAddr).Port
		httpListener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(httpsPort+httpsPortOffset))

		if err == nil {
			return httpsListener, httpListener
		}

		_ = httpsListener.Close()
	}

	t.Fatal("找不到相差 5 的空闲端口")

	return nil, nil
}

// testDesktopAppList 是假被控端默认的应用列表，与 Sunshine 默认 apps.json 一样只有 Desktop。
const testDesktopAppList = `<root status_code="200"><App><AppTitle>Desktop</AppTitle><ID>881448767</ID></App></root>`

// startFakeSunshine 启动没有应用在运行、只有 Desktop 应用的假被控端。
func startFakeSunshine(t *testing.T, acceptedClients ...[]byte) *fakeSunshine {
	t.Helper()

	return startFakeSunshineWithApps(t, "0", testDesktopAppList, acceptedClients...)
}

// startFakeSunshineWithApps 启动假被控端，HTTPS 只对 acceptedClients 中的客户端证书响应，其余返回 401。
// /applist 返回 appListXML，/serverinfo 返回 PairStatus 1 与 currentGame。
func startFakeSunshineWithApps(t *testing.T, currentGame string, appListXML string, acceptedClients ...[]byte) *fakeSunshine {
	t.Helper()

	sunshine := &fakeSunshine{
		serverKeyPair:   buildTestKeyPair(t, "Sunshine Gamestream Host"),
		acceptedClients: acceptedClients,
	}
	httpsListener, httpListener := listenPortPair(t)

	httpServer := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte(`<root status_code="200"><uniqueid>` + testServerUUID + `</uniqueid><PairStatus>0</PairStatus></root>`))
		}),
		ReadHeaderTimeout: time.Second,
	}
	serverCertificate, err := tls.X509KeyPair(sunshine.serverKeyPair.certificatePEM, sunshine.serverKeyPair.keyPEM)
	require.NoError(t, err)

	httpsServer := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.TLS == nil || len(request.TLS.PeerCertificates) == 0 || !sunshine.isAccepted(request.TLS.PeerCertificates[0].Raw) {
				writer.WriteHeader(http.StatusUnauthorized)

				return
			}

			if request.URL.Path == "/applist" {
				_, _ = writer.Write([]byte(appListXML))

				return
			}

			_, _ = writer.Write([]byte(`<root status_code="200"><uniqueid>` + testServerUUID + `</uniqueid><PairStatus>1</PairStatus><currentgame>` + currentGame + `</currentgame></root>`))
		}),
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{
				serverCertificate,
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

// isAccepted 判断客户端证书是否在被控端的配对列表里。
func (sunshine *fakeSunshine) isAccepted(certificateDER []byte) bool {
	for _, accepted := range sunshine.acceptedClients {
		if bytes.Equal(accepted, certificateDER) {
			return true
		}
	}

	return false
}

// buildPairedSettings 组装 Moonlight 已保存客户端身份与被控端证书的配置。
func buildPairedSettings(client testKeyPair, serverCertificatePEM []byte, host string, port string) string {
	return "[General]\ncertificate=" + encodeQtByteArray(client.certificatePEM) + "\nkey=" + encodeQtByteArray(client.keyPEM) + "\nuniqueid=" + testClientUniqueID + "\n\n[hosts]\n" +
		"1\\hostname=DeskLink\n1\\manualaddress=" + host + "\n1\\manualport=" + port + "\n1\\srvcert=" + encodeQtByteArray(serverCertificatePEM) + "\n1\\uuid=" + testServerUUID + "\nsize=1\n"
}

func TestReconcileHostKeepsPairingAcceptedBySunshine(t *testing.T) {
	client := buildTestKeyPair(t, "NVIDIA GameStream Client")
	sunshine := startFakeSunshine(t, client.certificateDER)
	host, port := splitAddress(t, sunshine.address)
	launcher, _ := writeHostsFile(t, buildPairedSettings(client, sunshine.serverKeyPair.certificatePEM, host, port))

	state, err := launcher.ReconcileHost(context.Background(), sunshine.address)

	require.NoError(t, err)
	assert.True(t, state.IsPaired)
}

func TestReconcileHostReportsUnpairedWhenSunshineRejectsClient(t *testing.T) {
	client := buildTestKeyPair(t, "NVIDIA GameStream Client")
	sunshine := startFakeSunshine(t)
	host, port := splitAddress(t, sunshine.address)
	launcher, _ := writeHostsFile(t, buildPairedSettings(client, sunshine.serverKeyPair.certificatePEM, host, port))

	state, err := launcher.ReconcileHost(context.Background(), sunshine.address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired, "被控端已撤销或禁用该客户端时，Moonlight 保存的证书不能算已配对")
}

func TestReconcileHostReportsUnpairedWhenServerCertificateChanged(t *testing.T) {
	client := buildTestKeyPair(t, "NVIDIA GameStream Client")
	sunshine := startFakeSunshine(t, client.certificateDER)
	host, port := splitAddress(t, sunshine.address)
	otherServer := buildTestKeyPair(t, "Old Sunshine")
	launcher, _ := writeHostsFile(t, buildPairedSettings(client, otherServer.certificatePEM, host, port))

	state, err := launcher.ReconcileHost(context.Background(), sunshine.address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired, "被控端证书变化后 Moonlight 会拒绝连接，必须重新配对")
}

func TestDecodeQtByteArrayHandlesQuotesAndEscapes(t *testing.T) {
	decoded, isFound := decodeQtByteArray(`"@ByteArray(a\nb\\c\x41\0d)"`)

	require.True(t, isFound)
	assert.Equal(t, []byte("a\nb\\cA\x00d"), decoded)

	_, isFound = decodeQtByteArray("plain")

	assert.False(t, isFound)
}
