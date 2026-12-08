/**
 * DeskLink 设备、连接、串流与原型状态的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-08
 */

export type ViewState = "empty" | "loading" | "success" | "error";

export type DeviceOs = "windows" | "macos" | "unknown";

export type LinkMode = "direct" | "relay";

export type QualityPreset = "smooth" | "balanced" | "hd" | "custom";

export type ConnectStage = "network" | "identity" | "pairing" | "streaming";

export type ResolutionKey = "720p" | "1080p" | "1440p" | "2160p";

export type VideoCodec = "H.264" | "HEVC" | "AV1";

export type CodecChoice = VideoCodec | "auto";

export interface DisplayCapability {
	id: string;
	label: string;
	nativeResolution: ResolutionKey;
	maxRefreshHz: number;
	hasHdr: boolean;
	isPrimary: boolean;
}

export interface EncoderCapability {
	name: string;
	codecs: VideoCodec[];
	maxResolution: ResolutionKey;
	maxFps: number;
	supportsTenBit: boolean;
}

export interface ControllerCapability {
	displayText: string;
	nativeResolution: ResolutionKey;
	refreshHz: number;
	hasHdrDisplay: boolean;
	decoderCodecs: VideoCodec[];
}

export interface QualityChoice<T> {
	label: string;
	value: T;
	isDisabled: boolean;
	reason: string;
}

export interface QualityPresetChoice {
	value: QualityPreset;
	label: string;
	resolution: ResolutionKey;
	frameRate: number;
	bitrateMbps: number;
}

export interface QualityOptions {
	resolutions: QualityChoice<ResolutionKey>[];
	frameRates: QualityChoice<number>[];
	codecs: QualityChoice<CodecChoice>[];
	presets: QualityPresetChoice[];
	maxFrameRate: number;
	hdrReason: string;
	isVirtualDisplay: boolean;
}

export interface DeskDevice {
	id: string;
	name: string;
	os: DeviceOs;
	osVersion: string;
	isOnline: boolean;
	linkMode: LinkMode;
	latencyMs: number;
	lastSeen: string;
	tailnetIp: string;
	canWake: boolean;
	wakeRelayName: string;
	kindText: string;
	displays: DisplayCapability[];
	encoder: EncoderCapability;
	dnsName: string;
	regionName: string;
	isLinkKnown: boolean;
}

export interface LocalMachine {
	name: string;
	os: DeviceOs;
	lanIp: string;
	tailnetIp: string;
	connectCode: string;
	hasFixedPassword: boolean;
}

export interface DeskAccount {
	email: string;
	tailnetName: string;
}

export interface ConnectionRecord {
	id: string;
	peerName: string;
	peerIp: string;
	startedAt: string;
	durationText: string;
	isSuccess: boolean;
	method: string;
}

export type TransferStatus = "queued" | "running" | "done" | "failed" | "cancelled";

export type TransferBatchStatus = "running" | "done" | "cancelled" | "failed" | "rejected";

export interface TransferItem {
	transferId: string;
	fileId: string;
	name: string;
	relativePath: string;
	sizeBytes: number;
	sentBytes: number;
	percent: number;
	bytesPerSecond: number;
	remainingSeconds: number;
	status: TransferStatus;
	message: string;
}

export interface TransferBatch {
	transferId: string;
	deviceId: string;
	status: TransferBatchStatus;
	message: string;
	fileCount: number;
	failedCount: number;
}

export interface ComponentVersion {
	name: string;
	current: string;
	latest: string;
}

export interface InstallTask {
	id: string;
	title: string;
	detail: string;
}

export interface DeskSnapshot {
	account: DeskAccount;
	localMachine: LocalMachine;
	devices: DeskDevice[];
	connectionRecords: ConnectionRecord[];
	transfers: TransferItem[];
	controller: ControllerCapability;
	componentVersions: ComponentVersion[];
	releaseNotes: string[];
	installTasks: InstallTask[];
	uninstallTasks: InstallTask[];
}

/**
 * 真实服务能提供的快照字段，其余字段由入口补充模拟数据
 */
