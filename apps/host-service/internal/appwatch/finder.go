// 在废纸篓以外查找 DeskLink.app 副本的查找器
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package appwatch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

const (
	// maxScanDepth 是目录扫描的最大层数，/Applications/Tools/DeskLink.app 为 2 层。
	maxScanDepth = 3

	// appSuffix 是应用包目录名后缀。
	appSuffix = ".app"

	// sharedUserDir 是 /Users 下不属于任何用户的共享目录名。
	sharedUserDir = "Shared"
)

// CopyFinder 查找废纸篓以外的 DeskLink.app 副本。
type CopyFinder interface {
	FindCopies(ctx context.Context) ([]string, error)
}

// SystemCopyFinder 用 Spotlight 加目录扫描查找副本，Spotlight 关闭时仍有目录扫描兜底。
type SystemCopyFinder struct {
	Layout    macdeploy.Layout
	Runner    macdeploy.CommandRunner
	UsersRoot string
	Logger    *slog.Logger
}

// FindCopies 返回有效副本，找不到副本且查询不完整时返回错误。
func (finder SystemCopyFinder) FindCopies(ctx context.Context) ([]string, error) {
	logger := finder.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	spotlight, spotlightErr := finder.querySpotlight(ctx, logger)
	scanned, scanErr := finder.scanApplicationDirs(ctx)
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("查找副本被取消: %w", err)
	}

	copySet := make(map[string]struct{})
	checkErr := addValidCopies(copySet, spotlight, true, logger)
	scanCheckErr := addValidCopies(copySet, scanned, false, logger)
	if len(copySet) == 0 {
		if err := errors.Join(spotlightErr, scanErr, checkErr, scanCheckErr); err != nil {
			return nil, err
		}
	}

	copies := make([]string, 0, len(copySet))
	for copyPath := range copySet {
		copies = append(copies, copyPath)
	}

	sort.Strings(copies)

	return copies, nil
}

func addValidCopies(copies map[string]struct{}, candidates []string, isSpotlightResult bool, logger *slog.Logger) error {
	var failures []error
	for _, candidate := range candidates {
		isValid, err := isValidCopy(candidate, isSpotlightResult, logger)
		if err != nil {
			failures = append(failures, err)

			continue
		}

		if isValid {
			copies[candidate] = struct{}{}
		}
	}

	return errors.Join(failures...)
}

func (finder SystemCopyFinder) querySpotlight(ctx context.Context, logger *slog.Logger) ([]string, error) {
	if finder.Runner == nil {
		return nil, nil
	}

	query := fmt.Sprintf("kMDItemCFBundleIdentifier == \"%s\"", macdeploy.AppBundleID)
	output, err := finder.Runner.Run(ctx, "mdfind", query)
	if err != nil {
		logger.Warn("Spotlight 查询副本失败，检查已知应用目录", "error", err)
	}

	var candidates []string
	for _, line := range strings.Split(string(output), "\n") {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" {
			continue
		}

		candidates = append(candidates, filepath.Clean(trimmedLine))
	}

	return candidates, err
}

func (finder SystemCopyFinder) scanApplicationDirs(ctx context.Context) ([]string, error) {
	systemApplications := filepath.Join(finder.Layout.Root(), "Applications")
	candidates, scanErr := scanForApps(ctx, systemApplications, 1)

	usersRoot := finder.UsersRoot
	if usersRoot == "" {
		usersRoot = filepath.Join(finder.Layout.Root(), "Users")
	}

	entries, err := readApplicationDirectory(usersRoot)
	if err != nil {
		return candidates, errors.Join(scanErr, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == sharedUserDir || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		userApplications := filepath.Join(usersRoot, entry.Name(), "Applications")
		userCopies, err := scanForApps(ctx, userApplications, 1)
		candidates = append(candidates, userCopies...)
		scanErr = errors.Join(scanErr, err)
	}

	return candidates, scanErr
}

func scanForApps(ctx context.Context, directory string, depth int) ([]string, error) {
	if depth > maxScanDepth || ctx.Err() != nil {
		return nil, ctx.Err()
	}

	entries, err := readApplicationDirectory(directory)
	if err != nil {
		return nil, err
	}

	var candidates []string
	var scanErr error
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		entryPath := filepath.Join(directory, entry.Name())
		if strings.HasSuffix(entry.Name(), appSuffix) {
			candidates = append(candidates, entryPath)

			continue
		}

		childCopies, err := scanForApps(ctx, entryPath, depth+1)
		candidates = append(candidates, childCopies...)
		scanErr = errors.Join(scanErr, err)
	}

	return candidates, scanErr
}

func readApplicationDirectory(directory string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("读取应用目录失败: %w", err)
	}

	return entries, nil
}

// isValidCopy 校验候选路径及应用标识，Spotlight 已匹配的二进制 plist 保留为有效候选。
func isValidCopy(candidate string, isSpotlightResult bool, logger *slog.Logger) (bool, error) {
	if hasTrashSegment(candidate) || !strings.HasSuffix(candidate, appSuffix) {
		return false, nil
	}

	identifier, err := ReadBundleIdentifier(candidate)
	if errors.Is(err, ErrPlistUnsupported) {
		if isSpotlightResult {
			logger.Warn("副本的 Info.plist 无法解析，按 Spotlight 结果接受", "path", candidate)
		}

		return isSpotlightResult, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return identifier == macdeploy.AppBundleID, err
}
