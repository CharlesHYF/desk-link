/**
 * 界面模拟数据源，不发起任何网络请求
 * 创建日期：2026-12-04
 * 修改日期：2026-12-08
 */
import { CONNECT_STAGE_DELAY_MS, CONNECT_STAGES, INSTALL_TICK_MS } from "@/constants";
import { normalizeFingerprint } from "@/utils/fingerprint";

import type {
	ActiveSessionRespVO,
	ComponentVersion,
	ConnectByCodeReqVO,
	ConnectCodeDataSource,
	ConnectCodeInfo,
	ConnectDeviceReqVO,
	ConnectFinishedRespVO,
	ConnectionRecordDataSource,
	ConnectionRecordFilterReqVO,
	ConnectionRecordRespVO,
	ConnectProgressRespVO,
	ConnectStage,
	ControllerCapability,
	DefaultPresetReqVO,
	DefaultQualityPreset,
	DeployStatusRespVO,
	DeskAccount,
	DeskDataSource,
	DeskDevice,
	DeskSetupSource,
	DiagnosticsExportRespVO,
	DirectRestoredRespVO,
	InstallerDataSource,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	InstallReqVO,
	InstallTask,
	LocalMachine,
	LocalStatusRespVO,
	NodeState,
	NodeStateRespVO,
	PeerLinkRespVO,
	PermissionStatusRespVO,
	QualityDataSource,
	QualityOptionsReqVO,
	QualityOptionsRespVO,
	RelayDowngradedRespVO,
	SaveQualitySelectionReqVO,
	ServiceStatusRespVO,
	SessionEndedRespVO,
	SetRemoteControlReqVO,
	SettingsDataSource,
	SettingsRespVO,
	SettingsSaveReqVO,
	StreamStats,
	SwitchDisplayReqVO,
	TransferItem,
	UninstallFinishedRespVO,
	UninstallInfoRespVO,
	UninstallReqVO,
	UpdateDataSource,
	UpdateStatusRespVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
} from "@/types";

const MOCK_ACCOUNT: DeskAccount = {
	email: "lin.chen@example.com",
	tailnetName: "lin-chen.example.com",
};

const MOCK_CERTIFICATE_FINGERPRINT = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

const MOCK_LOCAL_MACHINE: LocalMachine = {
	name: "Lin 的 MacBook Pro",
	os: "macos",
	lanIp: "192.168.1.23",
	tailnetIp: "100.101.12.8",
	connectCode: "482913",
	hasFixedPassword: false,
	certificateFingerprint: MOCK_CERTIFICATE_FINGERPRINT,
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
		kindText: "台式机 · 双显示器",
		dnsName: "office-pc.lin-chen.example.com",
		regionName: "",
		isLinkKnown: true,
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
		kindText: "Mac Studio · Studio Display",
		dnsName: "home-studio.lin-chen.example.com",
		regionName: "香港",
		isLinkKnown: true,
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
		kindText: "工作站 · 高刷 4K",
		dnsName: "render-box.lin-chen.example.com",
		regionName: "",
		isLinkKnown: true,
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
		kindText: "一体机",
		dnsName: "parents-imac.lin-chen.example.com",
		regionName: "东京",
		isLinkKnown: true,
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
		kindText: "笔记本 · 1080p 屏",
		dnsName: "meeting-room.lin-chen.example.com",
		regionName: "",
		isLinkKnown: true,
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

const MOCK_CONNECTION_RECORDS: ConnectionRecordRespVO[] = [
	{
		recordId: "r1",
		startedAt: 1796692320000,
		direction: "controlled",
		peerName: "办公室台式机",
		method: "same-account",
		linkKind: "direct",
		regionName: "",
		durationMs: 5040000,
		isInProgress: false,
		result: "success",
		endReason: "controller-ended",
	},

	{
		recordId: "r2",
		startedAt: 1796654400000,
		direction: "controlled",
		peerName: "203.0.113.42",
		method: "temporary-code",
		linkKind: "relay",
		regionName: "上海",
		durationMs: 0,
		isInProgress: false,
		result: "wrong-password",
		endReason: "none",
	},

	{
		recordId: "r3",
		startedAt: 1796626980000,
		direction: "control",
		peerName: "192.168.1.41",
		method: "fixed-password",
		linkKind: "lan",
		regionName: "",
		durationMs: 1080000,
		isInProgress: false,
		result: "success",
		endReason: "host-local-ended",
	},

	{
		recordId: "r4",
		startedAt: 1796558100000,
		direction: "control",
		peerName: "家里的 Mac Studio",
		method: "same-account",
		linkKind: "direct",
		regionName: "",
		durationMs: 0,
		isInProgress: true,
		result: "success",
		endReason: "none",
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

const MOCK_STREAM_STATS: StreamStats = {
	latencyMs: 8,
	bitrateMbps: 20,
	bitrateHistory: [
		19.2,
		20.4,
		21.1,
		18.8,
		20.0,
		19.6,
		21.3,
		20.7,
		19.9,
		20.2,
	],
};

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

const MOCK_PRODUCT_VERSION = "1.0.0";

const MOCK_DEFAULT_INSTALL_DIR = "C:\\Program Files\\DeskLink";

const MOCK_REQUIRED_BYTES = 312 * 1024 * 1024;

const MOCK_FREE_BYTES = 86.4 * 1024 * 1024 * 1024;

const MOCK_BROWSE_DIR = "D:\\Apps";

const MOCK_FAIL_KEYWORD = "fail";

const MOCK_LICENSE_TEXT = [
	"GNU GENERAL PUBLIC LICENSE",
	"Version 3, 29 June 2007",
	"",
	"Copyright (C) 2007 Free Software Foundation, Inc.",
	"Everyone is permitted to copy and distribute verbatim copies of this license document, but changing it is not allowed.",
	"",
	"（浏览器开发模式的节选文本，真实安装包内置 GPL-3.0 全文。）",
].join("\n");

const MOCK_INSTALL_COMPONENTS = [
	{
		id: "desklink",
		name: "DeskLink 主程序",
		version: "1.0.0",
		license: "GPL-3.0",
	},

	{
		id: "desk-link",
		name: "DeskLink 后台服务",
		version: "1.0.0",
		license: "GPL-3.0",
	},

	{
		id: "sunshine",
		name: "Sunshine",
		version: "2025.1.0",
		license: "GPL-3.0",
	},

	{
		id: "moonlight",
		name: "Moonlight",
		version: "6.0.0",
		license: "GPL-3.0",
	},
];

const MOCK_INSTALL_STEPS = [
	{
		stepId: "check-space",
		title: "检查磁盘空间",
	},

	{
		stepId: "copy-files",
		title: "复制程序文件",
	},

	{
		stepId: "register-services",
		title: "注册后台服务",
	},

	{
		stepId: "add-firewall-rules",
		title: "添加防火墙规则",
	},

	{
		stepId: "create-shortcuts",
		title: "创建快捷方式",
	},

	{
		stepId: "start-services",
		title: "启动后台服务",
	},
];

const MOCK_UNINSTALL_STEPS = [
	{
		stepId: "stop-processes",
		title: "结束相关进程",
	},

	{
		stepId: "remove-service-core",
		title: "删除 DeskLink 服务",
	},

	{
		stepId: "remove-firewall-rules",
		title: "删除防火墙规则",
	},

	{
		stepId: "remove-program-files",
		title: "删除程序文件",
	},

	{
		stepId: "remove-data",
		title: "删除数据目录",
	},
];

const MOCK_INSTALL_LOG_PATH = "C:\\Users\\Lin\\AppData\\Local\\Temp\\DeskLink\\setup-20261204-101500.log";

const MOCK_UNINSTALL_LOG_PATH = "C:\\Users\\Lin\\AppData\\Local\\Temp\\DeskLink\\uninstall-20261204-101500.log";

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
		},
	};
}

