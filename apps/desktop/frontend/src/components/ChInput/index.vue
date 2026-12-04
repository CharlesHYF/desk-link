<!--
单行输入框，支持浮动标签、前后缀、清空、密码切换、只读与禁用，可对变更事件限流
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<label
		class="ch-field"
		:class="{
			'is-focused': isFocused,
			'is-error': Boolean(error),
			'is-disabled': disabled,
			'is-readonly': readonly,
			'is-floating': floating && Boolean(label),
			'is-filled': hasValue,
		}"
	>
		<span
			v-if="label && !floating"
			class="ch-field__label"
		>
			{{ label }}
		</span>

		<span
			class="ch-input"
		>
			<span
				v-if="floating && label"
				class="ch-input__float"
			>
				{{ label }}
			</span>

			<span
				v-if="$slots.prefix"
				class="ch-input__affix"
			>
				<slot
					name="prefix"
				>
				</slot>
			</span>

			<input
				ref="inputRef"
				class="ch-input__el"
				:type="inputType"
				:readonly="readonly"
				:value="innerValue"
				:placeholder="floating ? undefined : placeholder"
				:disabled="disabled"
				:aria-label="label || placeholder || undefined"
				@input="handleInput"
				@compositionstart="isComposing = true"
				@compositionend="finishComposition"
				@focus="handleFocus"
				@blur="handleBlur"
				@keydown.enter="emit('enter', String(innerValue))"
			/>

			<button
				v-if="showPassword"
				type="button"
				class="ch-input__eye"
				:aria-label="isPasswordVisible ? '隐藏密码' : '显示密码'"
				@mousedown.prevent
				@click.prevent="isPasswordVisible = !isPasswordVisible"
			>
				<Transition
					name="ch-fade-scale"
					mode="out-in"
				>
					<span
						:key="String(isPasswordVisible)"
						class="ch-input__eye-icon"
						v-html="isPasswordVisible ? ICONS.eyeOff : ICONS.eye"
					>
					</span>
				</Transition>
			</button>

			<Transition
				name="ch-fade-scale"
			>
				<button
					v-if="canClear"
					type="button"
					class="ch-input__clear"
					aria-label="清除"
					@mousedown.prevent
					@click.prevent="clearValue"
					v-html="ICONS.x"
				>
				</button>
			</Transition>

			<span
				v-if="$slots.suffix"
				class="ch-input__affix"
			>
				<slot
					name="suffix"
				>
				</slot>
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

		<Transition
			name="ch-slide-down"
			mode="out-in"
		>
			<span
				v-if="error || hint"
				:key="error || hint"
				class="ch-field__msg"
			>
				{{ error || hint }}
			</span>
		</Transition>
	</label>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { RateLimitMode } from "@/types";

interface InputProps {
	modelValue?: string | number;
	label?: string;
	placeholder?: string;
	type?: string;
	clearable?: boolean;
	floating?: boolean;
	readonly?: boolean;
	showPassword?: boolean;
	disabled?: boolean;
	error?: string;
	hint?: string;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const props = withDefaults(defineProps<InputProps>(), {
	modelValue: "",
	label: "",
	placeholder: "",
	type: "text",
	error: "",
	hint: "",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	change: [value: string];
	trigger: [value: string];
	clear: [];
	enter: [value: string];
	focus: [];
	blur: [];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue<string | number>(() => props.modelValue, "", isPending);
const inputRef = ref<HTMLInputElement | null>(null);
const isFocused = ref(false);
const isComposing = ref(false);
const isPasswordVisible = ref(false);

const hasValue = computed(() => innerValue.value !== "" && innerValue.value !== null && innerValue.value !== undefined);

const canClear = computed(() => props.clearable && hasValue.value && !props.disabled && !props.readonly);

const inputType = computed(() => {
	if (!props.showPassword) {
		return props.type;
	}

	return isPasswordVisible.value ? "text" : "password";
});

/**
 * 按限流策略派发新值
 * @param value 输入值
 */
function commitValue(value: string): void {
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});
}

/**
 * 同步输入值，输入法组字期间只更新界面不派发事件
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	const value = (event.target as HTMLInputElement).value;
	innerValue.value = value;

	if (isComposing.value) {
		return;
	}

	emit("trigger", value);
	commitValue(value);
}

/**
 * 输入法组字结束后补发一次输入
 * @param event 组字结束事件
 */
function finishComposition(event: CompositionEvent): void {
	isComposing.value = false;
	handleInput(event);
}

/**
 * 记录聚焦状态
 */
function handleFocus(): void {
	isFocused.value = true;
	emit("focus");
}

/**
 * 记录失焦状态
 */
function handleBlur(): void {
	isFocused.value = false;
	emit("blur");
}

/**
 * 清空输入并保持焦点
 */
function clearValue(): void {
	innerValue.value = "";
	emit("update:modelValue", "");
	emit("change", "");
	emit("clear");

	if (inputRef.value) {
		inputRef.value.focus();
	}
}
</script>
