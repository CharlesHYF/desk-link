/**
 * 界面展示的设备、账号、本机数据与连接状态，以及登录、设备刷新和连接动作
 * 创建日期：2026-12-04
 * 修改日期：2026-12-08
 */
import { reactive } from "vue";

import { DEVICE_POLL_INTERVAL_MS, LOCAL_STATUS_POLL_INTERVAL_MS } from "@/constants";
import { connectCodeDataSource, connectionRecordDataSource, deskDataSource, installerDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";
import { buildCodePeerDevice, buildDeskDevice, sortDeskDevices } from "@/utils/deskDevice";

import type {
	ActiveSessionRespVO,
	ConnectByCodeReqVO,
	ConnectCodeInfo,
	ConnectFinishedRespVO,
	ConnectionRecordFilterReqVO,
	ConnectionRecordRespVO,
	ConnectProgressRespVO,
	ConnectRequestEvent,
	ConnectStage,
	DeskDevice,
	DeskSessionEnded,
	DeskSnapshot,
	DiagnosticsExportRespVO,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	InstallReqVO,
	LocalStatusRespVO,
	NodeState,
	NodeStateRespVO,
	ServiceStatusRespVO,
	SessionEndedRespVO,
	UninstallFinishedRespVO,
	UninstallInfoRespVO,
	UninstallReqVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
} from "@/types";

const WATCH_RETRY_MIN_MS = 1000;
const WATCH_RETRY_MAX_MS = 10000;

export const deskData = reactive<DeskSnapshot>({
	account: {
		email: "",
		tailnetName: "",
	},
	localMachine: {
		name: "",
		os: "macos",
		lanIp: "",
		tailnetIp: "",
		connectCode: "",
		hasFixedPassword: false,
		certificateFingerprint: "",
	},
	devices: [],
	transfers: [],
	incomingFileNames: [],
	controller: {
		displayText: "",
		nativeResolution: "1080p",
		refreshHz: 60,
		hasHdrDisplay: false,
		decoderCodecs: [],
	},
	componentVersions: [],
	releaseNotes: [],
	installTasks: [],
	uninstallTasks: [],
});

export interface DeskConnectStatus {
	deviceId: string;
	deviceName: string;
	stage: ConnectStage;
	status: "idle" | "running" | "failed" | "success";
	reason: string;
	message: string;
	peerCertificateFingerprint: string;
}

export interface DeskStatus {
	nodeState: NodeState;
	authUrl: string;
	isLoginPending: boolean;
	loginError: string;
	isServiceAvailable: boolean;
	serviceMessage: string;
	isRemoteControlAllowed: boolean;
	hasActiveSession: boolean;
	activeClientName: string;
	isLanConnectAllowed: boolean;
	devicesError: string;
	connect: DeskConnectStatus;
	sessionEnded: DeskSessionEnded;
}

export const codePeerState = reactive<{ device: DeskDevice | null }>({
	device: null,
});

export interface RecordsState {
	records: ConnectionRecordRespVO[];
	recentRecords: ConnectionRecordRespVO[];
	isLoading: boolean;
	errorMessage: string;
}

export const recordsState = reactive<RecordsState>({
	records: [],
	recentRecords: [],
	isLoading: false,
	errorMessage: "",
});

export const connectRequestState = reactive<{ pending: ConnectRequestEvent | null }>({
	pending: null,
});

export const deskStatus = reactive<DeskStatus>({
	nodeState: "unknown",
	authUrl: "",
	isLoginPending: false,
	loginError: "",
	isServiceAvailable: true,
	serviceMessage: "",
	isRemoteControlAllowed: false,
	hasActiveSession: false,
	activeClientName: "",
	isLanConnectAllowed: true,
	devicesError: "",
	connect: {
		deviceId: "",
		deviceName: "",
		stage: "network",
		status: "idle",
		reason: "",
		message: "",
		peerCertificateFingerprint: "",
	},
	sessionEnded: {
		nonce: 0,
		deviceId: "",
		message: "",
	},
});

const CANCELLED_REASON = "cancelled";

const UNKNOWN_REASON = "unknown";

let eventUnsubscribers: InstallerUnsubscribe[] = [];

let devicePollTimer: ReturnType<typeof setInterval> | null = null;

let localStatusPollTimer: ReturnType<typeof setInterval> | null = null;

let isLocalStatusRefreshing = false;

let lastConnectDeviceId = "";

let recordsRequestSerial = 0;

/**
 * 取出错误的可读文案
 * @param error 捕获到的错误
 */
function getErrorMessage(error: unknown): string {
	if (error instanceof Error) {
		return error.message;
	}

	return String(error);
}

/**
 * 把本机状态写入界面状态，并同步账号、本机信息与原型开关
 * @param status 后台返回的本机状态
 */
function applyLocalStatus(status: LocalStatusRespVO): void {
	deskStatus.nodeState = status.state;
	deskStatus.authUrl = status.authUrl;
	deskStatus.isRemoteControlAllowed = status.isRemoteControlAllowed;
	deskStatus.hasActiveSession = status.hasActiveSession;
	deskStatus.activeClientName = status.activeClientName;
	deskData.account.email = status.accountLoginName;
	deskData.account.tailnetName = status.tailnetName;

	if (status.hostname !== "") {
		deskData.localMachine.name = status.hostname;
	}

	if (status.os !== "unknown") {
		deskData.localMachine.os = status.os;
	}

	if (status.tailscaleIps.length > 0) {
		deskData.localMachine.tailnetIp = status.tailscaleIps[0];
	}

	prototypeState.isSignedIn = status.state === "running";
	prototypeState.isAllowRemote = status.isRemoteControlAllowed;
	prototypeState.isBeingControlled = status.hasActiveSession;
	prototypeState.controllerName = status.activeClientName;
}

/**
 * 保留上一轮列表中已知的系统与显示器信息，后台对端链路不提供这些字段
 * @param device 新转换出的设备
 * @param previousDevices 上一轮设备列表
 */
function mergeKnownCapabilities(device: DeskDevice, previousDevices: DeskDevice[]): DeskDevice {
	for (const previousDevice of previousDevices) {
		if (previousDevice.id !== device.id || previousDevice.displays.length === 0) {
			continue;
		}

		return {
			...device,
			os: previousDevice.os,
			osVersion: previousDevice.osVersion,
			tailnetIp: previousDevice.tailnetIp,
			canWake: previousDevice.canWake,
			wakeRelayName: previousDevice.wakeRelayName,
			kindText: previousDevice.kindText,
			displays: previousDevice.displays,
			encoder: previousDevice.encoder,
		};
	}

	return device;
}

/**
 * 查找设备名，列表中没有时返回设备 ID
 * @param deviceId 设备 ID
 */
function getDeviceName(deviceId: string): string {
	for (const device of deskData.devices) {
		if (device.id === deviceId) {
			return device.name;
		}
	}

	return deviceId;
}

/**
 * 处理节点状态事件：写入状态，进入运行状态或登录完成时结束等待并刷新本机状态与设备
 * @param payload 节点状态事件载荷
 */
function handleNodeState(payload: NodeStateRespVO): void {
	deskStatus.nodeState = payload.state;
	deskStatus.authUrl = payload.authUrl;
	prototypeState.isSignedIn = payload.state === "running";

	if (payload.errorMessage !== "") {
		deskStatus.loginError = payload.errorMessage;
	}

	if (payload.state === "running" || payload.isLoginFinished) {
		deskStatus.isLoginPending = false;
		deskStatus.loginError = "";
		void refreshLocalStatus();
		void refreshDevices();
	}
}

/**
 * 后台服务恢复可用后重新读取本机状态，读取成功且已登录时再刷新设备列表
 */
async function refreshAfterServiceRecovered(): Promise<void> {
	await refreshLocalStatus();

	if (!deskStatus.isServiceAvailable || deskStatus.nodeState !== "running") {
		return;
	}

	await refreshDevices();
}

/**
 * 处理后台服务可用性事件，恢复可用时重新读取桌面应用先启动时未取到的本机状态
 * @param payload 服务状态事件载荷
 */
function handleServiceStatus(payload: ServiceStatusRespVO): void {
	deskStatus.isServiceAvailable = payload.isAvailable;
	deskStatus.serviceMessage = payload.message;

	if (payload.isAvailable) {
		void refreshAfterServiceRecovered();
	}
}

/**
 * 处理连接进度事件，记录当前所处步骤
 * @param payload 连接进度事件载荷
 */
function handleConnectProgress(payload: ConnectProgressRespVO): void {
	deskStatus.connect.deviceId = payload.deviceId;
	deskStatus.connect.deviceName = getDeviceName(payload.deviceId);
	deskStatus.connect.stage = payload.stage;
	deskStatus.connect.status = "running";
}

/**
 * 处理连接结束事件，用户取消时回到空闲状态
 * @param payload 连接结束事件载荷
 */
function handleConnectFinished(payload: ConnectFinishedRespVO): void {
	const isSameDevice = payload.deviceId === deskStatus.connect.deviceId;
	const hasKnownName = isSameDevice && deskStatus.connect.deviceName !== "";

	// 失败与取消事件不带设备名，已有设备名时保留，避免失败页设备名被清空
	if (payload.deviceName !== "") {
		deskStatus.connect.deviceName = payload.deviceName;
	} else if (!hasKnownName) {
		deskStatus.connect.deviceName = getDeviceName(payload.deviceId);
	}

	deskStatus.connect.deviceId = payload.deviceId;
	deskStatus.connect.stage = payload.stage;
	deskStatus.connect.reason = payload.reason;
	deskStatus.connect.message = payload.message;
	deskStatus.connect.peerCertificateFingerprint = payload.peerCertificateFingerprint ?? "";

	if (payload.isSuccess) {
		deskStatus.connect.status = "success";
	} else if (payload.reason === CANCELLED_REASON) {
		deskStatus.connect.status = "idle";
	} else {
		deskStatus.connect.status = "failed";
	}
}

/**
 * 处理会话结束事件，通知串流页提示连接断开
 * @param payload 会话结束事件载荷
 */
function handleSessionEnded(payload: SessionEndedRespVO): void {
	deskStatus.connect.status = "idle";
	deskStatus.connect.message = payload.errorMessage;
	deskStatus.sessionEnded.deviceId = payload.deviceId;
	deskStatus.sessionEnded.message = payload.errorMessage;
	deskStatus.sessionEnded.nonce += 1;
}

/**
 * 处理被控会话事件，横幅与提示条页面据此显示或隐藏控制端名称
 * @param payload 被控会话事件载荷
 */
function handleActiveSession(payload: ActiveSessionRespVO): void {
	deskStatus.hasActiveSession = payload.hasActiveSession;
	deskStatus.activeClientName = payload.clientName;
	prototypeState.isBeingControlled = payload.hasActiveSession;
	prototypeState.controllerName = payload.clientName;
}

/**
 * 订阅被控会话事件，提示条页面据此显示控制端名称，返回取消订阅的函数
 */
export function startActiveSessionWatch(): InstallerUnsubscribe {
	return deskDataSource.onActiveSession(handleActiveSession);
}

/**
 * 订阅全部后台事件，重复调用时先取消上一次的订阅
 */
function subscribeDeskEvents(): void {
	for (const unsubscribe of eventUnsubscribers) {
		unsubscribe();
	}

	eventUnsubscribers = [
		deskDataSource.onNodeState(handleNodeState),

		deskDataSource.onServiceStatus(handleServiceStatus),

		deskDataSource.onConnectProgress(handleConnectProgress),

		deskDataSource.onConnectFinished(handleConnectFinished),

		deskDataSource.onSessionEnded(handleSessionEnded),
	];
}

/**
 * 读取界面数据并订阅后台事件，快照读取失败时仍读取本机状态后再抛出错误
 */
export async function loadDeskData(): Promise<void> {
	subscribeDeskEvents();

	try {
		const snapshot = await deskDataSource.loadSnapshot();

		Object.assign(deskData, snapshot);
		prototypeState.connectCode = snapshot.localMachine.connectCode;
		prototypeState.hasFixedPassword = snapshot.localMachine.hasFixedPassword;
		await loadInitialConnectCodeInfo();
	} finally {
		await refreshLocalStatus();
	}
}

/**
 * 首次读取连接码状态，读取失败时清空快照里的模拟连接码与 IP，避免展示不属于本机的数据
 */
async function loadInitialConnectCodeInfo(): Promise<void> {
	try {
		await loadConnectCodeInfo();
	} catch {
		prototypeState.connectCode = "";
		prototypeState.hasFixedPassword = false;
		deskData.localMachine.lanIp = "";
		deskData.localMachine.certificateFingerprint = "";
	}
}

/**
 * 读取本机状态并写入界面，读取失败时标记后台服务不可用
 */
export async function refreshLocalStatus(): Promise<void> {
	try {
		applyLocalStatus(await deskDataSource.getLocalStatus());
		deskStatus.isServiceAvailable = true;
		deskStatus.serviceMessage = "";
	} catch (error) {
		deskStatus.isServiceAvailable = false;
		deskStatus.serviceMessage = getErrorMessage(error);
	}
}

/**
 * 刷新设备列表：转换并排序后写入，失败时保留上次列表并记录原因
 */
export async function refreshDevices(): Promise<void> {
	try {
		const peerLinks = await deskDataSource.listPeerLinks();
		const previousDevices = [...deskData.devices];
		const devices: DeskDevice[] = [];

		for (const peerLink of peerLinks) {
			devices.push(mergeKnownCapabilities(buildDeskDevice(peerLink), previousDevices));
		}

		deskData.devices = sortDeskDevices(devices);
		deskStatus.devicesError = "";
	} catch (error) {
		deskStatus.devicesError = getErrorMessage(error);
	}
}

/**
 * 开始定时刷新设备列表，未登录时跳过请求
 */
export function startDevicePolling(): void {
	if (devicePollTimer !== null) {
		return;
	}

	devicePollTimer = setInterval(() => {
		if (deskStatus.nodeState !== "running") {
			return;
		}

		void refreshDevices();
	}, DEVICE_POLL_INTERVAL_MS);
}

/**
 * 停止定时刷新设备列表
 */
export function stopDevicePolling(): void {
	if (devicePollTimer === null) {
		return;
	}

	clearInterval(devicePollTimer);
	devicePollTimer = null;
}

/**
 * 开始定时读取本机状态，上一次读取未结束时跳过本次
 */
export function startLocalStatusPolling(): void {
	if (localStatusPollTimer !== null) {
		return;
	}

	localStatusPollTimer = setInterval(() => {
		if (isLocalStatusRefreshing) {
			return;
		}

		isLocalStatusRefreshing = true;
		void refreshLocalStatus().finally(() => {
			isLocalStatusRefreshing = false;
		});
	}, LOCAL_STATUS_POLL_INTERVAL_MS);
}

/**
 * 停止定时读取本机状态
 */
export function stopLocalStatusPolling(): void {
	if (localStatusPollTimer === null) {
		return;
	}

	clearInterval(localStatusPollTimer);
	localStatusPollTimer = null;
}

/**
 * 发起登录并进入等待状态，失败时记录原因
 */
export async function startLogin(): Promise<void> {
	deskStatus.isLoginPending = true;
	deskStatus.loginError = "";

	try {
		await deskDataSource.startLogin();
	} catch (error) {
		deskStatus.isLoginPending = false;
		deskStatus.loginError = getErrorMessage(error);
	}
}

/**
 * 重新用浏览器打开登录页，失败时记录原因
 */
export async function reopenLoginPage(): Promise<void> {
	try {
		await deskDataSource.openLoginPage();
		deskStatus.loginError = "";
	} catch (error) {
		deskStatus.loginError = getErrorMessage(error);
	}
}

/**
 * 退出账号，成功后清空设备列表并刷新本机状态
 */
export async function logout(): Promise<void> {
	await deskDataSource.logout();
	deskStatus.isLoginPending = false;
	deskData.devices = [];
	await refreshLocalStatus();
}

/**
 * 设置是否允许被远程控制，失败时回滚开关并抛出错误
 * @param isAllowed 是否允许
 */
export async function setRemoteControlAllowed(isAllowed: boolean): Promise<void> {
	const previousValue = deskStatus.isRemoteControlAllowed;

	deskStatus.isRemoteControlAllowed = isAllowed;
	prototypeState.isAllowRemote = isAllowed;

	try {
		await deskDataSource.setRemoteControlAllowed({
			isAllowed,
		});
	} catch (error) {
		deskStatus.isRemoteControlAllowed = previousValue;
		prototypeState.isAllowRemote = previousValue;

		throw error;
	}
}

/**
 * 结束正在控制本机的会话，无论成败都刷新本机状态，失败时抛出原错误
 */
export async function endActiveSession(): Promise<void> {
	try {
		await deskDataSource.endActiveSession();
	} finally {
		await refreshLocalStatus();
	}
}

/**
 * 导出诊断包，用户在保存对话框中取消时返回 isCancelled 为 true，失败时抛出带原因的错误
 */
export function exportDiagnostics(): Promise<DiagnosticsExportRespVO> {
	return deskDataSource.exportDiagnostics();
}

/**
 * 连接设备，进度与结果经事件写入 deskStatus.connect，发起失败时直接标记失败
 * @param deviceId 设备 ID
 */
export async function connectDevice(deviceId: string): Promise<void> {
	lastConnectDeviceId = deviceId;
	deskStatus.connect.deviceId = deviceId;
	const deviceName = getDeviceName(deviceId);
	deskStatus.connect.deviceName = deviceName;
	deskStatus.connect.stage = "network";
	deskStatus.connect.status = "running";
	deskStatus.connect.reason = "";
	deskStatus.connect.message = "";
	deskStatus.connect.peerCertificateFingerprint = "";

	try {
		await deskDataSource.connectDevice({
			deviceId,
			deviceName,
		});
	} catch (error) {
		deskStatus.connect.status = "failed";
		deskStatus.connect.reason = UNKNOWN_REASON;
		deskStatus.connect.message = getErrorMessage(error);
	}
}

/**
 * 用连接码或固定密码按 IP 连接，进度与结果经事件写入 deskStatus.connect，发起失败时直接标记失败
 * @param request 对方 IP、认证方式与凭据
 */
export async function connectByCode(request: ConnectByCodeReqVO): Promise<void> {
	lastConnectDeviceId = "";
	codePeerState.device = buildCodePeerDevice(request.address);
	deskStatus.connect.deviceId = request.address;
	deskStatus.connect.deviceName = request.address;
	deskStatus.connect.stage = "network";
	deskStatus.connect.status = "running";
	deskStatus.connect.reason = "";
	deskStatus.connect.message = "";
	deskStatus.connect.peerCertificateFingerprint = "";

	try {
		await deskDataSource.connectByCode(request);
	} catch (error) {
		// 先写入原因与文案再切换状态，监听状态的页面才能读到完整失败信息
		deskStatus.connect.reason = UNKNOWN_REASON;
		deskStatus.connect.message = getErrorMessage(error);
		deskStatus.connect.status = "failed";
	}
}

/**
 * 重试上一次连接的设备，没有连接过时不执行
 */
export async function retryConnect(): Promise<void> {
	if (lastConnectDeviceId === "") {
		return;
	}

	await connectDevice(lastConnectDeviceId);
}

/**
 * 取消进行中的连接
 */
export function cancelConnect(): Promise<void> {
	return deskDataSource.cancelConnect();
}

/**
 * 结束当前远程会话
 */
export async function endConnection(): Promise<void> {
	await deskDataSource.endConnection();
	deskStatus.connect.status = "idle";
}

/**
 * 读取安装信息：产品版本、默认目录、是否覆盖安装、所需空间与组件清单
 */
export function getInstallInfo(): Promise<InstallInfoRespVO> {
	return installerDataSource.getInstallInfo();
}

/**
 * 读取组件许可文本，组件 ID 为 product 时为产品许可全文
 * @param componentId 组件 ID
 */
export function getLicenseText(componentId: string): Promise<string> {
	return installerDataSource.getLicenseText(componentId);
}

/**
 * 校验安装目录并返回归一化路径与可用空间
 * @param request 待校验的目录
 */
export function validateInstallDir(request: ValidateInstallDirReqVO): Promise<ValidateInstallDirRespVO> {
	return installerDataSource.validateInstallDir(request);
}

/**
 * 打开目录选择对话框，用户取消时返回空字符串
 */
export function browseInstallDir(): Promise<string> {
	return installerDataSource.browseInstallDir();
}

/**
 * 开始安装，进度与结果经订阅函数推送
 * @param request 安装目录与桌面快捷方式选项
 */
export function startInstall(request: InstallReqVO): Promise<void> {
	return installerDataSource.install(request);
}

/**
 * 订阅安装进度事件
 * @param handler 进度处理函数
 */
export function subscribeInstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe {
	return installerDataSource.onInstallProgress(handler);
}

/**
 * 订阅安装结束事件
 * @param handler 结束处理函数
 */
export function subscribeInstallFinished(handler: InstallerEventHandler<InstallFinishedRespVO>): InstallerUnsubscribe {
	return installerDataSource.onInstallFinished(handler);
}

/**
 * 以普通权限启动已安装的 DeskLink 桌面应用
 */
export function launchDesktop(): Promise<void> {
	return installerDataSource.launchDesktop();
}

/**
 * 读取卸载信息：安装目录与是否有正在进行的远程会话
 */
export function getUninstallInfo(): Promise<UninstallInfoRespVO> {
	return installerDataSource.getUninstallInfo();
}

/**
 * 开始卸载，进度与结果经订阅函数推送
 * @param request 是否保留用户数据
 */
export function startUninstall(request: UninstallReqVO): Promise<void> {
	return installerDataSource.uninstall(request);
}

/**
 * 订阅卸载进度事件
 * @param handler 进度处理函数
 */
export function subscribeUninstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe {
	return installerDataSource.onUninstallProgress(handler);
}

/**
 * 订阅卸载结束事件
 * @param handler 结束处理函数
 */
export function subscribeUninstallFinished(handler: InstallerEventHandler<UninstallFinishedRespVO>): InstallerUnsubscribe {
	return installerDataSource.onUninstallFinished(handler);
}

/**
 * 退出安装器窗口
 */
export function quitInstaller(): Promise<void> {
	return installerDataSource.quit();
}

/**
 * 把连接码状态同步到界面状态与本机信息
 * @param info 数据源返回的连接码状态
 */
function applyConnectCodeInfo(info: ConnectCodeInfo): void {
	prototypeState.connectCode = info.temporaryCode;
	prototypeState.hasFixedPassword = info.hasFixedPassword;
	prototypeState.isConfirmRequired = info.isConfirmRequired;
	prototypeState.isConnectCodeSuspended = info.isSuspended;
	deskData.localMachine.lanIp = info.lanIps[0] ?? "";
	deskData.localMachine.certificateFingerprint = info.certificateFingerprint;
	deskStatus.isLanConnectAllowed = info.isLanConnectAllowed ?? true;
}

/**
 * 重新读取连接码状态
 */
export async function loadConnectCodeInfo(): Promise<void> {
	applyConnectCodeInfo(await connectCodeDataSource.getConnectCodeInfo());
}

/**
 * 手动刷新临时连接码
 */
export async function refreshConnectCode(): Promise<void> {
	prototypeState.connectCode = await connectCodeDataSource.refreshConnectCode();
}

/**
 * 设置或修改固定密码，失败时抛出带原因的错误
 * @param password 新密码
 */
export async function saveFixedPassword(password: string): Promise<void> {
	await connectCodeDataSource.setFixedPassword(password);
	prototypeState.hasFixedPassword = true;
}

/**
 * 清除固定密码
 */
export async function clearFixedPassword(): Promise<void> {
	await connectCodeDataSource.clearFixedPassword();
	prototypeState.hasFixedPassword = false;
}

/**
 * 设置临时码连接是否需要本机确认
 * @param isRequired 是否需要确认
 */
export async function saveConfirmRequired(isRequired: boolean): Promise<void> {
	await connectCodeDataSource.setConfirmRequired(isRequired);
	prototypeState.isConfirmRequired = isRequired;
}

/**
 * 手动恢复被暂停的连接码连接，并读取最新的临时码
 */
export async function resumeConnectCode(): Promise<void> {
	await connectCodeDataSource.resumeConnectCode();
	await loadConnectCodeInfo();
}

/**
 * 响应当前的本机确认请求并关闭弹窗
 * @param isAllowed 是否允许
 */
export async function respondConnectRequest(isAllowed: boolean): Promise<void> {
	const request = connectRequestState.pending;

	if (!request) {
		return;
	}

	connectRequestState.pending = null;
	await connectCodeDataSource.respondConnectRequest(request.requestId, isAllowed);
}

/**
 * 设置是否允许局域网连接码连接，失败时回滚开关并抛出带原因的错误
 * @param isAllowed 是否允许
 */
export async function saveLanConnectAllowed(isAllowed: boolean): Promise<void> {
	const previousValue = deskStatus.isLanConnectAllowed;

	deskStatus.isLanConnectAllowed = isAllowed;

	try {
		await connectionRecordDataSource.setLanConnectAllowed(isAllowed);
	} catch (error) {
		deskStatus.isLanConnectAllowed = previousValue;

		throw error;
	}
}

/**
 * 按方向与结果读取连接记录，较早发出的请求晚返回时丢弃，失败时保留原列表并记录原因
 * @param filter 方向与结果筛选条件
 */
export async function loadConnectionRecords(filter: ConnectionRecordFilterReqVO): Promise<void> {
	recordsRequestSerial += 1;

	const requestSerial = recordsRequestSerial;

	recordsState.isLoading = true;

	try {
		const records = await connectionRecordDataSource.listConnectionRecords(filter);

		if (requestSerial !== recordsRequestSerial) {
			return;
		}

		recordsState.records = records;
		recordsState.errorMessage = "";
	} catch (error) {
		if (requestSerial !== recordsRequestSerial) {
			return;
		}

		recordsState.errorMessage = getErrorMessage(error);
	} finally {
		if (requestSerial === recordsRequestSerial) {
			recordsState.isLoading = false;
		}
	}
}

/**
 * 读取本机控制过且成功的连接记录，供连接码页的最近连接使用，失败时清空列表
 */
export async function loadRecentConnectionRecords(): Promise<void> {
	try {
		recordsState.recentRecords = await connectionRecordDataSource.listConnectionRecords({
			direction: "control",
			result: "success",
		});
	} catch {
		recordsState.recentRecords = [];
	}
}

/**
 * 清空全部连接记录，成功后清空界面列表，失败时抛出带原因的错误
 */
export async function clearConnectionRecords(): Promise<void> {
	await connectionRecordDataSource.clearConnectionRecords();
	recordsRequestSerial += 1;
	recordsState.records = [];
	recordsState.recentRecords = [];
	recordsState.errorMessage = "";
	recordsState.isLoading = false;
}

/**
 * 等待指定毫秒数，signal 取消时提前结束
 * @param delayMs 等待毫秒数
 * @param signal 取消等待的信号
 */
function waitDelay(delayMs: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve) => {
		const timer = setTimeout(resolve, delayMs);

		signal.addEventListener(
			"abort",
			() => {
				clearTimeout(timer);
				resolve();
			},
			{ once: true },
		);
	});
}

