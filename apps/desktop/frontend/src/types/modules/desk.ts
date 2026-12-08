/**
 * DeskLink 设备、连接、串流与原型状态的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-09
 */

export type ViewState = "empty" | "loading" | "success" | "error";

export type DeviceOs = "windows" | "macos" | "unknown";

export type LinkMode = "direct" | "relay";

export type QualityPreset = "smooth" | "balanced" | "hd" | "custom";

export type ConnectStage = "network" | "identity" | "pairing" | "streaming";

export type ResolutionKey = "720p" | "1080p" | "1440p" | "2160p";

export type VideoCodec = "H.264" | "HEVC" | "AV1";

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
	certificateFingerprint: string;
}

export interface DeskAccount {
	email: string;
	tailnetName: string;
}

export type ConnectionDirection = "control" | "controlled";

export type ConnectionMethod = "same-account" | "temporary-code" | "fixed-password" | "unknown";

export type ConnectionLinkKind = "direct" | "relay" | "lan" | "unknown";

export type ConnectionResult = "success" | "wrong-password" | "rejected" | "timeout" | "peer-unavailable" | "locked";

export type ConnectionEndReason = "controller-ended" | "host-local-ended" | "network-lost" | "remote-control-disabled" | "none";

export interface ConnectionRecordRespVO {
	recordId: string;
	startedAt: number;
	direction: ConnectionDirection;
	peerName: string;
	method: ConnectionMethod;
	linkKind: ConnectionLinkKind;
	regionName: string;
	durationMs: number;
	isInProgress: boolean;
	result: ConnectionResult;
	endReason: ConnectionEndReason;
}

export interface ConnectionRecordFilterReqVO {
	direction: ConnectionDirection | "all";
	result: ConnectionResult | "all";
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

/**
 * 串流中的实时统计，没有真实来源时为 null，界面显示暂无数据
 */
export interface StreamStats {
	latencyMs: number;
	bitrateMbps: number;
	bitrateHistory: number[];
}

export interface DeskSnapshot {
	account: DeskAccount;
	localMachine: LocalMachine;
	devices: DeskDevice[];
	transfers: TransferItem[];
	controller: ControllerCapability;
	componentVersions: ComponentVersion[];
	releaseNotes: string[];
	installTasks: InstallTask[];
	uninstallTasks: InstallTask[];
	streamStats?: StreamStats | null;
}

/**
 * 真实服务能提供的快照字段，其余字段在 Wails 环境内取空值或安全默认值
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
	peerCertificateFingerprint: string;
}

export interface ActiveSessionRespVO {
	hasActiveSession: boolean;
	clientName: string;
	sessionId: string;
}

export interface DiagnosticsExportRespVO {
	filePath: string;
	isCancelled: boolean;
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

export type ConnectCodeMethod = "code" | "password";

export interface ConnectByCodeReqVO {
	address: string;
	method: ConnectCodeMethod;
	credential: string;
	peerFingerprint: string;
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
	connectByCode(request: ConnectByCodeReqVO): Promise<void>;
	cancelConnect(): Promise<void>;
	endConnection(): Promise<void>;
	endActiveSession(): Promise<void>;
	exportDiagnostics(): Promise<DiagnosticsExportRespVO>;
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
	onActiveSession(handler: InstallerEventHandler<ActiveSessionRespVO>): InstallerUnsubscribe;
	onClipboardState(handler: InstallerEventHandler<ClipboardStateRespVO>): InstallerUnsubscribe;
	onClipboardSynced(handler: InstallerEventHandler<ClipboardSyncedRespVO>): InstallerUnsubscribe;
	onClipboardSkipped(handler: InstallerEventHandler<ClipboardSkippedRespVO>): InstallerUnsubscribe;
	onTransferStarted(handler: InstallerEventHandler<TransferStartedRespVO>): InstallerUnsubscribe;
	onTransferProgress(handler: InstallerEventHandler<TransferProgressRespVO>): InstallerUnsubscribe;
	onTransferFinished(handler: InstallerEventHandler<TransferFinishedRespVO>): InstallerUnsubscribe;
}

/**
 * 被控端连接码状态，来自本机服务的 GetConnectCodeInfo，isLanConnectAllowed 缺省时按允许局域网连接处理
 */
export interface ConnectCodeInfo {
	temporaryCode: string;
	hasFixedPassword: boolean;
	isConfirmRequired: boolean;
	isSuspended: boolean;
	lanIps: string[];
	certificateFingerprint: string;
	isLanConnectAllowed?: boolean;
}

/**
 * 本机确认请求事件，isResolved 为 true 表示请求已结束，界面应关闭弹窗
 * isStateChanged 为 true 表示临时码或暂停状态已变化，界面应重新读取连接码状态
 */
export interface ConnectRequestEvent {
	requestId: string;
	sourceHost: string;
	expiresAtMs: number;
	isResolved: boolean;
	isStateChanged: boolean;
}

/**
 * 连接码数据来源，Wails 环境经 /api/local 代理访问本机服务，浏览器开发模式使用模拟实现
 */
export interface ConnectCodeDataSource {
	getConnectCodeInfo(): Promise<ConnectCodeInfo>;
	refreshConnectCode(): Promise<string>;
	setFixedPassword(password: string): Promise<void>;
	clearFixedPassword(): Promise<void>;
	setConfirmRequired(isRequired: boolean): Promise<void>;
	resumeConnectCode(): Promise<void>;
	respondConnectRequest(requestId: string, isAllowed: boolean): Promise<void>;
	watchConnectRequests(onEvent: (event: ConnectRequestEvent) => void, signal: AbortSignal): Promise<void>;
}

/**
 * 连接记录与局域网连接开关的数据来源，Wails 环境经 /api/local 代理访问本机服务，浏览器开发模式使用模拟实现
 */
export interface ConnectionRecordDataSource {
	listConnectionRecords(filter: ConnectionRecordFilterReqVO): Promise<ConnectionRecordRespVO[]>;
	clearConnectionRecords(): Promise<void>;
	setLanConnectAllowed(isAllowed: boolean): Promise<void>;
}
