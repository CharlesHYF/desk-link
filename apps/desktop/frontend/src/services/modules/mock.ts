/**
 * 界面模拟数据源，不发起任何网络请求
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { INSTALL_TICK_MS } from "@/constants";

import type {
	ComponentVersion,
	ConnectionRecord,
	ControllerCapability,
	DeployStatusRespVO,
	DeskAccount,
	DeskDataSource,
	DeskDevice,
	DeskSetupSource,
	InstallerDataSource,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	InstallReqVO,
	InstallTask,
	LocalMachine,
	PermissionStatusRespVO,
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
