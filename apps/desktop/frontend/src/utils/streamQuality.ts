/**
 * 按被控端显示器、编码器和本机屏幕、解码器的交集计算可选画质与默认码率
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { BALANCED_SAME_RESOLUTION_RATIO, BITRATE_MAX_MBPS, BITRATE_MIN_MBPS, BITRATE_RESOLUTION_POINTS, FRAME_RATE_VALUES, PRESET_MAX_FPS, RESOLUTION_LABEL_MAP, RESOLUTION_OPTIONS, VIDEO_CODEC_VALUES } from "@/constants";

import type { CodecChoice, ControllerCapability, DeskDevice, DisplayCapability, QualityChoice, QualityOptions, QualityPresetChoice, ResolutionKey } from "@/types";

const FPS_FACTOR_BASE = 30;

const HIGH_FPS_THRESHOLD = 60;

/**
 * 后台未提供显示器信息时使用的默认显示器，与默认编码器能力一致
 */
export const DEFAULT_DISPLAY: DisplayCapability = {
	id: "m1",
	label: "主屏",
	nativeResolution: "1080p",
	maxRefreshHz: 60,
	hasHdr: false,
	isPrimary: true,
};

/**
 * 分辨率在阶梯中的位置，720p 为 0
 * @param resolution 分辨率
 */
function resolutionIndex(resolution: ResolutionKey): number {
	for (const [index, option] of RESOLUTION_OPTIONS.entries()) {
		if (option.value === resolution) {
			return index;
		}
	}

	return 0;
}

/**
 * 按阶梯位置取分辨率，越界时取边界值
 * @param index 阶梯位置
 */
function resolutionAt(index: number): ResolutionKey {
	const safeIndex = Math.min(RESOLUTION_OPTIONS.length - 1, Math.max(0, index));

	return RESOLUTION_OPTIONS[safeIndex].value;
}

/**
 * 读取分辨率的像素数
 * @param resolution 分辨率
 */
function resolutionPixels(resolution: ResolutionKey): number {
	return RESOLUTION_OPTIONS[resolutionIndex(resolution)].pixels;
}

/**
 * 按像素数在基准点之间线性插值得到分辨率系数
 * @param pixels 像素数
 */
function resolutionFactor(pixels: number): number {
	const points = BITRATE_RESOLUTION_POINTS;

	if (pixels <= points[0].pixels) {
		return points[0].mbps;
	}

	for (let index = 1; index < points.length; index++) {
		const lower = points[index - 1];
		const upper = points[index];

		if (pixels <= upper.pixels) {
			const ratio = (pixels - lower.pixels) / (upper.pixels - lower.pixels);

			return lower.mbps + ratio * (upper.mbps - lower.mbps);
		}
	}

	return points[points.length - 1].mbps;
}

/**
 * 帧率系数：60 帧以内为 fps/30，超过 60 帧为 sqrt(fps/60)*60/30
 * @param frameRate 帧率
 */
function frameRateFactor(frameRate: number): number {
	if (frameRate <= HIGH_FPS_THRESHOLD) {
		return frameRate / FPS_FACTOR_BASE;
	}

	return Math.sqrt(frameRate / HIGH_FPS_THRESHOLD) * HIGH_FPS_THRESHOLD / FPS_FACTOR_BASE;
}

/**
 * 限制码率范围并按 0.5 Mbps 取整
 * @param mbps 原始码率
 */
function clampBitrate(mbps: number): number {
	const clamped = Math.min(BITRATE_MAX_MBPS, Math.max(BITRATE_MIN_MBPS, mbps));

	return Math.round(clamped * 2) / 2;
}

/**
 * 默认码率，与 moonlight-qt 的算法一致，例如 1080p60 为 20、4K60 为 80、4K120 约 113
 * @param resolution 分辨率
 * @param frameRate 帧率
 */
export function suggestBitrate(resolution: ResolutionKey, frameRate: number): number {
	return clampBitrate(resolutionFactor(resolutionPixels(resolution)) * frameRateFactor(frameRate));
}

/**
 * 格式化为"4K 60"这样的简短画质描述
 * @param resolution 分辨率
 * @param frameRate 帧率
 */
export function formatQuality(resolution: ResolutionKey, frameRate: number): string {
	return `${RESOLUTION_LABEL_MAP[resolution]} ${frameRate}`;
}

/**
 * 计算某个显示器在双方能力交集下的全部画质选项与三档预设
 * @param device 被控设备
 * @param display 正在串流的显示器
 * @param controller 本机屏幕与解码器
 * @param isPrivacyOn 是否开启防窥，Windows 防窥使用与本机同分辨率的虚拟显示器
 */
