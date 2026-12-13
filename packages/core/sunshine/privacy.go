// 通过已认证的 Sunshine 管理接口设置当前会话是否显示防窥遮罩
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package sunshine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// privacyModePath 是 DeskLink Sunshine 分支提供的会话防窥开关接口。
const privacyModePath = "/api/desklink/privacy-mode"

// ErrPrivacyAPIUnsupported 表示当前 Sunshine 不是带防窥接口的 DeskLink 分支。
var ErrPrivacyAPIUnsupported = errors.New("当前版本的 Sunshine 缺少防窥接口")

// SetPrivacyMode 设置当前会话是否显示防窥遮罩，关闭时 Sunshine 立即移除遮罩，开启后从下一次抓屏开始生效。
func (client *Client) SetPrivacyMode(ctx context.Context, isEnabled bool) error {
	payload := struct {
		IsEnabled bool `json:"enabled"`
	}{
		IsEnabled: isEnabled,
	}

	result, err := client.callAdmin(ctx, http.MethodPost, privacyModePath, payload)

	if err != nil {
		var statusError httpStatusError

		if errors.As(err, &statusError) && statusError.statusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %w", ErrPrivacyAPIUnsupported, err)
		}

		return err
	}

	var response struct {
		IsEnabled *bool `json:"enabled"`
	}

	if err := json.Unmarshal(result, &response); err != nil || response.IsEnabled == nil || *response.IsEnabled != isEnabled {
		return fmt.Errorf("防窥开关未确认: %w", ErrUnexpectedResponse)
	}

	return nil
}
