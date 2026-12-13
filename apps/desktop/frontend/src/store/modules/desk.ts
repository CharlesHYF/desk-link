/**
 * 界面展示的设备、账号、本机数据、连接状态、剪贴板同步与文件传输，以及登录、设备刷新、连接和传输动作
 * 创建日期：2026-12-04
 * 修改日期：2026-12-12
 */
import { reactive } from "vue";

import { CLIPBOARD_SKIPPED_TEXT, DEVICE_POLL_INTERVAL_MS, LOCAL_STATUS_POLL_INTERVAL_MS } from "@/constants";
import { connectCodeDataSource, connectionRecordDataSource, connectRequestDataSource, deskDataSource, installerDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";
import { buildCodePeerDevice, buildDeskDevice, sortDeskDevices } from "@/utils/deskDevice";
import { formatDeviceCode, normalizeDeviceCode } from "@/utils/deviceCode";
import { calculatePercent } from "@/utils/transfer";

import type {
	ActiveSessionRespVO,
	ClipboardSkippedRespVO,
	ClipboardStateRespVO,
	ClipboardSyncedRespVO,
	ConnectByDeviceCodeReqVO,
	ConnectCodeInfo,
	ConnectFinishedRespVO,
	ConnectionRecordFilterReqVO,
	ConnectionRecordRespVO,
	ConnectProgressRespVO,
	ConnectRequestRespVO,
	ConnectRequestsRespVO,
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
	TransferBatch,
	TransferFinishedRespVO,
	TransferItem,
	TransferProgressRespVO,
	TransferStartedRespVO,
	UninstallFinishedRespVO,
	UninstallInfoRespVO,
	UninstallReqVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
	VerificationMode,
} from "@/types";

interface ConnectRequestReply {
	phase: "submitting" | "awaiting-verification" | "retry-ready" | "closed";
	expiresAtMs: number;
	retryVersion: number;
	isVerifying: boolean;
}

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
	isPrivacyModeEnabled: boolean;
	devicesError: string;
	// isDevicesLoaded 表示设备列表已完成首次读取，之前列表为空不代表账号下没有设备
	isDevicesLoaded: boolean;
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

export const connectRequestState = reactive<{ pending: ConnectRequestRespVO | null }>({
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
	isPrivacyModeEnabled: false,
	devicesError: "",
	isDevicesLoaded: false,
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

export interface DeskClipboardStatus {
	isEnabled: boolean;
	isSessionActive: boolean;
	isSupported: boolean;
	lastNotice: string;
	syncedNonce: number;
	skippedNonce: number;
}

export interface DeskTransferNotice {
	nonce: number;
	transferId: string;
	status: TransferBatch["status"];
	message: string;
	fileCount: number;
	failedCount: number;
}

export const deskClipboard = reactive<DeskClipboardStatus>({
	isEnabled: true,
	isSessionActive: false,
	isSupported: true,
	lastNotice: "",
	syncedNonce: 0,
	skippedNonce: 0,
});

export const deskTransferBatches = reactive<TransferBatch[]>([]);

export const deskTransferNotice = reactive<DeskTransferNotice>({
	nonce: 0,
	transferId: "",
	status: "done",
	message: "",
	fileCount: 0,
	failedCount: 0,
});

const CANCELLED_REASON = "cancelled";

const CONNECT_REQUEST_SUBSCRIBE_RETRY_MS = 500;

const MAX_CONNECT_REQUEST_SUBSCRIBE_RETRIES = 3;

const MAX_TRANSFER_BATCH_HISTORY = 20;

const UNKNOWN_REASON = "unknown";

let eventUnsubscribers: InstallerUnsubscribe[] = [];

let devicePollTimer: ReturnType<typeof setInterval> | null = null;

let localStatusPollTimer: ReturnType<typeof setInterval> | null = null;

let isLocalStatusRefreshing = false;

let lastConnectDeviceId = "";

let recordsRequestSerial = 0;

let loginAttemptSerial = 0;

const connectRequestReplies = new Map<string, ConnectRequestReply>();

let connectRequestRetryVersion = 0;

let scheduleConnectRequestRefresh: (() => void) | undefined;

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
	deskStatus.isPrivacyModeEnabled = status.isPrivacyModeEnabled ?? false;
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
 * 把剪贴板状态写入界面状态，并同步设置页与串流面板共用的同步开关
 * @param payload 后台返回的剪贴板状态
 */
function applyClipboardState(payload: ClipboardStateRespVO): void {
	deskClipboard.isEnabled = payload.isEnabled;
	deskClipboard.isSessionActive = payload.isSessionActive;
	deskClipboard.isSupported = payload.isSupported;
	prototypeState.isClipboardSync = payload.isEnabled;
}

/**
 * 处理剪贴板状态事件
 * @param payload 剪贴板状态事件载荷
 */
function handleClipboardState(payload: ClipboardStateRespVO): void {
	applyClipboardState(payload);
}

/**
 * 处理剪贴板同步完成事件，串流页据此闪烁剪贴板图标
 * @param _payload 剪贴板同步事件载荷
 */
function handleClipboardSynced(_payload: ClipboardSyncedRespVO): void {
	deskClipboard.syncedNonce += 1;
}

/**
 * 处理剪贴板内容超限未同步事件，后台没有给出文案时使用默认提示
 * @param payload 剪贴板跳过事件载荷
 */
function handleClipboardSkipped(payload: ClipboardSkippedRespVO): void {
	deskClipboard.lastNotice = payload.message === "" ? CLIPBOARD_SKIPPED_TEXT : payload.message;
	deskClipboard.skippedNonce += 1;
}

/**
 * 查找一条文件传输行
 * @param transferId 批次编号
 * @param fileId 批内文件编号
 */
function findTransferRow(transferId: string, fileId: string): TransferItem | null {
	for (const row of deskData.transfers) {
		if (row.transferId === transferId && row.fileId === fileId) {
			return row;
		}
	}

	return null;
}

/**
 * 查找一个传输批次
 * @param transferId 批次编号
 */
function findTransferBatch(transferId: string): TransferBatch | null {
	for (const batch of deskTransferBatches) {
		if (batch.transferId === transferId) {
			return batch;
		}
	}

	return null;
}

/**
 * 删除一个批次及其文件行
 * @param transferId 批次编号
 */
function removeTransferBatch(transferId: string): void {
	const keptRows: TransferItem[] = [];

	for (const row of deskData.transfers) {
		if (row.transferId !== transferId) {
			keptRows.push(row);
		}
	}

	deskData.transfers = keptRows;

	for (const [index, batch] of deskTransferBatches.entries()) {
		if (batch.transferId === transferId) {
			deskTransferBatches.splice(index, 1);

			return;
		}
	}
}

/**
 * 批次数超过上限时从最旧的已结束批次开始删除，进行中的批次保留
 */
function trimTransferHistory(): void {
	while (deskTransferBatches.length > MAX_TRANSFER_BATCH_HISTORY) {
		let oldestFinishedId = "";

		for (const batch of deskTransferBatches) {
			if (batch.status !== "running") {
				oldestFinishedId = batch.transferId;
			}
		}

		if (oldestFinishedId === "") {
			return;
		}

		removeTransferBatch(oldestFinishedId);
	}
}

/**
 * 处理批次开始事件：建立批次与排队中的文件行，新批次排在最前
 * @param payload 批次开始事件载荷
 */
function handleTransferStarted(payload: TransferStartedRespVO): void {
	removeTransferBatch(payload.transferId);

	const files = payload.files ?? [];
	const rows: TransferItem[] = [];

	for (const file of files) {
		rows.push({
			transferId: payload.transferId,
			fileId: file.fileId,
			name: file.name,
			relativePath: file.relativePath,
			sizeBytes: file.sizeBytes,
			sentBytes: 0,
			percent: 0,
			bytesPerSecond: 0,
			remainingSeconds: -1,
			status: "queued",
			message: "",
		});
	}

	deskData.transfers = [...rows, ...deskData.transfers];
	deskTransferBatches.unshift({
		transferId: payload.transferId,
		deviceId: payload.deviceId,
		status: "running",
		message: "",
		fileCount: files.length,
		failedCount: 0,
	});
	trimTransferHistory();
}

/**
 * 处理文件进度事件，更新对应文件行的字节、速度、剩余时间与状态，找不到文件行时忽略
 * @param payload 文件进度事件载荷
 */
function handleTransferProgress(payload: TransferProgressRespVO): void {
	const row = findTransferRow(payload.transferId, payload.fileId);

	if (row === null) {
		return;
	}

	row.sizeBytes = payload.sizeBytes;
	row.sentBytes = payload.sentBytes;
	row.percent = payload.status === "done" ? 100 : calculatePercent(payload.sentBytes, payload.sizeBytes);
	row.bytesPerSecond = payload.bytesPerSecond;
	row.remainingSeconds = payload.remainingSeconds;
	row.status = payload.status;
	row.message = payload.message;
}

/**
 * 处理批次结束事件：汇总整批结果，未完成的文件行按整批结果收尾，并记录结束提示
 * @param payload 批次结束事件载荷
 */
function handleTransferFinished(payload: TransferFinishedRespVO): void {
	let batch = findTransferBatch(payload.transferId);

	if (batch === null) {
		deskTransferBatches.unshift({
			transferId: payload.transferId,
			deviceId: "",
			status: "running",
			message: "",
			fileCount: payload.fileCount,
			failedCount: 0,
		});
		batch = deskTransferBatches[0];
	}

	batch.status = payload.status;
	batch.message = payload.message;
	batch.fileCount = payload.fileCount;
	batch.failedCount = payload.failedCount;

	for (const row of deskData.transfers) {
		if (row.transferId !== payload.transferId || (row.status !== "queued" && row.status !== "running")) {
			continue;
		}

		row.status = payload.status === "cancelled" ? "cancelled" : "failed";
		row.bytesPerSecond = 0;
		row.remainingSeconds = 0;

		if (row.message === "") {
			row.message = payload.message;
		}
	}

	deskTransferNotice.transferId = payload.transferId;
	deskTransferNotice.status = payload.status;
	deskTransferNotice.message = payload.message;
	deskTransferNotice.fileCount = payload.fileCount;
	deskTransferNotice.failedCount = payload.failedCount;
	deskTransferNotice.nonce += 1;
	trimTransferHistory();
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

		deskDataSource.onClipboardState(handleClipboardState),

		deskDataSource.onClipboardSynced(handleClipboardSynced),

		deskDataSource.onClipboardSkipped(handleClipboardSkipped),

		deskDataSource.onTransferStarted(handleTransferStarted),

		deskDataSource.onTransferProgress(handleTransferProgress),

		deskDataSource.onTransferFinished(handleTransferFinished),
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
		await refreshClipboardState();
	}
}

/**
 * 读取剪贴板同步状态并写入界面，读取失败时保留当前状态
 */
export async function refreshClipboardState(): Promise<void> {
	try {
		applyClipboardState(await deskDataSource.getClipboardState());
	} catch {
		return;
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
 * 后台服务晚于界面启动时首次读取连接码会失败，读取成功后补读一次连接码状态
 */
export async function refreshLocalStatus(): Promise<void> {
	try {
		applyLocalStatus(await deskDataSource.getLocalStatus());
		deskStatus.isServiceAvailable = true;
		deskStatus.serviceMessage = "";

		if (prototypeState.connectCode === "") {
			await loadConnectCodeInfo().catch(() => undefined);
		}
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

	deskStatus.isDevicesLoaded = true;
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
	loginAttemptSerial += 1;

	const attemptSerial = loginAttemptSerial;

	deskStatus.isLoginPending = true;
	deskStatus.loginError = "";

	try {
		await deskDataSource.startLogin();
	} catch (error) {
		if (attemptSerial !== loginAttemptSerial) {
			return;
		}

		deskStatus.isLoginPending = false;
		deskStatus.loginError = getErrorMessage(error);
	}
}

/**
 * 放弃本次界面登录等待并清除登录错误，不退出账号也不影响后台随后返回的登录结果
 */
export function cancelLoginWait(): void {
	loginAttemptSerial += 1;
	deskStatus.isLoginPending = false;
	deskStatus.loginError = "";
}

/**
 * 重新用浏览器打开登录页，返回结果只更新发出请求的登录轮次
 */
export async function reopenLoginPage(): Promise<void> {
	const attemptSerial = loginAttemptSerial;
	let loginError = "";

	try {
		await deskDataSource.openLoginPage();
	} catch (error) {
		loginError = getErrorMessage(error);
	}

	if (attemptSerial === loginAttemptSerial) {
		deskStatus.loginError = loginError;
	}
}

/**
 * 退出账号，成功后清空设备列表并刷新本机状态
 */
export async function logout(): Promise<void> {
	await deskDataSource.logout();
	deskStatus.isLoginPending = false;
	deskData.devices = [];
	deskStatus.isDevicesLoaded = false;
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
 * 设置被控时本机屏幕是否显示遮罩，失败时回滚开关并抛出错误
 * @param isEnabled 是否开启防窥模式
 */
export async function savePrivacyModeEnabled(isEnabled: boolean): Promise<void> {
	const previousValue = deskStatus.isPrivacyModeEnabled;

	deskStatus.isPrivacyModeEnabled = isEnabled;

	try {
		await deskDataSource.setPrivacyModeEnabled(isEnabled);
	} catch (error) {
		deskStatus.isPrivacyModeEnabled = previousValue;

		throw error;
	}
}

/**
 * 设置剪贴板同步开关，失败时回滚开关并抛出错误
 * @param isEnabled 是否开启同步
 */
export async function setClipboardSyncEnabled(isEnabled: boolean): Promise<void> {
	const previousValue = deskClipboard.isEnabled;

	deskClipboard.isEnabled = isEnabled;
	prototypeState.isClipboardSync = isEnabled;

	try {
		await deskDataSource.setClipboardSyncEnabled(isEnabled);
	} catch (error) {
		deskClipboard.isEnabled = previousValue;
		prototypeState.isClipboardSync = previousValue;

		throw error;
	}
}

/**
 * 弹出系统对话框选择待发送的文件或文件夹，用户取消时返回空数组
 * @param isDirectory 为 true 时选择文件夹
 */
export function pickFilesToSend(isDirectory: boolean): Promise<string[]> {
	return deskDataSource.pickFilesToSend(isDirectory);
}

/**
 * 向设备发送文件，进度与结果经事件写入传输列表，返回批次编号
 * @param deviceId 接收设备 ID
 * @param paths 待发送的文件或文件夹路径
 */
export function sendFiles(deviceId: string, paths: string[]): Promise<string> {
	return deskDataSource.sendFiles(deviceId, paths);
}

/**
 * 取消一整批文件传输
 * @param transferId 批次编号
 */
export function cancelTransfer(transferId: string): Promise<void> {
	return deskDataSource.cancelTransfer(transferId);
}

/**
 * 读取本机文件接收目录，未设置时为空字符串
 */
export function getReceiveDirectory(): Promise<string> {
	return deskDataSource.getReceiveDirectory();
}

/**
 * 弹出系统对话框选择文件接收目录，返回保存后的目录，用户取消时返回当前目录
 */
export function pickReceiveDirectory(): Promise<string> {
	return deskDataSource.pickReceiveDirectory();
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
 * 用设备 ID 与验证码或固定密码连接，进度与结果经事件写入 deskStatus.connect，发起失败时直接标记失败
 * @param request 对方设备 ID、凭据与用户确认继续的新证书指纹
 */
export async function connectByDeviceCode(request: ConnectByDeviceCodeReqVO): Promise<void> {
	const deviceCode = normalizeDeviceCode(request.deviceCode);

	lastConnectDeviceId = "";
	codePeerState.device = buildCodePeerDevice(deviceCode);
	deskStatus.connect.deviceId = deviceCode;
	deskStatus.connect.deviceName = formatDeviceCode(deviceCode);
	deskStatus.connect.stage = "network";
	deskStatus.connect.status = "running";
	deskStatus.connect.reason = "";
	deskStatus.connect.message = "";
	deskStatus.connect.peerCertificateFingerprint = "";

	try {
		await deskDataSource.connectByDeviceCode({
			...request,
			deviceCode,
		});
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
 * 把设备 ID、验证方式与验证码状态同步到界面状态与本机信息
 * @param info 数据源返回的验证码状态
 */
function applyConnectCodeInfo(info: ConnectCodeInfo): void {
	prototypeState.deviceCode = info.deviceCode;
	prototypeState.verificationMode = info.verificationMode;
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
 * 手动刷新临时验证码
 */
export async function refreshConnectCode(): Promise<void> {
	prototypeState.connectCode = await connectCodeDataSource.refreshConnectCode();
}

/**
 * 保存验证方式，没有固定密码时只能使用临时验证码，失败时抛出带原因的错误
 * @param mode 新的验证方式
 */
export async function saveVerificationMode(mode: VerificationMode): Promise<void> {
	await connectCodeDataSource.setVerificationMode(mode);
	prototypeState.verificationMode = mode;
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
	prototypeState.verificationMode = "temporary-code";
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
 * 手动恢复被暂停的验证码连接，并读取最新的临时验证码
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

	const previousReply = connectRequestReplies.get(request.requestId);

	if (request.expiresAtMs <= Date.now() || (previousReply && previousReply.phase !== "retry-ready")) {
		return;
	}

	const reply: ConnectRequestReply = {
		phase: "submitting",
		expiresAtMs: request.expiresAtMs,
		retryVersion: 0,
		isVerifying: false,
	};
	connectRequestReplies.set(request.requestId, reply);

	try {
		if (previousReply) {
			const isPending = await connectCodeDataSource.verifyConnectRequest(request.requestId);

			if (!isPending || request.expiresAtMs <= Date.now()) {
				reply.phase = "closed";

				return;
			}
		}

		await connectCodeDataSource.respondConnectRequest(request.requestId, isAllowed);
		reply.phase = "closed";
	} catch (error) {
		connectRequestRetryVersion += 1;
		reply.phase = "awaiting-verification";
		reply.retryVersion = connectRequestRetryVersion;
		scheduleConnectRequestRefresh?.();

		throw error;
	}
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
 * 订阅桌面确认事件，在监听就绪、答复失败和窗口恢复时读取当前请求
 */
export function startWatchConnectRequests(): () => void {
	let isStopped = false;
	let lastRevision = -1;
	let latestRequest: ConnectRequestRespVO | null = null;
	let hasTriedSubscription = false;
	let isSubscribing = false;
	let subscribeRetryCount = 0;
	let unsubscribe: InstallerUnsubscribe | undefined;
	let expirationTimer: ReturnType<typeof setTimeout> | undefined;
	let refreshTimer: ReturnType<typeof setTimeout> | undefined;
	let subscribeRetryTimer: ReturnType<typeof setTimeout> | undefined;

	function applySnapshot(snapshot: ConnectRequestsRespVO, retryVersion?: number): void {
		if (isStopped) {
			return;
		}

		if (snapshot.isStateChanged) {
			void loadConnectCodeInfo().catch(() => undefined);
		}

		if (snapshot.revision < lastRevision) {
			return;
		}

		lastRevision = snapshot.revision;

		const now = Date.now();

		for (const [requestId, reply] of connectRequestReplies) {
			if (reply.expiresAtMs <= now) {
				connectRequestReplies.delete(requestId);
			}
		}

		const request = snapshot.pending;
		latestRequest = request;

		if (!request || request.expiresAtMs <= now) {
			showPendingRequest(null);

			return;
		}

		const reply = connectRequestReplies.get(request.requestId);

		if (reply && reply.phase !== "retry-ready") {
			showPendingRequest(null);

			if (reply.phase === "awaiting-verification" && retryVersion !== undefined && retryVersion >= reply.retryVersion && !reply.isVerifying) {
				void verifyRetry(request.requestId, reply);
			}

			return;
		}

		showPendingRequest(request);
	}

	function showPendingRequest(request: ConnectRequestRespVO | null): void {
		clearTimeout(expirationTimer);

		const now = Date.now();

		if (!request || request.expiresAtMs <= now) {
			connectRequestState.pending = null;

			return;
		}

		connectRequestState.pending = request;
		expirationTimer = setTimeout(() => {
			connectRequestState.pending = null;
		}, request.expiresAtMs - now);
	}

	async function verifyRetry(requestId: string, reply: ConnectRequestReply): Promise<void> {
		reply.isVerifying = true;

		try {
			const isPending = await connectCodeDataSource.verifyConnectRequest(requestId);

			if (isStopped || connectRequestReplies.get(requestId) !== reply) {
				return;
			}

			if (!isPending) {
				reply.phase = "closed";

				return;
			}

			if (latestRequest?.requestId === requestId && latestRequest.expiresAtMs > Date.now()) {
				reply.phase = "retry-ready";
				showPendingRequest(latestRequest);
			}
		} catch {
			// 核验失败时继续等待，前台读取可再次核验。
		} finally {
			reply.isVerifying = false;
		}
	}

	function refreshSnapshot(): void {
		clearTimeout(refreshTimer);

		const retryVersion = connectRequestRetryVersion;

		void connectRequestDataSource.getConnectRequests().then((snapshot) => {
			applySnapshot(snapshot, retryVersion);
		}).catch(() => undefined);
	}

	function scheduleSnapshotRefresh(): void {
		clearTimeout(refreshTimer);
		refreshTimer = setTimeout(refreshSnapshot, 0);
	}

	function scheduleSubscriptionRetry(): void {
		if (subscribeRetryCount >= MAX_CONNECT_REQUEST_SUBSCRIBE_RETRIES) {
			return;
		}

		const delay = CONNECT_REQUEST_SUBSCRIBE_RETRY_MS * 2 ** subscribeRetryCount;

		subscribeRetryCount += 1;
		subscribeRetryTimer = setTimeout(subscribe, delay);
	}

	async function subscribe(): Promise<void> {
		if (isStopped || isSubscribing || unsubscribe) {
			return;
		}

		const isFirstAttempt = !hasTriedSubscription;

		hasTriedSubscription = true;
		isSubscribing = true;

		let isAttemptActive = true;
		let stopSubscription: InstallerUnsubscribe;

		try {
			stopSubscription = await connectRequestDataSource.subscribeConnectRequests((snapshot) => {
				if (isAttemptActive) {
					applySnapshot(snapshot);
				}
			});
		} catch {
			isAttemptActive = false;

			if (isStopped) {
				return;
			}

			if (isFirstAttempt) {
				refreshSnapshot();
			}

			scheduleSubscriptionRetry();

			return;
		} finally {
			isSubscribing = false;
		}

		if (isStopped) {
			stopSubscription();

			return;
		}

		unsubscribe = stopSubscription;
		refreshSnapshot();
	}

	function refreshFocusedWindow(): void {
		refreshSnapshot();

		if (!unsubscribe && !isSubscribing) {
			clearTimeout(subscribeRetryTimer);
			subscribeRetryCount = 0;
			void subscribe();
		}
	}

	function refreshVisibleWindow(): void {
		if (!document.hidden) {
			refreshFocusedWindow();
		}
	}

	scheduleConnectRequestRefresh = scheduleSnapshotRefresh;
	window.addEventListener("focus", refreshFocusedWindow);
	document.addEventListener("visibilitychange", refreshVisibleWindow);
	void subscribe();

	return () => {
		isStopped = true;
		unsubscribe?.();
		window.removeEventListener("focus", refreshFocusedWindow);
		document.removeEventListener("visibilitychange", refreshVisibleWindow);
		clearTimeout(expirationTimer);
		clearTimeout(refreshTimer);
		clearTimeout(subscribeRetryTimer);

		if (scheduleConnectRequestRefresh === scheduleSnapshotRefresh) {
			scheduleConnectRequestRefresh = undefined;
		}

		connectRequestState.pending = null;
	};
}
