// 生成并持久化局域网接口使用的自签名 TLS 证书
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package daemon

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LANCertificateFileName 是数据目录下保存局域网接口证书与私钥的文件名。
const LANCertificateFileName = "lan-api-cert.pem"

// lanCertificateValidity 是自签名证书的有效期，到期前一周起重新生成。
const lanCertificateValidity = 10 * 365 * 24 * time.Hour

// lanCertificateRenewBefore 是证书剩余有效期低于该值时重新生成。
const lanCertificateRenewBefore = 7 * 24 * time.Hour

// lanCertificateFileMode 是证书文件权限，只允许当前用户读写，文件内含私钥。
const lanCertificateFileMode = 0o600

// lanCertificateDirMode 是证书目录权限。
const lanCertificateDirMode = 0o700

// loadOrCreateLANCertificate 读取已保存的证书，文件不存在、损坏或即将过期时生成新证书并保存。
// path 为空或保存失败时证书只存在于内存，重启后指纹会变化，保存失败只记录告警。
func loadOrCreateLANCertificate(logger *slog.Logger, path string) (tls.Certificate, error) {
	if path != "" {
		certificate, err := readLANCertificate(path)

		if err == nil {
			return certificate, nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			logger.Warn("局域网接口证书不可用，重新生成", "path", path, "error", err)
		}
	}

	certificate, pemContent, err := generateLANCertificate()

	if err != nil {
		return tls.Certificate{}, err
	}

	if path == "" {
		return certificate, nil
	}

	if err := writeLANCertificate(path, pemContent); err != nil {
		logger.Warn("保存局域网接口证书失败，本次运行使用内存证书", "path", path, "error", err)
	}

	return certificate, nil
}

// readLANCertificate 读取证书文件并校验未接近过期。
func readLANCertificate(path string) (tls.Certificate, error) {
	content, err := os.ReadFile(path)

	if err != nil {
		return tls.Certificate{}, fmt.Errorf("读取证书文件失败: %w", err)
	}

	certificate, err := tls.X509KeyPair(content, content)

	if err != nil {
		return tls.Certificate{}, fmt.Errorf("解析证书文件失败: %w", err)
	}

	parsed, err := x509.ParseCertificate(certificate.Certificate[0])

	if err != nil {
		return tls.Certificate{}, fmt.Errorf("解析证书内容失败: %w", err)
	}

	if time.Until(parsed.NotAfter) < lanCertificateRenewBefore {
		return tls.Certificate{}, errors.New("证书即将过期")
	}

	return certificate, nil
}

// generateLANCertificate 生成 ECDSA P-256 自签名证书，返回证书与证书加私钥的 PEM 内容。
func generateLANCertificate() (tls.Certificate, []byte, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("生成证书私钥失败: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))

	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("生成证书序列号失败: %w", err)
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: "desklink-lan-api"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(lanCertificateValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	rawCertificate, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)

	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("创建自签名证书失败: %w", err)
	}

	rawKey, err := x509.MarshalPKCS8PrivateKey(privateKey)

	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("序列化证书私钥失败: %w", err)
	}

	pemContent := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rawCertificate})
	pemContent = append(pemContent, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: rawKey})...)

	certificate, err := tls.X509KeyPair(pemContent, pemContent)

	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("组装证书失败: %w", err)
	}

	return certificate, pemContent, nil
}

// writeLANCertificate 先写同目录临时文件再改名覆盖，避免中途失败留下半截文件。
func writeLANCertificate(path string, content []byte) error {
	directory := filepath.Dir(path)

	if err := os.MkdirAll(directory, lanCertificateDirMode); err != nil {
		return fmt.Errorf("创建证书目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, ".lan-api-cert-*.tmp")

	if err != nil {
		return fmt.Errorf("创建证书临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if err := finishLANCertificateTempFile(tempFile, content); err != nil {
		_ = os.Remove(tempPath)

		return err
	}

	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("替换证书文件失败: %w", err)
	}

	return nil
}

// finishLANCertificateTempFile 写入内容、设置权限、刷盘并关闭临时文件。
func finishLANCertificateTempFile(tempFile *os.File, content []byte) error {
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("写入证书临时文件失败: %w", err)
	}

	if err := tempFile.Chmod(lanCertificateFileMode); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("设置证书文件权限失败: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("刷新证书临时文件失败: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("关闭证书临时文件失败: %w", err)
	}

	return nil
}

// getCertificateFingerprint 返回证书的 SHA-256 指纹，十六进制大写，与控制端比对的格式一致。
func getCertificateFingerprint(certificate tls.Certificate) string {
	sum := sha256.Sum256(certificate.Certificate[0])

	return strings.ToUpper(hex.EncodeToString(sum[:]))
}