export interface DeskRealSnapshot {
	account: DeskAccount;
	localMachine: Pick<LocalMachine, "name" | "os" | "tailnetIp">;
	devices: DeskDevice[];
}

export type InstallStepState = "running" | "done" | "failed" | "skipped" | "rolled-back";

export interface InstallComponentRespVO {
	id: string;
	name: string;
	version: string;
	license: string;
}

export interface InstallInfoRespVO {
	productVersion: string;
	defaultInstallDir: string;
	isUpgrade: boolean;
	previousVersion: string;
	requiredBytes: number;
	components: InstallComponentRespVO[];
}

export interface ValidateInstallDirReqVO {
	path: string;
}

export interface ValidateInstallDirRespVO {
	normalizedPath: string;
	freeBytes: number;
	isEnough: boolean;
	errorMessage: string;
}

export interface InstallReqVO {
	installDir: string;
	createDesktopShortcut: boolean;
}

export interface InstallProgressRespVO {
	stepId: string;
	title: string;
	state: InstallStepState;
	percent: number;
	message: string;
}

export interface InstallFinishedRespVO {
	isSuccess: boolean;
	reason: string;
	failedStepId: string;
	logPath: string;
}

export interface UninstallInfoRespVO {
	hasActiveSession: boolean;
	installDir: string;
}

export interface UninstallReqVO {
	keepData: boolean;
}

export interface UninstallLeftoverRespVO {
	item: string;
	reason: string;
	manualAction: string;
}

export interface UninstallFinishedRespVO {
	isSuccess: boolean;
	reason: string;
	leftovers: UninstallLeftoverRespVO[];
	keptDataDirs: string[];
	rebootRequired: boolean;
	logPath: string;
}

export type NodeState = "starting" | "needs-login" | "needs-machine-auth" | "running" | "stopped" | "unknown";

export type PeerLinkKind = "direct" | "relay" | "peer-relay" | "offline" | "unknown";

export interface LocalStatusRespVO {
	state: NodeState;
	authUrl: string;
	hostname: string;
	dnsName: string;
	tailscaleIps: string[];
	accountLoginName: string;
	tailnetName: string;
	deviceId: string;
	os: DeviceOs;
	isRemoteControlAllowed: boolean;
	hasActiveSession: boolean;
	activeClientName: string;
}

export interface PeerLinkRespVO {
	deviceId: string;
	name: string;
	dnsName: string;
	regionName: string;
	kind: PeerLinkKind;
	latencyMs: number;
}

export interface NodeStateRespVO {
	state: NodeState;
	authUrl: string;
	isLoginFinished: boolean;
	errorMessage: string;
}

export interface ServiceStatusRespVO {
	isAvailable: boolean;
	message: string;
}

export interface ConnectProgressRespVO {
	deviceId: string;
	stage: ConnectStage;
}

export interface ConnectFinishedRespVO {
	deviceId: string;
	deviceName: string;
	isSuccess: boolean;
	stage: ConnectStage;
	reason: string;
	message: string;
}

export interface SessionEndedRespVO {
	deviceId: string;
	errorMessage: string;
}

export type ClipboardDirection = "incoming" | "outgoing";

export type ClipboardContentType = "text" | "image";

export interface ClipboardStateRespVO {
	isEnabled: boolean;
	isSessionActive: boolean;
	isSupported: boolean;
}

export interface ClipboardSyncedRespVO {
	direction: ClipboardDirection;
	contentType: ClipboardContentType;
	sizeBytes: number;
}

export interface ClipboardSkippedRespVO {
	contentType: ClipboardContentType;
	sizeBytes: number;
	message: string;
}

export interface TransferStartedFileRespVO {
	fileId: string;
	name: string;
	relativePath: string;
	sizeBytes: number;
}

export interface TransferStartedRespVO {
	transferId: string;
	deviceId: string;
	files: TransferStartedFileRespVO[];
}

export interface TransferProgressRespVO {
	transferId: string;
	fileId: string;
	sentBytes: number;
	sizeBytes: number;
	bytesPerSecond: number;
	remainingSeconds: number;
	status: Exclude<TransferStatus, "queued">;
	message: string;
}

