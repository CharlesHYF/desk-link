<!--
属性微调卡片组件，以检查器形式展示设计属性，智能体调整时数值滚动、字段高亮、预览平滑变化
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-fine"
		:class="{
			'is-dragging': draggingField !== null,
		}"
		@pointermove="handlePointerMove"
		@pointerup="endDrag"
		@pointerleave="endDrag"
	>
		<div
			class="ch-fine__layout"
		>
			<div
				class="ch-fine__panel"
			>
				<div
					class="ch-fine__head"
				>
					<span
						class="ch-fine__title"
					>
						{{ title }}
					</span>

					<button
						type="button"
						class="ch-fine__adjust"
						:class="{
							'is-busy': adjusting,
						}"
						:disabled="adjusting"
						:aria-busy="adjusting"
						@click="emit('adjust')"
					>
						<span
							class="ch-fine__adjust-icon"
							aria-hidden="true"
						>
							<span
								v-if="adjusting"
								class="ch-fine__spinner"
							>
							</span>

							<span
								v-else
								v-html="ICONS.spark"
							>
							</span>
						</span>

						<span>
							{{ adjusting ? "调整中" : "调整" }}
						</span>
					</button>
				</div>

				<div
					class="ch-fine__section"
				>
					<div
						class="ch-fine__section-title"
					>
						布局
					</div>

					<div
						class="ch-fine__segment"
						role="radiogroup"
						aria-label="布局"
					>
						<span
							class="ch-fine__segment-thumb"
							:style="{
								transform: `translate3d(${layoutIndex * 100}%, 0, 0)`,
							}"
							aria-hidden="true"
						>
						</span>

						<button
							v-for="option in LAYOUT_OPTIONS"
							:key="option.value"
							type="button"
							class="ch-fine__segment-item"
							:class="{
								'is-active': option.value === current.layout,
							}"
							role="radio"
							:aria-checked="option.value === current.layout"
							:aria-label="option.label"
							:title="option.label"
							@click="commitValue({ ...current, layout: option.value })"
						>
							<span
								class="ch-fine__segment-icon"
								v-html="option.svg"
							>
							</span>
						</button>

						<span
							v-if="isFlashing('layout')"
							:key="flash.key"
							class="ch-fine__flash"
							aria-hidden="true"
						>
						</span>
					</div>

					<div
						class="ch-fine__fields"
					>
						<div
							v-for="config in NUMBER_FIELDS"
							:key="config.key"
							class="ch-fine__field"
						>
							<span
								class="ch-fine__field-label"
								:class="{
									'is-active': draggingField === config.key,
								}"
								@pointerdown="handleLabelPointerDown(config, $event)"
							>
								{{ config.label }}
							</span>

							<input
								class="ch-fine__input"
								type="text"
								inputmode="numeric"
								:aria-label="config.label"
								:value="drafts[config.key] ?? String(Math.round(display[config.key]))"
								@focus="drafts[config.key] = String(current[config.key])"
								@input="drafts[config.key] = ($event.target as HTMLInputElement).value"
								@blur="commitDraft(config)"
								@keydown="handleInputKeyDown(config, $event)"
							/>

							<span
								v-if="config.unit"
								class="ch-fine__unit"
							>
								{{ config.unit }}
							</span>

							<span
								v-if="isFlashing(config.key)"
								:key="flash.key"
								class="ch-fine__flash"
								aria-hidden="true"
							>
							</span>
						</div>
					</div>
				</div>

				<label
					class="ch-fine__foot"
				>
					<span
						class="ch-fine__foot-label"
					>
						类型
					</span>

					<span
						class="ch-fine__select"
						:class="{
							'is-empty': current.type === '',
						}"
					>
						<select
							class="ch-fine__select-input"
							:value="current.type"
							aria-label="类型"
							@change="commitValue({ ...current, type: ($event.target as HTMLSelectElement).value })"
						>
							<option
								value=""
								disabled
							>
								选择类型
							</option>

							<option
								v-for="option in typeOptions"
								:key="option.value"
								:value="option.value"
							>
								{{ option.label }}
							</option>
						</select>

						<span
							class="ch-fine__select-icon"
							v-html="ICONS.chev"
						>
						</span>

						<span
							v-if="isFlashing('type')"
							:key="flash.key"
							class="ch-fine__flash"
							aria-hidden="true"
						>
						</span>
					</span>
				</label>
			</div>

			<div
				v-if="preview"
				class="ch-fine__preview"
				aria-hidden="true"
			>
				<div
					class="ch-fine__stage"
				>
					<div
						class="ch-fine__sample"
						:style="previewStyle"
					>
						<div
							:key="current.layout"
							class="ch-fine__blocks"
							:class="`ch-fine__blocks--${current.layout}`"
						>
							<span
								v-for="index in PREVIEW_BLOCK_COUNT"
								:key="index"
								class="ch-fine__block"
							>
							</span>
						</div>
					</div>
				</div>

				<div
					class="ch-fine__caption"
				>
					{{ `${typeLabel || "未选择类型"} · ${Math.round(display.width)} × ${Math.round(display.height)}` }}
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";

