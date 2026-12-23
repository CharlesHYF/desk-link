<!--
多行文本域，支持自适应行数、字数统计、清空、只读与快捷键提交，可对变更事件限流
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
		}"
	>
		<span
			v-if="label"
			class="ch-field__label"
		>
			{{ label }}
		</span>

		<span
			class="ch-input ch-input--area"
			:class="{
				'is-resize': Boolean(resize),
				'is-resize-both': resize === 'both',
				'has-clear': clearable,
			}"
		>
			<textarea
				ref="textareaRef"
				class="ch-input__el"
				:rows="rows"
				:value="innerValue"
				:placeholder="placeholder"
				:maxlength="maxlength"
				:readonly="readonly"
				:disabled="disabled"
				:aria-label="label || placeholder || undefined"
				@input="handleInput"
				@keydown="handleKeydown"
				@compositionstart="isComposing = true"
				@compositionend="finishComposition"
				@focus="isFocused = true"
				@blur="isFocused = false"
			>
			</textarea>

			<Transition
				name="ch-fade-scale"
			>
				<button
					v-if="canClear"
					type="button"
					class="ch-input__clear"
					aria-label="清空"
					@mousedown.prevent
					@click.prevent="clearValue"
					v-html="ICONS.x"
				>
				</button>
			</Transition>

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
			class="ch-field__foot"
		>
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

			<span
				v-if="shortcutText || maxlength"
				class="ch-field__extra"
			>
				<span
					v-if="shortcutText"
					class="ch-field__kbd"
				>
					{{ shortcutText }}
				</span>

				<span
					v-if="maxlength"
					class="ch-field__count"
					:class="{
						'is-near': characterCount >= maxlength * NEAR_LIMIT_RATIO,
						'is-full': characterCount >= maxlength,
					}"
				>
					{{ characterCount }} / {{ maxlength }}
				</span>
			</span>
		</span>
	</label>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { RateLimitMode } from "@/types";

interface TextareaProps {
	modelValue?: string;
	label?: string;
	placeholder?: string;
	rows?: number;
	maxRows?: number;
	maxlength?: number;
	autosize?: boolean;
	resize?: boolean | "both";
	clearable?: boolean;
	readonly?: boolean;
	disabled?: boolean;
	error?: string;
	hint?: string;
	submitKey?: "" | "enter" | "mod+enter";
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const NEAR_LIMIT_RATIO = 0.85;

const FALLBACK_LINE_HEIGHT = 22;

const MAC_PLATFORM_PATTERN = /Mac/;

const props = withDefaults(defineProps<TextareaProps>(), {
	modelValue: "",
	label: "",
	placeholder: "",
	rows: 3,
	maxRows: 0,
	maxlength: undefined,
	autosize: true,
	resize: false,
	error: "",
	hint: "",
	submitKey: "",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	change: [value: string];
	trigger: [value: string];
	submit: [value: string];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue(() => props.modelValue, "", isPending);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const isFocused = ref(false);
const isComposing = ref(false);

const canClear = computed(() => props.clearable && Boolean(innerValue.value) && !props.disabled && !props.readonly);

const characterCount = computed(() => (innerValue.value || "").length);

const shortcutText = computed(() => {
	if (props.submitKey === "mod+enter") {
		const isMac = typeof navigator !== "undefined" && MAC_PLATFORM_PATTERN.test(navigator.platform);

		return `${isMac ? "⌘" : "Ctrl"} + Enter 提交`;
	}

	if (props.submitKey === "enter") {
		return "Enter 提交 · Shift + Enter 换行";
	}

	return "";
});

watch(innerValue, () => {
	void nextTick(fitHeight);
});

onMounted(() => {
	void nextTick(fitHeight);
});

/**
 * 按内容计算高度，限制在最小行数与最大行数之间
 */
function fitHeight(): void {
	const textarea = textareaRef.value;

	if (!textarea) {
		return;
	}

	const lineHeight = Number.parseFloat(getComputedStyle(textarea).lineHeight) || FALLBACK_LINE_HEIGHT;
	textarea.style.minHeight = `${lineHeight * props.rows}px`;

	if (!props.autosize) {
		return;
	}

	const maxHeight = props.maxRows ? lineHeight * props.maxRows : Number.POSITIVE_INFINITY;
	const previousHeight = textarea.offsetHeight;
	textarea.style.height = "auto";
	const nextHeight = Math.min(Math.max(textarea.scrollHeight, lineHeight * props.rows), maxHeight);
	textarea.style.height = `${previousHeight}px`;
	void textarea.offsetHeight;
	textarea.style.height = `${nextHeight}px`;
}

/**
 * 同步输入值，输入法组字期间只更新界面不派发事件
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	const value = (event.target as HTMLTextAreaElement).value;
	innerValue.value = value;
	fitHeight();

	if (isComposing.value) {
		return;
	}

	emit("trigger", value);
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});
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
 * 按配置的快捷键提交内容
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (!props.submitKey || event.key !== "Enter" || isComposing.value || event.isComposing) {
		return;
	}

	const hasModifier = event.metaKey || event.ctrlKey;
	const isEnterSubmit = props.submitKey === "enter" && !event.shiftKey && !hasModifier;
	const isModSubmit = props.submitKey === "mod+enter" && hasModifier;

	if (isEnterSubmit || isModSubmit) {
		event.preventDefault();
		emit("submit", innerValue.value);
	}
}

/**
 * 清空内容并保持焦点
 */
function clearValue(): void {
	innerValue.value = "";
	emit("update:modelValue", "");
	emit("change", "");
	void nextTick(fitHeight);

	if (textareaRef.value) {
		textareaRef.value.focus();
	}
}
</script>
