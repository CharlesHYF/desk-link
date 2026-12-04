<!--
折叠面板容器，记录展开项并支持手风琴模式
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-collapse"
	>
		<slot>
		</slot>
	</div>
</template>

<script setup lang="ts">
import { provide, ref, watch } from "vue";

import { COLLAPSE_CONTEXT_KEY } from "@/types";

import type { CollapseName } from "@/types";

interface CollapseProps {
	modelValue?: CollapseName[];
	accordion?: boolean;
}

const props = withDefaults(defineProps<CollapseProps>(), {
	modelValue: () => [],
});

const emit = defineEmits<{
	"update:modelValue": [value: CollapseName[]];
	change: [value: CollapseName[]];
}>();

const openNames = ref<CollapseName[]>([...props.modelValue]);

watch(() => props.modelValue, (names) => {
	openNames.value = [...names];
});

provide(COLLAPSE_CONTEXT_KEY, {
	isOpen: (name: CollapseName) => openNames.value.includes(name),
	toggle: toggleItem,
});

/**
 * 切换面板展开状态，手风琴模式下只保留一个展开项
 * @param name 面板标识
 */
function toggleItem(name: CollapseName): void {
	const nextNames: CollapseName[] = [];

	if (openNames.value.includes(name)) {
		for (const openName of openNames.value) {
			if (openName !== name) {
				nextNames.push(openName);
			}
		}
	} else if (props.accordion) {
		nextNames.push(name);
	} else {
		nextNames.push(...openNames.value, name);
	}

	openNames.value = nextNames;
	emit("update:modelValue", nextNames);
	emit("change", nextNames);
}
</script>
