// 枚举本机用户主目录并删除各用户下属于 DeskLink 的数据
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// errUserPathRedirected 表示用户数据路径的父目录经过符号链接，清理以 root 运行，跟随链接会删除主目录外的文件。
var errUserPathRedirected = errors.New("父目录含符号链接，为安全起见没有删除")

// loginItemPlistName 是桌面应用登录项在用户 Library/LaunchAgents 下的 plist 文件名，与桌面端 presence.LaunchAgentLabel 一致。
const loginItemPlistName = "com.desklink.desktop.plist"

// listUserHomes 返回 usersRoot 下含 Library 目录的用户主目录，目录不存在返回空。
func listUserHomes(usersRoot string) ([]string, error) {
	entries, err := os.ReadDir(usersRoot)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("读取用户目录 %s 失败: %w", usersRoot, err)
	}

	var homes []string

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		home := filepath.Join(usersRoot, entry.Name())

		libraryInfo, statErr := os.Stat(filepath.Join(home, "Library"))
		if statErr != nil || !libraryInfo.IsDir() {
			continue
		}

		homes = append(homes, home)
	}

	return homes, nil
}

// removeUserData 删除每个本地用户主目录下属于 DeskLink 的数据与桌面应用登录项。
func (current *cleaner) removeUserData(ctx context.Context) {
	homes, err := listUserHomes(current.usersRoot)
	if err != nil {
		current.recordFailure(ctx, stepRemoveUserData, err)

		return
	}

	for _, home := range homes {
		userPaths := current.options.Layout.UserDataPaths(home)
		userPaths = append(userPaths, filepath.Join(home, "Library", "LaunchAgents", loginItemPlistName))

		for _, userPath := range userPaths {
			current.removeUserPath(ctx, home, userPath)
		}
	}
}

// removeUserPath 校验父目录没有经过符号链接后删除用户数据路径，父目录不存在时视为已删除。
func (current *cleaner) removeUserPath(ctx context.Context, home string, userPath string) {
	hasParent, err := checkUserPathParent(home, userPath)
	if err != nil {
		current.recordFailure(ctx, stepRemoveUserData, err)

		return
	}

	if !hasParent {
		return
	}

	err = current.removeOwnedPath(userPath)
	if err != nil {
		current.recordFailure(ctx, stepRemoveUserData, err)
	}
}

// checkUserPathParent 校验从主目录到 userPath 父目录之间没有符号链接，返回父目录是否存在。
func checkUserPathParent(home string, userPath string) (bool, error) {
	parent := filepath.Dir(userPath)

	resolvedParent, err := filepath.EvalSymlinks(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("解析 %s 失败: %w", parent, err)
	}

	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return false, fmt.Errorf("解析 %s 失败: %w", home, err)
	}

	expectedRelative, err := filepath.Rel(home, parent)
	if err != nil {
		return false, fmt.Errorf("计算 %s 的相对路径失败: %w", userPath, err)
	}

	actualRelative, err := filepath.Rel(resolvedHome, resolvedParent)
	if err != nil || actualRelative != expectedRelative {
		return false, fmt.Errorf("跳过删除 %s: %w", userPath, errUserPathRedirected)
	}

	return true, nil
}
