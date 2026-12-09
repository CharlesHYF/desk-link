// 迁移 Sunshine 的已配对状态并限制用户会话的文件访问
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const (
	directoryOpenFlags       = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	privateFileMode          = 0o600
	maximumMigratedFileBytes = 32 << 20
	certificateFileName      = "cacert.pem"
	privateKeyFileName       = "cakey.pem"
)

// PrepareSunshineStorage 保留旧配对、证书与凭据并为已登记用户准备独立运行目录。
func PrepareSunshineStorage(layout Layout, user ConsoleUser) error {
	if !user.IsValid() {
		return ErrNoConsoleUser
	}

	rootOwner := uint32(os.Geteuid())
	config, err := openSunshineConfigDirectory(layout, rootOwner)
	if err != nil {
		return err
	}

	defer func() {
		_ = config.Close()
	}()

	if err := provisionSunshineCertificate(config, user, rootOwner); err != nil {
		return fmt.Errorf("准备 Sunshine 证书失败: %w", err)
	}

	if err := prepareSunshineRuntime(config, user, rootOwner); err != nil {
		return fmt.Errorf("准备 Sunshine 运行目录失败: %w", err)
	}

	return unix.Fchmod(int(config.Fd()), 0o711)
}

func openSunshineConfigDirectory(layout Layout, rootOwner uint32) (*os.File, error) {
	parentFD, err := unix.Open(layout.DataDir(), directoryOpenFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("读取 DeskLink 数据目录失败: %w", err)
	}

	parent := os.NewFile(uintptr(parentFD), layout.DataDir())
	defer func() {
		_ = parent.Close()
	}()

	if err := validateDirectory(parent, rootOwner); err != nil {
		return nil, err
	}

	return openDirectoryAt(parent, filepath.Base(layout.SunshineConfigDir()), rootOwner)
}

func openDirectoryAt(parent *os.File, name string, owner uint32) (*os.File, error) {
	fd, err := unix.Openat(int(parent.Fd()), name, directoryOpenFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("打开目录 %s 失败: %w", name, err)
	}

	directory := os.NewFile(uintptr(fd), filepath.Join(parent.Name(), name))
	if err := validateDirectory(directory, owner); err != nil {
		_ = directory.Close()

		return nil, err
	}

	return directory, nil
}

func validateDirectory(directory *os.File, owner uint32) error {
	var status unix.Stat_t
	if err := unix.Fstat(int(directory.Fd()), &status); err != nil {
		return err
	}

	if status.Uid != owner || status.Mode&0o022 != 0 {
		return fmt.Errorf("无法核验 Sunshine 目录所有者或权限: %s", directory.Name())
	}

	return nil
}

func openRegularFileAt(directory *os.File, name string, owners ...uint32) (*os.File, error) {
	if name != filepath.Base(name) || name == "." || name == ".." {
		return nil, ErrPathInvalid
	}

	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("打开 Sunshine 文件 %s 失败: %w", name, err)
	}

	var status unix.Stat_t
	if err := unix.Fstat(fd, &status); err != nil {
		_ = unix.Close(fd)

		return nil, err
	}

	if status.Mode&unix.S_IFMT == unix.S_IFREG && status.Nlink == 1 {
		for _, owner := range owners {
			if status.Uid == owner {
				return os.NewFile(uintptr(fd), name), nil
			}
		}
	}

	_ = unix.Close(fd)

	return nil, fmt.Errorf("无法核验 Sunshine 文件 %s 的归属或类型", name)
}

func prepareSunshineRuntime(config *os.File, user ConsoleUser, rootOwner uint32) error {
	runtime, err := openDirectoryAt(config, "runtime", user.UID)
	if err == nil {
		defer func() {
			_ = runtime.Close()
		}()

		if err := validatePrivateSunshineDirectory(runtime); err != nil {
			return err
		}

		home, err := openDirectoryAt(runtime, "home", user.UID)
		if err != nil {
			return err
		}

		privacyErr := validatePrivateSunshineDirectory(home)

		return errors.Join(privacyErr, home.Close())
	}

	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	stagePath, err := os.MkdirTemp(config.Name(), ".sunshine-runtime.")
	if err != nil {
		return err
	}

	defer func() {
		_ = os.RemoveAll(stagePath)
	}()

	stage, err := openDirectoryAt(config, filepath.Base(stagePath), rootOwner)
	if err != nil {
		return err
	}

	defer func() {
		_ = stage.Close()
	}()

	runtimePath := filepath.Join(stagePath, "runtime")
	homePath := filepath.Join(runtimePath, "home")
	if err := os.MkdirAll(homePath, 0o700); err != nil {
		return err
	}

	for _, name := range []string{"sunshine_state.json", "apps.json", "sunshine.log"} {
		content, err := readRegularFileAt(config, name, rootOwner)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return err
		}

		if err := writeOwnedFile(filepath.Join(runtimePath, name), content, user, privateFileMode); err != nil {
			return err
		}
	}

	for _, path := range []string{homePath, runtimePath} {
		if err := os.Chmod(path, 0o700); err != nil {
			return err
		}

		if err := os.Chown(path, int(user.UID), int(user.GID)); err != nil {
			return err
		}
	}

	return unix.RenameatxNp(int(stage.Fd()), "runtime", int(config.Fd()), "runtime", unix.RENAME_EXCL)
}

