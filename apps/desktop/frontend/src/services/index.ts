/**
 * 界面数据源、连接码数据源、设置数据源、部署权限数据源、安装器数据源、更新数据源与画质数据源的唯一入口，按运行环境选择 Wails 实现或模拟数据
 * 创建日期：2026-12-04
 * 修改日期：2026-12-12
 */
import { wailsDeskDataSource } from "@/services/modules/desk";
import { isWailsEnvironment, isWailsHost, waitForWailsEnvironment, wailsInstallerDataSource } from "@/services/modules/installer";
import { localConnectCodeDataSource, localConnectionRecordDataSource } from "@/services/modules/local";
import { mockConnectCodeDataSource, mockConnectionRecordDataSource, mockDeskDataSource, mockDeskSetupSource, mockInstallerDataSource, mockQualityDataSource, mockSettingsDataSource, mockUpdateDataSource } from "@/services/modules/mock";
import { wailsQualityDataSource } from "@/services/modules/quality";
import { wailsSettingsDataSource } from "@/services/modules/settings";
import { wailsUpdateDataSource } from "@/services/modules/update";
import { wailsDeskSetupSource } from "@/services/modules/wails";

import type {
	ConnectByDeviceCodeReqVO,
	ConnectCodeDataSource,
	ConnectDeviceReqVO,
	ConnectionRecordDataSource,
	ConnectionRecordFilterReqVO,
	ConnectRequestsRespVO,
	DefaultPresetReqVO,
	DeskDataSource,
	DeskRealSnapshot,
	DeskSetupSource,
	DeskSnapshot,
	DeviceReqVO,
	InstallerDataSource,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallReqVO,
	OpenPermissionSettingsReqVO,
	UpdatePermissionCheckReqVO,
	QualityDataSource,
	QualityOptionsReqVO,
	SaveQualitySelectionReqVO,
	SettingsDataSource,
	SettingsSaveReqVO,
	SetRemoteControlReqVO,
	SwitchDisplayReqVO,
	UninstallReqVO,
	UpdateDataSource,
	UpdateStatusRespVO,
	ValidateInstallDirReqVO,
	VerificationMode,
} from "@/types";

interface WebviewMessageBridge {
	chrome?: {
		webview?: unknown;
	};
	webkit?: {
		messageHandlers?: {
			external?: unknown;
		};
	};
}

/**
 * 判断当前页面是否运行在 Wails 窗口中，每次调用时重新检测
 * macOS 的 window._wails 在页面加载完成后才注入，所以同时检测 WebView 在页面脚本执行前就存在的消息通道
 */
function isWailsRuntime(): boolean {
	if (typeof window === "undefined") {
		return false;
	}

	if ("_wails" in window) {
		return true;
	}

	const bridge = window as unknown as WebviewMessageBridge;

	return bridge.webkit?.messageHandlers?.external !== undefined || bridge.chrome?.webview !== undefined;
}

function selectSetupSource(): DeskSetupSource {
	return isWailsRuntime() ? wailsDeskSetupSource : mockDeskSetupSource;
}

/**
 * 每次调用时才选择数据源，因为 Wails 窗口在页面脚本之后才注入 environment
 * 已注入或页面由 Wails 原生窗口承载时使用真实服务，否则使用模拟实现
 * @param wailsSource Wails 真实实现
 * @param mockSource 浏览器预览用的模拟实现
 */
async function resolveSource<TSource>(wailsSource: TSource, mockSource: TSource): Promise<TSource> {
	if (isWailsEnvironment()) {
		return wailsSource;
	}

	if (!isWailsHost()) {
		return mockSource;
	}

	await waitForWailsEnvironment();

	return wailsSource;
}

function resolveInstallerDataSource(): Promise<InstallerDataSource> {
	return resolveSource(wailsInstallerDataSource, mockInstallerDataSource);
}

function resolveUpdateDataSource(): Promise<UpdateDataSource> {
	return resolveSource(wailsUpdateDataSource, mockUpdateDataSource);
}

function resolveQualityDataSource(): Promise<QualityDataSource> {
	return resolveSource(wailsQualityDataSource, mockQualityDataSource);
}

/**
 * 订阅事件时数据源可能尚未确定，确定后再订阅，取消订阅对两种时机都有效
 * @param resolve 获取已确定的数据源
 * @param subscribe 在已确定的数据源上订阅事件并返回取消订阅函数
 */
