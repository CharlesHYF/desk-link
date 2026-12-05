/**
 * 界面模拟数据源，不发起任何网络请求
 * 创建日期：2026-12-04
 * 修改日期：2026-12-06
 */
import type {
	ComponentVersion,
	ConnectionRecord,
	ControllerCapability,
	DeskAccount,
	DeskDataSource,
	DeskDevice,
	DeskSetupSource,
	DeployStatusRespVO,
	InstallTask,
	LocalMachine,
	PermissionStatusRespVO,
	TransferItem,
} from "@/types";

const MOCK_ACCOUNT: DeskAccount = {
	email: "lin.chen@example.com",
	tailnetName: "lin-chen.example.com",
};

const MOCK_LOCAL_MACHINE: LocalMachine = {
	name: "Lin 的 MacBook Pro",
	os: "macos",
	lanIp: "192.168.1.23",
	tailnetIp: "100.101.12.8",
	connectCode: "482913",
	hasFixedPassword: false,
};

const MOCK_DEVICES: DeskDevice[] = [
	{
		id: "office-pc",
		name: "办公室台式机",
		os: "windows",
		osVersion: "Windows 11 23H2",
		isOnline: true,
		linkMode: "direct",
		latencyMs: 6,
		lastSeen: "在线",
		tailnetIp: "100.88.41.17",
		canWake: true,
		wakeRelayName: "",
		kindText: "台式机 · 双显示器",
		displays: [
			{
				id: "m1",
				label: "Dell U2723QE",
				nativeResolution: "2160p",
				maxRefreshHz: 60,
				hasHdr: true,
				isPrimary: true,
			},

			{
				id: "m2",
				label: "LG 27GP850",
				nativeResolution: "1440p",
				maxRefreshHz: 165,
				hasHdr: false,
				isPrimary: false,
			},
		],
		encoder: {
			name: "NVIDIA NVENC",
			codecs: [
				"H.264",
				"HEVC",
				"AV1",
			],
			maxResolution: "2160p",
			maxFps: 120,
			supportsTenBit: true,
		},
	},

	{
		id: "home-studio",
		name: "家里的 Mac Studio",
		os: "macos",
		osVersion: "macOS 15.2",
		isOnline: true,
		linkMode: "relay",
		latencyMs: 48,
		lastSeen: "在线",
		tailnetIp: "100.64.9.200",
		canWake: false,
		wakeRelayName: "",
		kindText: "Mac Studio · Studio Display",
		displays: [
			{
				id: "m1",
				label: "Studio Display",
				nativeResolution: "2160p",
				maxRefreshHz: 60,
				hasHdr: false,
				isPrimary: true,
			},
		],
		encoder: {
			name: "Apple VideoToolbox",
			codecs: [
				"H.264",
				"HEVC",
			],
			maxResolution: "2160p",
			maxFps: 60,
			supportsTenBit: true,
		},
	},

	{
		id: "render-box",
		name: "渲染工作站",
		os: "windows",
		osVersion: "Windows 10 22H2",
		isOnline: false,
		linkMode: "direct",
		latencyMs: 0,
		lastSeen: "2 小时前",
		tailnetIp: "100.92.3.55",
		canWake: true,
		wakeRelayName: "办公室台式机",
		kindText: "工作站 · 高刷 4K",
		displays: [
			{
				id: "m1",
				label: "ASUS PG32UCDM",
				nativeResolution: "2160p",
				maxRefreshHz: 144,
				hasHdr: true,
				isPrimary: true,
			},
		],
		encoder: {
			name: "NVIDIA NVENC",
			codecs: [
				"H.264",
				"HEVC",
				"AV1",
			],
			maxResolution: "2160p",
			maxFps: 144,
			supportsTenBit: true,
		},
	},

	{
		id: "parents-imac",
		name: "爸妈的 iMac",
		os: "macos",
		osVersion: "macOS 14.6",
		isOnline: false,
		linkMode: "relay",
		latencyMs: 0,
		lastSeen: "3 天前",
		tailnetIp: "100.77.120.4",
		canWake: false,
		wakeRelayName: "",
		kindText: "一体机",
		displays: [
			{
				id: "m1",
				label: "iMac 内建显示器",
				nativeResolution: "2160p",
				maxRefreshHz: 60,
				hasHdr: false,
				isPrimary: true,
			},
		],
		encoder: {
			name: "Apple VideoToolbox",
			codecs: [
				"H.264",
				"HEVC",
			],
			maxResolution: "2160p",
			maxFps: 60,
			supportsTenBit: true,
		},
	},

	{
		id: "meeting-room",
		name: "会议室笔记本",
		os: "windows",
		osVersion: "Windows 11 24H2",
		isOnline: true,
		linkMode: "direct",
		latencyMs: 11,
		lastSeen: "在线",
		tailnetIp: "100.70.33.91",
		canWake: true,
		wakeRelayName: "",
		kindText: "笔记本 · 1080p 屏",
		displays: [
			{
				id: "m1",
				label: "笔记本内建屏幕",
				nativeResolution: "1080p",
				maxRefreshHz: 60,
				hasHdr: false,
				isPrimary: true,
			},
		],
		encoder: {
			name: "Intel Quick Sync",
			codecs: [
				"H.264",
				"HEVC",
			],
			maxResolution: "2160p",
			maxFps: 60,
			supportsTenBit: false,
		},
	},
];

