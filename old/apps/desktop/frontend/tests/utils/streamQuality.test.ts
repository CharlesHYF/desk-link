/**
 * 画质展示格式化函数的单元测试：分辨率、显示器文案、当前选择摘要与显示器单选项
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { describe, expect, it } from "vitest";

import { buildDisplayOptions, formatDisplayDetail, formatDisplayName, formatResolution, formatSelectionSummary } from "@/utils/streamQuality";

import type { QualityHostDisplayRespVO, QualitySelectionRespVO } from "@/types";

const PRIMARY_DISPLAY: QualityHostDisplayRespVO = {
	id: "display-1",
	name: "主显示器",
	isPrimary: true,
	width: 3840,
	height: 2160,
	maxRefreshHz: 144,
	isHdrEnabled: true,
};

const SECONDARY_DISPLAY: QualityHostDisplayRespVO = {
	id: "display-2",
	name: "副显示器",
	isPrimary: false,
	width: 1920,
	height: 1080,
	maxRefreshHz: 60,
	isHdrEnabled: false,
};

const VIRTUAL_DISPLAY: QualityHostDisplayRespVO = {
	id: "virtual-privacy",
	name: "虚拟显示器（防窥）",
	isPrimary: false,
	width: 0,
	height: 0,
	maxRefreshHz: 0,
	isHdrEnabled: false,
};

const SELECTION: QualitySelectionRespVO = {
	preset: "balanced",
	width: 2560,
	height: 1440,
	fps: 60,
	bitrateMbps: 40,
	codec: "auto",
	isHdr: false,
};

describe("formatResolution", () => {
	it("按宽×高格式化数值分辨率", () => {
		expect(formatResolution(3840, 2160)).toBe("3840×2160");
		expect(formatResolution(1280, 720)).toBe("1280×720");
	});
});

describe("formatDisplayDetail", () => {
	it("写出原生分辨率与最高刷新率，开启 HDR 时追加 HDR", () => {
		expect(formatDisplayDetail(PRIMARY_DISPLAY)).toBe("3840×2160 · 144 Hz · HDR");
	});

	it("未开启 HDR 时不追加 HDR", () => {
		expect(formatDisplayDetail(SECONDARY_DISPLAY)).toBe("1920×1080 · 60 Hz");
	});
});

describe("formatDisplayName", () => {
	it("主屏追加主屏标记，其他显示器只写名称", () => {
		expect(formatDisplayName(PRIMARY_DISPLAY)).toBe("主显示器（主屏）");
		expect(formatDisplayName(SECONDARY_DISPLAY)).toBe("副显示器");
	});
});

describe("formatSelectionSummary", () => {
	it("写出分辨率、帧率与自动编码", () => {
		expect(formatSelectionSummary(SELECTION)).toBe("2560×1440 · 60 fps · 自动编码");
	});

	it("指定编码并开启 HDR 时写出编码与 HDR", () => {
		expect(formatSelectionSummary({
			...SELECTION,
			codec: "HEVC",
			isHdr: true,
		})).toBe("2560×1440 · 60 fps · HEVC · HDR");
	});
});

describe("buildDisplayOptions", () => {
	it("按显示器顺序生成单选项，描述为分辨率、刷新率与 HDR", () => {
		const options = buildDisplayOptions([
			PRIMARY_DISPLAY,
			SECONDARY_DISPLAY,
		]);

		expect(options).toEqual([
			{
				label: "主显示器（主屏）",
				desc: "3840×2160 · 144 Hz · HDR",
				value: "display-1",
			},

			{
				label: "副显示器",
				desc: "1920×1080 · 60 Hz",
				value: "display-2",
			},
		]);
	});

	it("没有分辨率的虚拟显示器不写描述", () => {
		const options = buildDisplayOptions([
			VIRTUAL_DISPLAY,
		]);

		expect(options[0].label).toBe("虚拟显示器（防窥）");
		expect(options[0].desc).toBe("");
	});

	it("显示器列表为空时返回空数组", () => {
		expect(buildDisplayOptions([])).toEqual([]);
	});
});

describe("TS 侧不再保留画质计算", () => {
	it("模块只导出格式化函数与默认显示器常量", async () => {
		const exported = await import("@/utils/streamQuality");

		expect(Object.keys(exported).sort()).toEqual([
			"DEFAULT_DISPLAY",
			"buildDisplayOptions",
			"formatDisplayDetail",
			"formatDisplayName",
			"formatResolution",
			"formatSelectionSummary",
		]);
	});
});
