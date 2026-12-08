/**
 * DeskLink 原型的选项、阶段与导航配置
 * 创建日期：2026-12-04
 * 修改日期：2026-12-08
 */
import { ICONS } from "@/utils/icons";

import type { ConnectStage, SideGroup } from "@/types";

export const VIEW_STATE_OPTIONS = [
	{
		label: "空",
		value: "empty",
	},

	{
		label: "加载",
		value: "loading",
	},

	{
		label: "成功",
		value: "success",
	},

	{
		label: "错误",
		value: "error",
	},
] as const;

export const LINK_MODE_OPTIONS = [
	{
		label: "直连",
		tag: "success",
		value: "direct",
	},

	{
		label: "中继",
		tag: "warning",
		value: "relay",
	},
] as const;

export const LINK_MODE_MAP: Record<string, string> = {};

for (const option of LINK_MODE_OPTIONS) {
	LINK_MODE_MAP[option.value] = option.label;
}

export const OS_OPTIONS = [
	{
		label: "Windows",
		tag: "windows",
		value: "windows",
	},

	{
		label: "macOS",
		tag: "macos",
		value: "macos",
	},
] as const;

export const OS_MAP: Record<string, string> = {};

for (const option of OS_OPTIONS) {
	OS_MAP[option.value] = option.label;
}

export const DEVICE_FILTER_OPTIONS = [
	{
		label: "全部",
		value: "all",
	},

	{
		label: "在线",
		value: "online",
	},

	{
		label: "离线",
		value: "offline",
	},
] as const;

export const QUALITY_PRESET_OPTIONS = [
	{
		label: "流畅",
		value: "smooth",
	},

	{
		label: "均衡",
		value: "balanced",
	},

	{
		label: "高清",
		value: "hd",
	},

	{
		label: "自定义",
		value: "custom",
	},
] as const;

export const RESOLUTION_OPTIONS = [
	{
		label: "720p",
		value: "720p",
		height: 720,
		pixels: 1280 * 720,
	},

	{
		label: "1080p",
		value: "1080p",
		height: 1080,
		pixels: 1920 * 1080,
	},

	{
		label: "2K",
		value: "1440p",
		height: 1440,
		pixels: 2560 * 1440,
	},

	{
		label: "4K",
		value: "2160p",
		height: 2160,
		pixels: 3840 * 2160,
	},
] as const;

export const RESOLUTION_LABEL_MAP: Record<string, string> = {};

for (const option of RESOLUTION_OPTIONS) {
	RESOLUTION_LABEL_MAP[option.value] = option.label;
}

export const FRAME_RATE_VALUES = [
	30,
	60,
	90,
	120,
	144,
];

export const VIDEO_CODEC_VALUES = [
	"H.264",
	"HEVC",
	"AV1",
] as const;

export const BITRATE_RESOLUTION_POINTS = [
	{
		pixels: 1280 * 720,
		mbps: 5,
	},

	{
		pixels: 1920 * 1080,
		mbps: 10,
	},

	{
		pixels: 2560 * 1440,
		mbps: 20,
	},

	{
		pixels: 3840 * 2160,
		mbps: 40,
	},
];

export const RELAY_MAX_BITRATE_MBPS = 10;

export const BALANCED_SAME_RESOLUTION_RATIO = 0.6;

export const PRESET_MAX_FPS = 60;

export const BITRATE_MIN_MBPS = 1;

export const BITRATE_MAX_MBPS = 150;

export const BITRATE_STEP_MBPS = 0.5;

export const CONNECT_STAGES: Array<{ key: ConnectStage; title: string; desc: string; failText: string }> = [
	{
		key: "network",
		title: "检查网络",
		desc: "通过 Tailscale 建立加密通道",
		failText: "无法与对方建立网络连接，对方可能已离线或网络受限",
	},

	{
		key: "identity",
		title: "验证身份",
		desc: "确认对方与本机属于同一账号",
		failText: "身份验证失败，请确认两台设备登录了同一个 Tailscale 账号",
	},

	{
		key: "pairing",
		title: "配对",
		desc: "交换凭据，无需输入 PIN",
		failText: "配对被拒绝，对方可能关闭了'允许本机被远程控制'",
	},

	{
		key: "streaming",
		title: "启动画面",
		desc: "启动 Sunshine 并等待首帧画面",
		failText: "串流服务没有响应，可在对方电脑上重启 DeskLink",
	},
];

