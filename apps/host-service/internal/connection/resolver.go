// 控制端按 9 位设备 ID 查找被控端地址：局域网广播发现与同一 tailnet 内逐个询问并行进行
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connection

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/discovery"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// lanDiscoveryWait 是局域网发现的应答收集时间。
const lanDiscoveryWait = 1500 * time.Millisecond

// tailnetIdentityTimeout 是向 tailnet 对端询问设备 ID 的单次超时。
const tailnetIdentityTimeout = 2 * time.Second

// ErrDeviceUnresolved 表示局域网与 tailnet 内都没有找到该设备 ID。
var ErrDeviceUnresolved = errors.New("没有找到该设备 ID")

// ResolvedDevice 是按设备 ID 找到的被控端。
type ResolvedDevice struct {
	Address                netip.Addr
	IsRemoteControlAllowed bool
	// IsReachable 表示对端的凭据接口正在监听，为 false 时按对方离线提示。
	IsReachable bool
}

// DeviceResolver 按 9 位设备 ID 查找被控端地址，找不到时返回 ErrDeviceUnresolved；跨账号查找另行实现该接口。
type DeviceResolver interface {
	ResolveDevice(ctx context.Context, deviceCode string) (ResolvedDevice, error)
}

// PeerLister 列出当前 tailnet 中的对端，*tailnet.Node 已满足。
type PeerLister interface {
	ListPeers(ctx context.Context) ([]tailnet.PeerInfo, error)
}

// multiDeviceResolver 并行调用多个解析实现，按实现顺序取第一个找到的结果。
type multiDeviceResolver struct {
	resolvers []DeviceResolver
}

// ResolveDevice 并行查找，排在前面的实现找到时优先使用，全部找不到时返回 ErrDeviceUnresolved。
func (resolver *multiDeviceResolver) ResolveDevice(ctx context.Context, deviceCode string) (ResolvedDevice, error) {
	results := make([]ResolvedDevice, len(resolver.resolvers))
	errs := make([]error, len(resolver.resolvers))

	var waitGroup sync.WaitGroup

	for index, current := range resolver.resolvers {
		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			results[index], errs[index] = current.ResolveDevice(ctx, deviceCode)
		}()
	}

	waitGroup.Wait()

	for index := range resolver.resolvers {
		if errs[index] == nil {
			return results[index], nil
		}
	}

	if ctx.Err() != nil {
		return ResolvedDevice{}, ctx.Err()
	}

	return ResolvedDevice{}, ErrDeviceUnresolved
}

// tailnetDeviceResolver 在已登录时向同一 tailnet 的在线对端询问设备 ID。
type tailnetDeviceResolver struct {
	peers            PeerDirectory
	newSessionClient func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient
}

// ResolveDevice 并行调用在线对端的 GetDeviceIdentity，设备 ID 一致的第一个对端即为结果；未登录或不支持列出对端时返回 ErrDeviceUnresolved。
func (resolver *tailnetDeviceResolver) ResolveDevice(ctx context.Context, deviceCode string) (ResolvedDevice, error) {
	lister, isLister := resolver.peers.(PeerLister)

	if !isLister {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	status, err := resolver.peers.GetStatus(ctx)

	if err != nil || status.DeviceID == "" {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	peers, err := lister.ListPeers(ctx)

	if err != nil {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	queryContext, cancel := context.WithTimeout(ctx, tailnetIdentityTimeout)
	defer cancel()

	found := make(chan ResolvedDevice, len(peers))

	var waitGroup sync.WaitGroup

	for _, peer := range peers {
		if !peer.IsOnline || !peer.Address.IsValid() {
			continue
		}

		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			resolved, isMatched := resolver.queryPeer(queryContext, peer.Address, deviceCode)

			if isMatched {
				found <- resolved
			}
		}()
	}

	go func() {
		waitGroup.Wait()
		close(found)
	}()

	resolved, isFound := <-found

	if !isFound {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	return resolved, nil
}

// queryPeer 询问一个对端的设备 ID，与 deviceCode 一致时第二个返回值为 true。
func (resolver *tailnetDeviceResolver) queryPeer(ctx context.Context, address netip.Addr, deviceCode string) (ResolvedDevice, bool) {
	client := resolver.newSessionClient(address, "")
	response, err := client.GetDeviceIdentity(ctx, connect.NewRequest(&desklinkv1.GetDeviceIdentityRequest{}))

	if err != nil || response.Msg.GetDeviceCode() != deviceCode {
		return ResolvedDevice{}, false
	}

	return ResolvedDevice{
		Address:                address,
		IsRemoteControlAllowed: response.Msg.GetIsRemoteControlAllowed(),
		IsReachable:            true,
	}, true
}

// lanDeviceResolver 用 UDP 广播在局域网内查找设备 ID。
type lanDeviceResolver struct {
	listTargets func() []netip.AddrPort
}

// ResolveDevice 广播发现请求，收到匹配应答时返回应答来源地址。
func (resolver *lanDeviceResolver) ResolveDevice(ctx context.Context, deviceCode string) (ResolvedDevice, error) {
	answer, err := discovery.Query(ctx, deviceCode, resolver.listTargets(), lanDiscoveryWait)

	if err != nil {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	return ResolvedDevice{
		Address:                answer.Address,
		IsRemoteControlAllowed: answer.IsRemoteControlAllowed,
		IsReachable:            answer.IsReachable,
	}, nil
}

// newDefaultDeviceResolver 创建默认解析器：同一 tailnet 的结果优先，其次是局域网发现。
func newDefaultDeviceResolver(peers PeerDirectory, newSessionClient func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient) DeviceResolver {
	return &multiDeviceResolver{
		resolvers: []DeviceResolver{
			&tailnetDeviceResolver{
				peers:            peers,
				newSessionClient: newSessionClient,
			},
			&lanDeviceResolver{
				listTargets: func() []netip.AddrPort {
					return discovery.ListBroadcastTargets(ports.RemoteAPIPort)
				},
			},
		},
	}
}