function subscribeWhenResolved<TSource>(resolve: () => Promise<TSource>, subscribe: (dataSource: TSource) => InstallerUnsubscribe): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: InstallerUnsubscribe | null = null;

	void resolve().then((dataSource) => {
		if (isCancelled) {
			return;
		}

		cancelSubscription = subscribe(dataSource);
	});

	return () => {
		isCancelled = true;

		if (cancelSubscription !== null) {
			cancelSubscription();
		}
	};
}

function subscribeInstallerWhenResolved(subscribe: (dataSource: InstallerDataSource) => InstallerUnsubscribe): InstallerUnsubscribe {
	return subscribeWhenResolved(resolveInstallerDataSource, subscribe);
}

function resolveDeskDataSource(): Promise<typeof wailsDeskDataSource | DeskDataSource> {
	return resolveSource<typeof wailsDeskDataSource | DeskDataSource>(wailsDeskDataSource, mockDeskDataSource);
}

/**
 * 组装空快照，Wails 环境内没有真实来源的字段取空值或安全默认值，不含任何模拟数据
 */
function buildEmptySnapshot(): DeskSnapshot {
	return {
		account: {
			email: "",
			tailnetName: "",
		},
		localMachine: {
			name: "",
			os: "unknown",
			lanIp: "",
			tailnetIp: "",
			connectCode: "",
			hasFixedPassword: false,
			certificateFingerprint: "",
		},
		devices: [],
		transfers: [],
		controller: {
			displayText: "",
			nativeResolution: "1080p",
			refreshHz: 60,
			hasHdrDisplay: false,
			decoderCodecs: [],
		},
		releaseNotes: [],
		installTasks: [],
		uninstallTasks: [],
		streamStats: null,
	};
}

/**
 * 读取界面快照：浏览器预览使用模拟数据，Wails 窗口内只合并真实服务提供的账号、本机名称与系统、tailnet IP、设备列表
 * 真实服务不可用时这些字段保持为空，由 store 的本机状态读取记录不可用原因
 */
async function loadDeskSnapshot(): Promise<DeskSnapshot> {
	if ((await resolveDeskDataSource()) !== wailsDeskDataSource) {
		return mockDeskDataSource.loadSnapshot();
	}

	const snapshot = buildEmptySnapshot();

	try {
		const realSnapshot: DeskRealSnapshot = await wailsDeskDataSource.loadRealSnapshot();

		snapshot.account = realSnapshot.account;
		snapshot.localMachine.name = realSnapshot.localMachine.name;
		snapshot.localMachine.os = realSnapshot.localMachine.os;
		snapshot.localMachine.tailnetIp = realSnapshot.localMachine.tailnetIp;
		snapshot.devices = realSnapshot.devices;
	} catch {
		return snapshot;
	}

	return snapshot;
}

export const deskDataSource: DeskDataSource = {
	loadSnapshot: loadDeskSnapshot,

	async getLocalStatus() {
		return (await resolveDeskDataSource()).getLocalStatus();
	},

	async listPeerLinks() {
		return (await resolveDeskDataSource()).listPeerLinks();
	},

	async startLogin() {
		await (await resolveDeskDataSource()).startLogin();
	},

	async openLoginPage() {
		await (await resolveDeskDataSource()).openLoginPage();
	},

	async logout() {
		await (await resolveDeskDataSource()).logout();
	},

	async setRemoteControlAllowed(request: SetRemoteControlReqVO) {
		await (await resolveDeskDataSource()).setRemoteControlAllowed(request);
	},

	async setPrivacyModeEnabled(isEnabled: boolean) {
		await (await resolveDeskDataSource()).setPrivacyModeEnabled(isEnabled);
	},

	async endActiveSession() {
		await (await resolveDeskDataSource()).endActiveSession();
	},

	async exportDiagnostics() {
		return (await resolveDeskDataSource()).exportDiagnostics();
	},

	async connectDevice(request: ConnectDeviceReqVO) {
		await (await resolveDeskDataSource()).connectDevice(request);
	},

	async connectByDeviceCode(request: ConnectByDeviceCodeReqVO) {
		await (await resolveDeskDataSource()).connectByDeviceCode(request);
	},

	async cancelConnect() {
		await (await resolveDeskDataSource()).cancelConnect();
	},

	async endConnection() {
		await (await resolveDeskDataSource()).endConnection();
	},

	async getClipboardState() {
		return (await resolveDeskDataSource()).getClipboardState();
	},

	async setClipboardSyncEnabled(isEnabled: boolean) {
		await (await resolveDeskDataSource()).setClipboardSyncEnabled(isEnabled);
	},

	async pickFilesToSend(isDirectory: boolean) {
		return (await resolveDeskDataSource()).pickFilesToSend(isDirectory);
	},

	async sendFiles(deviceId: string, paths: string[]) {
		return (await resolveDeskDataSource()).sendFiles(deviceId, paths);
	},

	async cancelTransfer(transferId: string) {
		await (await resolveDeskDataSource()).cancelTransfer(transferId);
	},

	async getReceiveDirectory() {
		return (await resolveDeskDataSource()).getReceiveDirectory();
	},

	async pickReceiveDirectory() {
		return (await resolveDeskDataSource()).pickReceiveDirectory();
	},

	onNodeState(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onNodeState(handler));
	},

	onServiceStatus(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onServiceStatus(handler));
	},

	onConnectProgress(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onConnectProgress(handler));
	},

	onConnectFinished(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onConnectFinished(handler));
	},

	onSessionEnded(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onSessionEnded(handler));
	},

	onActiveSession(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onActiveSession(handler));
	},

	onClipboardState(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onClipboardState(handler));
	},

	onClipboardSynced(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onClipboardSynced(handler));
	},

	onClipboardSkipped(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onClipboardSkipped(handler));
	},

	onTransferStarted(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onTransferStarted(handler));
	},

	onTransferProgress(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onTransferProgress(handler));
	},

	onTransferFinished(handler) {
		return subscribeWhenResolved(resolveDeskDataSource, (dataSource) => dataSource.onTransferFinished(handler));
	},
};

