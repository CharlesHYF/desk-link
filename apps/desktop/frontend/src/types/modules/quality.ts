/**
 * 控制端画质 Wails 绑定的请求、响应、事件载荷与画质数据源类型
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import type { InstallerEventHandler, InstallerUnsubscribe, QualityPreset } from "@/types/modules/desk";

export type QualityOs = "windows" | "macos" | "unknown";

export type QualityCodecValue = "auto" | "H.264" | "HEVC" | "AV1";

export type DefaultQualityPreset = "hd" | "balanced" | "smooth";

export interface QualityOptionsReqVO {
	deviceId: string;
	displayId: string;
	isPrivacyMode: boolean;
}

export interface SaveQualitySelectionReqVO {
	deviceId: string;
	displayId: string;
	isPrivacyMode: boolean;
	preset: QualityPreset;
	width: number;
	height: number;
	fps: number;
	bitrateMbps: number;
	codec: QualityCodecValue;
	isHdr: boolean;
}

export interface SwitchDisplayReqVO {
	deviceId: string;
	displayId: string;
}

export interface DeviceReqVO {
	deviceId: string;
}

export interface DefaultPresetReqVO {
	preset: DefaultQualityPreset;
}

export interface QualityHostDisplayRespVO {
	id: string;
	name: string;
	isPrimary: boolean;
	width: number;
	height: number;
	maxRefreshHz: number;
	isHdrEnabled: boolean;
}

export interface QualityHostRespVO {
	deviceName: string;
	os: QualityOs;
	activeDisplayId: string;
	displays: QualityHostDisplayRespVO[];
}

export interface QualityControllerRespVO {
	width: number;
	height: number;
	refreshHz: number;
	isHdrSupported: boolean;
	decoderCodecs: string[];
}

export interface QualityResolutionChoiceRespVO {
	width: number;
	height: number;
	label: string;
	isDisabled: boolean;
	reason: string;
}

export interface QualityFrameRateChoiceRespVO {
	value: number;
	label: string;
	isDisabled: boolean;
	reason: string;
}

export interface QualityCodecChoiceRespVO {
	value: QualityCodecValue;
	label: string;
	isDisabled: boolean;
	reason: string;
}

export interface QualityHdrRespVO {
	isDisabled: boolean;
	reason: string;
}

export interface QualityBitrateRespVO {
	minMbps: number;
	maxMbps: number;
	stepMbps: number;
	recommendedMbps: number;
	isHigh: boolean;
}

export interface QualityPresetRespVO {
	value: DefaultQualityPreset;
	label: string;
	width: number;
	height: number;
	fps: number;
	bitrateMbps: number;
}

export interface QualitySelectionRespVO {
	preset: QualityPreset;
	width: number;
	height: number;
	fps: number;
	bitrateMbps: number;
	codec: QualityCodecValue;
	isHdr: boolean;
}

export interface QualityOptionsRespVO {
	deviceId: string;
	host: QualityHostRespVO;
	controller: QualityControllerRespVO;
	selectedDisplayId: string;
	isVirtualDisplay: boolean;
	isRelay: boolean;
	resolutions: QualityResolutionChoiceRespVO[];
	frameRates: QualityFrameRateChoiceRespVO[];
	codecs: QualityCodecChoiceRespVO[];
	hdr: QualityHdrRespVO;
	bitrate: QualityBitrateRespVO;
	presets: QualityPresetRespVO[];
	selection: QualitySelectionRespVO;
	adjustments: string[];
}

export interface RelayDowngradedRespVO {
	deviceId: string;
	previousPreset: QualityPreset;
	message: string;
}

export interface DirectRestoredRespVO {
	deviceId: string;
	previousPreset: QualityPreset;
}

/**
 * 单台设备的画质界面状态
 */
export interface DeviceQualityState {
	options: QualityOptionsRespVO | null;
	isLoading: boolean;
	errorMessage: string;
	isRelayLocked: boolean;
	relayMessage: string;
	restorePreset: QualityPreset | "";
}

/**
 * 画质数据来源，Wails 环境调用 streaming.Service，浏览器开发模式使用静态模拟值
 */
export interface QualityDataSource {
	getQualityOptions(request: QualityOptionsReqVO): Promise<QualityOptionsRespVO>;
	stopWatchingHostInfo(request: DeviceReqVO): Promise<void>;
	saveQualitySelection(request: SaveQualitySelectionReqVO): Promise<QualityOptionsRespVO>;
	getDefaultPreset(): Promise<DefaultQualityPreset>;
	setDefaultPreset(request: DefaultPresetReqVO): Promise<void>;
	switchDisplay(request: SwitchDisplayReqVO): Promise<QualityOptionsRespVO>;
	restorePreset(request: DeviceReqVO): Promise<void>;
	onQualityOptions(handler: InstallerEventHandler<QualityOptionsRespVO>): InstallerUnsubscribe;
	onRelayDowngraded(handler: InstallerEventHandler<RelayDowngradedRespVO>): InstallerUnsubscribe;
	onDirectRestored(handler: InstallerEventHandler<DirectRestoredRespVO>): InstallerUnsubscribe;
}
