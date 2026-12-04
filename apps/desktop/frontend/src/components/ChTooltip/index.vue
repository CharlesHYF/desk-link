<!--
文字提示，悬停、聚焦或轻触时在指定方向显示
创建日期：2026-10-13
修改日期：2026-10-15
-->
<template>
	<span
		ref="trigger"
		class="ch-tooltip"
	>
		<slot></slot>

		<span
			ref="contentHost"
			hidden
		>
			<slot name="content">
				{{ content }}
			</slot>
		</span>
	</span>
</template>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";

import { bindTooltip } from "@/utils/tooltip";

interface TooltipProps {
	content?: string;
	placement?: "top" | "bottom" | "left" | "right";
	disabled?: boolean;
}

const props = withDefaults(defineProps<TooltipProps>(), {
	content: "",
	placement: "top",
});
const trigger = ref<HTMLElement | null>(null);
const contentHost = ref<HTMLElement | null>(null);
let dispose = () => {};

function bindTrigger(): void {
	dispose();

	if (trigger.value && contentHost.value) {
		dispose = bindTooltip(
			trigger.value,
			() => contentHost.value!,
			props.placement,
			() => Boolean(props.disabled),
		);
	}
}

onMounted(bindTrigger);
watch(() => [props.placement, props.disabled], bindTrigger);
onBeforeUnmount(() => dispose());
</script>
