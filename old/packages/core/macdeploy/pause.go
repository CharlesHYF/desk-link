// 读写暂停监视应用包的标记文件
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package macdeploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// MaxPauseDuration 是暂停监视的最长时间，防止应用异常退出后服务永久不再监视。
const MaxPauseDuration = 30 * time.Minute

// pauseMarker 是暂停标记文件的内容。
type pauseMarker struct {
	Until time.Time `json:"until"`
}

// WritePauseMarker 写入暂停监视标记，时长超过 MaxPauseDuration 时截断，不大于 0 返回错误。
func WritePauseMarker(layout Layout, duration time.Duration, now time.Time) error {
	if duration <= 0 {
		return fmt.Errorf("暂停时长必须大于 0，实际 %s", duration)
	}

	if duration > MaxPauseDuration {
		duration = MaxPauseDuration
	}

	content, err := json.Marshal(pauseMarker{Until: now.Add(duration)})
	if err != nil {
		return fmt.Errorf("编码暂停标记失败: %w", err)
	}

	return writeFileAtomic(layout.PauseMarkerFile(), content)
}

// RemovePauseMarker 删除暂停监视标记，文件不存在不报错。
func RemovePauseMarker(layout Layout) error {
	err := os.Remove(layout.PauseMarkerFile())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除暂停标记失败: %w", err)
	}

	return nil
}

// IsWatchPaused 判断当前是否处于暂停监视期；文件不存在或已过期返回 false，内容损坏返回 false 与错误。
func IsWatchPaused(layout Layout, now time.Time) (bool, error) {
	content, err := os.ReadFile(layout.PauseMarkerFile())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("读取暂停标记失败: %w", err)
	}

	var marker pauseMarker

	err = json.Unmarshal(content, &marker)
	if err != nil {
		return false, fmt.Errorf("解析暂停标记失败: %w", err)
	}

	if marker.Until.IsZero() {
		return false, errors.New("暂停标记缺少 until 字段")
	}

	return now.Before(marker.Until), nil
}
