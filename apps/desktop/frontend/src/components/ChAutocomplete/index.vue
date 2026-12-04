<!--
搜索输入，支持同步或异步建议、关键字高亮与键盘选择，默认对搜索请求防抖
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-ac"
		@keydown="handleKeydown"
	>
		<label
			class="ch-field"
			:class="{
				'is-focused': isFocused,
				'is-disabled': disabled,
			}"
		>
			<span
				v-if="label"
				class="ch-field__label"
			>
				{{ label }}
			</span>

			<span
				ref="boxRef"
				class="ch-input"
			>
				<span
					class="ch-input__affix"
					v-html="ICONS.search"
				>
				</span>

				<input
					ref="inputRef"
					class="ch-input__el"
					:value="innerValue"
					:placeholder="placeholder"
					:disabled="disabled"
					role="combobox"
					:aria-label="label || placeholder || '搜索'"
					:aria-expanded="isMenuVisible"
					autocomplete="off"
					@input="handleInput"
					@focus="handleFocus"
					@blur="handleBlur"
					@compositionstart="isComposing = true"
					@compositionend="finishComposition"
				/>

				<Transition
					name="ch-fade-scale"
					mode="out-in"
				>
					<span
						v-if="isLoading"
						key="loading"
						class="ch-spinner ch-spinner--xs"
					>
					</span>

					<button
						v-else-if="clearable && innerValue"
						key="clear"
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
					v-if="isPending"
					:key="pendingKey"
					class="ch-pending"
					:style="{
						animationDuration: `${rateMs}ms`,
					}"
				>
				</span>
			</span>
		</label>

		<Teleport
			to="body"
		>
			<Transition
				name="ch-dropdown"
			>
				<ul
					v-if="isMenuVisible"
					ref="menuRef"
					class="ch-select__menu is-fixed"
					:class="{
						'is-up': isUp,
					}"
					:style="floatingStyle"
					role="listbox"
					@mousedown.prevent
				>
					<li
						v-if="!results.length"
						class="ch-select__empty"
					>
						{{ emptyText }}
					</li>

					<li
						v-for="(option, optionIndex) in results"
						:key="`${String(option.value)}-${optionIndex}`"
						role="option"
						class="ch-select__opt"
						:class="{
							'is-hover': optionIndex === hoverIndex,
						}"
						:style="{
							animationDelay: `${optionIndex * OPTION_STAGGER_MS}ms`,
						}"
						@mouseenter="hoverIndex = optionIndex"
						@click="pickOption(option)"
					>
						<span
							class="ch-select__opt-main"
						>
							<template
								v-for="(part, partIndex) in splitHighlight(option.label, innerValue)"
								:key="partIndex"
							>
								<mark
									v-if="part.isMatch"
									class="ch-hl"
								>
									{{ part.text }}
								</mark>

								<template
									v-else
								>
									{{ part.text }}
								</template>
							</template>

							<small
								v-if="option.desc"
							>
								{{ option.desc }}
							</small>
						</span>
					</li>
				</ul>
			</Transition>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import { useFloating } from "@/composables/useFloating";
import { useRateLimit } from "@/composables/useRateLimit";
import { matchesOption, normalizeOptions, splitHighlight } from "@/utils/option";
import { ICONS } from "@/utils/icons";

import type { OptionItem, OptionSource, RateLimitMode } from "@/types";

type SuggestionLoader = (query: string) => OptionSource[] | Promise<OptionSource[]>;

