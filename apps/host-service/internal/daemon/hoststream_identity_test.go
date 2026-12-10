// 被控端同一客户端证书重复配对记录处理的单元测试
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package daemon

import (
	"context"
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

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// identityDevice 是模拟状态文件中的一条配对记录。
type identityDevice struct {
	Name    string `json:"name"`
	Cert    string `json:"cert"`
	UUID    string `json:"uuid"`
	Enabled string `json:"enabled"`
}

// identityState 模拟 Sunshine 的配对表，任何变更都同步写出状态文件。
type identityState struct {
	t         *testing.T
	stateFile string
	devices   []identityDevice
}

// newIdentityState 创建配对表并写出初始状态文件。
func newIdentityState(t *testing.T, devices []identityDevice) *identityState {
	t.Helper()

	state := &identityState{
		t:         t,
		stateFile: filepath.Join(t.TempDir(), "sunshine_state.json"),
		devices:   devices,
	}
	state.save()

	return state
}

// save 按 Sunshine save_state 的结构写出状态文件，enabled 与 boost ptree 一样写成字符串。
func (state *identityState) save() {
	content, err := json.Marshal(map[string]any{
		"root": map[string]any{
			"uniqueid":      "host-unique-id",
			"named_devices": state.devices,
		},
	})
	require.NoError(state.t, err)
	require.NoError(state.t, os.WriteFile(state.stateFile, content, 0o600))
}

// listClients 返回与 /api/clients/list 一致的列表。
func (state *identityState) listClients() []sunshine.PairedClient {
	clients := make([]sunshine.PairedClient, 0, len(state.devices))

	for _, device := range state.devices {
		clients = append(clients, sunshine.PairedClient{
			Name: device.Name,
			UUID: device.UUID,
		})
	}

	return clients
}

// attach 让替身 API 的提交与取消配对作用在配对表上，appended 是配对完成后 Sunshine 写入的记录。
// isReplacing 为 true 时模拟新版 Sunshine：先删除同一证书的旧记录再追加；否则模拟旧版直接追加。
func (state *identityState) attach(fixture *streamFixture, appended identityDevice, isReplacing bool) {
	api := fixture.instance.api
	fixture.instance.stateFile = state.stateFile
	api.pairedClients = state.listClients()
	api.onSubmit = func(api *fakeSunshineAPI) {
		if isReplacing {
			state.removeByCertificate(appended.Cert)
		}

		state.devices = append(state.devices, appended)
		state.save()
		api.pairedClients = state.listClients()
	}
	api.onUnpair = func(api *fakeSunshineAPI, uuid string) {
		state.removeByUUID(uuid)
		state.save()
		api.pairedClients = state.listClients()
	}
}

// removeByCertificate 删除证书相同的记录。
func (state *identityState) removeByCertificate(certificate string) {
	kept := state.devices[:0]

	for _, device := range state.devices {
		if device.Cert == certificate {
			continue
		}

		kept = append(kept, device)
	}

	state.devices = kept
}

// removeByUUID 删除编号相同的记录。
func (state *identityState) removeByUUID(uuid string) {
	kept := state.devices[:0]

	for _, device := range state.devices {
		if device.UUID == uuid {
			continue
		}

		kept = append(kept, device)
	}

	state.devices = kept
}

// enabledCountByCertificate 统计证书相同且启用的记录数。
func (state *identityState) enabledCountByCertificate(certificate string) int {
	count := 0

	for _, device := range state.devices {
		if device.Cert == certificate && device.Enabled == "true" {
			count++
		}
	}

	return count
}

// submitSessionPin 为同账号会话提交配对 PIN。
func (fixture *streamFixture) submitSessionPin(t *testing.T, response *desklinkv1.RequestSessionResponse, clientName string) {
	t.Helper()

	_, err := fixture.newSessionClient().SubmitPairingPin(context.Background(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "1234",
		ClientName: clientName,
	}, response.GetSessionToken()))

	require.NoError(t, err)
}

