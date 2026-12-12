/**
 * 设置页关于区的界面测试
 * 创建日期：2026-12-11
 * 修改日期：2026-12-11
 */
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import { ChUI } from "@/components";
import AboutSection from "@/views/Settings/components/AboutSection/index.vue";

describe("设置页关于区", () => {
	it("显示版本与开源组件，不再显示卸载区块", () => {
		const wrapper = mount(AboutSection, {
			global: {
				plugins: [
					ChUI,
				],
			},
		});

		expect(wrapper.text()).toContain("DeskLink");
		expect(wrapper.text()).toContain("Moonlight");
		expect(wrapper.text()).not.toContain("卸载");
		expect(wrapper.find("[data-testid=\"mac-uninstall-note\"]").exists()).toBe(false);

		wrapper.unmount();
	});
});