import { tweenValues } from "@/utils/chart";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { FineTuneLayout, FineTuneNumberField, FineTuneTypeOption, FineTuneValue } from "@/types";

interface FineTuneProps {
	title?: string;
	value?: FineTuneValue;
	defaultValue?: FineTuneValue;
	typeOptions?: FineTuneTypeOption[];
	adjusting?: boolean;
	preview?: boolean;
}

type FineTuneField = FineTuneNumberField | "layout" | "type";

type NumberValues = Record<FineTuneNumberField, number>;

interface NumberFieldConfig {
	key: FineTuneNumberField;
	label: string;
	min: number;
	max: number;
	unit?: string;
}

interface LayoutOption {
	value: FineTuneLayout;
	label: string;
	svg: string;
}

interface DragState {
	field: FineTuneNumberField;
	startX: number;
	startValue: number;
}

const DEFAULT_VALUE: FineTuneValue = {
	layout: "row",
	width: 324,
	height: 96,
	radius: 28,
	opacity: 100,
	type: "",
};

const MAX_SIZE = 9999;

const MAX_OPACITY = 100;

const NUMBER_FIELDS: NumberFieldConfig[] = [
	{
		key: "width",
		label: "宽",
		min: 1,
		max: MAX_SIZE,
	},

	{
		key: "height",
		label: "高",
		min: 1,
		max: MAX_SIZE,
	},

	{
		key: "radius",
		label: "圆角",
		min: 0,
		max: MAX_SIZE,
	},

	{
		key: "opacity",
		label: "不透明度",
		min: 0,
		max: MAX_OPACITY,
		unit: "%",
	},
];

const LAYOUT_OPTIONS: LayoutOption[] = [
	{
		value: "row",
		label: "横排",
		svg: `<svg viewBox="0 0 24 16" fill="none" stroke="currentColor" stroke-width="1.5"><circle cx="5" cy="8" r="2.5"/><circle cx="12" cy="8" r="2.5"/><circle cx="19" cy="8" r="2.5"/></svg>`,
	},

	{
		value: "column",
		label: "竖排",
		svg: `<svg viewBox="0 0 24 16" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="9" y="1.5" width="6" height="5.5" rx="1.5"/><rect x="9" y="9" width="6" height="5.5" rx="1.5"/></svg>`,
	},

	{
		value: "grid",
		label: "网格",
		svg: `<svg viewBox="0 0 24 16" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="5.5" y="1.5" width="5.5" height="5.5" rx="1.5"/><rect x="13" y="1.5" width="5.5" height="5.5" rx="1.5"/><rect x="5.5" y="9" width="5.5" height="5.5" rx="1.5"/><rect x="13" y="9" width="5.5" height="5.5" rx="1.5"/></svg>`,
	},
];

