// 在服务进程之外查询控制台会话的显示器，供 Windows 服务在会话 0 中上报显示器
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package hostinfo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// ListDisplaysCommand 是在控制台会话中查询显示器并以 JSON 输出到标准输出的子命令。
const ListDisplaysCommand = "list-displays"

// WriteDisplays 查询本机显示器并以 JSON 写入 writer，供 ListDisplaysCommand 子命令使用。
func WriteDisplays(ctx context.Context, writer io.Writer) error {
	displays, err := display.List(ctx)

	if err != nil {
		return err
	}

	return encodeDisplays(writer, displays)
}

// encodeDisplays 把显示器列表编码为 JSON。
func encodeDisplays(writer io.Writer, displays []display.Display) error {
	if err := json.NewEncoder(writer).Encode(displays); err != nil {
		return fmt.Errorf("输出显示器列表失败: %w", err)
	}

	return nil
}

// newConsoleDisplayLister 创建经查询进程获取显示器的查询函数，cacheDuration 内复用上一次成功结果。
func newConsoleDisplayLister(run func(ctx context.Context) ([]byte, error), cacheDuration time.Duration, now func() time.Time) DisplayLister {
	var mutex sync.Mutex
	var cachedDisplays []display.Display
	var cachedAt time.Time
	hasCache := false

	return func(ctx context.Context) ([]display.Display, error) {
		mutex.Lock()
		defer mutex.Unlock()

		if hasCache && now().Sub(cachedAt) < cacheDuration {
			return cachedDisplays, nil
		}

		output, err := run(ctx)

		if err != nil {
			return nil, fmt.Errorf("在控制台会话中查询显示器失败: %w", err)
		}

		var displays []display.Display

		if err := json.Unmarshal(output, &displays); err != nil {
			return nil, fmt.Errorf("解析控制台会话显示器列表失败: %w", err)
		}

		cachedDisplays = displays
		cachedAt = now()
		hasCache = true

		return displays, nil
	}
}