interface AutocompleteProps {
	modelValue?: string;
	label?: string;
	placeholder?: string;
	suggestions?: OptionSource[] | SuggestionLoader;
	minChars?: number;
	clearable?: boolean;
	emptyText?: string;
	disabled?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const OPTION_STAGGER_MS = 18;

const MENU_MAX_HEIGHT = 264;

const props = withDefaults(defineProps<AutocompleteProps>(), {
	modelValue: "",
	label: "",
	placeholder: "",
	suggestions: () => [],
	minChars: 0,
	clearable: true,
	emptyText: "无匹配结果",
	rateLimit: "debounce",
	rateMs: 250,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	select: [option: OptionItem];
	search: [query: string];
	trigger: [query: string];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = ref(props.modelValue || "");
const results = ref<OptionItem[]>([]);
const isLoading = ref(false);
const isOpen = ref(false);
const isFocused = ref(false);
const isComposing = ref(false);
const hoverIndex = ref(-1);
const boxRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);
const menuRef = ref<HTMLElement | null>(null);
let requestSequence = 0;

const isMenuVisible = computed(() => {
	if (!isOpen.value) {
		return false;
	}

	if (results.value.length) {
		return true;
	}

	return !isLoading.value && innerValue.value !== "" && innerValue.value.length >= props.minChars;
});

const { floatingStyle, isUp, updatePosition } = useFloating(boxRef, menuRef, () => isMenuVisible.value, {
	shouldMatchWidth: true,
	maxHeight: MENU_MAX_HEIGHT,
});

watch(() => props.modelValue, (value) => {
	if (value !== innerValue.value) {
		innerValue.value = value || "";
	}
});

watch(results, () => {
	void nextTick(updatePosition);
});

/**
 * 查询建议列表，异步结果按请求序号丢弃过期响应
 * @param query 关键字
 */
function searchSuggestions(query: string): void {
	emit("search", query);

	if (query.length < props.minChars) {
		results.value = [];
		isLoading.value = false;

		return;
	}

	if (typeof props.suggestions === "function") {
		requestSequence++;
		const currentSequence = requestSequence;
		isLoading.value = true;
		Promise.resolve(props.suggestions(query)).then((options) => {
			if (currentSequence !== requestSequence) {
				return;
			}

			results.value = normalizeOptions(options || []);
			isLoading.value = false;
			hoverIndex.value = results.value.length ? 0 : -1;
		}).catch(() => {
			if (currentSequence === requestSequence) {
				results.value = [];
				isLoading.value = false;
			}
		});

		return;
	}

	const matched: OptionItem[] = [];

	for (const option of normalizeOptions(props.suggestions)) {
		if (matchesOption(option, query)) {
			matched.push(option);
		}
	}

	results.value = matched;
	hoverIndex.value = matched.length ? 0 : -1;
}

/**
 * 输入时立即回显并按限流策略发起搜索
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	const value = (event.target as HTMLInputElement).value;
	innerValue.value = value;
	emit("update:modelValue", value);

	if (isComposing.value) {
		return;
	}

	isOpen.value = true;
	emit("trigger", value);

	if (typeof props.suggestions === "function" && value.length >= props.minChars) {
		isLoading.value = true;
	}

	run(() => {
		searchSuggestions(value);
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
 * 聚焦时展开并刷新建议
 */
function handleFocus(): void {
	isFocused.value = true;

	if (innerValue.value.length >= props.minChars) {
		isOpen.value = true;
		searchSuggestions(innerValue.value);
	}
}

/**
 * 失焦时收起建议
 */
function handleBlur(): void {
	isFocused.value = false;
	isOpen.value = false;
}

/**
 * 选择建议项
 * @param option 建议项
 */
function pickOption(option: OptionItem): void {
	innerValue.value = option.label;
	emit("update:modelValue", option.label);
	emit("select", option);
	isOpen.value = false;
}

/**
 * 清空关键字并保持焦点
 */
function clearValue(): void {
	innerValue.value = "";
	emit("update:modelValue", "");

	if (inputRef.value) {
		inputRef.value.focus();
	}

	searchSuggestions("");
}

/**
 * 键盘上下切换建议、回车选择、Esc 收起
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	const resultCount = results.value.length;

	if ((event.key === "ArrowDown" || event.key === "ArrowUp") && resultCount) {
		event.preventDefault();
		isOpen.value = true;
		const step = event.key === "ArrowDown" ? 1 : -1;
		hoverIndex.value = (hoverIndex.value + step + resultCount) % resultCount;

		return;
	}

	const hovered = results.value[hoverIndex.value];

	if (event.key === "Enter" && isOpen.value && hovered) {
		event.preventDefault();
		pickOption(hovered);

		return;
	}

	if (event.key === "Escape") {
		isOpen.value = false;
	}
}
</script>
