<!--
时间选择器，滚动吸附的时分秒列，支持分钟步长与开始结束范围，手机上为底部弹层
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-dp"
		:class="{
			'is-open': isOpen,
		}"
	>
		<div
			class="ch-select__trigger ch-dp__trigger"
			:class="{
				'is-disabled': disabled,
			}"
			:tabindex="disabled ? -1 : 0"
			role="button"
			aria-haspopup="dialog"
			:aria-expanded="isOpen"
			@click="togglePanel"
			@keydown.enter.prevent="togglePanel"
			@keydown.space.prevent="togglePanel"
		>
			<span
				class="ch-select__icon"
				v-html="ICONS.clock"
			>
			</span>

			<span
				class="ch-dp__val"
			>
				<span
					class="ch-dp__part"
					:class="{
						'is-ph': !valueParts[0],
						'is-active': isRange && isOpen && activeSide === 0,
					}"
				>
					{{ valueParts[0] || placeholderParts[0] }}
				</span>

				<template
					v-if="isRange"
				>
					<span
						class="ch-dp__arrow"
					>
						→
					</span>

					<span
						class="ch-dp__part"
						:class="{
							'is-ph': !valueParts[1],
							'is-active': isOpen && activeSide === 1,
						}"
					>
						{{ valueParts[1] || placeholderParts[1] }}
					</span>
				</template>
			</span>

			<button
				v-if="modelValue && !disabled"
				type="button"
				class="ch-select__clear"
				aria-label="清空"
				@click.stop="clearValue"
				v-html="ICONS.x"
			>
			</button>
		</div>

		<Teleport
			to="body"
		>
			<div
				v-if="isRendered"
				ref="panelRef"
				class="ch-pop ch-tp"
				:class="{
					'is-in': isShown,
					'is-out': isLeaving,
					'is-sheet': isSheet,
					'is-up': isUp && !isSheet,
				}"
				:style="isSheet ? undefined : floatingStyle"
				role="dialog"
				aria-label="选择时间"
			>
				<div
					v-if="isRange"
					class="ch-tp__tabs"
				>
					<button
						type="button"
						:class="{
							'is-on': activeSide === 0,
						}"
						@click="switchSide(0)"
					>
						开始
					</button>

					<button
						type="button"
						:class="{
							'is-on': activeSide === 1,
						}"
						@click="switchSide(1)"
					>
						结束
					</button>

					<span
						class="ch-tp__ink"
						:style="{
							transform: `translateX(${activeSide * FULL_PERCENT}%)`,
						}"
					>
					</span>
				</div>

				<div
					class="ch-tp__cols"
				>
					<div
						class="ch-tp__lens"
					>
					</div>

					<div
						v-for="(column, columnIndex) in columns"
						:key="column.unit"
						:ref="(element) => setColumnElement(element, columnIndex)"
						class="ch-tp__col"
						:data-col="column.unit"
					>
						<button
							v-for="cellValue in column.values"
							:key="cellValue"
							type="button"
							class="ch-tp__cell"
							:class="{
								'is-on': cellValue === currentTime[column.unit],
							}"
							:data-value="cellValue"
							@click="pickCell(column.unit, cellValue)"
						>
							{{ padNumber(cellValue) }}
						</button>
					</div>
				</div>

				<div
					class="ch-cal__foot"
				>
					<button
						type="button"
						class="ch-cal__chip"
						@click="pickNow"
					>
						此刻
					</button>

					<span
						class="ch-cal__hint"
					>
						{{ hintText }}
					</span>

					<ChButton
						size="sm"
						class="ch-tp__ok"
						@click="confirmTime"
					>
						确定
					</ChButton>
				</div>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";

import { useFloating } from "@/composables/useFloating";
import { useMediaQuery } from "@/composables/useMediaQuery";
import { MOBILE_MEDIA_QUERY } from "@/constants";
import ChButton from "@/components/ChButton/index.vue";
import { formatTime, getAlignedNow, padNumber, parseTime } from "@/utils/date";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { TimeValue } from "@/utils/date";
import type { PickerSide } from "@/types";

