<!--
AI 回答分支切换，在同一问题的多个版本之间左右切换
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-branch"
	>
		<div
			class="ch-branch__view"
		>
			<Transition
				:name="`ch-tab-${direction}`"
			>
				<div
					:key="currentIndex"
				>
					<slot
						:index="currentIndex"
					>
					</slot>
				</div>
			</Transition>
		</div>

		<div
			v-if="count > 1"
			class="ch-branch__nav"
		>
			<button
				type="button"
				aria-label="上一个版本"
				:disabled="currentIndex === 0"
				@click="goToBranch(currentIndex - 1)"
				v-html="ICONS.left"
			>
			</button>

			<span>
				{{ currentIndex + 1 }} / {{ count }}
			</span>

			<button
				type="button"
				aria-label="下一个版本"
				:disabled="currentIndex === count - 1"
				@click="goToBranch(currentIndex + 1)"
				v-html="ICONS.right"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { ref, watch } from "vue";

import { ICONS } from "@/utils/icons";

interface BranchProps {
	count?: number;
	modelValue?: number;
}

const props = withDefaults(defineProps<BranchProps>(), {
	count: 1,
	modelValue: 0,
});

const emit = defineEmits<{
	"update:modelValue": [index: number];
}>();

const currentIndex = ref(props.modelValue);
const direction = ref<"next" | "prev">("next");

watch(() => props.modelValue, (index) => {
	direction.value = index > currentIndex.value ? "next" : "prev";
	currentIndex.value = index;
});

/**
 * 切换到指定版本
 * @param index 版本序号
 */
function goToBranch(index: number): void {
	if (index < 0 || index >= props.count) {
		return;
	}

	direction.value = index > currentIndex.value ? "next" : "prev";
	currentIndex.value = index;
	emit("update:modelValue", index);
}
</script>
