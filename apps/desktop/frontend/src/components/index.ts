/**
 * CH UI Vue 组件库入口，安装时全局注册全部组件并导出函数式 API
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { toast } from "@/composables/useToast";

import type { App, Component } from "vue";

const COMPONENT_MODULES = import.meta.glob<{ default: Component }>("./Ch*/index.vue", {
	eager: true,
});

const COMPONENT_NAME_PATTERN = /^\.\/(Ch\w+)\/index\.vue$/;

/**
 * 读取全部组件及其注册名
 */
export function getComponentEntries(): Array<[string, Component]> {
	const entries: Array<[string, Component]> = [];

	for (const [path, module] of Object.entries(COMPONENT_MODULES)) {
		const match = COMPONENT_NAME_PATTERN.exec(path);

		if (match) {
			entries.push([match[1], module.default]);
		}
	}

	return entries;
}

export const ChUI = {
	install(app: App): void {
		for (const [name, component] of getComponentEntries()) {
			app.component(name, component);
		}

		app.config.globalProperties.$toast = toast;
		app.provide("chToast", toast);
	},
};

export { toast };

export type { DiagramExportHandle, DiagramExportOptions } from "@/utils/diagram";
