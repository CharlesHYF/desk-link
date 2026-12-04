<!--
下拉选择器，支持搜索、多选、禁用选项、清空，手机上切换为底部弹层
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-select"
		:class="{
			'is-open': isOpen,
			'is-disabled': disabled,
			'is-multiple': multiple,
		}"
	>
		<span
			v-if="label"
			class="ch-field__label"
		>
			{{ label }}
		</span>

		<div
			class="ch-select__box"
		>
			<div
				ref="triggerRef"
				class="ch-select__trigger"
				role="combobox"
				:tabindex="filterable ? -1 : 0"
				:aria-expanded="isOpen"
				aria-haspopup="listbox"
				@click="toggleMenu"
				@keydown="handleKeydown"
			>
				<span
					v-if="icon"
					class="ch-select__icon"
					v-html="icon"
				>
				</span>

				<div
					class="ch-select__values"
				>
					<TransitionGroup
						v-if="multiple"
						name="ch-pop"
					>
						<span
							v-for="option in selectedOptions"
							:key="String(option.value)"
							class="ch-tag ch-tag--primary ch-select__tag"
						>
							{{ option.label }}

							<button
								type="button"
								class="ch-tag__close"
								aria-label="移除"
								@click.stop="pickOption(option)"
								v-html="ICONS.x"
							>
							</button>
						</span>
					</TransitionGroup>

					<input
						v-if="filterable"
						ref="filterInputRef"
						v-model="query"
						class="ch-select__search"
						:class="{
							'has-value': !multiple && singleOption,
						}"
						:placeholder="placeholderText"
						:disabled="disabled"
						:readonly="isSheet"
						autocomplete="off"
					/>

					<span
						v-else-if="!multiple || !selectedOptions.length"
						:class="{
							'ch-select__ph': !singleOption,
						}"
					>
						{{ singleOption ? singleOption.label : placeholder }}
					</span>
				</div>

				<Transition
					name="ch-fade-scale"
					mode="out-in"
				>
					<button
						v-if="clearable && hasValue && !disabled"
						key="clear"
						type="button"
						class="ch-select__clear"
						aria-label="清空"
						@click.stop="clearValue"
						v-html="ICONS.x"
					>
					</button>

					<span
						v-else
						key="arrow"
						class="ch-select__arrow"
						v-html="ICONS.chev"
					>
					</span>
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
			</div>
		</div>

		<Teleport
			to="body"
		>
			<Transition
				name="ch-dropdown"
			>
				<ul
					v-if="isOpen && !isSheet"
					ref="menuRef"
					class="ch-select__menu is-fixed"
					:class="{
						'is-up': isUp,
					}"
					:style="floatingStyle"
					role="listbox"
					@mousedown="keepFocus"
				>
					<li
						v-if="searchable"
						class="ch-select__msearch"
					>
						<span
							v-html="ICONS.search"
						>
						</span>

						<input
							ref="menuInputRef"
							v-model="query"
							:placeholder="searchPlaceholder"
							autocomplete="off"
							@keydown="handleKeydown"
						/>
					</li>

					<li
						v-if="!visibleOptions.length"
						class="ch-select__empty"
					>
						{{ noMatchText }}
					</li>

					<li
						v-for="(option, optionIndex) in visibleOptions"
						:key="String(option.value)"
						role="option"
						:aria-selected="isSelected(option)"
						class="ch-select__opt"
						:class="{
							'is-active': isSelected(option),
							'is-hover': optionIndex === hoverIndex,
							'is-disabled': option.disabled,
						}"
						:style="{
							animationDelay: `${optionIndex * OPTION_STAGGER_MS}ms`,
						}"
						@mouseenter="hoverIndex = optionIndex"
						@click="pickOption(option)"
					>
						<span
							v-if="multiple"
							class="ch-select__check"
						>
							<span
								v-if="isSelected(option)"
								class="ch-select__check-icon"
								v-html="ICONS.check"
							>
							</span>
						</span>

						<span
							class="ch-select__opt-main"
						>
							<template
								v-for="(part, partIndex) in splitHighlight(option.label, query)"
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

						<span
							v-if="!multiple && isSelected(option)"
							class="ch-select__check-icon"
							v-html="ICONS.check"
						>
						</span>
					</li>
				</ul>
			</Transition>

			<Transition
				name="ch-fade"
			>
				<div
					v-if="isOpen && isSheet"
					class="ch-overlay"
					@click="closeMenu"
				>
				</div>
			</Transition>

			<Transition
				name="ch-sheet"
			>
				<div
					v-if="isOpen && isSheet"
					class="ch-sheet"
					role="listbox"
				>
					<div
						class="ch-sheet__grip"
					>
					</div>

					<div
						class="ch-sheet__title"
					>
						{{ label || placeholder }}

						<template
							v-if="multiple"
						>
							· 已选 {{ selectedOptions.length }}
						</template>
					</div>

					<input
						v-if="filterable || searchable"
						ref="sheetInputRef"
						v-model="query"
						class="ch-select__search"
						:placeholder="searchPlaceholder"
						autocomplete="off"
					/>

					<div
						v-if="!visibleOptions.length"
						class="ch-select__empty"
					>
						{{ noMatchText }}
					</div>

					<div
						v-for="(option, optionIndex) in visibleOptions"
						:key="String(option.value)"
						class="ch-select__opt"
						:class="{
							'is-active': isSelected(option),
							'is-disabled': option.disabled,
						}"
						:style="{
							animationDelay: `${SHEET_STAGGER_BASE_MS + optionIndex * SHEET_STAGGER_MS}ms`,
						}"
						@click="pickOption(option)"
					>
						<span
							class="ch-select__opt-main"
						>
							{{ option.label }}

							<small
								v-if="option.desc"
							>
								{{ option.desc }}
							</small>
						</span>

						<span
							v-if="isSelected(option)"
							class="ch-select__check-icon"
							v-html="ICONS.check"
						>
						</span>
					</div>
				</div>
			</Transition>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useFloating } from "@/composables/useFloating";