/**
 * 创建一组事件处理函数的登记表
 */
function createHandlerRegistry<TPayload>() {
	const handlers = new Set<InstallerEventHandler<TPayload>>();

	return {
		subscribe(handler: InstallerEventHandler<TPayload>): InstallerUnsubscribe {
			handlers.add(handler);

			return () => {
				handlers.delete(handler);
			};
		},

		emit(payload: TPayload): void {
			for (const handler of handlers) {
				handler(payload);
			}
		},
	};
}

/**
 * 等待一个模拟步骤的耗时
 */
function waitStepTime(): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, INSTALL_TICK_MS);
	});
}

const installProgressRegistry = createHandlerRegistry<InstallProgressRespVO>();

const installFinishedRegistry = createHandlerRegistry<InstallFinishedRespVO>();

const uninstallProgressRegistry = createHandlerRegistry<InstallProgressRespVO>();

const uninstallFinishedRegistry = createHandlerRegistry<UninstallFinishedRespVO>();

/**
 * 逐步推送模拟进度，failStepId 非空时在该步骤失败并停止
 * @returns 失败的步骤 ID，全部成功时为空字符串
 */
async function playMockSteps(
	steps: Array<{ stepId: string; title: string }>,
	emitProgress: (payload: InstallProgressRespVO) => void,
	failStepId: string,
): Promise<string> {
	for (const [index, step] of steps.entries()) {
		emitProgress({
			stepId: step.stepId,
			title: step.title,
			state: "running",
			percent: Math.floor(index * 100 / steps.length),
			message: "",
		});

		await waitStepTime();

		if (step.stepId === failStepId) {
			emitProgress({
				stepId: step.stepId,
				title: step.title,
				state: "failed",
				percent: Math.floor(index * 100 / steps.length),
				message: "服务创建失败，请确认以管理员身份运行且没有冲突的同名服务",
			});

			return step.stepId;
		}

		emitProgress({
			stepId: step.stepId,
			title: step.title,
			state: "done",
			percent: Math.floor((index + 1) * 100 / steps.length),
			message: "",
		});
	}

	return "";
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

/**
 * 浏览器开发模式使用的安装器模拟实现，路径含 fail 时模拟注册服务失败
 */
export const mockInstallerDataSource: InstallerDataSource = {
	async getInstallInfo(): Promise<InstallInfoRespVO> {
		return structuredClone({
			productVersion: MOCK_PRODUCT_VERSION,
			defaultInstallDir: MOCK_DEFAULT_INSTALL_DIR,
			isUpgrade: false,
			previousVersion: "",
			requiredBytes: MOCK_REQUIRED_BYTES,
			components: MOCK_INSTALL_COMPONENTS,
		});
	},

	async getLicenseText(): Promise<string> {
		return MOCK_LICENSE_TEXT;
	},

	async validateInstallDir(request: ValidateInstallDirReqVO): Promise<ValidateInstallDirRespVO> {
		const trimmedPath = request.path.trim().replace(/[\\/]+$/, "");

		if (trimmedPath === "") {
			return {
				normalizedPath: "",
				freeBytes: 0,
				isEnough: false,
				errorMessage: "安装目录无效: 目录为空",
			};
		}

		const lastSegment = trimmedPath.split(/[\\/]/).pop() ?? "";
		const normalizedPath = lastSegment.toLowerCase().startsWith("desklink") ? trimmedPath : `${trimmedPath}\\DeskLink`;
		const isTinyDisk = normalizedPath.toLowerCase().startsWith("z:");

		return {
			normalizedPath,
			freeBytes: isTinyDisk ? MOCK_REQUIRED_BYTES : MOCK_FREE_BYTES,
			isEnough: !isTinyDisk,
			errorMessage: "",
		};
	},

	async browseInstallDir(): Promise<string> {
		return MOCK_BROWSE_DIR;
	},

	async install(request: InstallReqVO): Promise<void> {
		const failStepId = request.installDir.toLowerCase().includes(MOCK_FAIL_KEYWORD) ? "register-services" : "";

		void playMockSteps(MOCK_INSTALL_STEPS, installProgressRegistry.emit, failStepId).then((failedStepId) => {
			installFinishedRegistry.emit({
				isSuccess: failedStepId === "",
				reason: failedStepId === "" ? "" : "服务创建失败，请确认以管理员身份运行且没有冲突的同名服务",
				failedStepId,
				logPath: MOCK_INSTALL_LOG_PATH,
			});
		});
	},

	onInstallProgress: installProgressRegistry.subscribe,

	onInstallFinished: installFinishedRegistry.subscribe,

	async launchDesktop(): Promise<void> {},

	async getUninstallInfo(): Promise<UninstallInfoRespVO> {
		return {
			hasActiveSession: false,
			installDir: MOCK_DEFAULT_INSTALL_DIR,
		};
	},

	async uninstall(request: UninstallReqVO): Promise<void> {
		void playMockSteps(MOCK_UNINSTALL_STEPS, uninstallProgressRegistry.emit, "").then(() => {
			uninstallFinishedRegistry.emit({
				isSuccess: true,
				reason: "",
				leftovers: [],
				keptDataDirs: request.keepData ? ["C:\\ProgramData\\DeskLink"] : [],
				rebootRequired: false,
				logPath: MOCK_UNINSTALL_LOG_PATH,
			});
		});
	},

	onUninstallProgress: uninstallProgressRegistry.subscribe,

	onUninstallFinished: uninstallFinishedRegistry.subscribe,

	async quit(): Promise<void> {},
};

const MOCK_LOGIN_DELAY_MS = 3000;

const MOCK_AUTH_URL = "https://login.tailscale.com/a/mock-login";

const MOCK_FAILURE_PEER_PREFIX = "mock-fail-";

const MOCK_REJECTED_CREDENTIAL = "000000";

const MOCK_FAILURES: Array<{ reason: string; stage: ConnectStage; name: string; message: string }> = [
	{
		reason: "peer-offline",
		stage: "network",
		name: "失败演示：对方离线",
		message: "对方设备不在线，请确认它已开机并联网",
	},

	{
		reason: "remote-control-disabled",
		stage: "identity",
		name: "失败演示：未允许被控",
		message: "对方没有开启允许被远程控制",
	},

	{
		reason: "account-mismatch",
		stage: "identity",
		name: "失败演示：账号不一致",
		message: "对方登录的 Tailscale 账号与本机不同",
	},

	{
		reason: "peer-busy",
		stage: "pairing",
		name: "失败演示：对方占用",
		message: "对方正在被其他设备控制",
	},

	{
		reason: "peer-permission-missing",
		stage: "pairing",
		name: "失败演示：缺少权限",
		message: "对方缺少屏幕录制或辅助功能权限",
	},

	{
		reason: "pairing-timeout",
		stage: "pairing",
		name: "失败演示：配对超时",
		message: "等待配对超时，请稍后重试",
	},

	{
		reason: "pairing-failed",
		stage: "pairing",
		name: "失败演示：配对失败",
		message: "配对被对方拒绝",
	},

	{
		reason: "moonlight-launch-failed",
		stage: "streaming",
		name: "失败演示：无法启动画面",
		message: "没有找到 Moonlight，无法启动画面",
	},
];

const mockNodeStateRegistry = createHandlerRegistry<NodeStateRespVO>();

const mockServiceStatusRegistry = createHandlerRegistry<ServiceStatusRespVO>();

const mockConnectProgressRegistry = createHandlerRegistry<ConnectProgressRespVO>();

const mockConnectFinishedRegistry = createHandlerRegistry<ConnectFinishedRespVO>();

const mockSessionEndedRegistry = createHandlerRegistry<SessionEndedRespVO>();

const mockActiveSessionRegistry = createHandlerRegistry<ActiveSessionRespVO>();

const mockDeskState = {
	nodeState: "running" as NodeState,
	isRemoteControlAllowed: true,
	activeDeviceId: "",
	isConnecting: false,
	hasActiveSession: false,
	connectToken: 0,
};

/**
 * 把模拟设备转换为后台对端链路，失败演示设备追加在列表末尾
 */
function buildMockPeerLinks(): PeerLinkRespVO[] {
	const peerLinks: PeerLinkRespVO[] = [];

	for (const device of MOCK_DEVICES) {
		let kind: PeerLinkRespVO["kind"] = "direct";

		if (!device.isOnline) {
			kind = "offline";
		} else if (device.linkMode === "relay") {
			kind = "relay";
		}

		peerLinks.push({
			deviceId: device.id,
			name: device.name,
			dnsName: device.dnsName,
			regionName: device.regionName,
			kind,
			latencyMs: device.latencyMs,
		});
	}

	for (const failure of MOCK_FAILURES) {
		peerLinks.push({
			deviceId: `${MOCK_FAILURE_PEER_PREFIX}${failure.reason}`,
			name: failure.name,
			dnsName: `${failure.reason}.mock.example.com`,
			regionName: "",
			kind: "direct",
			latencyMs: 20,
		});
	}

	return peerLinks;
}

/**
 * 查找设备名，失败演示设备取演示名称
 * @param deviceId 设备 ID
 */
function getMockDeviceName(deviceId: string): string {
	for (const peerLink of buildMockPeerLinks()) {
		if (peerLink.deviceId === deviceId) {
			return peerLink.name;
		}
	}

	return deviceId;
}

/**
 * 等待一个模拟连接步骤的耗时
 */
function waitConnectStageTime(): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, CONNECT_STAGE_DELAY_MS);
	});
}