type TimeUnit = keyof TimeValue;

interface TimePickerProps {
	modelValue?: string;
	mode?: "time" | "range";
	placeholder?: string;
	disabled?: boolean;
	step?: number | string;
	seconds?: boolean;
}

interface TimeColumn {
	unit: TimeUnit;
	values: number[];
}

const HOURS_PER_DAY = 24;

const MINUTES_PER_HOUR = 60;

const LAST_HOUR = 23;

const FULL_PERCENT = 100;

const HALF = 0.5;

const PANEL_LEAVE_MS = 260;

const PANEL_GAP = 8;

const props = withDefaults(defineProps<TimePickerProps>(), {
	modelValue: "",
	mode: "time",
	placeholder: "",
	disabled: false,
	step: 1,
	seconds: false,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	change: [value: string];
}>();

const rootRef = ref<HTMLElement | null>(null);
const panelRef = ref<HTMLElement | null>(null);
const columnElements: Array<HTMLElement | null> = [];
const isSheet = useMediaQuery(MOBILE_MEDIA_QUERY);
const isOpen = ref(false);
const isRendered = ref(false);
const isShown = ref(false);
const isLeaving = ref(false);
const activeSide = ref<PickerSide>(0);
const times = ref<[TimeValue, TimeValue]>([
	createEmptyTime(),
	createEmptyTime(),
]);
let leaveTimer: ReturnType<typeof setTimeout> | null = null;
const { floatingStyle, isUp } = useFloating(rootRef, panelRef, () => isRendered.value && !isSheet.value, {
	gap: PANEL_GAP,
});

const isRange = computed(() => props.mode === "range");

const minuteStep = computed(() => Math.max(1, Number(props.step) || 1));

const valueParts = computed(() => (props.modelValue || "").split(","));

const placeholderParts = computed(() => {
	const fallback = isRange.value ? "开始,结束" : "请选择";
	const parts = (props.placeholder || fallback).split(",");

	return [parts[0], parts[1] || parts[0]];
});

const columns = computed<TimeColumn[]>(() => {
	const result: TimeColumn[] = [
		{
			unit: "hour",
			values: buildSequence(HOURS_PER_DAY, 1),
		},

		{
			unit: "minute",
			values: buildSequence(MINUTES_PER_HOUR, minuteStep.value),
		},
	];

	if (props.seconds) {
		result.push({
			unit: "second",
			values: buildSequence(MINUTES_PER_HOUR, 1),
		});
	}

	return result;
});

const currentTime = computed(() => times.value[activeSide.value]);

const hintText = computed(() => {
	const startText = formatTime(times.value[0], props.seconds);

	if (!isRange.value) {
		return startText;
	}

	return `${startText} → ${formatTime(times.value[1], props.seconds)}`;
});

onMounted(() => {
	document.addEventListener("pointerdown", closeOnOutside);
	window.addEventListener("keydown", closeOnEscape);
});

onBeforeUnmount(() => {
	document.removeEventListener("pointerdown", closeOnOutside);
	window.removeEventListener("keydown", closeOnEscape);

	if (leaveTimer !== null) {
		clearTimeout(leaveTimer);
	}
});

/**
 * 创建 00:00:00 时间
 */
function createEmptyTime(): TimeValue {
	return {
		hour: 0,
		minute: 0,
		second: 0,
	};
}

/**
 * 生成按步长递增的数值序列
 * @param count 上限（不含）
 * @param step 步长
 */
function buildSequence(count: number, step: number): number[] {
	const values: number[] = [];

	for (let value = 0; value < count; value += step) {
		values.push(value);
	}

	return values;
}

/**
 * 记录列元素用于滚动定位
 * @param element 列元素
 * @param columnIndex 列序号
 */
function setColumnElement(element: Element | ComponentPublicInstance | null, columnIndex: number): void {
	columnElements[columnIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 将各列滚动到当前选中值居中
 * @param isSmooth 是否平滑滚动
 */
function syncColumns(isSmooth: boolean): void {
	for (const [columnIndex, column] of columns.value.entries()) {
		const element = columnElements[columnIndex];

		if (!element) {
			continue;
		}

		const target = element.querySelector<HTMLElement>(`[data-value="${currentTime.value[column.unit]}"]`);

		if (!target) {
			continue;
		}

		element.scrollTo({
			top: target.offsetTop - (element.clientHeight - target.offsetHeight) * HALF,
			behavior: isSmooth && getMotionSpeed() ? "smooth" : "auto",
		});
	}
}

/**
 * 打开面板，空值时以当前时间为起点
 */
function openPanel(): void {
	const parts = (props.modelValue || "").split(",");
	const start = parseTime(parts[0]) ?? getAlignedNow(minuteStep.value);
	const fallbackEnd: TimeValue = {
		...start,
		hour: Math.min(LAST_HOUR, start.hour + 1),
	};

	if (!parts[0]) {
		start.second = 0;
	}

	times.value = [start, parseTime(parts[1]) ?? fallbackEnd];
	activeSide.value = 0;

	if (leaveTimer !== null) {
		clearTimeout(leaveTimer);
		leaveTimer = null;
	}

	isOpen.value = true;
	isRendered.value = true;
	isLeaving.value = false;
	requestAnimationFrame(() => {
		isShown.value = true;
	});
	void nextTick(() => {
		syncColumns(false);
	});
}

/**
 * 关闭面板并在离场动画结束后移除
 */
function closePanel(): void {
	if (!isOpen.value) {
		return;
	}

	isOpen.value = false;
	isShown.value = false;
	isLeaving.value = true;
	activeSide.value = 0;
	leaveTimer = setTimeout(() => {
		isRendered.value = false;
		isLeaving.value = false;
		leaveTimer = null;
	}, PANEL_LEAVE_MS);
}

/**
 * 点击触发器时切换面板
 */
function togglePanel(): void {
	if (props.disabled) {
		return;
	}

	if (isOpen.value) {
		closePanel();

		return;
	}

	openPanel();
}

/**
 * 点击组件与面板之外的区域时关闭
 * @param event 指针事件
 */
function closeOnOutside(event: PointerEvent): void {
	if (!isOpen.value) {
		return;
	}

	const target = event.target as Node;
	const isInsideRoot = Boolean(rootRef.value && rootRef.value.contains(target));
	const isInsidePanel = Boolean(panelRef.value && panelRef.value.contains(target));

	if (!isInsideRoot && !isInsidePanel) {
		closePanel();
	}
}

/**
 * 按 Esc 关闭面板
 * @param event 键盘事件
 */
function closeOnEscape(event: KeyboardEvent): void {
	if (event.key === "Escape" && isOpen.value) {
		closePanel();
	}
}

/**
 * 切换正在编辑的开始或结束时间
 * @param side 0 为开始，1 为结束
 */
function switchSide(side: PickerSide): void {
	activeSide.value = side;
	void nextTick(() => {
		syncColumns(true);
	});
}

/**
 * 选择某一列的数值
 * @param unit 时、分或秒
 * @param value 数值
 */
function pickCell(unit: TimeUnit, value: number): void {
	times.value[activeSide.value][unit] = value;
	syncColumns(true);
}

/**
 * 将当前编辑项设为此刻
 */
function pickNow(): void {
	times.value[activeSide.value] = getAlignedNow(minuteStep.value);
	void nextTick(() => {
		syncColumns(true);
	});
}

/**
 * 确定选择，范围模式先切到结束时间再提交
 */
function confirmTime(): void {
	if (isRange.value && activeSide.value === 0) {
		switchSide(1);

		return;
	}

	const startText = formatTime(times.value[0], props.seconds);
	const value = isRange.value ? `${startText},${formatTime(times.value[1], props.seconds)}` : startText;
	emit("update:modelValue", value);
	emit("change", value);
	closePanel();
}

/**
 * 清空已选值
 */
function clearValue(): void {
	emit("update:modelValue", "");
	emit("change", "");
	closePanel();
}
</script>