import { useMediaQuery } from "@/composables/useMediaQuery";
import { useScrollLock } from "@/composables/useOverlay";
import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS, MOBILE_MEDIA_QUERY } from "@/constants";
import { ICONS } from "@/utils/icons";
import { matchesOption, normalizeOptions, splitHighlight } from "@/utils/option";

import type { OptionItem, OptionSource, OptionValue, RateLimitMode } from "@/types";

type SelectValue = OptionValue | OptionValue[] | null;

interface SelectProps {
	modelValue?: SelectValue;
	options?: OptionSource[];
	label?: string;
	placeholder?: string;
	disabled?: boolean;
	filterable?: boolean;
	searchable?: boolean;
	icon?: string;
	searchPlaceholder?: string;
	multiple?: boolean;
	clearable?: boolean;
	noMatchText?: string;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const OPTION_STAGGER_MS = 18;

const SHEET_STAGGER_BASE_MS = 60;

const SHEET_STAGGER_MS = 22;

const MENU_MAX_HEIGHT = 264;

const SEARCH_FOCUS_DELAY_MS = 30;

const props = withDefaults(defineProps<SelectProps>(), {
	modelValue: undefined,
	options: () => [],
	placeholder: "请选择",
	searchPlaceholder: "搜索…",
	noMatchText: "无匹配选项",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: SelectValue];
	change: [value: SelectValue];
	trigger: [value: SelectValue];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue<SelectValue>(() => props.modelValue, props.multiple ? [] : null, isPending);
const isSheet = useMediaQuery(MOBILE_MEDIA_QUERY);
const query = ref("");
const isOpen = ref(false);
const hoverIndex = ref(-1);
const rootRef = ref<HTMLElement | null>(null);
const triggerRef = ref<HTMLElement | null>(null);
const menuRef = ref<HTMLElement | null>(null);
const filterInputRef = ref<HTMLInputElement | null>(null);
const menuInputRef = ref<HTMLInputElement | null>(null);
const sheetInputRef = ref<HTMLInputElement | null>(null);
const { floatingStyle, isUp, updatePosition } = useFloating(triggerRef, menuRef, () => isOpen.value && !isSheet.value, {
	shouldMatchWidth: true,
	maxHeight: MENU_MAX_HEIGHT,
});

const normalizedOptions = computed<OptionItem[]>(() => normalizeOptions(props.options));

const visibleOptions = computed<OptionItem[]>(() => {
	const matched: OptionItem[] = [];

	for (const option of normalizedOptions.value) {
		if (matchesOption(option, query.value)) {
			matched.push(option);
		}
	}

	return matched;
});

const selectedValues = computed<OptionValue[]>(() => {
	if (Array.isArray(innerValue.value)) {
		return innerValue.value;
	}

	return [];
});

const singleOption = computed<OptionItem | null>(() => {
	if (props.multiple) {
		return null;
	}

	return normalizedOptions.value.find((option) => option.value === innerValue.value) ?? null;
});

const selectedOptions = computed<OptionItem[]>(() => {
	const selected: OptionItem[] = [];

	for (const value of selectedValues.value) {
		const option = normalizedOptions.value.find((item) => item.value === value);
		selected.push(option ?? {
			label: String(value),
			value,
		});
	}

	return selected;
});

const hasValue = computed(() => {
	if (props.multiple) {
		return selectedValues.value.length > 0;
	}

	return innerValue.value !== null && innerValue.value !== undefined && innerValue.value !== "";
});

const placeholderText = computed(() => {
	if (props.multiple) {
		return selectedOptions.value.length ? "" : props.placeholder;
	}

	return singleOption.value ? singleOption.value.label : props.placeholder;
});

useScrollLock(() => isOpen.value && isSheet.value);

watch(query, (keyword) => {
	hoverIndex.value = visibleOptions.value.length ? 0 : -1;

	if (keyword) {
		openMenu();
	}

	void nextTick(updatePosition);
});

watch(selectedOptions, () => {
	void nextTick(updatePosition);
});

onMounted(() => {
	document.addEventListener("pointerdown", closeOnOutside);
});

onBeforeUnmount(() => {
	document.removeEventListener("pointerdown", closeOnOutside);
});

/**
 * 判断选项是否已选中
 * @param option 选项
 */
function isSelected(option: OptionItem): boolean {
	if (props.multiple) {
		return selectedValues.value.includes(option.value);
	}

	return option.value === innerValue.value;
}

/**
 * 展开菜单并聚焦对应的搜索框
 */
function openMenu(): void {
	if (props.disabled || isOpen.value) {
		return;
	}

	isOpen.value = true;
	hoverIndex.value = visibleOptions.value.findIndex(isSelected);

	if (isSheet.value && (props.filterable || props.searchable)) {
		void nextTick(() => {
			sheetInputRef.value?.focus();
		});

		return;
	}

	if (props.searchable) {
		void nextTick(() => {
			setTimeout(() => {
				menuInputRef.value?.focus();
			}, SEARCH_FOCUS_DELAY_MS);
		});
	}
}

/**
 * 收起菜单并清空搜索词
 */
function closeMenu(): void {
	isOpen.value = false;
	query.value = "";
}

/**
 * 点击触发器时切换菜单，可输入模式下聚焦输入框
 */
function toggleMenu(): void {
	if (props.disabled) {
		return;
	}

	if (props.filterable && !isSheet.value) {
		filterInputRef.value?.focus();
		openMenu();

		return;
	}

	if (isOpen.value) {
		closeMenu();

		return;
	}

	openMenu();
}

/**
 * 菜单内按下鼠标时保持输入框焦点
 * @param event 鼠标事件
 */
function keepFocus(event: MouseEvent): void {
	const target = event.target as HTMLElement;

	if (target.tagName !== "INPUT") {
		event.preventDefault();
	}
}

/**
 * 点击组件与菜单之外的区域时收起
 * @param event 指针事件
 */
function closeOnOutside(event: PointerEvent): void {
	if (!isOpen.value || isSheet.value) {
		return;
	}

	const target = event.target as Node;
	const isInsideRoot = Boolean(rootRef.value && rootRef.value.contains(target));
	const isInsideMenu = Boolean(menuRef.value && menuRef.value.contains(target));

	if (!isInsideRoot && !isInsideMenu) {
		closeMenu();
	}
}

/**
 * 更新选中值，立即刷新界面并按限流策略派发事件
 * @param value 新值
 */
function commitValue(value: SelectValue): void {
	innerValue.value = value;
	emit("trigger", value);
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});
}

