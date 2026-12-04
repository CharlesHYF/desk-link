/**
 * 接入图示导出面板并提供模板 ref 的图片导出方法
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { onBeforeUnmount, onMounted } from "vue";

import { createDiagramExportUi } from "@/utils/diagramExportUi";
import { createDiagramExport, exportDiagramPng } from "@/utils/diagram";

import type { Ref } from "vue";
import type { DiagramExportControl, DiagramExportHandle } from "@/utils/diagram";

export function useDiagramExport(
	rootRef: Ref<HTMLElement | null>,
	name: string,
): DiagramExportHandle {
	let control: DiagramExportControl | null = null;

	onMounted(() => {
		if (rootRef.value) {
			control = createDiagramExport(rootRef.value, name, createDiagramExportUi());
		}
	});

	onBeforeUnmount(() => {
		control?.destroy();
	});

	return {
		exportPng: async (options = {}) => {
			if (!rootRef.value) {
				throw new Error("暂无可导出内容");
			}

			return (await exportDiagramPng(rootRef.value, options)).blob;
		},
	};
}