/**
 * 按四步推送连接进度，失败演示设备在对应步骤推送失败，被取消的连接不再推送
 * @param deviceId 设备 ID
 * @param connectToken 本次连接的序号，序号变化表示已被取消
 */
async function playMockConnect(deviceId: string, connectToken: number): Promise<void> {
	const failure = MOCK_FAILURES.find((item) => `${MOCK_FAILURE_PEER_PREFIX}${item.reason}` === deviceId);
	const deviceName = getMockDeviceName(deviceId);

	for (const stage of CONNECT_STAGES) {
		mockConnectProgressRegistry.emit({
			deviceId,
			stage: stage.key,
		});

		await waitConnectStageTime();

		if (connectToken !== mockDeskState.connectToken) {
			return;
		}

		if (failure !== undefined && failure.stage === stage.key) {
			mockDeskState.isConnecting = false;
			mockConnectFinishedRegistry.emit({
				deviceId,
				deviceName,
				isSuccess: false,
				stage: stage.key,
				reason: failure.reason,
				message: failure.message,
				peerCertificateFingerprint: "",
			});

			return;
		}
	}

	mockDeskState.isConnecting = false;
	mockDeskState.hasActiveSession = true;
	mockConnectFinishedRegistry.emit({
		deviceId,
		deviceName,
		isSuccess: true,
		stage: "streaming",
		reason: "",
		message: "",
		peerCertificateFingerprint: "",
	});
}