export const CONNECT_STAGE_DELAY_MS = 900;

export const DEVICE_POLL_INTERVAL_MS = 5000;

// 本机状态轮询间隔，用于及时发现被控会话的开始与结束
export const LOCAL_STATUS_POLL_INTERVAL_MS = 2000;

export const CONNECT_CODE_LENGTH = 6;

export const CLIPBOARD_SKIPPED_TEXT = "剪贴板内容过大，未同步";

export const CLIPBOARD_FLASH_MS = 900;

export const MAX_TRANSFER_FILE_COUNT = 1000;

export const TRANSFER_TOO_MANY_TEXT = "单次最多发送 1000 个文件，请分批发送";

export const TRANSFER_NO_FILE_TEXT = "没有可发送的文件";

export const TRANSFER_BUSY_TEXT = "正在传输文件，请等待完成或取消后再发送";

export const TRANSFER_DISK_FULL_TEXT = "对方磁盘剩余空间不足，已取消发送";

export const TRANSFER_CANCELLED_TEXT = "已取消发送";

export const TRANSFER_SESSION_ENDED_TEXT = "会话已结束，传输中断";

export const TRANSFER_VISIBLE_FILE_LIMIT = 50;

export const MOCK_TRANSFER_TICK_MS = 250;

export const MAIN_NAV_GROUPS: SideGroup[] = [
	{
		group: "远程",
		children: [
			{
				label: "设备",
				value: "devices",
				icon: ICONS.monitor,
			},

			{
				label: "连接码连接",
				value: "connect-code",
				icon: ICONS.key,
			},
		],
	},

	{
		group: "应用",
		children: [
			{
				label: "设置",
				value: "settings",
				icon: ICONS.settings,
			},
		],
	},
];

export const SETTINGS_NAV_GROUPS: SideGroup[] = [
	{
		group: "基础",
		children: [
			{
				label: "通用",
				value: "general",
				icon: ICONS.settings,
			},

			{
				label: "网络",
				value: "network",
				icon: ICONS.globe,
			},

			{
				label: "被控",
				value: "host",
				icon: ICONS.shield,
			},
		],
	},

	{
		group: "串流",
		children: [
			{
				label: "画质",
				value: "quality",
				icon: ICONS.sliders,
			},

			{
				label: "防窥",
				value: "privacy",
				icon: ICONS.eyeOff,
			},

			{
				label: "剪贴板与文件",
				value: "clipboard",
				icon: ICONS.clipboard,
			},

			{
				label: "唤醒",
				value: "wake",
				icon: ICONS.power,
			},
		],
	},

	{
		group: "维护",
		children: [
			{
				label: "更新",
				value: "update",
				icon: ICONS.download,
			},

			{
				label: "诊断导出",
				value: "diagnostics",
				icon: ICONS.file,
			},

			{
				label: "关于",
				value: "about",
				icon: ICONS.info,
			},
		],
	},
];

export const ONBOARDING_STEPS = [
	{
		key: "welcome",
		title: "欢迎",
	},

	{
		key: "deploy",
		title: "部署",
	},

	{
		key: "permission",
		title: "系统权限",
	},

	{
		key: "login",
		title: "登录",
	},

	{
		key: "host",
		title: "允许被控",
	},

	{
		key: "done",
		title: "完成",
	},
] as const;

export const INSTALLER_STEPS = [
	{
		title: "欢迎与许可",
	},

	{
		title: "安装位置",
	},

	{
		title: "安装进度",
	},

	{
		title: "完成",
	},
];

export const UNINSTALLER_STEPS = [
	{
		title: "确认",
	},

	{
		title: "卸载",
	},

	{
		title: "完成",
	},
];

export const INSTALL_TICK_MS = 120;