const NUMBER_KEYS: FineTuneNumberField[] = [
	"width",

	"height",

	"radius",

	"opacity",
];

const COMPARED_KEYS: FineTuneField[] = [
	"layout",

	"width",

	"height",

	"radius",

	"opacity",

	"type",
];

const PREVIEW_BLOCK_COUNT = 4;

const PREVIEW_SCALE = 0.5;

const TWEEN_MS = 720;

const FLASH_MS = 1200;

const KEY_STEP = 1;

const KEY_SHIFT_STEP = 10;

const DRAG_PX_PER_STEP = 2;

defineOptions({
	name: "ChFineTune",
});

const props = withDefaults(defineProps<FineTuneProps>(), {
	title: "",
	value: undefined,
	defaultValue: undefined,
	typeOptions: () => [],
	adjusting: false,
	preview: true,
});

const emit = defineEmits<{
	change: [value: FineTuneValue];
	adjust: [];
}>();

const innerValue = ref<FineTuneValue>(props.value ?? props.defaultValue ?? DEFAULT_VALUE);
const display = ref<NumberValues>(getNumberValues(innerValue.value));
const drafts = reactive<Partial<Record<FineTuneNumberField, string>>>({});
const flash = ref<{ fields: FineTuneField[]; key: number }>({
	fields: [],
	key: 0,
});
const draggingField = ref<FineTuneNumberField | null>(null);
let isInternalChange = false;
let dragState: DragState | null = null;
let cancelTween: () => void = () => undefined;
let flashTimer: number | undefined;

const current = computed<FineTuneValue>(() => innerValue.value);

const layoutIndex = computed(() => Math.max(0, LAYOUT_OPTIONS.findIndex((option) => option.value === current.value.layout)));

const typeLabel = computed(() => {
	let label = "";

	for (const option of props.typeOptions) {
		if (option.value === current.value.type) {
			label = option.label;
		}
	}

	return label;
});

const previewStyle = computed<Record<string, string>>(() => ({
	width: `${display.value.width * PREVIEW_SCALE}px`,
	height: `${display.value.height * PREVIEW_SCALE}px`,
	borderRadius: `${display.value.radius * PREVIEW_SCALE}px`,
	opacity: String(display.value.opacity / MAX_OPACITY),
}));

watch(() => props.value, (value) => {
	if (value !== undefined) {
		innerValue.value = value;
	}
});

watch(innerValue, (next, previous) => {
	const changed = getChangedFields(previous, next);
	const isInternal = isInternalChange;
	isInternalChange = false;

	if (changed.length === 0) {
		return;
	}

	cancelTween();

	if (isInternal) {
		display.value = getNumberValues(next);

		return;
	}

	const speed = getMotionSpeed();
	const from = display.value;
	const target = getNumberValues(next);
	const fromList: number[] = [];
	const targetList: number[] = [];

	for (const key of NUMBER_KEYS) {
		fromList.push(from[key]);
		targetList.push(target[key]);
		delete drafts[key];
	}

	cancelTween = tweenValues(fromList, targetList, TWEEN_MS * speed, (values) => {
		display.value = {
			width: values[0],
			height: values[1],
			radius: values[2],
			opacity: values[3],
		};
	});

	if (speed <= 0) {
		return;
	}

	window.clearTimeout(flashTimer);
	flash.value = {
		fields: changed,
		key: flash.value.key + 1,
	};
	flashTimer = window.setTimeout(() => {
		flash.value = {
			fields: [],
			key: flash.value.key,
		};
	}, FLASH_MS * speed);
});

onBeforeUnmount(() => {
	cancelTween();
	window.clearTimeout(flashTimer);
});

/**
 * 读取属性对象中的四个数值字段
 * @param value 属性对象
 */
function getNumberValues(value: FineTuneValue): NumberValues {
	return {
		width: value.width,
		height: value.height,
		radius: value.radius,
		opacity: value.opacity,
	};
}

