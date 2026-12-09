// 读取 macOS 启动代次并执行已安装应用的短期维护检查
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

func runtimeBootSession() (string, error) {
	return macdeploy.ReadRuntimeBootSession()
}

func readRuntimeMacInstallRecord(layout macdeploy.Layout) (macdeploy.InstallRecord, error) {
	if err := localapi.VerifyRuntimeSystemPath(layout.DataDir()); err != nil {
		return macdeploy.InstallRecord{}, err
	}

	record, err := macdeploy.ReadTrustedInstallRecord(layout)
	if err != nil {
		return macdeploy.InstallRecord{}, err
	}

	if !filepath.IsAbs(record.AppBundlePath) || filepath.Clean(record.AppBundlePath) != record.AppBundlePath ||
		filepath.Ext(record.AppBundlePath) != ".app" || record.Version == "" || record.InstalledAt.IsZero() {
		return macdeploy.InstallRecord{}, errors.New("应用安装记录不可核验")
	}

	return record, nil
}

func verifyMacRuntimeBundle() error {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return err
	}

	record, err := readRuntimeMacInstallRecord(layout)
	if err != nil {
		return err
	}

	return verifyRuntimeMacBundlePath(record.AppBundlePath)
}

func verifyMacRuntimeStart(ctx context.Context) error {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return err
	}

	record, err := readRuntimeMacInstallRecord(layout)
	if err != nil {
		return err
	}

	finder := appwatch.SystemCopyFinder{Layout: layout, Runner: macdeploy.ExecRunner{}, Logger: slog.Default()}

	return verifyRuntimeMacStartPath(ctx, record.AppBundlePath, finder)
}

func verifyRuntimeMacStartPath(ctx context.Context, installedPath string, finder appwatch.CopyFinder) error {
	installedErr := verifyRuntimeMacBundlePath(installedPath)
	if installedErr == nil {
		return nil
	}

	copies, err := finder.FindCopies(ctx)
	if err != nil {
		return errors.Join(installedErr, err)
	}

	for _, candidate := range copies {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := verifyRuntimeMacBundlePath(candidate); err == nil {
			return nil
		}
	}

	return installedErr
}

func verifyRuntimeMacBundlePath(bundlePath string) error {
	for _, segment := range strings.Split(bundlePath, string(filepath.Separator)) {
		if segment == ".Trash" || segment == ".Trashes" {
			return errors.New("已安装的 DeskLink 应用位于废纸篓")
		}
	}

	bundleID, err := appwatch.ReadBundleIdentifier(bundlePath)
	if err != nil {
		return err
	}

	if bundleID != macdeploy.AppBundleID {
		return errors.New("已安装的 DeskLink 应用标识不匹配")
	}

	return nil
}

func runMacRuntimeMaintenance(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return err
	}

	record, err := readRuntimeMacInstallRecord(layout)
	if err != nil {
		slog.Warn("跳过安装维护，无法核验安装记录", "error", err)

		return nil
	}

	watcher, err := newInstallWatcher(layout, slog.Default(), func() error {
		current, err := readRuntimeMacInstallRecord(layout)
		if err != nil {
			return err
		}

		if current.AppBundlePath != record.AppBundlePath || !current.InstalledAt.Equal(record.InstalledAt) ||
			current.Version != record.Version {
			return errors.New("安装记录已更新，本次不执行卸载")
		}

		isPaused, err := macdeploy.IsWatchPaused(layout, time.Now())
		if err != nil {
			return err
		}

		if isPaused || ctx.Err() != nil {
			return errors.New("应用更新或新的本机操作已取消本次维护")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return watcher.RunMaintenance(ctx)
}
