// 局域网接口 TLS 证书生成与持久化的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package daemon

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadOrCreateLANCertificateIsStableWhenPersisted(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), "nested", LANCertificateFileName)

	first, err := loadOrCreateLANCertificate(logger, path)

	require.NoError(t, err)

	second, err := loadOrCreateLANCertificate(logger, path)

	require.NoError(t, err)
	assert.Equal(t, getCertificateFingerprint(first), getCertificateFingerprint(second))

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)

		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "证书文件含私钥，只允许当前用户读写")
	}
}

func TestLoadOrCreateLANCertificateRegeneratesCorruptFile(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), LANCertificateFileName)

	require.NoError(t, os.WriteFile(path, []byte("not a certificate"), 0o600))

	certificate, err := loadOrCreateLANCertificate(logger, path)

	require.NoError(t, err)

	reloaded, err := loadOrCreateLANCertificate(logger, path)

	require.NoError(t, err)
	assert.Equal(t, getCertificateFingerprint(certificate), getCertificateFingerprint(reloaded), "损坏的文件应被新证书覆盖")
}

func TestLoadOrCreateLANCertificateWithoutPathStaysInMemory(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	first, err := loadOrCreateLANCertificate(logger, "")

	require.NoError(t, err)

	second, err := loadOrCreateLANCertificate(logger, "")

	require.NoError(t, err)
	assert.NotEqual(t, getCertificateFingerprint(first), getCertificateFingerprint(second))
}

func TestLoadOrCreateLANCertificateKeepsRunningWhenSaveFails(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	blocker := filepath.Join(t.TempDir(), "file")

	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	certificate, err := loadOrCreateLANCertificate(logger, filepath.Join(blocker, LANCertificateFileName))

	require.NoError(t, err, "证书无法保存时仍应使用内存证书")
	assert.NotEmpty(t, certificate.Certificate)
}
