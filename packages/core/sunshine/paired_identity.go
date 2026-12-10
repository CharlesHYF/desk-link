// 读取 Sunshine 状态文件中的已配对证书身份，并找出同一证书的重复配对记录
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package sunshine

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"strings"
)

// PairedIdentity 是状态文件中的一条已配对记录，CertificateDER 为空表示证书无法解析。
type PairedIdentity struct {
	UUID           string
	Name           string
	IsEnabled      bool
	CertificateDER []byte
}

// pairedStateDocument 是 sunshine_state.json 中与配对记录相关的部分。
type pairedStateDocument struct {
	Root struct {
		NamedDevices []pairedStateDevice `json:"named_devices"`
	} `json:"root"`
}

// pairedStateDevice 是状态文件中的一条配对记录，enabled 由 boost ptree 写成字符串，旧版本没有该字段。
type pairedStateDevice struct {
	Name    string          `json:"name"`
	Cert    string          `json:"cert"`
	UUID    string          `json:"uuid"`
	Enabled json.RawMessage `json:"enabled"`
}

// ReadPairedIdentities 读取状态文件中的全部配对记录，顺序与文件一致。
func ReadPairedIdentities(stateFile string) ([]PairedIdentity, error) {
	content, err := os.ReadFile(stateFile)

	if err != nil {
		return nil, fmt.Errorf("读取 Sunshine 状态文件失败: %w", err)
	}

	var document pairedStateDocument

	if err := json.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("解析 Sunshine 状态文件失败: %w", err)
	}

	identities := make([]PairedIdentity, 0, len(document.Root.NamedDevices))

	for _, device := range document.Root.NamedDevices {
		identities = append(identities, PairedIdentity{
			UUID:           device.UUID,
			Name:           device.Name,
			IsEnabled:      parseEnabledFlag(device.Enabled),
			CertificateDER: parseCertificateDER(device.Cert),
		})
	}

	return identities, nil
}

// parseEnabledFlag 解析启用标记，缺失时按 Sunshine 的默认值视为启用，无法识别的值视为禁用。
func parseEnabledFlag(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}

	var flag bool

	if err := json.Unmarshal(raw, &flag); err == nil {
		return flag
	}

	var text string

	if err := json.Unmarshal(raw, &text); err != nil {
		return false
	}

	return strings.EqualFold(strings.TrimSpace(text), "true")
}

// parseCertificateDER 把 PEM 证书解析为 DER，无法解析时返回 nil。
func parseCertificateDER(certificatePEM string) []byte {
	block, _ := pem.Decode([]byte(certificatePEM))

	if block == nil || block.Type != "CERTIFICATE" {
		return nil
	}

	certificate, err := x509.ParseCertificate(block.Bytes)

	if err != nil {
		return nil
	}

	return certificate.Raw
}

// PlanDuplicateRemoval 返回需要取消的重复配对编号：证书 DER 完全相同的记录只保留一条。
// 同组有禁用记录时保留第一条禁用记录，不恢复授权；全部启用时优先保留 preferredUUIDs 中的记录，否则保留文件中最早的一条。
func PlanDuplicateRemoval(identities []PairedIdentity, preferredUUIDs map[string]struct{}) []string {
	groups := make(map[string][]PairedIdentity)
	groupOrder := make([]string, 0, len(identities))

	for _, identity := range identities {
		if len(identity.CertificateDER) == 0 || identity.UUID == "" {
			continue
		}

		key := string(identity.CertificateDER)

		if _, isKnown := groups[key]; !isKnown {
			groupOrder = append(groupOrder, key)
		}

		groups[key] = append(groups[key], identity)
	}

	var removedUUIDs []string

	for _, key := range groupOrder {
		group := groups[key]

		if len(group) < 2 {
			continue
		}

		keptUUID := selectKeptIdentity(group, preferredUUIDs)

		for _, identity := range group {
			if identity.UUID == keptUUID {
				continue
			}

			removedUUIDs = append(removedUUIDs, identity.UUID)
		}
	}

	return removedUUIDs
}

// selectKeptIdentity 选出同一证书重复记录中要保留的编号。
func selectKeptIdentity(group []PairedIdentity, preferredUUIDs map[string]struct{}) string {
	for _, identity := range group {
		if !identity.IsEnabled {
			return identity.UUID
		}
	}

	for _, identity := range group {
		if _, isPreferred := preferredUUIDs[identity.UUID]; isPreferred {
			return identity.UUID
		}
	}

	return group[0].UUID
}
