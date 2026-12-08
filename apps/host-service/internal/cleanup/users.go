// 枚举本机用户主目录并删除各用户下属于 DeskLink 的数据
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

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

		current.removeOwnedPaths(ctx, stepRemoveUserData, userPaths)
	}
}