/**
 * 模拟连接码直连：凭据为 MOCK_REJECTED_CREDENTIAL 时在验证身份步骤失败，其余走完四步成功
 * @param request 直连请求
 * @param connectToken 本次连接的序号，被取消后不再推送结果
 */
async function playMockCodeConnect(request: ConnectByCodeReqVO, connectToken: number): Promise<void> {
	for (const stage of CONNECT_STAGES) {
		mockConnectProgressRegistry.emit({
			deviceId: request.address,
			stage: stage.key,
		});

		await waitConnectStageTime();

		if (connectToken !== mockDeskState.connectToken) {
			return;
		}

		if (stage.key === "identity" && normalizeFingerprint(request.peerFingerprint) !== MOCK_CERTIFICATE_FINGERPRINT) {
			mockDeskState.isConnecting = false;
			mockConnectFinishedRegistry.emit({
				deviceId: request.address,
				deviceName: request.address,
				isSuccess: false,
				stage: "identity",
				reason: "certificate-unverified",
				message: "尚未核对对方电脑的证书指纹，凭据没有发送",
				peerCertificateFingerprint: MOCK_CERTIFICATE_FINGERPRINT,
			});

			return;
		}

		if (stage.key === "identity" && request.credential === MOCK_REJECTED_CREDENTIAL) {
			mockDeskState.isConnecting = false;
			mockConnectFinishedRegistry.emit({
				deviceId: request.address,
				deviceName: request.address,
				isSuccess: false,
				stage: "identity",
				reason: "credential-rejected",
				message: "连接码或密码不正确，还可以再试 4 次",
				peerCertificateFingerprint: "",
			});

			return;
		}
	}

	mockDeskState.isConnecting = false;
	mockDeskState.hasActiveSession = true;
	mockConnectFinishedRegistry.emit({
		deviceId: request.address,
		deviceName: request.address,
		isSuccess: true,
		stage: "streaming",
		reason: "",
		message: "",
		peerCertificateFingerprint: "",
	});
}

/**
 * 浏览器开发模式使用的桌面模拟实现：登录数秒后完成，连接按四步推送，每种失败原因各有一台演示设备
 */