/**
 * 选择或取消选择一个选项
 * @param option 选项
 */
function pickOption(option: OptionItem): void {
	if (option.disabled) {
		return;
	}

	if (!props.multiple) {
		commitValue(option.value);
		closeMenu();

		return;
	}

	const nextValues: OptionValue[] = [];
	let isRemoved = false;

	for (const value of selectedValues.value) {
		if (value === option.value) {
			isRemoved = true;
			continue;
		}

		nextValues.push(value);
	}

	if (!isRemoved) {
		nextValues.push(option.value);
	}

	commitValue(nextValues);
	query.value = "";

	if (props.filterable && !isSheet.value) {
		filterInputRef.value?.focus();
	}
}

/**
 * 清空已选值
 */
function clearValue(): void {
	commitValue(props.multiple ? [] : null);
}

/**
 * 键盘上下选择、回车确认、Esc 收起、退格删除最后一个标签
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	const optionCount = visibleOptions.value.length;

	if (event.key === "ArrowDown" || event.key === "ArrowUp") {
		event.preventDefault();

		if (!isOpen.value) {
			openMenu();

			return;
		}

		if (optionCount) {
			const step = event.key === "ArrowDown" ? 1 : -1;
			hoverIndex.value = (hoverIndex.value + step + optionCount) % optionCount;
		}

		return;
	}

	if (event.key === "Enter") {
		event.preventDefault();

		if (!isOpen.value) {
			openMenu();

			return;
		}

		const hovered = visibleOptions.value[hoverIndex.value];

		if (hovered) {
			pickOption(hovered);
		}

		return;
	}

	if (event.key === "Escape") {
		closeMenu();

		return;
	}

	if (event.key === "Backspace" && props.multiple && !query.value && selectedValues.value.length) {
		commitValue(selectedValues.value.slice(0, -1));

		return;
	}

	const target = event.target as HTMLElement;

	if (event.key === " " && !props.filterable && target.tagName !== "INPUT") {
		event.preventDefault();
		toggleMenu();
	}
}
</script>