export interface TransferFinishedRespVO {
	transferId: string;
	status: Exclude<TransferBatchStatus, "running">;
	message: string;
	fileCount: number;
	failedCount: number;
}

export interface DeskClipboardNotice {
	nonce: number;
	message: string;
}

export interface DeskSessionEnded {
	nonce: number;
	deviceId: string;
	message: string;
}

export interface ConnectDeviceReqVO {
	deviceId: string;
	deviceName: string;
}

export interface SetRemoteControlReqVO {
	isAllowed: boolean;
}

export type InstallerEventHandler<TPayload> = (payload: TPayload) => void;

export type InstallerUnsubscribe = () => void;

/**
 * 安装器与卸载器的数据来源，Wails 环境调用后台服务，浏览器开发模式使用模拟实现
 */
export interface InstallerDataSource {
	getInstallInfo(): Promise<InstallInfoRespVO>;
	getLicenseText(componentId: string): Promise<string>;
	validateInstallDir(request: ValidateInstallDirReqVO): Promise<ValidateInstallDirRespVO>;
	browseInstallDir(): Promise<string>;
	install(request: InstallReqVO): Promise<void>;
	onInstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe;
	onInstallFinished(handler: InstallerEventHandler<InstallFinishedRespVO>): InstallerUnsubscribe;
	launchDesktop(): Promise<void>;
	getUninstallInfo(): Promise<UninstallInfoRespVO>;
	uninstall(request: UninstallReqVO): Promise<void>;
	onUninstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe;
	onUninstallFinished(handler: InstallerEventHandler<UninstallFinishedRespVO>): InstallerUnsubscribe;
	quit(): Promise<void>;
}

/**
 * 界面数据来源，Wails 环境调用 DeskService，浏览器开发模式使用模拟实现
 */
export interface DeskDataSource {
	loadSnapshot(): Promise<DeskSnapshot>;
	getLocalStatus(): Promise<LocalStatusRespVO>;
	listPeerLinks(): Promise<PeerLinkRespVO[]>;
	startLogin(): Promise<void>;
	openLoginPage(): Promise<void>;
	logout(): Promise<void>;
	setRemoteControlAllowed(request: SetRemoteControlReqVO): Promise<void>;
	connectDevice(request: ConnectDeviceReqVO): Promise<void>;
	cancelConnect(): Promise<void>;
	endConnection(): Promise<void>;
	endActiveSession(): Promise<void>;
	getClipboardState(): Promise<ClipboardStateRespVO>;
	setClipboardSyncEnabled(isEnabled: boolean): Promise<void>;
	pickFilesToSend(isDirectory: boolean): Promise<string[]>;
	sendFiles(deviceId: string, paths: string[]): Promise<string>;
	cancelTransfer(transferId: string): Promise<void>;
	getReceiveDirectory(): Promise<string>;
	pickReceiveDirectory(): Promise<string>;
	onNodeState(handler: InstallerEventHandler<NodeStateRespVO>): InstallerUnsubscribe;
	onServiceStatus(handler: InstallerEventHandler<ServiceStatusRespVO>): InstallerUnsubscribe;
	onConnectProgress(handler: InstallerEventHandler<ConnectProgressRespVO>): InstallerUnsubscribe;
	onConnectFinished(handler: InstallerEventHandler<ConnectFinishedRespVO>): InstallerUnsubscribe;
	onSessionEnded(handler: InstallerEventHandler<SessionEndedRespVO>): InstallerUnsubscribe;
	onClipboardState(handler: InstallerEventHandler<ClipboardStateRespVO>): InstallerUnsubscribe;
	onClipboardSynced(handler: InstallerEventHandler<ClipboardSyncedRespVO>): InstallerUnsubscribe;
	onClipboardSkipped(handler: InstallerEventHandler<ClipboardSkippedRespVO>): InstallerUnsubscribe;
	onTransferStarted(handler: InstallerEventHandler<TransferStartedRespVO>): InstallerUnsubscribe;
	onTransferProgress(handler: InstallerEventHandler<TransferProgressRespVO>): InstallerUnsubscribe;
	onTransferFinished(handler: InstallerEventHandler<TransferFinishedRespVO>): InstallerUnsubscribe;
}
