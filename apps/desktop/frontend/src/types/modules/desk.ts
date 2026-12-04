/**
 * DeskLink 设备、连接、串流与原型状态的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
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
 * 界面数据来源，当前由模拟数据实现，接入后台服务后替换为真实接口
 */
export interface DeskDataSource {
	loadSnapshot(): Promise<DeskSnapshot>;
}