/**
 * 对比新旧属性，返回发生变化的字段
 * @param previous 旧属性
 * @param next 新属性
 */
function getChangedFields(previous: FineTuneValue, next: FineTuneValue): FineTuneField[] {
	const changed: FineTuneField[] = [];

	for (const key of COMPARED_KEYS) {
		if (previous[key] !== next[key]) {
			changed.push(key);
		}
	}

	return changed;
}

/**
 * 把数值取整并限制在字段允许的范围内
 * @param config 字段配置
 * @param rawValue 原始数值
 */
function clampFieldValue(config: NumberFieldConfig, rawValue: number): number {
	return Math.min(config.max, Math.max(config.min, Math.round(rawValue)));
}

/**
 * 判断字段是否处于本次调整的高亮中
 * @param field 字段名
 */
function isFlashing(field: FineTuneField): boolean {
	return flash.value.fields.includes(field);
}

/**
 * 提交一次用户修改：更新内部值并派发变更事件，值未变化时跳过
 * @param next 新属性
 */
function commitValue(next: FineTuneValue): void {
	if (getChangedFields(innerValue.value, next).length === 0) {
		return;
	}

	isInternalChange = true;
	innerValue.value = next;
	emit("change", next);
}

/**
 * 把数值字段限制在合法范围后提交
 * @param config 字段配置
 * @param rawValue 原始数值
 */
function commitNumber(config: NumberFieldConfig, rawValue: number): void {
	commitValue({
		...innerValue.value,
		[config.key]: clampFieldValue(config, rawValue),
	});
}

/**
 * 结束输入框编辑：内容为合法数字时提交，否则恢复为上一次的合法值
 * @param config 字段配置
 */
function commitDraft(config: NumberFieldConfig): void {
	const draft = drafts[config.key];

	delete drafts[config.key];

	if (draft === undefined) {
		return;
	}

	const parsed = Number(draft.trim());

	if (draft.trim() === "" || Number.isNaN(parsed)) {
		return;
	}

	commitNumber(config, parsed);
}

/**
 * 处理数值输入框的回车提交与上下方向键增减
 * @param config 字段配置
 * @param event 键盘事件
 */
function handleInputKeyDown(config: NumberFieldConfig, event: KeyboardEvent): void {
	if (event.key === "Enter") {
		(event.currentTarget as HTMLInputElement).blur();

		return;
	}

	if (event.key !== "ArrowUp" && event.key !== "ArrowDown") {
		return;
	}

	event.preventDefault();

	const step = event.shiftKey ? KEY_SHIFT_STEP : KEY_STEP;
	const direction = event.key === "ArrowUp" ? 1 : -1;
	const nextValue = clampFieldValue(config, innerValue.value[config.key] + step * direction);

	commitNumber(config, nextValue);
	drafts[config.key] = String(nextValue);
}

/**
 * 在字段标签上按下指针，开始左右拖动调节数值
 * @param config 字段配置
 * @param event 指针事件
 */
function handleLabelPointerDown(config: NumberFieldConfig, event: PointerEvent): void {
	if (event.button !== 0) {
		return;
	}

	event.preventDefault();
	dragState = {
		field: config.key,
		startX: event.clientX,
		startValue: innerValue.value[config.key],
	};
	draggingField.value = config.key;
}

/**
 * 拖动标签时按水平位移换算数值
 * @param event 指针事件
 */
function handlePointerMove(event: PointerEvent): void {
	const drag = dragState;

	if (!drag) {
		return;
	}

	const config = NUMBER_FIELDS.find((field) => field.key === drag.field);

	if (!config) {
		return;
	}

	const steps = Math.round((event.clientX - drag.startX) / DRAG_PX_PER_STEP);

	commitNumber(config, drag.startValue + steps);
}

/**
 * 结束标签拖动，指针抬起或离开组件时调用
 */
function endDrag(): void {
	if (!dragState) {
		return;
	}

	dragState = null;
	draggingField.value = null;
}
</script>
