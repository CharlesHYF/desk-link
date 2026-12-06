// 在废纸篓以外查找 DeskLink.app 副本的查找器
// 创建日期：2026-12-04
// 修改日期：2026-12-05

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

// FindCopies 返回去重并按路径排序的副本列表，ctx 取消时返回 ctx 的错误。
func (finder SystemCopyFinder) FindCopies(ctx context.Context) ([]string, error) {
	logger := finder.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	copySet := make(map[string]struct{})

	for _, candidate := range finder.querySpotlight(ctx, logger) {
		if !isValidCopy(candidate, true, logger) {
			continue
		}

		copySet[candidate] = struct{}{}
	}

	if ctx.Err() != nil {
		return nil, fmt.Errorf("查找副本被取消: %w", ctx.Err())
	}

	for _, candidate := range finder.scanApplicationDirs(ctx, logger) {
		if !isValidCopy(candidate, false, logger) {
			continue
		}

		copySet[candidate] = struct{}{}
	}

	if ctx.Err() != nil {
		return nil, fmt.Errorf("查找副本被取消: %w", ctx.Err())
	}

	copies := make([]string, 0, len(copySet))
	for copyPath := range copySet {
		copies = append(copies, copyPath)
	}

	sort.Strings(copies)

	return copies, nil
}

// querySpotlight 用 mdfind 按应用标识查询候选路径，失败只记日志并返回空。
func (finder SystemCopyFinder) querySpotlight(ctx context.Context, logger *slog.Logger) []string {
	if finder.Runner == nil {
		return nil
	}

	query := fmt.Sprintf("kMDItemCFBundleIdentifier == \"%s\"", macdeploy.AppBundleID)

	output, err := finder.Runner.Run(ctx, "mdfind", query)
	if err != nil {
		logger.Warn("Spotlight 查询副本失败，只使用目录扫描结果", "error", err)

		return nil
	}

	var candidates []string

	for _, line := range strings.Split(string(output), "\n") {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" {
			continue
		}

		candidates = append(candidates, filepath.Clean(trimmedLine))
	}

	return candidates
}

// scanApplicationDirs 扫描 /Applications 与每个用户的 ~/Applications，返回候选 .app 路径。
func (finder SystemCopyFinder) scanApplicationDirs(ctx context.Context, logger *slog.Logger) []string {
	var candidates []string

	systemApplications := filepath.Join(finder.Layout.Root(), "Applications")
	candidates = append(candidates, scanForApps(ctx, systemApplications, 1, logger)...)

	usersRoot := finder.UsersRoot
	if usersRoot == "" {
		usersRoot = filepath.Join(finder.Layout.Root(), "Users")
	}

	entries, err := os.ReadDir(usersRoot)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logger.Warn("读取用户目录失败，跳过用户应用目录扫描", "path", usersRoot, "error", err)
		}

		return candidates
	}

	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == sharedUserDir || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		userApplications := filepath.Join(usersRoot, entry.Name(), "Applications")
		candidates = append(candidates, scanForApps(ctx, userApplications, 1, logger)...)
	}

	return candidates
}

// scanForApps 递归扫描目录下的 .app，depth 为 dir 内条目所处的层数，不进入 .app 与隐藏目录。
func scanForApps(ctx context.Context, dir string, depth int, logger *slog.Logger) []string {
	if depth > maxScanDepth || ctx.Err() != nil {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logger.Warn("读取应用目录失败，跳过", "path", dir, "error", err)
		}

		return nil
	}

	var candidates []string

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		entryPath := filepath.Join(dir, entry.Name())

		if strings.HasSuffix(entry.Name(), appSuffix) {
			candidates = append(candidates, entryPath)

			continue
		}

		candidates = append(candidates, scanForApps(ctx, entryPath, depth+1, logger)...)
	}

	return candidates
}

// isValidCopy 校验候选路径：不在废纸篓内，且 Info.plist 的应用标识为 DeskLink。
// isSpotlightResult 为 true 时 Spotlight 已按标识匹配，plist 格式无法解析也接受。
func isValidCopy(candidate string, isSpotlightResult bool, logger *slog.Logger) bool {
	if hasTrashSegment(candidate) || !strings.HasSuffix(candidate, appSuffix) {
		return false
	}

	identifier, err := ReadBundleIdentifier(candidate)
	if errors.Is(err, ErrPlistUnsupported) && isSpotlightResult {
		logger.Warn("副本的 Info.plist 无法解析，按 Spotlight 结果接受", "path", candidate)

		return true
	}

	if err != nil {
		return false
	}

	return identifier == macdeploy.AppBundleID
}
