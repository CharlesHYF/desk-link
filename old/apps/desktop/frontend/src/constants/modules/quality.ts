/**
 * 控制端画质 Wails 绑定前缀、事件名与界面固定文案
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
export const QUALITY_BINDING_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming.Service";

export const QUALITY_OPTIONS_EVENT = "quality:options";

export const QUALITY_RELAY_DOWNGRADED_EVENT = "quality:relay-downgraded";

export const QUALITY_DIRECT_RESTORED_EVENT = "quality:direct-restored";

export const QUALITY_BITRATE_HIGH_TEXT = "码率明显高于推荐值，可能超出网络带宽";

export const QUALITY_RELAY_TEXT = "已切换到中继，画质降为流畅";

export const QUALITY_VIRTUAL_DISPLAY_TEXT = "虚拟显示器（防窥）";

export const QUALITY_VIRTUAL_DISPLAY_ID = "virtual-privacy";

export const QUALITY_PRESET_LABEL_MAP: Record<string, string> = {
	hd: "高清",
	balanced: "均衡",
	smooth: "流畅",
	custom: "自定义",
};