export const mockDeskDataSource: DeskDataSource = {
	async loadSnapshot() {
		return structuredClone({
			account: MOCK_ACCOUNT,
			localMachine: MOCK_LOCAL_MACHINE,
			devices: MOCK_DEVICES,
			transfers: MOCK_TRANSFERS,
			incomingFileNames: MOCK_NEW_FILE_NAMES,
			controller: MOCK_CONTROLLER,
			componentVersions: MOCK_COMPONENT_VERSIONS,
			releaseNotes: MOCK_RELEASE_NOTES,
			installTasks: MOCK_INSTALL_TASKS,
			uninstallTasks: MOCK_UNINSTALL_TASKS,
			streamStats: MOCK_STREAM_STATS,
		});
	},

	async getLocalStatus(): Promise<LocalStatusRespVO> {
		const isSignedIn = mockDeskState.nodeState === "running";

		return {
			state: mockDeskState.nodeState,
			authUrl: "",
			hostname: MOCK_LOCAL_MACHINE.name,
			dnsName: "lin-macbook.lin-chen.example.com",
			tailscaleIps: [MOCK_LOCAL_MACHINE.tailnetIp],
			accountLoginName: isSignedIn ? MOCK_ACCOUNT.email : "",
			tailnetName: isSignedIn ? MOCK_ACCOUNT.tailnetName : "",
			deviceId: "mock-local-device",
			os: MOCK_LOCAL_MACHINE.os,
			isRemoteControlAllowed: mockDeskState.isRemoteControlAllowed,
			hasActiveSession: mockDeskState.hasActiveSession,
			activeClientName: "",
		};
	},

	async listPeerLinks(): Promise<PeerLinkRespVO[]> {
		return buildMockPeerLinks();
	},

	async startLogin(): Promise<void> {
		mockDeskState.nodeState = "needs-login";
		mockNodeStateRegistry.emit({
			state: "needs-login",
			authUrl: MOCK_AUTH_URL,
			isLoginFinished: false,
			errorMessage: "",
		});

		setTimeout(() => {
			if (mockDeskState.nodeState !== "needs-login") {
				return;
			}

			mockDeskState.nodeState = "running";
			mockNodeStateRegistry.emit({
				state: "running",
				authUrl: "",
				isLoginFinished: true,
				errorMessage: "",
			});
		}, MOCK_LOGIN_DELAY_MS);
	},

	async openLoginPage(): Promise<void> {
		return;
	},

	async logout(): Promise<void> {
		mockDeskState.nodeState = "needs-login";
		mockNodeStateRegistry.emit({
			state: "needs-login",
			authUrl: "",
			isLoginFinished: false,
			errorMessage: "",
		});
	},

	async setRemoteControlAllowed(request: SetRemoteControlReqVO): Promise<void> {
		mockDeskState.isRemoteControlAllowed = request.isAllowed;
	},

	async connectDevice(request: ConnectDeviceReqVO): Promise<void> {
		if (mockDeskState.isConnecting || mockDeskState.hasActiveSession) {
			throw new Error("已有连接正在进行");
		}

		mockDeskState.isConnecting = true;
		mockDeskState.activeDeviceId = request.deviceId;
		mockDeskState.connectToken += 1;
		void playMockConnect(request.deviceId, mockDeskState.connectToken);
	},

	async connectByCode(request: ConnectByCodeReqVO): Promise<void> {
		if (mockDeskState.isConnecting || mockDeskState.hasActiveSession) {
			throw new Error("已有连接正在进行");
		}

		mockDeskState.isConnecting = true;
		mockDeskState.activeDeviceId = request.address;
		mockDeskState.connectToken += 1;
		void playMockCodeConnect(request, mockDeskState.connectToken);
	},

	async cancelConnect(): Promise<void> {
		if (!mockDeskState.isConnecting) {
			return;
		}

		mockDeskState.isConnecting = false;
		mockDeskState.connectToken += 1;
		mockConnectFinishedRegistry.emit({
			deviceId: mockDeskState.activeDeviceId,
			deviceName: getMockDeviceName(mockDeskState.activeDeviceId),
			isSuccess: false,
			stage: "network",
			reason: "cancelled",
			message: "已取消连接",
			peerCertificateFingerprint: "",
		});
	},

	async endConnection(): Promise<void> {
		if (!mockDeskState.hasActiveSession) {
			return;
		}

		mockDeskState.hasActiveSession = false;
		mockSessionEndedRegistry.emit({
			deviceId: mockDeskState.activeDeviceId,
			errorMessage: "",
		});
	},

	async endActiveSession(): Promise<void> {
		mockDeskState.hasActiveSession = false;
		mockActiveSessionRegistry.emit({
			hasActiveSession: false,
			clientName: "",
			sessionId: "",
		});
	},

	async exportDiagnostics(): Promise<DiagnosticsExportRespVO> {
		await new Promise((resolve) => setTimeout(resolve, MOCK_EXPORT_DELAY_MS));

		return {
			filePath: MOCK_DIAGNOSTICS_PATH,
			isCancelled: false,
		};
	},

	onNodeState: mockNodeStateRegistry.subscribe,

	onServiceStatus: mockServiceStatusRegistry.subscribe,

	onConnectProgress: mockConnectProgressRegistry.subscribe,

	onConnectFinished: mockConnectFinishedRegistry.subscribe,

	onSessionEnded: mockSessionEndedRegistry.subscribe,

	onActiveSession: mockActiveSessionRegistry.subscribe,
};

const MOCK_EXPORT_DELAY_MS = 800;

const MOCK_DIAGNOSTICS_PATH = "~/Desktop/desklink-diagnostics-20261208.zip";

const MOCK_UPDATE_TOTAL_BYTES = 48000000;

const MOCK_UPDATE_STEP_COUNT = 10;

/**
 * 创建更新模拟数据源：检查后发现 1.0.1，下载按步骤推进到安装阶段
 * @param currentVersion 模拟的当前版本
 */
export function createMockUpdateDataSource(currentVersion: string): UpdateDataSource {
	const registry = createHandlerRegistry<UpdateStatusRespVO>();

	let status: UpdateStatusRespVO = {
		state: "idle",
		currentVersion,
		latestVersion: "",
		releaseNotes: "",
		releaseUrl: "",
		downloadedBytes: 0,
		totalBytes: 0,
		lastCheckedAt: "0001-01-01T00:00:00Z",
		isAutoCheckEnabled: true,
		message: "",
		errorMessage: "",
		installResultMessage: "",
		isInstallResultFailed: false,
	};

	/**
	 * 合并字段、保存快照并通知订阅者
	 */
	function publish(changes: Partial<UpdateStatusRespVO>): void {
		status = {
			...status,
			...changes,
		};
		registry.emit({
			...status,
		});
	}

	/**
	 * 模拟下载进度，结束后进入安装阶段
	 */
	async function playDownload(): Promise<void> {
		for (let step = 1; step <= MOCK_UPDATE_STEP_COUNT; step++) {
			await waitStepTime();
			publish({
				downloadedBytes: Math.floor(MOCK_UPDATE_TOTAL_BYTES * step / MOCK_UPDATE_STEP_COUNT),
			});
		}

		publish({
			state: "installing",
			message: "正在安装更新",
		});
	}

	return {
		async getStatus() {
			return {
				...status,
			};
		},

		async checkNow() {
			publish({
				state: "checking",
				errorMessage: "",
			});
			await waitStepTime();
			publish({
				state: "available",
				latestVersion: "1.0.1",
				releaseNotes: MOCK_RELEASE_NOTES.join("\n"),
				totalBytes: MOCK_UPDATE_TOTAL_BYTES,
				lastCheckedAt: new Date().toISOString(),
				message: "有新版本 1.0.1",
			});

			return {
				...status,
			};
		},

		async startUpdate() {
			if (status.state !== "available") {
				throw new Error("没有可安装的新版本");
			}

			publish({
				state: "downloading",
				downloadedBytes: 0,
				message: "正在下载更新",
			});
			void playDownload();
		},

		async setAutoCheck(isEnabled: boolean) {
			publish({
				isAutoCheckEnabled: isEnabled,
			});
		},

		onStatusChanged(handler) {
			return registry.subscribe(handler);
		},
	};
}