// buildClientCertificatePEM 生成一张客户端自签名证书。
func buildClientCertificatePEM(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "NVIDIA GameStream Client",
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

func TestRepeatedPairingWithSameCertificateLeavesSingleEnabledIdentity(t *testing.T) {
	certificate := buildClientCertificatePEM(t)
	fixture := newStreamFixture(t)
	state := newIdentityState(t, []identityDevice{
		{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-account", Enabled: "true"},
	})
	state.attach(fixture, identityDevice{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-repeat", Enabled: "true"}, false)
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	fixture.submitSessionPin(t, response, "HoladeAir.lan")

	assert.Equal(t, 1, state.enabledCountByCertificate(certificate), "同一证书只能剩一条启用记录，否则 Sunshine 拒绝认证")
	assert.Equal(t, []string{"uuid-repeat"}, fixture.instance.api.getUnpairedUUIDs(), "保留提交 PIN 前已有的编号")
}

func TestCodeSessionReusingAccountIdentityKeepsItAfterEnd(t *testing.T) {
	certificate := buildClientCertificatePEM(t)
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	state := newIdentityState(t, []identityDevice{
		{Name: "Office Mac", Cert: certificate, UUID: "uuid-account", Enabled: "true"},
	})
	state.attach(fixture, identityDevice{Name: "Office Mac", Cert: certificate, UUID: "uuid-replaced", Enabled: "true"}, true)
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSessionAs(t, "Office Mac")
	fixture.submitCodeSessionPin(t, response, "Office Mac")
	fixture.endCodeSession(t, response)

	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "连接码会话沿用了同账号已授权的证书，结束时不能撤销该授权")
	assert.Equal(t, 1, state.enabledCountByCertificate(certificate))
}

func TestCodeSessionNewIdentityIsStillRevokedAtEnd(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	state := newIdentityState(t, []identityDevice{
		{Name: "Office Mac", Cert: buildClientCertificatePEM(t), UUID: "uuid-account", Enabled: "true"},
	})
	state.attach(fixture, identityDevice{Name: "Office Mac", Cert: buildClientCertificatePEM(t), UUID: "uuid-code", Enabled: "true"}, false)
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSessionAs(t, "Office Mac")
	fixture.submitCodeSessionPin(t, response, "Office Mac")
	fixture.endCodeSession(t, response)

	assert.Equal(t, []string{"uuid-code"}, fixture.instance.api.getUnpairedUUIDs(), "同名不同证书是本会话新增的授权，结束时取消")
}

func TestSunshineStartRemovesLegacyDuplicateIdentities(t *testing.T) {
	certificate := buildClientCertificatePEM(t)
	fixture := newStreamFixture(t)
	state := newIdentityState(t, []identityDevice{
		{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-first", Enabled: "true"},
		{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-second", Enabled: "true"},
	})
	state.attach(fixture, identityDevice{}, false)
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "启动后取消历史重复记录", func() bool { return len(fixture.instance.api.getUnpairedUUIDs()) == 1 })
	assert.Equal(t, []string{"uuid-second"}, fixture.instance.api.getUnpairedUUIDs())
	assert.Equal(t, 1, state.enabledCountByCertificate(certificate))
}

func TestSunshineStartKeepsDisabledDuplicateIdentityRejected(t *testing.T) {
	certificate := buildClientCertificatePEM(t)
	fixture := newStreamFixture(t)
	state := newIdentityState(t, []identityDevice{
		{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-enabled", Enabled: "true"},
		{Name: "HoladeAir.lan", Cert: certificate, UUID: "uuid-disabled", Enabled: "false"},
	})
	state.attach(fixture, identityDevice{}, false)
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "启动后整理混合启用与禁用的重复记录", func() bool { return len(fixture.instance.api.getUnpairedUUIDs()) == 1 })
	assert.Equal(t, []string{"uuid-enabled"}, fixture.instance.api.getUnpairedUUIDs(), "禁用的身份不能被自动恢复授权")
	assert.Equal(t, 0, state.enabledCountByCertificate(certificate))
}
