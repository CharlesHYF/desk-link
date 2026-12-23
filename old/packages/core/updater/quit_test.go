// 核验退出阶段拒绝新的更新网络任务
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package updater

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type blockingQuitReleaseSource struct {
	entered   chan struct{}
	cancelled chan struct{}
	release   chan struct{}
}

func (source *blockingQuitReleaseSource) GetLatestRelease(ctx context.Context) (Release, error) {
	close(source.entered)
	<-ctx.Done()
	close(source.cancelled)
	<-source.release

	return Release{}, ctx.Err()
}

func TestClosingRefusesNewUpdateTasks(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.updater.Close()
	_, err := fixture.updater.CheckNow(context.Background())
	require.ErrorIs(t, err, ErrClosed)
	require.Zero(t, fixture.source.callCount())
	require.ErrorIs(t, fixture.updater.StartUpdate(), ErrClosed)
}

func TestClosingCancelsAndWaitsForManualUpdateCheck(t *testing.T) {
	source := &blockingQuitReleaseSource{
		entered: make(chan struct{}), cancelled: make(chan struct{}), release: make(chan struct{}),
	}
	fixture := newUpdaterFixture(t, func(options *Options, _ *updaterFixture) {
		options.Source = source
	})
	t.Cleanup(func() {
		select {
		case <-source.release:
		default:
			close(source.release)
		}
	})
	checkDone := make(chan error, 1)
	go func() {
		_, err := fixture.updater.CheckNow(context.Background())
		checkDone <- err
	}()

	select {
	case <-source.entered:
	case <-time.After(time.Second):
		t.Fatal("手动检查未启动")
	}

	closeDone := make(chan struct{})
	go func() {
		fixture.updater.Close()
		close(closeDone)
	}()
	select {
	case <-source.cancelled:
	case <-time.After(time.Second):
		t.Fatal("关闭时未取消手动检查")
	}

	select {
	case <-closeDone:
		t.Fatal("关闭提前返回")
	default:
	}

	close(source.release)
	require.ErrorIs(t, <-checkDone, context.Canceled)
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("手动检查结束后关闭仍未返回")
	}
}