const MOCK_CONNECTION_RECORDS: ConnectionRecord[] = [
	{
		id: "r1",
		peerName: "办公室台式机",
		peerIp: "100.88.41.17",
		startedAt: "今天 09:12",
		durationText: "1 小时 24 分",
		isSuccess: true,
		method: "同账号",
	},

	{
		id: "r2",
		peerName: "未知设备",
		peerIp: "203.0.113.42",
		startedAt: "昨天 22:40",
		durationText: "--",
		isSuccess: false,
		method: "连接码（错误 3 次）",
	},

	{
		id: "r3",
		peerName: "会议室笔记本",
		peerIp: "192.168.1.41",
		startedAt: "12 月 2 日 15:03",
		durationText: "18 分",
		isSuccess: true,
		method: "固定密码",
	},

	{
		id: "r4",
		peerName: "家里的 Mac Studio",
		peerIp: "100.64.9.200",
		startedAt: "12 月 1 日 20:15",
		durationText: "2 小时 6 分",
		isSuccess: true,
		method: "同账号",
	},
];

const MOCK_TRANSFERS: TransferItem[] = [
	{
		id: "t1",
		name: "季度报告.pdf",
		sizeText: "4.2 MB",
		percent: 100,
		direction: "upload",
		status: "done",
	},

	{
		id: "t2",
		name: "设计稿-v3.fig",
		sizeText: "86 MB",
		percent: 42,
		direction: "upload",
		status: "running",
	},

	{
		id: "t3",
		name: "导出日志.zip",
		sizeText: "12 MB",
		percent: 18,
		direction: "download",
		status: "failed",
	},
];

const MOCK_NEW_FILE_NAMES = [
	"截图 2026-12-04.png",
	"会议纪要.docx",
	"素材包.zip",
	"演示视频.mp4",
];

const MOCK_CONTROLLER: ControllerCapability = {
	displayText: "MacBook Pro 内建屏幕 3024 x 1964",
	nativeResolution: "1440p",
	refreshHz: 120,
	hasHdrDisplay: true,
	decoderCodecs: [
		"H.264",
		"HEVC",
	],
};

const MOCK_COMPONENT_VERSIONS: ComponentVersion[] = [
	{
		name: "DeskLink",
		current: "1.0.0",
		latest: "1.0.1",
	},

	{
		name: "Sunshine",
		current: "2025.118.151",
		latest: "2025.118.151",
	},

	{
		name: "Moonlight",
		current: "6.1.0",
		latest: "6.1.0",
	},

	{
		name: "Tailscale（内置）",
		current: "1.76.6",
		latest: "1.78.1",
	},
];

const MOCK_RELEASE_NOTES = [
	"修复 macOS 15 上偶发的剪贴板同步延迟",
	"中继模式下自动降低码率，减少卡顿",
	"Tailscale 组件升级到 1.78.1",
];

const MOCK_INSTALL_TASKS: InstallTask[] = [
	{
		id: "copy",
		title: "复制程序文件",
		detail: "C:\\Program Files\\DeskLink",
	},

	{
		id: "service-main",
		title: "注册服务 desk-link",
		detail: "开机自启，负责组网与配对",
	},

	{
		id: "service-sunshine",
		title: "注册服务 desk-link-sunshine",
		detail: "被控端串流服务",
	},

	{
		id: "firewall",
		title: "添加防火墙规则",
		detail: "仅允许 Tailscale 网卡与局域网入站",
	},

	{
		id: "shortcut",
		title: "创建开始菜单快捷方式",
		detail: "DeskLink",
	},
];

