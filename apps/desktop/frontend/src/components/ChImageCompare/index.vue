<!--
展示可通过指针和键盘调整分隔位置的图片对比
创建日期：2026-10-15
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		class="ch-image-compare"
	>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import { createImageCompare } from "./controller";
import { getMotionSpeed } from "@/utils/dom";

import type { ChImageCompareOptions } from "@/types";

interface ImageCompareProps extends Omit<
	ChImageCompareOptions,
	"value" | "onChange" | "onChangeEnd"
> {
	modelValue?: number;
}

const props = defineProps<ImageCompareProps>();
const emit = defineEmits<{
	"update:modelValue": [value: number];
	change: [value: number];
	"change-end": [value: number];
}>();
const rootRef = ref<HTMLElement>();
let instance: ReturnType<typeof createImageCompare> | undefined;

onMounted(() => {
	if (rootRef.value) {
		instance = createImageCompare(rootRef.value, buildOptions(), getMotionSpeed);
	}
});

watch(
	() => ({ ...props }),
	() => {
		instance?.update(buildOptions());
	},
	{ deep: true },
);

onBeforeUnmount(() => {
	instance?.destroy();
});

function buildOptions(): ChImageCompareOptions {
	return {
		...props,
		value: props.modelValue,
		onChange(value) {
			emit("update:modelValue", value);
			emit("change", value);
		},
		onChangeEnd(value) {
			emit("change-end", value);
		},
	};
}
</script>
