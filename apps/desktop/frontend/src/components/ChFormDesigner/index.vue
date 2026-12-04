<!--
提供 Vue 表单设计器与编辑状态同步
创建日期：2026-10-15
修改日期：2026-10-15
-->
<template>
	<div
		ref="host"
		class="ch-form-designer"
	>
		<DesignerView
			:key="viewKey"
			:editor="editor"
			:revision="revision"
		/>
	</div>
</template>
<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";
import { attachSelectionToolbar } from "@/utils/selectionToolbar";
import { createDesignerState } from "@/utils/lowcode";
import { useEscape } from "@/composables/useOverlay";
import { DesignerView } from "./view";
import { attachDesignerPointer } from "./pointer";

import type { LowcodeDesignerOptions } from "@/types";
const NARROW_WIDTH = 960;
const props = defineProps<
	Omit<LowcodeDesignerOptions, "value"> & { modelValue?: LowcodeDesignerOptions["value"] }
>();
const emit = defineEmits<{
	"update:modelValue": [schema: NonNullable<LowcodeDesignerOptions["value"]>];
	change: [schema: NonNullable<LowcodeDesignerOptions["value"]>];
	select: [id: string | null];
}>();
const host = ref<HTMLElement | null>(null);
const revision = ref(0);
const viewKey = "designer";
const editor = createDesignerState(getOptions(), () => {
	revision.value += 1;
});
let cleanup = () => {};
function getOptions(): LowcodeDesignerOptions {
	return {
		...props,
		value: props.modelValue,
		onChange(schema) {
			emit("update:modelValue", schema);
			emit("change", schema);
		},
		onSelect(id) {
			emit("select", id);
		},
	};
}
onMounted(() => {
	const root = host.value?.querySelector<HTMLElement>(".ch-lc");
	if (!root) {
		return;
	}
	const stopPointer = attachDesignerPointer(root, editor);
	const stopToolbar = attachSelectionToolbar(root);
	function measureWidth(): void {
		const width = root!.getBoundingClientRect().width;
		const isNarrow = width > 0 && width < NARROW_WIDTH;
		if (editor.isNarrow !== isNarrow) {
			editor.isNarrow = isNarrow;
			editor.refresh();
		}
	}
	const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measureWidth);
	observer?.observe(root);
	measureWidth();
	cleanup = () => {
		stopPointer();
		stopToolbar();
		observer?.disconnect();
	};
});
watch(
	() => [props.modelValue, props.height],
	() => {
		editor.update(getOptions());
	},
);
onBeforeUnmount(() => {
	cleanup();
});
useEscape(() => true, editor.cancel);
</script>
