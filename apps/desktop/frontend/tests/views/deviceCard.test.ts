/**
 * 设备卡片的单元测试：链路文案、中继警告、离线无连接按钮、未知系统图标与连接动作
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import { connectDevice } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import { ICONS } from "@/utils/icons";
import DeviceCard from "@/views/Devices/components/DeviceCard/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice, PeerLinkRespVO } from "@/types";

vi.mock("@/store", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/store")>();

	return {
		...actual,
		connectDevice: vi.fn().mockResolvedValue(undefined),
	};
});

const RELAY_TIP_TEXT = "无法直连，正在通过 Tailscale 中继服务器转发，延迟较高，画质会自动降到流畅档";

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用设备
 */
function buildDevice(overrides: Partial<PeerLinkRespVO>): DeskDevice {
	return buildDeskDevice({
		deviceId: "office-pc",
		name: "办公室台式机",
		dnsName: "office-pc.tail.example.com",
		regionName: "",
		kind: "direct",
		latencyMs: 12,
		...overrides,
	});
}

/**
 * 挂载设备卡片
 */
function mountCard(device: DeskDevice): VueWrapper {
	wrapper = mount(DeviceCard, {
		props: {
			device,
		},
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

/**
 * 把图标源码转为浏览器序列化后的内容，便于与渲染结果对比
 */
function serializeIcon(markup: string): string {
	const holder = document.createElement("div");

	holder.innerHTML = markup;

	return holder.innerHTML;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.mocked(connectDevice).mockClear();
});

describe("设备卡片链路文案", () => {
	it("直连显示直连与延迟，不带警告样式与中继提示", () => {
		const card = mountCard(buildDevice({}));

		expect(card.find("[data-testid=\"link-badge\"]").text()).toBe("直连 12 ms");
		expect(card.find("[data-testid=\"device-status\"]").text()).toBe("在线");
		expect(card.classes()).not.toContain("is-relay");
		expect(card.find("[data-testid=\"relay-tip\"]").exists()).toBe(false);
		expect(card.text()).not.toContain(RELAY_TIP_TEXT);
	});

	it("中继显示区域与延迟，卡片带警告样式与悬停提示原文", () => {
		const card = mountCard(buildDevice({
			kind: "relay",
			regionName: "香港",
			latencyMs: 86,
		}));

		expect(card.find("[data-testid=\"link-badge\"]").text()).toBe("中继·香港 86 ms");
		expect(card.classes()).toContain("is-relay");
		expect(card.find(".desk-pulse-dot").classes()).toContain("is-warn");
		expect(card.find(".ch-tag").classes().join(" ")).toContain("warning");
		expect(card.find("[data-testid=\"relay-tip\"]").text()).toContain(RELAY_TIP_TEXT);
	});

	it("对等中继同样按中继显示", () => {
		const card = mountCard(buildDevice({
			kind: "peer-relay",
			latencyMs: 40,
		}));

		expect(card.find("[data-testid=\"link-badge\"]").text()).toBe("中继·对等中继 40 ms");
		expect(card.classes()).toContain("is-relay");
	});

	it("链路未知显示检测中，不当作中继，仍可连接", () => {
		const card = mountCard(buildDevice({
			kind: "unknown",
			latencyMs: 0,
		}));

		expect(card.find("[data-testid=\"link-badge\"]").text()).toBe("检测中");
		expect(card.classes()).not.toContain("is-relay");
		expect(card.find("[data-action=\"connect\"]").exists()).toBe(true);
	});

	it("离线显示离线且没有连接按钮", () => {
		const card = mountCard(buildDevice({
			kind: "offline",
			latencyMs: 0,
		}));

		expect(card.find("[data-testid=\"link-badge\"]").text()).toBe("离线");
		expect(card.find("[data-testid=\"device-status\"]").text()).toBe("离线");
		expect(card.classes()).toContain("is-offline");
		expect(card.classes()).not.toContain("is-relay");
		expect(card.find("[data-action=\"connect\"]").exists()).toBe(false);
		expect(card.find("button").exists()).toBe(false);
		expect(card.text()).not.toContain("唤醒");
	});
});

describe("设备卡片系统信息", () => {
	it("系统未知时显示通用设备图标并隐藏系统文字", () => {
		const card = mountCard(buildDevice({}));
		const osElement = card.find(".device__os");

		expect(osElement.attributes("data-os")).toBe("unknown");
		expect(osElement.element.innerHTML).toBe(serializeIcon(ICONS.monitor));
		expect(card.find("[data-testid=\"device-meta\"]").exists()).toBe(false);
		expect(card.text()).not.toContain("macOS");
		expect(card.text()).not.toContain("Windows");
	});

	it("系统已知时显示对应图标与系统文字", () => {
		const macDevice = buildDevice({});

		macDevice.os = "macos";
		macDevice.osVersion = "14.5";
		macDevice.tailnetIp = "100.64.0.2";

		const card = mountCard(macDevice);

		expect(card.find(".device__os").element.innerHTML).toBe(serializeIcon(ICONS.apple));
		expect(card.find("[data-testid=\"device-meta\"]").text()).toBe("macOS 14.5 · 100.64.0.2");
	});
});

describe("设备卡片连接动作", () => {
	it("点击连接调用 connectDevice 并通知页面", async () => {
		const card = mountCard(buildDevice({}));

		await card.find("[data-action=\"connect\"]").trigger("click");

		expect(connectDevice).toHaveBeenCalledTimes(1);
		expect(connectDevice).toHaveBeenCalledWith("office-pc");
		expect(card.emitted("connect")?.length).toBe(1);
		expect(card.emitted("connect")?.[0]).toEqual([
			expect.objectContaining({
				id: "office-pc",
			}),
		]);
	});
});
