/**
 * 通过现有对话框与标签分段控件挂载图示导出面板
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { createApp, h, ref } from "vue";

import ChModal from "@/components/ChModal/index.vue";
import ChTabs from "@/components/ChTabs/index.vue";

import type { DiagramExportUi } from "@/utils/diagram";

export function createDiagramExportUi(): DiagramExportUi {
	return {
		mountPanel: (content, onClose) => {
			const host = document.createElement("div");

			document.body.appendChild(host);
			const app = createApp({
				render: () =>
					h(
						ChModal,
						{
							modelValue: true,
							onClose,
							showClose: false,
							width: "360px",
						},
						() =>
							h("div", {
								ref: (element) => {
									if (element instanceof HTMLElement) {
										element.appendChild(content);
									}
								},
							}),
					),
			});

			app.mount(host);

			return () => {
				app.unmount();
				host.remove();
			};
		},
		mountSegments: (host, label, values, labels, selected, onSelect) => {
			const items: Array<{ value: string; label: string }> = [];

			for (let index = 0; index < values.length; index++) {
				items.push({
					value: values[index],
					label: labels[index],
				});
			}

			const activeValue = ref(selected);
			const app = createApp({
				render: () =>
					h(ChTabs, {
						modelValue: activeValue.value,
						"onUpdate:modelValue": (value) => {
							activeValue.value = String(value);
						},
						items,
						variant: "pill",
						onChange: (value) => onSelect(String(value)),
					}),
			});

			app.mount(host);

			for (const button of host.querySelectorAll("button")) {
				button.title = `${label}：${button.textContent}`;
				button.setAttribute("aria-label", button.title);
			}

			return () => app.unmount();
		},
	};
}
