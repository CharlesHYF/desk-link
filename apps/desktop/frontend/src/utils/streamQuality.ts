/**
 * 把画质服务返回的分辨率、显示器与选择格式化为界面文案
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import type { DisplayCapability, OptionItem, QualityHostDisplayRespVO, QualitySelectionRespVO } from "@/types";

/**
 * 被控端没有返回显示器列表时界面使用的默认显示器，只用于展示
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
 * 格式化为"3840×2160"这样的分辨率文案
 * @param width 宽度
 * @param height 高度
 */
export function formatResolution(width: number, height: number): string {
	return `${width}×${height}`;
}

/**
 * 格式化显示器的详情文案，例如"3840×2160 · 144 Hz · HDR"
 * @param display 被控端显示器
 */
export function formatDisplayDetail(display: QualityHostDisplayRespVO): string {
	const hdrText = display.isHdrEnabled ? " · HDR" : "";

	return `${formatResolution(display.width, display.height)} · ${display.maxRefreshHz} Hz${hdrText}`;
}

/**
 * 格式化显示器的名称，主屏追加"（主屏）"
 * @param display 被控端显示器
 */
export function formatDisplayName(display: QualityHostDisplayRespVO): string {
	return display.isPrimary ? `${display.name}（主屏）` : display.name;
}

/**
 * 格式化当前画质选择，例如"2560×1440 · 60 fps · 自动编码"
 * @param selection 生效的画质选择
 */
export function formatSelectionSummary(selection: QualitySelectionRespVO): string {
	const codecText = selection.codec === "auto" ? "自动编码" : selection.codec;
	const hdrText = selection.isHdr ? " · HDR" : "";

	return `${formatResolution(selection.width, selection.height)} · ${selection.fps} fps · ${codecText}${hdrText}`;
}

/**
 * 把被控端显示器列表转换为单选项，描述为原生分辨率、最高刷新率与 HDR，没有分辨率的虚拟显示器不写描述
 * @param displays 被控端显示器列表
 */
export function buildDisplayOptions(displays: QualityHostDisplayRespVO[]): OptionItem[] {
	const options: OptionItem[] = [];

	for (const display of displays) {
		options.push({
			label: formatDisplayName(display),
			desc: display.width > 0 ? formatDisplayDetail(display) : "",
			value: display.id,
		});
	}

	return options;
}