export function computeQualityOptions(device: DeskDevice, display: DisplayCapability, controller: ControllerCapability, isPrivacyOn: boolean): QualityOptions {
	const encoder = device.encoder;
	const isVirtualDisplay = isPrivacyOn && device.os === "windows";
	const sourceResolution = isVirtualDisplay ? controller.nativeResolution : display.nativeResolution;
	const sourceRefreshHz = isVirtualDisplay ? controller.refreshHz : display.maxRefreshHz;
	const maxResolution = resolutionAt(Math.min(resolutionIndex(sourceResolution), resolutionIndex(encoder.maxResolution)));
	const maxFrameRate = Math.min(sourceRefreshHz, encoder.maxFps, controller.refreshHz);
	const resolutions: QualityChoice<ResolutionKey>[] = [];
	const frameRates: QualityChoice<number>[] = [];
	const codecs: QualityChoice<CodecChoice>[] = [
		{
			label: "自动",
			value: "auto",
			isDisabled: false,
			reason: "",
		},
	];

	for (const option of RESOLUTION_OPTIONS) {
		let reason = "";
		const index = resolutionIndex(option.value);

		if (index > resolutionIndex(sourceResolution)) {
			reason = isVirtualDisplay ? `虚拟显示器与本机屏幕一致，最高 ${RESOLUTION_LABEL_MAP[sourceResolution]}` : `目标显示器最高 ${RESOLUTION_LABEL_MAP[sourceResolution]}`;
		} else if (index > resolutionIndex(encoder.maxResolution)) {
			reason = `对方编码器最高 ${RESOLUTION_LABEL_MAP[encoder.maxResolution]}`;
		}

		resolutions.push({
			label: option.label,
			value: option.value,
			isDisabled: reason !== "",
			reason,
		});
	}

	for (const frameRate of FRAME_RATE_VALUES) {
		let reason = "";

		if (frameRate > sourceRefreshHz) {
			reason = `目标显示器最高 ${sourceRefreshHz} Hz`;
		} else if (frameRate > encoder.maxFps) {
			reason = `对方编码器最高 ${encoder.maxFps} 帧`;
		} else if (frameRate > controller.refreshHz) {
			reason = `本机屏幕不支持 ${frameRate} Hz`;
		}

		frameRates.push({
			label: `${frameRate} 帧`,
			value: frameRate,
			isDisabled: reason !== "",
			reason,
		});
	}

	for (const codec of VIDEO_CODEC_VALUES) {
		let reason = "";

		if (!encoder.codecs.includes(codec)) {
			reason = `对方不支持 ${codec} 编码`;
		} else if (!controller.decoderCodecs.includes(codec)) {
			reason = `本机不支持 ${codec} 解码`;
		}

		codecs.push({
			label: codec,
			value: codec,
			isDisabled: reason !== "",
			reason,
		});
	}

	let hdrReason = "";

	if (!display.hasHdr || isVirtualDisplay) {
		hdrReason = "目标显示器未开启 HDR";
	} else if (!encoder.supportsTenBit) {
		hdrReason = "对方编码器不支持 10-bit";
	} else if (!controller.hasHdrDisplay) {
		hdrReason = "本机屏幕不支持 HDR";
	}

	const presetFps = Math.min(PRESET_MAX_FPS, maxFrameRate);
	const hdIndex = resolutionIndex(maxResolution);
	const balancedIndex = Math.min(hdIndex, Math.max(hdIndex - 1, resolutionIndex("1080p")));
	const smoothIndex = Math.max(0, Math.min(balancedIndex - 1, resolutionIndex("1080p")));
	const hdResolution = resolutionAt(hdIndex);
	const balancedResolution = resolutionAt(balancedIndex);
	const smoothResolution = resolutionAt(smoothIndex);
	const balancedRatio = balancedIndex === hdIndex ? BALANCED_SAME_RESOLUTION_RATIO : 1;
	const presets: QualityPresetChoice[] = [
		{
			value: "smooth",
			label: `流畅 · ${formatQuality(smoothResolution, presetFps)}`,
			resolution: smoothResolution,
			frameRate: presetFps,
			bitrateMbps: suggestBitrate(smoothResolution, presetFps),
		},

		{
			value: "balanced",
			label: `均衡 · ${formatQuality(balancedResolution, presetFps)}`,
			resolution: balancedResolution,
			frameRate: presetFps,
			bitrateMbps: clampBitrate(suggestBitrate(balancedResolution, presetFps) * balancedRatio),
		},

		{
			value: "hd",
			label: `高清 · ${formatQuality(hdResolution, maxFrameRate)}`,
			resolution: hdResolution,
			frameRate: maxFrameRate,
			bitrateMbps: suggestBitrate(hdResolution, maxFrameRate),
		},
	];

	return {
		resolutions,
		frameRates,
		codecs,
		presets,
		maxFrameRate,
		hdrReason,
		isVirtualDisplay,
	};
}

/**
 * 生成被控端能力摘要，按显示器分别列出，例如"4K 60 HDR / 2K 120 · HEVC/AV1"
 * @param device 被控设备
 */
export function summarizeHost(device: DeskDevice): string {
	const displayParts: string[] = [];

	for (const display of device.displays) {
		let resolution = display.nativeResolution;

		if (resolutionIndex(device.encoder.maxResolution) < resolutionIndex(resolution)) {
			resolution = device.encoder.maxResolution;
		}

		const frameRate = Math.min(display.maxRefreshHz, device.encoder.maxFps);
		const isHdr = display.hasHdr && device.encoder.supportsTenBit;
		displayParts.push(`${formatQuality(resolution, frameRate)}${isHdr ? " HDR" : ""}`);
	}

	const parts = [displayParts.join(" / ")];
	const modernCodecs: string[] = [];

	for (const codec of device.encoder.codecs) {
		if (codec !== "H.264") {
			modernCodecs.push(codec);
		}
	}

	if (modernCodecs.length > 0) {
		parts.push(modernCodecs.join("/"));
	}

	return parts.join(" · ");
}

/**
 * 按编号查找设备的显示器，找不到时返回第一块显示器，设备没有显示器信息时返回默认显示器
 * @param device 被控设备
 * @param monitorId 显示器编号
 */
export function findDisplay(device: DeskDevice, monitorId: string): DisplayCapability {
	if (device.displays.length === 0) {
		return DEFAULT_DISPLAY;
	}

	for (const display of device.displays) {
		if (display.id === monitorId) {
			return display;
		}
	}

	return device.displays[0];
}
