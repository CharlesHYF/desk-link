// 写入与删除暂停监视标记的部署子命令实现
// 创建日期：2026-12-06
// 修改日期：2026-12-06

package deploy

import (
	"fmt"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// PauseWatch 写入暂停监视标记，时长超过 macdeploy.MaxPauseDuration 时由底层截断。
func PauseWatch(layout macdeploy.Layout, duration time.Duration, now time.Time) error {
	err := macdeploy.WritePauseMarker(layout, duration, now)
	if err != nil {
		return fmt.Errorf("暂停监视应用包失败: %w", err)
	}

	return nil
}

// ResumeWatch 删除暂停监视标记，标记不存在时视为成功。
func ResumeWatch(layout macdeploy.Layout) error {
	err := macdeploy.RemovePauseMarker(layout)
	if err != nil {
		return fmt.Errorf("恢复监视应用包失败: %w", err)
	}

	return nil
}