const MOCK_UNINSTALL_TASKS: InstallTask[] = [
	{
		id: "stop",
		title: "停止服务",
		detail: "desk-link、desk-link-sunshine",
	},

	{
		id: "remove-service",
		title: "移除服务与防火墙规则",
		detail: "撤销安装时添加的系统配置",
	},

	{
		id: "remove-files",
		title: "删除程序文件",
		detail: "C:\\Program Files\\DeskLink",
	},

	{
		id: "user-data",
		title: "处理用户数据",
		detail: "%APPDATA%\\DeskLink",
	},
];

export const mockDeskDataSource: DeskDataSource = {
	async loadSnapshot() {
		return structuredClone({
			account: MOCK_ACCOUNT,
			localMachine: MOCK_LOCAL_MACHINE,
			devices: MOCK_DEVICES,
			connectionRecords: MOCK_CONNECTION_RECORDS,
			transfers: MOCK_TRANSFERS,
			incomingFileNames: MOCK_NEW_FILE_NAMES,
			controller: MOCK_CONTROLLER,
			componentVersions: MOCK_COMPONENT_VERSIONS,
			releaseNotes: MOCK_RELEASE_NOTES,
			installTasks: MOCK_INSTALL_TASKS,
			uninstallTasks: MOCK_UNINSTALL_TASKS,
		});
	},
};

const MOCK_APP_VERSION = "0.0.0-dev";

const MOCK_SETTINGS_ENTRY_NAME = "DeskLink";

const MOCK_CANCELED_TEXT = "已取消管理员授权";

const MOCK_DEPLOY_MESSAGES = {
	"not-deployed": "后台服务尚未部署",
	outdated: "后台服务需要更新",
	stopped: "后台服务已部署但没有运行",
	ready: "后台服务运行正常",
	unsupported: "",
	"bundle-not-installed": "请先把 DeskLink 拖进'应用程序'再打开",
} as const;

export interface MockSetupOptions {
	deployState: DeployStatusRespVO["state"];
	permissions: Pick<PermissionStatusRespVO, "screenRecording" | "accessibility" | "isReauthRequired">;
	isDeployCanceled: boolean;
}

/**
 * 创建可调整初始状态的模拟部署与权限数据源，部署成功后变为 ready，打开系统设置后对应权限变为 granted
 * @param options 初始部署状态、权限状态与是否模拟取消授权
 */
export function createMockDeskSetupSource(options: MockSetupOptions): DeskSetupSource {
	let deployState = options.deployState;
	let screenRecording = options.permissions.screenRecording;
	let accessibility = options.permissions.accessibility;
	let isReauthRequired = options.permissions.isReauthRequired;

	/**
	 * 组装当前部署状态响应
	 */
	function buildDeployStatus(): DeployStatusRespVO {
		return {
			state: deployState,
			appVersion: MOCK_APP_VERSION,
			serviceVersion: deployState === "not-deployed" ? "" : MOCK_APP_VERSION,
			message: MOCK_DEPLOY_MESSAGES[deployState],
		};
	}

	/**
	 * 组装当前权限状态响应
	 */
	function buildPermissionStatus(): PermissionStatusRespVO {
		return {
			screenRecording,
			accessibility,
			isReauthRequired,
			settingsEntryName: MOCK_SETTINGS_ENTRY_NAME,
		};
	}

	return {
		async getDeployStatus() {
			return buildDeployStatus();
		},

		async deploy() {
			if (options.isDeployCanceled) {
				throw new Error(MOCK_CANCELED_TEXT);
			}

			if (deployState !== "unsupported" && deployState !== "bundle-not-installed") {
				deployState = "ready";
			}

			return buildDeployStatus();
		},

		async getPermissionStatus() {
			return buildPermissionStatus();
		},

		async openPermissionSettings(request) {
			if (request.kind === "screen-recording" && screenRecording === "missing") {
				screenRecording = "granted";
			}

			if (request.kind === "accessibility" && accessibility === "missing") {
				accessibility = "granted";
			}
		},

		async acknowledgeReauth() {
			isReauthRequired = false;

			return buildPermissionStatus();
		},
	};
}

export const mockDeskSetupSource: DeskSetupSource = createMockDeskSetupSource({
	deployState: "unsupported",
	permissions: {
		screenRecording: "not-required",
		accessibility: "not-required",
		isReauthRequired: false,
	},
	isDeployCanceled: false,
});
