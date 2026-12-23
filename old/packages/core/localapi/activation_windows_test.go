// Windows 本机激活管道的连接与取消测试
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestRuntimePipeWaitClosesConnectedClient(t *testing.T) {
	path := `\\.\pipe\DeskLink.ActivationTest.` + rand.Text()
	activation, err := openRuntimePipe(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, activation.Close()) })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- activation.Wait(ctx) }()

	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	client, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING,
		windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, windows.CloseHandle(client)) })
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("等待后台激活连接超时")
	}

	var received [1]byte
	var byteCount uint32
	require.ErrorIs(t, windows.ReadFile(client, received[:], &byteCount, nil), windows.ERROR_PIPE_NOT_CONNECTED)
}

func TestRuntimePipeRejectsDuplicateFirstInstance(t *testing.T) {
	path := `\\.\pipe\DeskLink.ActivationTest.` + rand.Text()
	activation, err := openRuntimePipe(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, activation.Close()) })

	duplicate, err := openRuntimePipe(path)
	require.True(t, errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_PIPE_BUSY), "%v", err)
	require.Nil(t, duplicate)
}

func TestRuntimePipeWaitCancelsWithoutConnection(t *testing.T) {
	activation, err := openRuntimePipe(`\\.\pipe\DeskLink.ActivationTest.` + rand.Text())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, activation.Close()) })

	for range 2 {
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
		waitErr := activation.Wait(ctx)
		cancel()
		require.ErrorIs(t, waitErr, context.DeadlineExceeded)
	}
}

func TestRuntimePipeWaitStopsOnConcurrentClose(t *testing.T) {
	activation, err := openRuntimePipe(`\\.\pipe\DeskLink.ActivationTest.` + rand.Text())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, activation.Close()) })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- activation.Wait(ctx) }()

	var closers sync.WaitGroup
	closeResults := make(chan error, 4)
	for range cap(closeResults) {
		closers.Go(func() { closeResults <- activation.Close() })
	}

	closers.Wait()
	close(closeResults)
	for err := range closeResults {
		require.NoError(t, err)
	}

	require.ErrorIs(t, <-result, net.ErrClosed)
	require.ErrorIs(t, activation.Wait(ctx), net.ErrClosed)
}

func TestRuntimeActivationReturnsContextErrorForMissingPipe(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, activateRuntimePipe(ctx, `\\.\pipe\DeskLink.ActivationTest.`+rand.Text()), context.DeadlineExceeded)
}