func provisionSunshineCertificate(config *os.File, user ConsoleUser, rootOwner uint32) error {
	if err := unix.Mkdirat(int(config.Fd()), "credentials", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}

	credentials, err := openDirectoryAt(config, "credentials", rootOwner)
	if err != nil {
		return err
	}

	defer func() {
		_ = credentials.Close()
	}()

	certificate, certErr := openRegularFileAt(credentials, certificateFileName, rootOwner)
	privateKey, keyErr := openRegularFileAt(credentials, privateKeyFileName, rootOwner, user.UID)

	if certificate != nil {
		defer func() {
			_ = certificate.Close()
		}()
	}

	if privateKey != nil {
		defer func() {
			_ = privateKey.Close()
		}()
	}

	if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		for _, name := range []string{"sunshine_state.json", "runtime"} {
			var previous unix.Stat_t

			if err := unix.Fstatat(int(config.Fd()), name, &previous, unix.AT_SYMLINK_NOFOLLOW); !errors.Is(err, os.ErrNotExist) {
				return errors.New("已有 Sunshine 状态缺少完整证书，保留原状态等待修复")
			}
		}

		return generateSunshineCertificate(config, user)
	}

	if certErr != nil || keyErr != nil {
		return errors.Join(certErr, keyErr)
	}

	certificatePEM, certErr := readBoundedSunshineFile(certificate)
	keyPEM, keyErr := readBoundedSunshineFile(privateKey)
	if certErr != nil || keyErr != nil {
		return errors.Join(certErr, keyErr)
	}

	if _, err := tls.X509KeyPair(certificatePEM, keyPEM); err != nil {
		return err
	}

	if err := privateKey.Chmod(privateFileMode); err != nil {
		return err
	}

	if err := privateKey.Chown(int(user.UID), int(user.GID)); err != nil {
		return err
	}

	if err := certificate.Chmod(0o644); err != nil {
		return err
	}

	return unix.Fchmod(int(credentials.Fd()), 0o711)
}

func generateSunshineCertificate(config *os.File, user ConsoleUser) error {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}

	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Sunshine"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().AddDate(20, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	encoded, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return err
	}

	stagePath, err := os.MkdirTemp(config.Name(), ".sunshine-credentials.")
	if err != nil {
		return err
	}

	defer func() {
		_ = os.RemoveAll(stagePath)
	}()

	stage, err := openDirectoryAt(config, filepath.Base(stagePath), uint32(os.Geteuid()))
	if err != nil {
		return err
	}

	defer func() {
		_ = stage.Close()
	}()

	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: encoded})
	key := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})

	certificatePath := filepath.Join(stagePath, certificateFileName)
	if err := os.WriteFile(certificatePath, certificate, 0o644); err != nil {
		return err
	}

	if err := os.Chmod(certificatePath, 0o644); err != nil {
		return err
	}

	if err := writeOwnedFile(filepath.Join(stagePath, privateKeyFileName), key, user, privateFileMode); err != nil {
		return err
	}

	if err := stage.Chmod(0o711); err != nil {
		return err
	}

	return unix.Renameat(int(config.Fd()), filepath.Base(stagePath), int(config.Fd()), "credentials")
}

func writeOwnedFile(path string, content []byte, owner ConsoleUser, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}

	if _, err := file.Write(content); err != nil {
		return errors.Join(err, file.Close())
	}

	return errors.Join(file.Chown(int(owner.UID), int(owner.GID)), file.Close())
}

func readRegularFileAt(directory *os.File, name string, owner uint32) ([]byte, error) {
	file, err := openRegularFileAt(directory, name, owner)
	if err != nil {
		return nil, err
	}

	defer func() {
		_ = file.Close()
	}()

	return readBoundedSunshineFile(file)
}

func readBoundedSunshineFile(file *os.File) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(file, maximumMigratedFileBytes+1))
	if err != nil {
		return nil, err
	}

	if len(content) > maximumMigratedFileBytes {
		return nil, fmt.Errorf("无法读取超出大小上限的 Sunshine 文件 %s", file.Name())
	}

	return content, nil
}

// OpenSunshineRuntimeState 打开已登记用户的普通状态文件，拒绝目录和文件链接。
func OpenSunshineRuntimeState(configPath string, user ConsoleUser) (*os.File, error) {
	return openSunshineRuntimeFile(configPath, user, "sunshine_state.json")
}

// OpenSunshineRuntimeLog 打开登记用户可写的固定普通日志文件。
func OpenSunshineRuntimeLog(configPath string, user ConsoleUser) (*os.File, error) {
	return openSunshineRuntimeFile(configPath, user, "sunshine.log")
}

func openSunshineRuntimeFile(configPath string, user ConsoleUser, fileName string) (*os.File, error) {
	if !user.IsValid() {
		return nil, ErrNoConsoleUser
	}

	rootFD, err := unix.Open(configPath, directoryOpenFlags, 0)
	if err != nil {
		return nil, err
	}

	config := os.NewFile(uintptr(rootFD), configPath)
	defer func() {
		_ = config.Close()
	}()

	if err := validateDirectory(config, uint32(os.Geteuid())); err != nil {
		return nil, err
	}

	runtime, err := openDirectoryAt(config, "runtime", user.UID)
	if err != nil {
		return nil, err
	}

	defer func() {
		_ = runtime.Close()
	}()

	if err := validatePrivateSunshineDirectory(runtime); err != nil {
		return nil, err
	}

	return openRegularFileAt(runtime, fileName, user.UID)
}

func validatePrivateSunshineDirectory(directory *os.File) error {
	info, err := directory.Stat()
	if err != nil {
		return err
	}

	if info.Mode().Perm() != 0o700 {
		return fmt.Errorf("仅允许登记用户访问 Sunshine 运行目录: %s", directory.Name())
	}

	return nil
}
