<!--
提供 Vue 页面搭建器与编辑状态同步
创建日期：2026-10-15
修改日期：2026-10-15
-->
<template>
	<div
		ref="host"
		class="ch-page-builder"
	>
		<PageBuilderView
			:key="viewKey"
			:editor="editor"
			:revision="revision"
		/>
	</div>
</template>
<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";
import { attachSelectionToolbar } from "@/utils/selectionToolbar";
import { createPageDesignerState } from "@/utils/lowcode";
import { useEscape } from "@/composables/useOverlay";
import { PageBuilderView } from "./view";
import { attachDesignerPointer } from "@/components/ChFormDesigner/pointer";

import type { LowcodePageOptions } from "@/types";
const NARROW_WIDTH = 960;
const props = defineProps<
	Omit<LowcodePageOptions, "value"> & { modelValue?: LowcodePageOptions["value"] }
>();
const emit = defineEmits<{
	"update:modelValue": [schema: NonNullable<LowcodePageOptions["value"]>];
	change: [schema: NonNullable<LowcodePageOptions["value"]>];
	select: [id: string | null];
}>();
const host = ref<HTMLElement | null>(null);
const revision = ref(0);
const viewKey = "designer";
const editor = createPageDesignerState(getOptions(), () => {
	revision.value += 1;
});
let cleanup = () => {};
function getOptions(): LowcodePageOptions {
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