export const deskSetupSource: DeskSetupSource = {
	getDeployStatus() {
		return selectSetupSource().getDeployStatus();
	},

	watchRuntimeRecovery(handler) {
		return selectSetupSource().watchRuntimeRecovery(handler);
	},

	deploy() {
		return selectSetupSource().deploy();
	},

	getPermissionStatus() {
		return selectSetupSource().getPermissionStatus();
	},

	updatePermissionCheck(request: UpdatePermissionCheckReqVO) {
		return selectSetupSource().updatePermissionCheck(request);
	},

	openPermissionSettings(request: OpenPermissionSettingsReqVO) {
		return selectSetupSource().openPermissionSettings(request);
	},

	acknowledgeReauth() {
		return selectSetupSource().acknowledgeReauth();
	},
};

export const installerDataSource: InstallerDataSource = {
	async getInstallInfo() {
		return (await resolveInstallerDataSource()).getInstallInfo();
	},

	async getLicenseText(componentId: string) {
		return (await resolveInstallerDataSource()).getLicenseText(componentId);
	},

	async validateInstallDir(request: ValidateInstallDirReqVO) {
		return (await resolveInstallerDataSource()).validateInstallDir(request);
	},

	async browseInstallDir() {
		return (await resolveInstallerDataSource()).browseInstallDir();
	},

	async install(request: InstallReqVO) {
		await (await resolveInstallerDataSource()).install(request);
	},

	onInstallProgress(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onInstallProgress(handler));
	},

	onInstallFinished(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onInstallFinished(handler));
	},

	async launchDesktop() {
		await (await resolveInstallerDataSource()).launchDesktop();
	},

	async getUninstallInfo() {
		return (await resolveInstallerDataSource()).getUninstallInfo();
	},

	async uninstall(request: UninstallReqVO) {
		await (await resolveInstallerDataSource()).uninstall(request);
	},

	onUninstallProgress(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onUninstallProgress(handler));
	},

	onUninstallFinished(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onUninstallFinished(handler));
	},

	async quit() {
		await (await resolveInstallerDataSource()).quit();
	},
};

export const updateDataSource: UpdateDataSource = {
	async getStatus() {
		return (await resolveUpdateDataSource()).getStatus();
	},

	async checkNow() {
		return (await resolveUpdateDataSource()).checkNow();
	},

	async startUpdate() {
		await (await resolveUpdateDataSource()).startUpdate();
	},

	async setAutoCheck(isEnabled: boolean) {
		await (await resolveUpdateDataSource()).setAutoCheck(isEnabled);
	},

	onStatusChanged(handler: (status: UpdateStatusRespVO) => void) {
		return subscribeWhenResolved(resolveUpdateDataSource, (dataSource) => dataSource.onStatusChanged(handler));
	},
};

