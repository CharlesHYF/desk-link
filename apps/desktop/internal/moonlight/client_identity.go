// 读取或按 Moonlight 的格式生成 DeskLink 独立配置中的 Moonlight 客户端证书与私钥
// 创建日期：2026-12-13
// 修改日期：2026-12-13

package moonlight

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// clientCertificateCommonName 是 Moonlight 客户端证书的主体与签发者名称，见 identitymanager.cpp。
const clientCertificateCommonName = "NVIDIA GameStream Client"

// clientKeyBits 是 Moonlight 生成客户端 RSA 私钥的位数。
const clientKeyBits = 2048

// clientCertificateValidity 是 Moonlight 客户端证书的有效期，Moonlight 按 20 个 365 天计算。
const clientCertificateValidity = 20 * 365 * 24 * time.Hour

// clientIdentity 是配对使用的 Moonlight 客户端证书、签名私钥与 uniqueid，私钥只保存在内存与配置文件中。
type clientIdentity struct {
	certificatePEM []byte
	certificate    *x509.Certificate
	signer         crypto.Signer
	tlsCertificate tls.Certificate
	uniqueID       string
}

// ensureClientIdentity 读取当前平台配置 [General] 中的客户端证书与私钥，缺失或无法解析时像 Moonlight 一样重新生成并写入，再读取或生成 uniqueid。
func (launcher *Launcher) ensureClientIdentity() (clientIdentity, error) {
	settingsPath := filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
	content, err := os.ReadFile(settingsPath)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return clientIdentity{}, fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	general := readSectionValues(lines, generalSectionHeader)
	certificatePEM, isCertificateFound := decodeQtByteArray(general["certificate"])
	keyPEM, isKeyFound := decodeQtByteArray(general["key"])
	isValid := false
	var identity clientIdentity

	if isCertificateFound && isKeyFound {
		var parseErr error
		identity, parseErr = buildClientIdentity(certificatePEM, keyPEM)
		isValid = parseErr == nil

		if parseErr != nil {
			slog.Warn("Moonlight 客户端证书或私钥无法解析，重新生成", "error", parseErr)
		}
	}

	if !isValid {
		identity, err = launcher.saveNewClientCredentials(settingsPath, string(content))

		if err != nil {
			return clientIdentity{}, err
		}
	}

	uniqueID, err := launcher.EnsureClientUniqueID()

	if err != nil {
		return clientIdentity{}, err
	}

	identity.uniqueID = uniqueID

	return identity, nil
}

// saveNewClientCredentials 生成客户端证书与私钥并写入 [General] 的 certificate 与 key，其余配置保持不变。
func (launcher *Launcher) saveNewClientCredentials(settingsPath string, content string) (clientIdentity, error) {
	certificatePEM, keyPEM, err := generateClientCredentials()

	if err != nil {
		return clientIdentity{}, err
	}

	updated := buildSettingsWithGeneralValue(content, "certificate", encodeQtByteArrayValue(certificatePEM))
	updated = buildSettingsWithGeneralValue(updated, "key", encodeQtByteArrayValue(keyPEM))

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return clientIdentity{}, fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	if err := writeFileAtomically(settingsPath, []byte(updated)); err != nil {
		return clientIdentity{}, err
	}

	slog.Info("已生成 Moonlight 客户端证书并写入 DeskLink 独立配置")

	return buildClientIdentity(certificatePEM, keyPEM)
}

// generateClientCredentials 按 identitymanager.cpp 的 createCredentials 生成 RSA 2048 自签名证书与 PKCS#8 私钥的 PEM。
func generateClientCredentials() ([]byte, []byte, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, clientKeyBits)

	if err != nil {
		return nil, nil, fmt.Errorf("生成 Moonlight 客户端私钥失败: %w", err)
	}

	now := time.Now()
	name := pkix.Name{CommonName: clientCertificateCommonName}
	template := &x509.Certificate{
		SerialNumber:       big.NewInt(0),
		Subject:            name,
		Issuer:             name,
		NotBefore:          now,
		NotAfter:           now.Add(clientCertificateValidity),
		SignatureAlgorithm: x509.SHA256WithRSA,
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)

	if err != nil {
		return nil, nil, fmt.Errorf("生成 Moonlight 客户端证书失败: %w", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)

	if err != nil {
		return nil, nil, fmt.Errorf("编码 Moonlight 客户端私钥失败: %w", err)
	}

	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	return certificatePEM, keyPEM, nil
}

// buildClientIdentity 解析客户端证书与私钥的 PEM，私钥必须能用于签名。
func buildClientIdentity(certificatePEM []byte, keyPEM []byte) (clientIdentity, error) {
	tlsCertificate, err := tls.X509KeyPair(certificatePEM, keyPEM)

	if err != nil {
		return clientIdentity{}, fmt.Errorf("解析 Moonlight 客户端证书失败: %w", err)
	}

	certificate, err := x509.ParseCertificate(tlsCertificate.Certificate[0])

	if err != nil {
		return clientIdentity{}, fmt.Errorf("解析 Moonlight 客户端证书失败: %w", err)
	}

	signer, isSigner := tlsCertificate.PrivateKey.(crypto.Signer)

	if !isSigner {
		return clientIdentity{}, errors.New("客户端私钥不能用于签名")
	}

	return clientIdentity{
		certificatePEM: certificatePEM,
		certificate:    certificate,
		signer:         signer,
		tlsCertificate: tlsCertificate,
	}, nil
}
