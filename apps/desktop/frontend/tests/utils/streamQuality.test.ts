/**
 * 画质交集、预设与默认码率规则的测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { beforeAll, describe, expect, it } from "vitest";

import { mockDeskDataSource } from "@/services/modules/mock";
import { computeQualityOptions, DEFAULT_DISPLAY, findDisplay, suggestBitrate, summarizeHost } from "@/utils/streamQuality";

import type { DeskDevice, DeskSnapshot } from "@/types";

let fixture: DeskSnapshot;

beforeAll(async () => {
	fixture = await mockDeskDataSource.loadSnapshot();
});

/**
 * 按编号取模拟设备
 * @param id 设备编号
 */
function deviceById(id: string): DeskDevice {
	for (const device of fixture.devices) {
		if (device.id === id) {
			return device;
		}
	}

	throw new Error(`未找到设备 ${id}`);
}

describe("suggestBitrate", () => {
	it("与 moonlight-qt 默认码率一致", () => {
		expect(suggestBitrate("1080p", 60)).toBe(20);
		expect(suggestBitrate("1440p", 60)).toBe(40);
		expect(suggestBitrate("2160p", 60)).toBe(80);
		expect(suggestBitrate("2160p", 120)).toBe(113);
	});
});

describe("computeQualityOptions", () => {
	it("4K 60Hz HDR 显示器：高清 4K 60、均衡 2K 60、流畅 1080p 60，90 帧不可选", () => {
		const device = deviceById("office-pc");
		const options = computeQualityOptions(device, findDisplay(device, "m1"), fixture.controller, false);
		const labels: string[] = [];

		for (const preset of options.presets) {
			labels.push(preset.label);
		}

		expect(labels).toEqual(["流畅 · 1080p 60", "均衡 · 2K 60", "高清 · 4K 60"]);
		expect(options.frameRates[2]).toMatchObject({
			value: 90,
			isDisabled: true,
			reason: "目标显示器最高 60 Hz",
		});
		expect(options.hdrReason).toBe("");
	});

	it("2K 165Hz 显示器：4K 不可选，帧率受本机 120Hz 与编码器限制", () => {
		const device = deviceById("office-pc");
		const options = computeQualityOptions(device, findDisplay(device, "m2"), fixture.controller, false);

		expect(options.resolutions[3]).toMatchObject({
			isDisabled: true,
			reason: "目标显示器最高 2K",
		});
		expect(options.maxFrameRate).toBe(120);
		expect(options.presets[2].label).toBe("高清 · 2K 120");
		expect(options.hdrReason).toBe("目标显示器未开启 HDR");
	});

	it("1080p 60 笔记本：均衡与高清同分辨率时码率取 60%，流畅降到 720p", () => {
		const device = deviceById("meeting-room");
		const options = computeQualityOptions(device, findDisplay(device, "m1"), fixture.controller, false);

		expect(options.presets[0]).toMatchObject({
			resolution: "720p",
			frameRate: 60,
		});
		expect(options.presets[1]).toMatchObject({
			resolution: "1080p",
			bitrateMbps: 12,
		});
		expect(options.presets[2]).toMatchObject({
			resolution: "1080p",
			bitrateMbps: 20,
		});
	});

	it("Windows 防窥开启后按本机屏幕分辨率提供虚拟显示器", () => {
		const device = deviceById("meeting-room");
		const options = computeQualityOptions(device, findDisplay(device, "m1"), fixture.controller, true);

		expect(options.isVirtualDisplay).toBe(true);
		expect(options.resolutions[2].isDisabled).toBe(false);
		expect(options.resolutions[3].isDisabled).toBe(true);
	});

	it("编码选项只保留双方都支持的格式，并提供自动", () => {
		const device = deviceById("office-pc");
		const options = computeQualityOptions(device, findDisplay(device, "m1"), fixture.controller, false);

		expect(options.codecs[0].value).toBe("auto");
		expect(options.codecs[3]).toMatchObject({
			value: "AV1",
			isDisabled: true,
			reason: "本机不支持 AV1 解码",
		});
	});
});

describe("summarizeHost", () => {
	it("按显示器分别列出画质，编码格式只列一次", () => {
		expect(summarizeHost(deviceById("office-pc"))).toBe("4K 60 HDR / 2K 120 · HEVC/AV1");
		expect(summarizeHost(deviceById("render-box"))).toBe("4K 144 HDR · HEVC/AV1");
		expect(summarizeHost(deviceById("meeting-room"))).toBe("1080p 60 · HEVC");
	});
});

describe("findDisplay", () => {
	it("找不到编号时返回设备的第一块显示器", () => {
		const device = deviceById("office-pc");

		expect(findDisplay(device, "missing")).toBe(device.displays[0]);
		expect(findDisplay(device, "m2")).toBe(device.displays[1]);
	});

	it("显示器列表为空时返回默认显示器：主屏、1080p、60 Hz、无 HDR", () => {
		const device: DeskDevice = {
			...deviceById("office-pc"),
			displays: [],
		};
		const display = findDisplay(device, "m1");

		expect(display).toBe(DEFAULT_DISPLAY);
		expect(display).toMatchObject({
			id: "m1",
			nativeResolution: "1080p",
			maxRefreshHz: 60,
			hasHdr: false,
			isPrimary: true,
		});
	});

	it("默认显示器可用于计算画质选项", () => {
		const device: DeskDevice = {
			...deviceById("office-pc"),
			displays: [],
		};
		const options = computeQualityOptions(device, findDisplay(device, ""), fixture.controller, false);

		expect(options.presets.length).toBeGreaterThan(0);
	});
});