export const qualityDataSource: QualityDataSource = {
	async getQualityOptions(request: QualityOptionsReqVO) {
		return (await resolveQualityDataSource()).getQualityOptions(request);
	},

	async stopWatchingHostInfo(request: DeviceReqVO) {
		await (await resolveQualityDataSource()).stopWatchingHostInfo(request);
	},

	async saveQualitySelection(request: SaveQualitySelectionReqVO) {
		return (await resolveQualityDataSource()).saveQualitySelection(request);
	},

	async getDefaultPreset() {
		return (await resolveQualityDataSource()).getDefaultPreset();
	},

	async setDefaultPreset(request: DefaultPresetReqVO) {
		await (await resolveQualityDataSource()).setDefaultPreset(request);
	},

	async switchDisplay(request: SwitchDisplayReqVO) {
		return (await resolveQualityDataSource()).switchDisplay(request);
	},

	async restorePreset(request: DeviceReqVO) {
		await (await resolveQualityDataSource()).restorePreset(request);
	},

	onQualityOptions(handler) {
		return subscribeWhenResolved(resolveQualityDataSource, (dataSource) => dataSource.onQualityOptions(handler));
	},

	onRelayDowngraded(handler) {
		return subscribeWhenResolved(resolveQualityDataSource, (dataSource) => dataSource.onRelayDowngraded(handler));
	},

	onDirectRestored(handler) {
		return subscribeWhenResolved(resolveQualityDataSource, (dataSource) => dataSource.onDirectRestored(handler));
	},
};

function resolveConnectCodeDataSource(): Promise<ConnectCodeDataSource> {
	return resolveSource(localConnectCodeDataSource, mockConnectCodeDataSource);
}

export const connectCodeDataSource: ConnectCodeDataSource = {
	async getConnectCodeInfo() {
		return (await resolveConnectCodeDataSource()).getConnectCodeInfo();
	},

	async refreshConnectCode() {
		return (await resolveConnectCodeDataSource()).refreshConnectCode();
	},

	async setVerificationMode(mode: VerificationMode) {
		await (await resolveConnectCodeDataSource()).setVerificationMode(mode);
	},

	async setFixedPassword(password: string) {
		await (await resolveConnectCodeDataSource()).setFixedPassword(password);
	},

	async clearFixedPassword() {
		await (await resolveConnectCodeDataSource()).clearFixedPassword();
	},

	async setConfirmRequired(isRequired: boolean) {
		await (await resolveConnectCodeDataSource()).setConfirmRequired(isRequired);
	},

	async resumeConnectCode() {
		await (await resolveConnectCodeDataSource()).resumeConnectCode();
	},

	async verifyConnectRequest(requestId: string) {
		return (await resolveConnectCodeDataSource()).verifyConnectRequest(requestId);
	},

	async respondConnectRequest(requestId: string, isAllowed: boolean) {
		await (await resolveConnectCodeDataSource()).respondConnectRequest(requestId, isAllowed);
	},
};

export const connectRequestDataSource = {
	async getConnectRequests(): Promise<ConnectRequestsRespVO> {
		const source = await resolveDeskDataSource();

		if ("getConnectRequests" in source) {
			return await source.getConnectRequests();
		}

		return {
			revision: 0,
			pending: null,
			isStateChanged: false,
		};
	},

	async subscribeConnectRequests(handler: InstallerEventHandler<ConnectRequestsRespVO>): Promise<InstallerUnsubscribe> {
		const source = await resolveDeskDataSource();

		if ("subscribeConnectRequests" in source) {
			return await source.subscribeConnectRequests(handler);
		}

		return () => undefined;
	},
};

function resolveConnectionRecordDataSource(): Promise<ConnectionRecordDataSource> {
	return resolveSource(localConnectionRecordDataSource, mockConnectionRecordDataSource);
}

export const connectionRecordDataSource: ConnectionRecordDataSource = {
	async listConnectionRecords(filter: ConnectionRecordFilterReqVO) {
		return (await resolveConnectionRecordDataSource()).listConnectionRecords(filter);
	},

	async clearConnectionRecords() {
		await (await resolveConnectionRecordDataSource()).clearConnectionRecords();
	},

	async setLanConnectAllowed(isAllowed: boolean) {
		await (await resolveConnectionRecordDataSource()).setLanConnectAllowed(isAllowed);
	},
};

function resolveSettingsDataSource(): Promise<SettingsDataSource> {
	return resolveSource(wailsSettingsDataSource, mockSettingsDataSource);
}

export const settingsDataSource: SettingsDataSource = {
	async getSettings() {
		return (await resolveSettingsDataSource()).getSettings();
	},

	async saveSettings(request: SettingsSaveReqVO) {
		return (await resolveSettingsDataSource()).saveSettings(request);
	},

	async chooseFileReceiveDir() {
		return (await resolveSettingsDataSource()).chooseFileReceiveDir();
	},
};