/**
 * 处理一条本机确认请求事件，请求结束或状态变化后同步刷新连接码状态
 * @param event 订阅收到的事件
 */
function applyConnectRequestEvent(event: ConnectRequestEvent): void {
	if (event.isStateChanged) {
		loadConnectCodeInfo().catch(() => undefined);

		return;
	}

	if (!event.isResolved) {
		connectRequestState.pending = event;

		return;
	}

	if (connectRequestState.pending?.requestId === event.requestId) {
		connectRequestState.pending = null;
	}

	loadConnectCodeInfo().catch(() => undefined);
}

/**
 * 订阅本机确认请求，订阅失败或连接断开后按退避间隔自动重连，signal 取消后停止
 * @param signal 停止订阅的信号
 */
async function runConnectRequestWatch(signal: AbortSignal): Promise<void> {
	let retryDelayMs = WATCH_RETRY_MIN_MS;

	while (!signal.aborted) {
		try {
			await connectCodeDataSource.watchConnectRequests(applyConnectRequestEvent, signal);
			retryDelayMs = WATCH_RETRY_MIN_MS;
		} catch {
			retryDelayMs = Math.min(retryDelayMs * 2, WATCH_RETRY_MAX_MS);
		}

		if (signal.aborted) {
			return;
		}

		// 断开期间可能错过请求结束事件，清除旧弹窗并重新读取状态，重连后服务会重新推送等待中的请求
		connectRequestState.pending = null;
		loadConnectCodeInfo().catch(() => undefined);

		await waitDelay(retryDelayMs, signal);
	}
}

/**
 * 订阅本机确认请求与连接码状态变化，断线后自动重连，返回停止订阅的函数
 */
export function startWatchConnectRequests(): () => void {
	const controller = new AbortController();

	runConnectRequestWatch(controller.signal).catch(() => undefined);

	return () => controller.abort();
}