export const mockUpdateDataSource: UpdateDataSource = createMockUpdateDataSource("1.0.0");

const MOCK_QUALITY_FALLBACK_DEVICE_ID = "office-pc";

const MOCK_DEFAULT_QUALITY_PRESET: DefaultQualityPreset = "balanced";

/**
 * 画质模拟返回值：覆盖 PRD 3.6 示例表的三组硬件，数值直接写成静态数据，不在前端计算
 */
const MOCK_QUALITY_OPTIONS: Record<string, QualityOptionsRespVO> = {
	"render-box": {
		deviceId: "render-box",
		host: {
			deviceName: "渲染工作站",
			os: "windows",
			activeDisplayId: "display-1",
			displays: [
				{
					id: "display-1",
					name: "主显示器",
					isPrimary: true,
					width: 3840,
					height: 2160,
					maxRefreshHz: 144,
					isHdrEnabled: true,
				},
			],
		},
		controller: {
			width: 2560,
			height: 1440,
			refreshHz: 120,
			isHdrSupported: true,
			decoderCodecs: [
				"H.264",
				"HEVC",
			],
		},
		selectedDisplayId: "display-1",
		isVirtualDisplay: false,
		isRelay: false,
		resolutions: [
			{
				width: 3840,
				height: 2160,
				label: "3840×2160",
				isDisabled: false,
				reason: "",
			},

			{
				width: 2560,
				height: 1440,
				label: "2560×1440",
				isDisabled: false,
				reason: "",
			},

			{
				width: 1920,
				height: 1080,
				label: "1920×1080",
				isDisabled: false,
				reason: "",
			},

			{
				width: 1280,
				height: 720,
				label: "1280×720",
				isDisabled: false,
				reason: "",
			},
		],
		frameRates: [
			{
				value: 30,
				label: "30 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 60,
				label: "60 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 90,
				label: "90 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 120,
				label: "120 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 144,
				label: "144 fps",
				isDisabled: true,
				reason: "本机显示器最高 120 Hz",
			},
		],
		codecs: [
			{
				value: "auto",
				label: "自动",
				isDisabled: false,
				reason: "",
			},

			{
				value: "H.264",
				label: "H.264",
				isDisabled: false,
				reason: "",
			},

			{
				value: "HEVC",
				label: "HEVC",
				isDisabled: false,
				reason: "",
			},

			{
				value: "AV1",
				label: "AV1",
				isDisabled: true,
				reason: "本机不支持 AV1 硬件解码",
			},
		],
		hdr: {
			isDisabled: false,
			reason: "",
		},
		bitrate: {
			minMbps: 1,
			maxMbps: 150,
			stepMbps: 0.5,
			recommendedMbps: 40,
			isHigh: false,
		},
		presets: [
			{
				value: "hd",
				label: "高清 · 3840×2160 · 120 fps · 113 Mbps",
				width: 3840,
				height: 2160,
				fps: 120,
				bitrateMbps: 113,
			},

			{
				value: "balanced",
				label: "均衡 · 2560×1440 · 60 fps · 40 Mbps",
				width: 2560,
				height: 1440,
				fps: 60,
				bitrateMbps: 40,
			},

			{
				value: "smooth",
				label: "流畅 · 1920×1080 · 60 fps · 20 Mbps",
				width: 1920,
				height: 1080,
				fps: 60,
				bitrateMbps: 20,
			},
		],
		selection: {
			preset: "balanced",
			width: 2560,
			height: 1440,
			fps: 60,
			bitrateMbps: 40,
			codec: "auto",
			isHdr: false,
		},
		adjustments: [],
	},

	"office-pc": {
		deviceId: "office-pc",
		host: {
			deviceName: "办公室台式机",
			os: "windows",
			activeDisplayId: "display-1",
			displays: [
				{
					id: "display-1",
					name: "主显示器",
					isPrimary: true,
					width: 2560,
					height: 1440,
					maxRefreshHz: 60,
					isHdrEnabled: false,
				},

				{
					id: "display-2",
					name: "副显示器",
					isPrimary: false,
					width: 1920,
					height: 1080,
					maxRefreshHz: 60,
					isHdrEnabled: false,
				},
			],
		},
		controller: {
			width: 1920,
			height: 1080,
			refreshHz: 60,
			isHdrSupported: false,
			decoderCodecs: [
				"H.264",
				"HEVC",
			],
		},
		selectedDisplayId: "display-1",
		isVirtualDisplay: false,
		isRelay: false,
		resolutions: [
			{
				width: 2560,
				height: 1440,
				label: "2560×1440",
				isDisabled: false,
				reason: "",
			},

			{
				width: 1920,
				height: 1080,
				label: "1920×1080",
				isDisabled: false,
				reason: "",
			},

			{
				width: 1280,
				height: 720,
				label: "1280×720",
				isDisabled: false,
				reason: "",
			},
		],
		frameRates: [
			{
				value: 30,
				label: "30 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 60,
				label: "60 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 90,
				label: "90 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},

			{
				value: 120,
				label: "120 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},

			{
				value: 144,
				label: "144 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},
		],
		codecs: [
			{
				value: "auto",
				label: "自动",
				isDisabled: false,
				reason: "",
			},

			{
				value: "H.264",
				label: "H.264",
				isDisabled: false,
				reason: "",
			},

			{
				value: "HEVC",
				label: "HEVC",
				isDisabled: false,
				reason: "",
			},

			{
				value: "AV1",
				label: "AV1",
				isDisabled: true,
				reason: "被控端不支持 AV1 编码",
			},
		],
		hdr: {
			isDisabled: true,
			reason: "被控端显示器未开启 HDR",
		},
		bitrate: {
			minMbps: 1,
			maxMbps: 150,
			stepMbps: 0.5,
			recommendedMbps: 20,
			isHigh: false,
		},
		presets: [
			{
				value: "hd",
				label: "高清 · 2560×1440 · 60 fps · 40 Mbps",
				width: 2560,
				height: 1440,
				fps: 60,
				bitrateMbps: 40,
			},

			{
				value: "balanced",
				label: "均衡 · 1920×1080 · 60 fps · 20 Mbps",
				width: 1920,
				height: 1080,
				fps: 60,
				bitrateMbps: 20,
			},

			{
				value: "smooth",
				label: "流畅 · 1280×720 · 60 fps · 10 Mbps",
				width: 1280,
				height: 720,
				fps: 60,
				bitrateMbps: 10,
			},
		],
		selection: {
			preset: "balanced",
			width: 1920,
			height: 1080,
			fps: 60,
			bitrateMbps: 20,
			codec: "auto",
			isHdr: false,
		},
		adjustments: [],
	},

	"meeting-room": {
		deviceId: "meeting-room",
		host: {
			deviceName: "会议室笔记本",
			os: "windows",
			activeDisplayId: "display-1",
			displays: [
				{
					id: "display-1",
					name: "笔记本内建屏幕",
					isPrimary: true,
					width: 1920,
					height: 1080,
					maxRefreshHz: 60,
					isHdrEnabled: false,
				},
			],
		},
		controller: {
			width: 1920,
			height: 1080,
			refreshHz: 60,
			isHdrSupported: false,
			decoderCodecs: [
				"H.264",
				"HEVC",
			],
		},
		selectedDisplayId: "display-1",
		isVirtualDisplay: false,
		isRelay: true,
		resolutions: [
			{
				width: 1920,
				height: 1080,
				label: "1920×1080",
				isDisabled: false,
				reason: "",
			},

			{
				width: 1280,
				height: 720,
				label: "1280×720",
				isDisabled: false,
				reason: "",
			},
		],
		frameRates: [
			{
				value: 30,
				label: "30 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 60,
				label: "60 fps",
				isDisabled: false,
				reason: "",
			},

			{
				value: 90,
				label: "90 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},

			{
				value: 120,
				label: "120 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},

			{
				value: 144,
				label: "144 fps",
				isDisabled: true,
				reason: "被控端显示器最高 60 Hz",
			},
		],
		codecs: [
			{
				value: "auto",
				label: "自动",
				isDisabled: false,
				reason: "",
			},

			{
				value: "H.264",
				label: "H.264",
				isDisabled: false,
				reason: "",
			},

			{
				value: "HEVC",
				label: "HEVC",
				isDisabled: false,
				reason: "",
			},

			{
				value: "AV1",
				label: "AV1",
				isDisabled: true,
				reason: "被控端不支持 AV1 编码",
			},
		],
		hdr: {
			isDisabled: true,
			reason: "被控端显示器未开启 HDR",
		},
		bitrate: {
			minMbps: 1,
			maxMbps: 10,
			stepMbps: 0.5,
			recommendedMbps: 10,
			isHigh: false,
		},
		presets: [
			{
				value: "hd",
				label: "高清 · 1920×1080 · 60 fps · 20 Mbps",
				width: 1920,
				height: 1080,
				fps: 60,
				bitrateMbps: 20,
			},

			{
				value: "balanced",
				label: "均衡 · 1920×1080 · 60 fps · 12 Mbps",
				width: 1920,
				height: 1080,
				fps: 60,
				bitrateMbps: 12,
			},

			{
				value: "smooth",
				label: "流畅 · 1280×720 · 60 fps · 10 Mbps",
				width: 1280,
				height: 720,
				fps: 60,
				bitrateMbps: 10,
			},
		],
		selection: {
			preset: "smooth",
			width: 1280,
			height: 720,
			fps: 60,
			bitrateMbps: 10,
			codec: "auto",
			isHdr: false,
		},
		adjustments: [],
	},
};

/**
 * 读取设备的画质模拟返回值副本，没有专门数据的设备使用办公室台式机的数据
 * @param deviceId 设备编号
 */
function cloneMockQualityOptions(deviceId: string): QualityOptionsRespVO {
	const source = MOCK_QUALITY_OPTIONS[deviceId] ?? MOCK_QUALITY_OPTIONS[MOCK_QUALITY_FALLBACK_DEVICE_ID];
	const options = structuredClone(source);
	options.deviceId = deviceId;

	return options;
}

const mockQualityOptionsRegistry = createHandlerRegistry<QualityOptionsRespVO>();

const mockRelayDowngradedRegistry = createHandlerRegistry<RelayDowngradedRespVO>();

const mockDirectRestoredRegistry = createHandlerRegistry<DirectRestoredRespVO>();

let mockDefaultQualityPreset: DefaultQualityPreset = MOCK_DEFAULT_QUALITY_PRESET;

/**
 * 浏览器开发模式使用的画质模拟实现：返回静态数据，保存与切换显示器只回填请求值
 */
export const mockQualityDataSource: QualityDataSource = {
	async getQualityOptions(request: QualityOptionsReqVO) {
		const options = cloneMockQualityOptions(request.deviceId);

		if (request.displayId !== "") {
			options.selectedDisplayId = request.displayId;
		}

		return options;
	},

	async stopWatchingHostInfo() {},

	async saveQualitySelection(request: SaveQualitySelectionReqVO) {
		const options = cloneMockQualityOptions(request.deviceId);

		if (request.displayId !== "") {
			options.selectedDisplayId = request.displayId;
		}

		if (options.isRelay) {
			return options;
		}

		options.selection = {
			preset: request.preset,
			width: request.width,
			height: request.height,
			fps: request.fps,
			bitrateMbps: request.bitrateMbps,
			codec: request.codec,
			isHdr: request.isHdr,
		};

		for (const preset of options.presets) {
			if (preset.value === request.preset) {
				options.selection.width = preset.width;
				options.selection.height = preset.height;
				options.selection.fps = preset.fps;
				options.selection.bitrateMbps = preset.bitrateMbps;
			}
		}

		return options;
	},

	async getDefaultPreset() {
		return mockDefaultQualityPreset;
	},

	async setDefaultPreset(request: DefaultPresetReqVO) {
		mockDefaultQualityPreset = request.preset;
	},

	async switchDisplay(request: SwitchDisplayReqVO) {
		const options = cloneMockQualityOptions(request.deviceId);
		options.selectedDisplayId = request.displayId;
		options.host.activeDisplayId = request.displayId;

		return options;
	},

	async restorePreset() {},

	onQualityOptions: mockQualityOptionsRegistry.subscribe,

	onRelayDowngraded: mockRelayDowngradedRegistry.subscribe,

	onDirectRestored: mockDirectRestoredRegistry.subscribe,
};

const MOCK_CODE_DIGITS = 6;

const mockCodeState: ConnectCodeInfo = {
	temporaryCode: MOCK_LOCAL_MACHINE.connectCode,
	hasFixedPassword: false,
	isConfirmRequired: true,
	isSuspended: false,
	lanIps: [MOCK_LOCAL_MACHINE.lanIp],
	certificateFingerprint: MOCK_CERTIFICATE_FINGERPRINT,
	isLanConnectAllowed: true,
};

let mockConnectionRecords: ConnectionRecordRespVO[] = structuredClone(MOCK_CONNECTION_RECORDS);

/**
 * 按方向与结果筛选模拟的连接记录，选择全部时不过滤对应条件
 * @param filter 方向与结果筛选条件
 */
function filterMockRecords(filter: ConnectionRecordFilterReqVO): ConnectionRecordRespVO[] {
	const records: ConnectionRecordRespVO[] = [];

	for (const record of mockConnectionRecords) {
		if (filter.direction !== "all" && record.direction !== filter.direction) {
			continue;
		}

		if (filter.result !== "all" && record.result !== filter.result) {
			continue;
		}

		records.push(structuredClone(record));
	}

	return records;
}

/**
 * 生成模拟的 6 位临时连接码
 */
function buildMockCode(): string {
	let code = "";

	for (let index = 0; index < MOCK_CODE_DIGITS; index++) {
		code += String(Math.floor(Math.random() * 10));
	}

	return code;
}

export const mockConnectCodeDataSource: ConnectCodeDataSource = {
	async getConnectCodeInfo() {
		return structuredClone(mockCodeState);
	},

	async refreshConnectCode() {
		mockCodeState.temporaryCode = buildMockCode();

		return mockCodeState.temporaryCode;
	},

	async setFixedPassword() {
		mockCodeState.hasFixedPassword = true;
	},

	async clearFixedPassword() {
		mockCodeState.hasFixedPassword = false;
	},

	async setConfirmRequired(isRequired) {
		mockCodeState.isConfirmRequired = isRequired;
	},

	async resumeConnectCode() {
		mockCodeState.isSuspended = false;
	},

	async respondConnectRequest() {},

	watchConnectRequests(_onEvent, signal) {
		return new Promise<void>((resolve) => {
			if (signal.aborted) {
				resolve();

				return;
			}

			signal.addEventListener("abort", () => resolve(), { once: true });
		});
	},
};

export const mockConnectionRecordDataSource: ConnectionRecordDataSource = {
	async listConnectionRecords(filter) {
		return filterMockRecords(filter);
	},

	async clearConnectionRecords() {
		mockConnectionRecords = [];
	},

	async setLanConnectAllowed(isAllowed) {
		mockCodeState.isLanConnectAllowed = isAllowed;
	},
};

const mockSettings: SettingsRespVO = {
	isOpenWindowAtLogin: false,
	isCloseToTray: true,
	language: "zh-CN",
	isPrivacyAutoOn: false,
	fileReceiveDir: "~/Downloads/DeskLink",
};

const MOCK_CHOSEN_RECEIVE_DIR = "~/Documents/DeskLink 接收";

export const mockSettingsDataSource: SettingsDataSource = {
	async getSettings() {
		return structuredClone(mockSettings);
	},

	async saveSettings(request: SettingsSaveReqVO) {
		Object.assign(mockSettings, request);

		return structuredClone(mockSettings);
	},

	async chooseFileReceiveDir() {
		return MOCK_CHOSEN_RECEIVE_DIR;
	},
};
