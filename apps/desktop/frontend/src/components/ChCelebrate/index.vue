<!--
喝彩按钮，点击后弹跳、描边对勾并从按钮中心喷出彩纸，再次点击复位
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<button
		ref="buttonRef"
		type="button"
		class="ch-btn ch-btn--primary ch-btn--lg ch-celebrate"
		:class="{
			'is-done': isDone,
		}"
		@click="toggleCelebrate"
	>
		<span
			class="ch-btn__fx"
		>
		</span>

		<span
			class="ch-celebrate__a"
		>
			<slot>
				完成
			</slot>
		</span>

		<span
			class="ch-celebrate__b"
		>
			<svg
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2.4"
				stroke-linecap="round"
				stroke-linejoin="round"
			>
				<path
					d="M5 12.5l4.5 4.5L19 7.5"
				>
				</path>
			</svg>

			{{ doneText }}
		</span>
	</button>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { launchConfetti } from "@/utils/confetti";

interface CelebrateProps {
	doneText?: string;
	count?: number;
}

const HALF = 0.5;

const props = withDefaults(defineProps<CelebrateProps>(), {
	doneText: "太棒了",
	count: 80,
});

const emit = defineEmits<{
	celebrate: [];
	reset: [];
}>();

const buttonRef = ref<HTMLButtonElement | null>(null);
const isDone = ref(false);

/**
 * 切换完成状态，进入完成状态时喷出彩纸
 */
function toggleCelebrate(): void {
	if (isDone.value) {
		isDone.value = false;
		emit("reset");

		return;
	}

	isDone.value = true;
	const button = buttonRef.value;

	if (button) {
		const rect = button.getBoundingClientRect();
		launchConfetti(rect.left + rect.width * HALF, rect.top + rect.height * HALF, props.count);
	}

	emit("celebrate");
}
</script>
