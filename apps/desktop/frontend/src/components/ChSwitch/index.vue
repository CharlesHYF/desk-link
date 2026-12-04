<!--
开关组件，支持禁用、加载状态与变更事件限流
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<button
		type="button"
		role="switch"
		class="ch-switch"
		:class="{
			'is-on': innerValue,
			'is-disabled': disabled,
		}"
		:aria-checked="innerValue"
		:disabled="disabled"
		@click="toggleValue"
	>
		<span
			class="ch-switch__track"
		>
			<span
				class="ch-switch__thumb"
			>
				<slot name="thumb">
				</slot>
				<span
					v-if="loading"
					class="ch-spinner ch-spinner--xs"
				>
				</span>
			</span>

			<span
				v-if="isPending"
				:key="pendingKey"
				class="ch-pending"
				:style="{
					animationDuration: `${rateMs}ms`,
				}"
			>
			</span>
		</span>

		<span
			v-if="$slots.default"
			class="ch-switch__label"
		>
			<slot>
			</slot>
		</span>
	</button>
</template>

<script setup lang="ts">
import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";

import type { RateLimitMode } from "@/types";

interface SwitchProps {
	modelValue?: boolean;
	disabled?: boolean;
	loading?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const props = withDefaults(defineProps<SwitchProps>(), {
	modelValue: false,
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	change: [value: boolean];
	trigger: [value: boolean];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue(() => props.modelValue, false, isPending);

/**
 * 切换开关，加载或禁用时忽略
 */
function toggleValue(): void {
	if (props.disabled || props.loading) {
		return;
	}

	const nextValue = !innerValue.value;
	innerValue.value = nextValue;
	emit("trigger", nextValue);
	run(() => {
		emit("update:modelValue", nextValue);
		emit("change", nextValue);
	});
}
</script>
