// Sunshine 已配对证书身份读取与重复记录判定的单元测试
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package sunshine

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testStateDevice 是写入测试状态文件的一条配对记录，Enabled 为 nil 时不写该字段。
type testStateDevice struct {
	Name    string `json:"name"`
	Cert    string `json:"cert"`
	UUID    string `json:"uuid"`
	Enabled any    `json:"enabled,omitempty"`
}

// buildTestCertificatePEM 用给定私钥与序列号生成自签名证书 PEM。
func buildTestCertificatePEM(t *testing.T, key *ecdsa.PrivateKey, serial int64, commonName string) string {
	t.Helper()

	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject: pkix.Name{
			CommonName: commonName,
		},
		NotBefore: time.Unix(1700000000, 0),
		NotAfter:  time.Unix(1900000000, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: der,
	}))
}

// newTestKey 生成测试私钥。
func newTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	return key
}

// writeTestState 写出与 Sunshine save_state 结构一致的状态文件。
func writeTestState(t *testing.T, devices []testStateDevice) string {
	t.Helper()

	document := map[string]any{
		"root": map[string]any{
			"uniqueid":      "host-unique-id",
			"named_devices": devices,
		},
	}
	content, err := json.Marshal(document)
	require.NoError(t, err)

	stateFile := filepath.Join(t.TempDir(), "sunshine_state.json")
	require.NoError(t, os.WriteFile(stateFile, content, 0o600))

	return stateFile
}

func TestReadPairedIdentitiesParsesBoostStringFlags(t *testing.T) {
	certificate := buildTestCertificatePEM(t, newTestKey(t), 1, "client")
	stateFile := writeTestState(t, []testStateDevice{
		{Name: "a", Cert: certificate, UUID: "uuid-a", Enabled: "true"},
		{Name: "b", Cert: certificate, UUID: "uuid-b", Enabled: "false"},
		{Name: "c", Cert: certificate, UUID: "uuid-c"},
		{Name: "d", Cert: "not a certificate", UUID: "uuid-d", Enabled: true},
	})

	identities, err := ReadPairedIdentities(stateFile)

	require.NoError(t, err)
	require.Len(t, identities, 4)
	assert.True(t, identities[0].IsEnabled)
	assert.False(t, identities[1].IsEnabled, "boost ptree 把 false 写成字符串")
	assert.True(t, identities[2].IsEnabled, "旧版本没有 enabled 字段时按启用处理")
	assert.NotEmpty(t, identities[0].CertificateDER)
	assert.Empty(t, identities[3].CertificateDER, "无法解析的证书不参与比较")
}

func TestReadPairedIdentitiesReportsMissingFile(t *testing.T) {
	_, err := ReadPairedIdentities(filepath.Join(t.TempDir(), "missing.json"))

	assert.Error(t, err)
}

func TestPlanDuplicateRemovalKeepsPreferredEnabledIdentity(t *testing.T) {
	certificate := buildTestCertificatePEM(t, newTestKey(t), 1, "client")
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: certificate, UUID: "uuid-old", Enabled: "true"},
		{Name: "Mac", Cert: certificate, UUID: "uuid-new", Enabled: "true"},
	})

	removed := PlanDuplicateRemoval(identities, map[string]struct{}{"uuid-old": {}})

	assert.Equal(t, []string{"uuid-new"}, removed, "保留提交 PIN 前已有的编号")
}

func TestPlanDuplicateRemovalKeepsEarliestWithoutPreference(t *testing.T) {
	certificate := buildTestCertificatePEM(t, newTestKey(t), 1, "client")
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: certificate, UUID: "uuid-first", Enabled: "true"},
		{Name: "Mac", Cert: certificate, UUID: "uuid-second", Enabled: "true"},
		{Name: "Mac", Cert: certificate, UUID: "uuid-third", Enabled: "true"},
	})

	removed := PlanDuplicateRemoval(identities, nil)

	assert.Equal(t, []string{"uuid-second", "uuid-third"}, removed)
}

func TestPlanDuplicateRemovalKeepsDisabledIdentityRejected(t *testing.T) {
	certificate := buildTestCertificatePEM(t, newTestKey(t), 1, "client")
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: certificate, UUID: "uuid-enabled", Enabled: "true"},
		{Name: "Mac", Cert: certificate, UUID: "uuid-disabled", Enabled: "false"},
	})

	removed := PlanDuplicateRemoval(identities, map[string]struct{}{"uuid-enabled": {}})

	assert.Equal(t, []string{"uuid-enabled"}, removed, "混合启用与禁用时只保留禁用记录，不自动恢复授权")
}

func TestPlanDuplicateRemovalKeepsSameNameDifferentCertificates(t *testing.T) {
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: buildTestCertificatePEM(t, newTestKey(t), 1, "client"), UUID: "uuid-a", Enabled: "true"},
		{Name: "Mac", Cert: buildTestCertificatePEM(t, newTestKey(t), 1, "client"), UUID: "uuid-b", Enabled: "true"},
	})

	assert.Empty(t, PlanDuplicateRemoval(identities, nil), "同名不同证书是不同身份")
}

func TestPlanDuplicateRemovalKeepsSamePublicKeyDifferentCertificates(t *testing.T) {
	key := newTestKey(t)
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: buildTestCertificatePEM(t, key, 1, "client"), UUID: "uuid-a", Enabled: "true"},
		{Name: "Mac", Cert: buildTestCertificatePEM(t, key, 2, "client"), UUID: "uuid-b", Enabled: "true"},
	})

	assert.Empty(t, PlanDuplicateRemoval(identities, nil), "同公钥但证书不同不合并")
}

func TestPlanDuplicateRemovalIgnoresUnparsableCertificates(t *testing.T) {
	identities := readTestIdentities(t, []testStateDevice{
		{Name: "Mac", Cert: "broken", UUID: "uuid-a", Enabled: "true"},
		{Name: "Mac", Cert: "broken", UUID: "uuid-b", Enabled: "true"},
	})

	assert.Empty(t, PlanDuplicateRemoval(identities, nil))
}

// readTestIdentities 写出状态文件后读回配对记录。
func readTestIdentities(t *testing.T, devices []testStateDevice) []PairedIdentity {
	t.Helper()

	identities, err := ReadPairedIdentities(writeTestState(t, devices))
	require.NoError(t, err)

	return identities
}
