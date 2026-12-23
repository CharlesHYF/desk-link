// 核验 Sunshine 用户运行目录、证书与配对迁移边界
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrepareSunshineStorageCreatesMatchingPairAndPreservesExistingPair(t *testing.T) {
	layout, user := newSunshineStorageFixture(t)
	require.NoError(t, PrepareSunshineStorage(layout, user))
	credentials := filepath.Join(layout.SunshineConfigDir(), "credentials")
	certPath := filepath.Join(credentials, certificateFileName)
	keyPath := filepath.Join(credentials, privateKeyFileName)
	cert, err := os.ReadFile(certPath)
	require.NoError(t, err)
	key, err := os.ReadFile(keyPath)
	require.NoError(t, err)
	_, err = tls.X509KeyPair(cert, key)
	require.NoError(t, err)

	migrated, _ := newSunshineStorageFixture(t)
	legacyCredentials := filepath.Join(migrated.SunshineConfigDir(), "credentials")
	require.NoError(t, os.Mkdir(legacyCredentials, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(legacyCredentials, certificateFileName), cert, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(legacyCredentials, privateKeyFileName), key, 0o600))
	state := []byte(`{"root":{"devices":[{"uniqueid":"existing-peer"}]}}`)
	require.NoError(t, os.WriteFile(filepath.Join(migrated.SunshineConfigDir(), "sunshine_state.json"), state, 0o600))

	require.NoError(t, PrepareSunshineStorage(migrated, user))
	require.NoError(t, PrepareSunshineStorage(migrated, user))
	copied, err := os.ReadFile(filepath.Join(migrated.SunshineRuntimeDir(), "sunshine_state.json"))
	require.NoError(t, err)
	assert.Equal(t, state, copied)
	gotCert, err := os.ReadFile(filepath.Join(legacyCredentials, certificateFileName))
	require.NoError(t, err)
	assert.Equal(t, cert, gotCert)
	gotKey, err := os.ReadFile(filepath.Join(legacyCredentials, privateKeyFileName))
	require.NoError(t, err)
	assert.Equal(t, key, gotKey)
}

func TestSunshineStorageRejectsLinkedRuntimeState(t *testing.T) {
	layout, user := newSunshineStorageFixture(t)
	require.NoError(t, PrepareSunshineStorage(layout, user))
	outside := filepath.Join(t.TempDir(), "outside.json")
	require.NoError(t, os.WriteFile(outside, []byte("protected"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(layout.SunshineRuntimeDir(), "sunshine_state.json")))

	_, err := OpenSunshineRuntimeState(layout.SunshineConfigDir(), user)

	require.Error(t, err)
	content, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "protected", string(content))
}

func newSunshineStorageFixture(t *testing.T) (Layout, ConsoleUser) {
	t.Helper()

	user := ConsoleUser{UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
	if !user.IsValid() {
		t.Skip("需要以图形会话用户权限运行隔离目录测试")
	}

	layout, err := NewLayout(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(layout.SunshineConfigDir(), 0o700))

	return layout, user
}
