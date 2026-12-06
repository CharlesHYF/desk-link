/**
 * 画质选择器收起动画的单元测试：详情行与中继提示收起时内容节点保留以播放过渡
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";

import { ChUI } from "@/components";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { deskData, loadDeskData, prototypeState } from "@/store";

import type { DOMWrapper, VueWrapper } from "@vue/test-utils";
import type { DeskDevice } from "@/types";

const DETAIL_SELECTOR = ".quality__detail";

const NOTES_SELECTOR = ".quality__notes";

let wrapper: VueWrapper | null = null;

/**
 * 获取详情行所在的折叠容器，它是组件内最后一个折叠容器
 * @param currentWrapper 画质选择器
 */
function getDetailExpand(currentWrapper: VueWrapper): DOMWrapper<Element> {
	return currentWrapper.findAll(".desk-expand").at(-1) as DOMWrapper<Element>;
}

/**
 * 获取提示区外层折叠容器，它是组件内第一个折叠容器
 * @param currentWrapper 画质选择器
 */
function getNotesExpand(currentWrapper: VueWrapper): DOMWrapper<Element> {
	return currentWrapper.findAll(".desk-expand")[0];
}

/**
 * 挂载画质选择器
 * @param device 目标设备
 * @param isRelayLimited 是否为中继连接
 */
function mountPicker(device: DeskDevice, isRelayLimited = false): VueWrapper {
	wrapper = mount(DeskQualityPicker, {
		props: {
			device,
			compact: true,
			relayLimited: isRelayLimited,
		},
		global: {
			plugins: [
				ChUI,
			],
		},
		attachTo: document.body,
	});

	return wrapper;
}

describe("DeskQualityPicker 收起动画", () => {
	let device: DeskDevice;

	beforeEach(async () => {
		wrapper?.unmount();
		wrapper = null;
		await loadDeskData();
		device = deskData.devices.find((candidate) => candidate.id === prototypeState.qualityHostId) as DeskDevice;
		prototypeState.qualityPreset = "custom";
		prototypeState.isPrivacyOn = false;
	});

	it("compact 模式下自定义时详情行展开", () => {
		const picker = mountPicker(device);

		expect(getDetailExpand(picker).classes()).toContain("is-open");
		expect(picker.find(DETAIL_SELECTOR).exists()).toBe(true);
	});

	it("compact 模式从自定义切回预设时详情行移除 is-open 且内容节点保留在 DOM 中", async () => {
		const picker = mountPicker(device);
		const tabs = picker.findAll("[role='tab']");

		await tabs[0].trigger("click");

		expect(prototypeState.qualityPreset).not.toBe("custom");
		expect(getDetailExpand(picker).classes()).not.toContain("is-open");
		expect(picker.find(DETAIL_SELECTOR).exists()).toBe(true);
	});

	it("中继提示条件变为 false 时折叠容器移除 is-open 且提示节点保留在 DOM 中", async () => {
		prototypeState.qualityPreset = "smooth";

		const picker = mountPicker(device, true);

		expect(getNotesExpand(picker).classes()).toContain("is-open");
		expect(picker.find(NOTES_SELECTOR).text()).toContain("中继连接");

		await picker.setProps({
			relayLimited: false,
		});

		expect(getNotesExpand(picker).classes()).not.toContain("is-open");
		expect(picker.find(NOTES_SELECTOR).text()).toContain("中继连接");
	});

	it("中继提示自身的折叠容器随 relayLimited 切换 is-open", async () => {
		prototypeState.qualityPreset = "smooth";

		const picker = mountPicker(device, true);
		const relayExpand = picker.find(NOTES_SELECTOR).findAll(".desk-expand")[0];

		expect(relayExpand.classes()).toContain("is-open");
		expect(relayExpand.attributes("aria-hidden")).toBe("false");

		await picker.setProps({
			relayLimited: false,
		});

		expect(relayExpand.classes()).not.toContain("is-open");
		expect(relayExpand.attributes("aria-hidden")).toBe("true");
		expect(relayExpand.text()).toContain("中继连接");
	});

	it("预设模式下 compact 详情行默认收起，切到自定义后展开", async () => {
		prototypeState.qualityPreset = "balanced";

		const picker = mountPicker(device);

		expect(getDetailExpand(picker).classes()).not.toContain("is-open");

		prototypeState.qualityPreset = "custom";
		await picker.vm.$nextTick();

		expect(getDetailExpand(picker).classes()).toContain("is-open");
	});
});
