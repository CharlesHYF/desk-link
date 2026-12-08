// 连接记录的数据结构、筛选条件与对端信息解析
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package records 保存本机的连接记录，只存在本机，不含连接码、密码、令牌与密钥。
package records

import (
	"net/netip"
	"strings"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// MaxRecordAge 是连接记录的最长保留时间，开始时间早于它的记录在写入与加载时删除。
const MaxRecordAge = 180 * 24 * time.Hour

// MaxRecordCount 是连接记录的最大保留条数，超出时保留开始时间最新的记录。
const MaxRecordCount = 5000

// FileName 是数据目录下保存连接记录的文件名。
const FileName = "connection-records.json"

// Record 是一次连接申请的记录，字段与 ConnectionRecord 一一对应，只保存展示所需的信息。
type Record struct {
	RecordID        string                         `json:"record_id"`
	StartedAtUnixMs int64                          `json:"started_at_unix_ms"`
	Direction       desklinkv1.ConnectionDirection `json:"direction"`
	PeerName        string                         `json:"peer_name"`
	Method          desklinkv1.ConnectionMethod    `json:"method"`
	Link            desklinkv1.ConnectionLink      `json:"link"`
	RegionName      string                         `json:"region_name"`
	DurationMs      int64                          `json:"duration_ms"`
	IsInProgress    bool                           `json:"is_in_progress"`
	Result          desklinkv1.ConnectionResult    `json:"result"`
	EndReason       desklinkv1.ConnectionEndReason `json:"end_reason"`
}

// Filter 是连接记录的筛选条件，UNSPECIFIED 表示不筛选该项。
type Filter struct {
	Direction desklinkv1.ConnectionDirection
	Result    desklinkv1.ConnectionResult
}

// Recorder 是连接记录的写入能力，由 Store 实现，被控侧与控制侧各自按需声明子集。
type Recorder interface {
	Append(record Record) (string, error)
	Finish(recordID string, endedAt time.Time, reason desklinkv1.ConnectionEndReason) error
}

// ToProto 把记录转换为接口消息。
func (record Record) ToProto() *desklinkv1.ConnectionRecord {
	return &desklinkv1.ConnectionRecord{
		RecordId:        record.RecordID,
		StartedAtUnixMs: record.StartedAtUnixMs,
		Direction:       record.Direction,
		PeerName:        record.PeerName,
		Method:          record.Method,
		Link:            record.Link,
		RegionName:      record.RegionName,
		DurationMs:      record.DurationMs,
		IsInProgress:    record.IsInProgress,
		Result:          record.Result,
		EndReason:       record.EndReason,
	}
}

// matches 判断记录是否满足筛选条件。
func (filter Filter) matches(record Record) bool {
	if filter.Direction != desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_UNSPECIFIED && record.Direction != filter.Direction {
		return false
	}

	if filter.Result != desklinkv1.ConnectionResult_CONNECTION_RESULT_UNSPECIFIED && record.Result != filter.Result {
		return false
	}

	return true
}

// ResolvePeerName 返回对端显示名：优先取设备名，没有设备名时取地址。
func ResolvePeerName(deviceName string, address string) string {
	trimmedName := strings.TrimSpace(deviceName)

	if trimmedName != "" {
		return trimmedName
	}

	return strings.TrimSpace(address)
}

// ConvertMethod 把认证方式转换为记录里的连接方式，无法识别时返回 UNSPECIFIED。
func ConvertMethod(method desklinkv1.AuthMethod) desklinkv1.ConnectionMethod {
	switch method {
	case desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT:
		return desklinkv1.ConnectionMethod_CONNECTION_METHOD_SAME_ACCOUNT
	case desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE:
		return desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE
	case desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD:
		return desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD
	default:
		return desklinkv1.ConnectionMethod_CONNECTION_METHOD_UNSPECIFIED
	}
}

// ConvertSessionEndReason 把会话结束原因转换为记录里的断开原因，未指定时按被控端本地断开处理。
func ConvertSessionEndReason(reason session.EndReason) desklinkv1.ConnectionEndReason {
	switch reason {
	case session.EndReasonControllerEnded:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED
	case session.EndReasonNetworkLost:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST
	case session.EndReasonRemoteControlDisabled:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_REMOTE_CONTROL_DISABLED
	default:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED
	}
}

// FindPeerLink 按对端地址在链路快照里查找链路类型与中继区域，直连返回 DIRECT，中继返回 RELAY 与区域名，找不到时返回 UNSPECIFIED。
func FindPeerLink(links []tailnet.PeerLink, address string) (desklinkv1.ConnectionLink, string) {
	peerAddress, err := netip.ParseAddr(strings.TrimSpace(address))

	if err != nil {
		return desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""
	}

	peerAddress = peerAddress.Unmap()

	for _, link := range links {
		if link.Address != peerAddress {
			continue
		}

		switch link.Kind {
		case tailnet.LinkKindDirect:
			return desklinkv1.ConnectionLink_CONNECTION_LINK_DIRECT, ""
		case tailnet.LinkKindRelay, tailnet.LinkKindPeerRelay:
			return desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY, link.RegionName
		default:
			return desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""
		}
	}

	return desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""
}
