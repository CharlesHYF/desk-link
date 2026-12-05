// tailnet 包单元测试共用的假后端
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"errors"
	"net/netip"
	"sync"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
)

// errFakeClosed 表示假事件流已经关闭。
var errFakeClosed = errors.New("假事件流已关闭")

// fakeBackend 记录调用次数并返回预设结果。
type fakeBackend struct {
	mu sync.Mutex

	startErr      error
	closeErr      error
	statusErr     error
	loginErr      error
	logoutErr     error
	whoIsErr      error
	pingErr       error
	status        *ipnstate.Status
	whoIsResponse *apitype.WhoIsResponse
	pingResults   map[netip.Addr][]*ipnstate.PingResult
	stream        *fakeEventStream

	startCount  int
	closeCount  int
	loginCount  int
	logoutCount int
	whoIsAddrs  []string
	pingCounts  map[netip.Addr]int
}

// fakeEventStream 按测试推送的事件逐条返回。
type fakeEventStream struct {
	events chan StateEvent
	done   chan struct{}
	once   sync.Once
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		status:      &ipnstate.Status{},
		pingResults: make(map[netip.Addr][]*ipnstate.PingResult),
		pingCounts:  make(map[netip.Addr]int),
		stream: &fakeEventStream{
			events: make(chan StateEvent, 8),
			done:   make(chan struct{}),
		},
	}
}

func (backend *fakeBackend) Start(_ context.Context) error {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	backend.startCount++

	return backend.startErr
}

func (backend *fakeBackend) Close() error {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	backend.closeCount++

	return backend.closeErr
}

func (backend *fakeBackend) GetStatus(_ context.Context, _ bool) (*ipnstate.Status, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	if backend.statusErr != nil {
		return nil, backend.statusErr
	}

	return backend.status, nil
}

func (backend *fakeBackend) WatchEvents(_ context.Context) (EventStream, error) {
	return backend.stream, nil
}

func (backend *fakeBackend) StartLogin(_ context.Context) error {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	backend.loginCount++

	return backend.loginErr
}

func (backend *fakeBackend) Logout(_ context.Context) error {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	backend.logoutCount++

	return backend.logoutErr
}

func (backend *fakeBackend) WhoIs(_ context.Context, remoteAddr string) (*apitype.WhoIsResponse, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	backend.whoIsAddrs = append(backend.whoIsAddrs, remoteAddr)

	if backend.whoIsErr != nil {
		return nil, backend.whoIsErr
	}

	return backend.whoIsResponse, nil
}

func (backend *fakeBackend) PingPeer(_ context.Context, address netip.Addr) (*ipnstate.PingResult, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()

	index := backend.pingCounts[address]
	backend.pingCounts[address] = index + 1

	if backend.pingErr != nil {
		return nil, backend.pingErr
	}

	results := backend.pingResults[address]

	if len(results) == 0 {
		return nil, errors.New("没有预设的 ping 结果")
	}

	if index >= len(results) {
		index = len(results) - 1
	}

	return results[index], nil
}

func (stream *fakeEventStream) Next() (StateEvent, error) {
	select {
	case event, isOpen := <-stream.events:
		if !isOpen {
			return StateEvent{}, errFakeClosed
		}

		return event, nil
	case <-stream.done:
		return StateEvent{}, errFakeClosed
	}
}

func (stream *fakeEventStream) Close() error {
	stream.once.Do(func() {
		close(stream.done)
	})

	return nil
}
