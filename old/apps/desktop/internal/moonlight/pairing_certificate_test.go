// 验证主机条目中的空证书与无效证书不被当作已配对
// 创建日期：2026-12-11
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// emptyCertificateSettings 是 Moonlight 添加主机后、配对完成前保存的主机条目，srvcert 为空 PEM 模板。
const emptyCertificateSettings = "[hosts]\n1\\hostname=DeskLink\n1\\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\\n-----END CERTIFICATE-----\\n)\n1\\uuid=" + testServerUUID + "\nsize=1\n"

func TestHostEntryRejectsInvalidServerCertificates(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{name: "missing"},
		{name: "empty-byte-array", value: "@ByteArray()"},
		{name: "empty-pem", value: `@ByteArray(-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n)`},
		{name: "quoted-empty-pem", value: `"@ByteArray(-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n)"`},
		{name: "invalid-der", value: encodeQtByteArray(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("invalid")}))},
		{name: "wrong-pem-type", value: encodeQtByteArray(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("invalid")}))},
		{name: "incomplete-pem", value: `@ByteArray(-----BEGIN CERTIFICATE-----\nYWJj)`},
		{name: "invalid-qt-escape", value: `@ByteArray(\xzz)`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			entry := hostEntry{values: map[string]string{"srvcert": testCase.value}}

			assert.False(t, entry.isPaired(), "无效证书不能表示配对成功")
		})
	}
}

func TestHostEntryAcceptsValidServerCertificate(t *testing.T) {
	certificate := buildTestKeyPair(t, "Sunshine Gamestream Host")
	encoded := encodeQtByteArray(certificate.certificatePEM)

	for _, value := range []string{encoded, `"` + encoded + `"`} {
		entry := hostEntry{values: map[string]string{"srvcert": value}}

		assert.True(t, entry.isPaired())
	}
}

func TestReconcileHostRejectsEmptyCertificateInWindowsSettings(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, "Moonlight Game Streaming Project", "Moonlight.ini")
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte("[hosts]\r\n1\\uuid="+testServerUUID+"\r\n1\\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\\n-----END CERTIFICATE-----\\n)\r\nsize=1\r\n"), 0o600))
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired)

	isPaired, err := launcher.isServerPairedInSettings(testServerUUID)

	require.NoError(t, err)
	assert.False(t, isPaired)
}
