<!--
复选框，支持半选状态与禁用，可对变更事件限流
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<label
		class="ch-check"
		:class="{
			'is-checked': innerValue && !indeterminate,
			'is-indeterminate': indeterminate,
			'is-disabled': disabled,
		}"
	>
		<input
			type="checkbox"
			class="ch-sr"
			:checked="innerValue"
			:disabled="disabled"
			:aria-label="ariaLabel"
			@change="handleChange"
		/>

		<span
			class="ch-check__box"
		>
			<svg
				viewBox="0 0 16 16"
			>
				<path
					v-if="!indeterminate"
					d="M3.5 8.5l3 3 6-7"
				>
				</path>

				<path
					v-else
					d="M4 8h8"
				>
				</path>
			</svg>
		</span>

		<span
			v-if="$slots.default"
			class="ch-check__label"
		>
			<slot>
			</slot>
		</span>
	</label>
</template>

<script setup lang="ts">
import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";

import type { RateLimitMode } from "@/types";

interface CheckboxProps {
	modelValue?: boolean;
	indeterminate?: boolean;
	disabled?: boolean;
	ariaLabel?: string;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const props = withDefaults(defineProps<CheckboxProps>(), {
	modelValue: false,
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	change: [value: boolean];
	trigger: [value: boolean];
}>();

const { run, isPending } = useRateLimit(props);
const innerValue = useInnerValue(() => props.modelValue, false, isPending);

/**
 * 同步勾选状态并按限流策略派发事件
 * @param event 原生变更事件
 */
function handleChange(event: Event): void {
	const isChecked = (event.target as HTMLInputElement).checked;
	innerValue.value = isChecked;
	emit("trigger", isChecked);
	run(() => {
		emit("update:modelValue", isChecked);
		emit("change", isChecked);
	});
}
</script>
