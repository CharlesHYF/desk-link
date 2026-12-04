/**
 * 使用操作菜单显示图示新增工具条中的形状选项
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { createApp, h, nextTick } from "vue";

import ChDropdown from "@/components/ChDropdown/index.vue";
import { createConnectionMenuHost } from "@/utils/diagram";

import type { DiagramControllerCallbacks } from "@/types";

export const mountDiagramConnectionMenu: NonNullable<
	DiagramControllerCallbacks["mountConnectionMenu"]
> = (point, buttons, onSelect) => {
	const menu = createConnectionMenuHost(point, buttons);
	let isClosed = false;
	const app = createApp({
		render: () =>
			h(
				ChDropdown,
				{
					items: menu.labels,
					onSelect: (option: { value?: string | number }) => {
						onSelect(Number(option.value));
						close();
					},
				},
				() =>
					h("button", {
						type: "button",
						"aria-label": "选择连接形状",
					}, "选择连接形状"),
			),
	});
	const close = (): void => {
		if (isClosed) {
			return;
		}

		isClosed = true;
		app.unmount();
		menu.destroy();
	};

	menu.setCleanup(close);
	app.mount(menu.host);
	void nextTick(() => {
		menu.host.querySelector("button")?.focus();
		menu.host.querySelector("button")?.click();
	});

	return close;
};
