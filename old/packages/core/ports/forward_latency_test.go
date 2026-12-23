// 转发附加延迟的测试与基准
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package ports

import (
	"io"
	"net"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 延迟测试的采样参数。
const (
	latencyWarmupCount = 100
	latencySampleCount = 1000
	// maxMedianOverhead 是转发相对直连的中位附加延迟上限，远小于串流 15 ms 的延迟预算。
	maxMedianOverhead = 2 * time.Millisecond
)

func TestForwardTCPMedianOverheadWithinBudget(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	directMedian := measureTCPMedian(t, targetAddress)
	forwardedMedian := measureTCPMedian(t, listenAddress)
	overhead := forwardedMedian - directMedian

	t.Logf("TCP 往返中位数 直连 %v 转发 %v 附加 %v", directMedian, forwardedMedian, overhead)
	assert.Less(t, overhead, maxMedianOverhead)
}

func TestForwardUDPMedianOverheadWithinBudget(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	stopEcho := startUDPEchoServer(t, targetAddress, nil)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkUDP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	directMedian := measureUDPMedian(t, targetAddress)
	forwardedMedian := measureUDPMedian(t, listenAddress)
	overhead := forwardedMedian - directMedian

	t.Logf("UDP 往返中位数 直连 %v 转发 %v 附加 %v", directMedian, forwardedMedian, overhead)
	assert.Less(t, overhead, maxMedianOverhead)
}

func BenchmarkForwardTCPRoundTrip(b *testing.B) {
	portSet := findFreePortSetForBenchmark(b)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])

	listener, err := net.Listen(NetworkTCP, targetAddress)
	require.NoError(b, err)
	defer func() {
		_ = listener.Close()
	}()

	go func() {
		for {
			connection, acceptErr := listener.Accept()

			if acceptErr != nil {
				return
			}

			go func() {
				defer func() {
					_ = connection.Close()
				}()

				_, _ = io.Copy(connection, connection)
			}()
		}
	}()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(b, err)
	defer func() {
		_ = forwarder.Close()
	}()

	connection, err := net.Dial(NetworkTCP, listenAddress)
	require.NoError(b, err)
	defer func() {
		_ = connection.Close()
	}()

	message := make([]byte, 64)
	reply := make([]byte, len(message))

	b.ResetTimer()

	for range b.N {
		_, _ = connection.Write(message)
		_, _ = io.ReadFull(connection, reply)
	}
}

// findFreePortSetForBenchmark 为基准测试找空闲端口组。
func findFreePortSetForBenchmark(b *testing.B) PortSet {
	b.Helper()

	for base := testFirstBase; base <= MaxBase-100; base += 100 {
		portSet, err := DerivePortSet(base)
		require.NoError(b, err)

		if IsForwardPortSetFree(portSet) {
			return portSet
		}
	}

	require.FailNow(b, "找不到空闲端口组")

	return PortSet{}
}

// measureTCPMedian 在已建立的连接上做小包往返，返回中位耗时。
func measureTCPMedian(t *testing.T, address string) time.Duration {
	t.Helper()

	connection := dialTCPClient(t, address)
	message := make([]byte, 64)
	reply := make([]byte, len(message))
	samples := make([]time.Duration, 0, latencySampleCount)

	for index := range latencyWarmupCount + latencySampleCount {
		startedAt := time.Now()

		_, err := connection.Write(message)
		require.NoError(t, err)
		_, err = io.ReadFull(connection, reply)
		require.NoError(t, err)

		if index >= latencyWarmupCount {
			samples = append(samples, time.Since(startedAt))
		}
	}

	return medianDuration(samples)
}

// measureUDPMedian 发送小数据报并等待回包，返回中位耗时。
func measureUDPMedian(t *testing.T, address string) time.Duration {
	t.Helper()

	connection := dialUDPClient(t, address)
	message := make([]byte, 64)
	reply := make([]byte, len(message))
	samples := make([]time.Duration, 0, latencySampleCount)

	for index := range latencyWarmupCount + latencySampleCount {
		require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))

		startedAt := time.Now()

		_, err := connection.Write(message)
		require.NoError(t, err)
		_, err = connection.Read(reply)
		require.NoError(t, err)

		if index >= latencyWarmupCount {
			samples = append(samples, time.Since(startedAt))
		}
	}

	return medianDuration(samples)
}

// medianDuration 返回样本的中位数。
func medianDuration(samples []time.Duration) time.Duration {
	sorted := append([]time.Duration(nil), samples...)

	sort.Slice(sorted, func(left int, right int) bool {
		return sorted[left] < sorted[right]
	})

	return sorted[len(sorted)/2]
}
