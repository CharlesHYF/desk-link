/**
 * DeskLink 设备、连接、串流与原型状态的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */

export type ViewState = "empty" | "loading" | "success" | "error";

export type DeviceOs = "windows" | "macos";

export type LinkMode = "direct" | "relay";

export type QualityPreset = "smooth" | "balanced" | "hd" | "custom";

export type ConnectStage = "network" | "pairing" | "streaming";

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

export interface TransferItem {
	id: string;
	name: string;
	sizeText: string;
	percent: number;
	direction: "upload" | "download";
	status: "running" | "done" | "failed";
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
	incomingFileNames: string[];
	controller: ControllerCapability;
	componentVersions: ComponentVersion[];
	releaseNotes: string[];
	installTasks: InstallTask[];
	uninstallTasks: InstallTask[];
}

/**
 * 被控端连接码状态，来自本机服务的 GetConnectCodeInfo
 */
export interface ConnectCodeInfo {
	temporaryCode: string;
	hasFixedPassword: boolean;
	isConfirmRequired: boolean;
	isSuspended: boolean;
	lanIps: string[];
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
 * 界面数据来源，连接码相关方法对接本机服务，其余数据当前由模拟数据实现
 */
export interface DeskDataSource {
	loadSnapshot(): Promise<DeskSnapshot>;
	getConnectCodeInfo(): Promise<ConnectCodeInfo>;
	refreshConnectCode(): Promise<string>;
	setFixedPassword(password: string): Promise<void>;
	clearFixedPassword(): Promise<void>;
	setConfirmRequired(isRequired: boolean): Promise<void>;
	resumeConnectCode(): Promise<void>;
	respondConnectRequest(requestId: string, isAllowed: boolean): Promise<void>;
	watchConnectRequests(onEvent: (event: ConnectRequestEvent) => void, signal: AbortSignal): Promise<void>;
}
