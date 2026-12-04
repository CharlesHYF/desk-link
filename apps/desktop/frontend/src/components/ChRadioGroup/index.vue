<!--
单选组，支持纵向或横向排列、选项描述与禁用选项，可对变更事件限流
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-radio-group"
		:class="`is-${direction}`"
		role="radiogroup"
	>
		<label
			v-for="option in normalizedOptions"
			:key="String(option.value)"
			class="ch-radio"
			:class="{
				'is-checked': innerValue === option.value,
				'is-disabled': disabled || option.disabled,
			}"
		>
			<input
				type="radio"
				class="ch-sr"
				:name="groupName"
				:checked="innerValue === option.value"
				:disabled="disabled || option.disabled"
				@change="pickOption(option.value)"
			/>

			<span
				class="ch-radio__dot"
			>
			</span>

			<span
				class="ch-radio__label"
			>
				<span>
					{{ option.label }}
				</span>

				<small
					v-if="option.desc"
				>
					{{ option.desc }}
				</small>
			</span>
		</label>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { normalizeOptions } from "@/utils/option";
import { createUid } from "@/utils/uid";

import type { OptionItem, OptionSource, OptionValue, RateLimitMode } from "@/types";

interface RadioGroupProps {
	modelValue?: OptionValue | null;
	options?: OptionSource[];
	direction?: "vertical" | "horizontal";
	disabled?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const props = withDefaults(defineProps<RadioGroupProps>(), {
	modelValue: null,
	options: () => [],
	direction: "vertical",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: OptionValue];
	change: [value: OptionValue];
	trigger: [value: OptionValue];
}>();

const { run, isPending } = useRateLimit(props);
const innerValue = useInnerValue<OptionValue | null>(() => props.modelValue, null, isPending);
const groupName = createUid("ch-radio");

const normalizedOptions = computed<OptionItem[]>(() => normalizeOptions(props.options));

/**
 * 选中选项并按限流策略派发事件
 * @param value 选项值
 */
function pickOption(value: OptionValue): void {
	innerValue.value = value;
	emit("trigger", value);
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});
}
</script>
