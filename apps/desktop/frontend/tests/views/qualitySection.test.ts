/**
 * 设置页画质区的单元测试：设备列表为空时的空态提示，真实设备显示器列表为空时的默认显示器回退
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { deskData, prototypeState } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import { DEFAULT_DISPLAY } from "@/utils/streamQuality";
import QualitySection from "@/views/Settings/components/QualitySection/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice } from "@/types";

vi.mock("@/services", () => ({
	deskDataSource: {},
	installerDataSource: {},
}));

const EMPTY_TEXT = "暂无可设置画质的设备，登录或用设备 ID 连接后可设置";

let wrapper: VueWrapper | null = null;

/**
 * 组装后台提供的真实设备，显示器列表为空
 * @param deviceId 设备编号
 */
function buildRealDevice(deviceId: string): DeskDevice {
	return buildDeskDevice({
		deviceId,
		name: `Peer ${deviceId}`,
		dnsName: `${deviceId}.tail.example.com`,
		regionName: "",
		kind: "direct",
		latencyMs: 12,
	});
}

/**
 * 挂载画质区
 */
function mountSection(): VueWrapper {
	wrapper = mount(QualitySection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
			components: {
				DeskQualityPicker,
			},
		},
	});

	return wrapper;
}

beforeEach(() => {
	prototypeState.qualityHostId = "peer-1";
	prototypeState.qualityMonitorId = "stale-monitor";
	deskData.devices = [];
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

describe("设置页画质区", () => {
	it("设备列表为空时不抛错，只显示空态提示", async () => {
		const section = mountSection();

		await flushPromises();

		expect(section.text()).toContain(EMPTY_TEXT);
		expect(section.find(".desk-expand").exists()).toBe(false);
		expect(section.find(".quality").exists()).toBe(false);
		expect(section.find("[data-testid=\"quality-host\"]").exists()).toBe(false);
	});

	it("设备显示器列表为空时不抛错，画质选择器按默认显示器渲染", async () => {
		deskData.devices = [
			buildRealDevice("peer-1"),
		];

		const section = mountSection();

		await flushPromises();

		expect(section.text()).not.toContain(EMPTY_TEXT);
		expect(section.find(".quality").exists()).toBe(true);
		expect(section.text()).toContain(DEFAULT_DISPLAY.label);
		expect(section.find(".desk-expand").classes()).not.toContain("is-open");
	});

	it("设备列表由空变为非空后恢复画质选择器", async () => {
		const section = mountSection();

		await flushPromises();
		deskData.devices = [
			buildRealDevice("peer-1"),
		];
		await flushPromises();

		expect(section.text()).not.toContain(EMPTY_TEXT);
		expect(section.find(".quality").exists()).toBe(true);
	});
});
