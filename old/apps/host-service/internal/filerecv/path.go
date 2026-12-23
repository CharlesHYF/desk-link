// 校验控制端上传文件的相对路径并拆分为路径段
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"fmt"
	"strings"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
)

// parseRelativePath 把控制端给出的相对路径按 / 拆成路径段，反斜杠先转换为 /。
// 空路径、绝对路径、盘符、含 .. 的路径段与 NUL 字符返回 ErrUploadInvalid，空段与 . 段直接去掉。
func parseRelativePath(rawPath string) ([]string, error) {
	if rawPath == "" {
		return nil, fmt.Errorf("relative_path 不能为空: %w", remoteapi.ErrUploadInvalid)
	}

	if strings.ContainsRune(rawPath, 0) {
		return nil, fmt.Errorf("relative_path 不能包含 NUL 字符: %w", remoteapi.ErrUploadInvalid)
	}

	unifiedPath := strings.ReplaceAll(rawPath, "\\", "/")

	if strings.HasPrefix(unifiedPath, "/") {
		return nil, fmt.Errorf("relative_path 不能是绝对路径: %w", remoteapi.ErrUploadInvalid)
	}

	segments := make([]string, 0, strings.Count(unifiedPath, "/")+1)

	for _, segment := range strings.Split(unifiedPath, "/") {
		if segment == "" || segment == "." {
			continue
		}

		if segment == ".." {
			return nil, fmt.Errorf("relative_path 不能包含 .. 路径段: %w", remoteapi.ErrUploadInvalid)
		}

		if strings.Contains(segment, ":") {
			return nil, fmt.Errorf("relative_path 不能包含盘符或冒号: %w", remoteapi.ErrUploadInvalid)
		}

		segments = append(segments, segment)
	}

	if len(segments) == 0 {
		return nil, fmt.Errorf("relative_path 没有文件名: %w", remoteapi.ErrUploadInvalid)
	}

	return segments, nil
}
