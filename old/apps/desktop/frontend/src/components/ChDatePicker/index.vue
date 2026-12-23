<!--
日期选择器，支持单日与范围选择、双月面板、悬停预览与快捷选项，手机上为底部弹层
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
				v-html="ICONS.calendar"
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
				class="ch-pop ch-cal"
				:class="{
					'is-range': isRange,
					'is-in': isShown,
					'is-out': isLeaving,
					'is-sheet': isSheet,
					'is-up': isUp && !isSheet,
				}"
				:style="isSheet ? undefined : floatingStyle"
				role="dialog"
				aria-label="选择日期"
				@mouseleave="hoverDate = null"
			>
				<div
					class="ch-cal__head"
				>
					<button
						type="button"
						class="ch-cal__nav"
						aria-label="上一年"
						@click="shiftView(-MONTHS_PER_YEAR)"
						v-html="ICONS.dleft"
					>
					</button>

					<button
						type="button"
						class="ch-cal__nav"
						aria-label="上个月"
						@click="shiftView(-1)"
						v-html="ICONS.left"
					>
					</button>

					<span>
					</span>

					<button
						type="button"
						class="ch-cal__nav"
						aria-label="下个月"
						@click="shiftView(1)"
						v-html="ICONS.right"
					>
					</button>

					<button
						type="button"
						class="ch-cal__nav"
						aria-label="下一年"
						@click="shiftView(MONTHS_PER_YEAR)"
						v-html="ICONS.dright"
					>
					</button>
				</div>

				<div
					class="ch-cal__body"
				>
					<div
						:key="viewKey"
						class="ch-cal__months"
						:class="slideDirection ? `is-${slideDirection}` : ''"
					>
						<div
							v-for="month in visibleMonths"
							:key="month.key"
							class="ch-cal__month"
						>
							<div
								class="ch-cal__title"
							>
								{{ month.title }}
							</div>

							<div
								class="ch-cal__week"
							>
								<span
									v-for="weekday in WEEKDAY_LABELS"
									:key="weekday"
								>
									{{ weekday }}
								</span>
							</div>

							<div
								class="ch-cal__grid"
							>
								<button
									v-for="day in month.days"
									:key="day.key"
									type="button"
									class="ch-cal__day"
									:class="getDayClasses(day)"
									:data-date="day.key"
									@click="pickDate(day.date)"
									@mouseenter="previewDate(day.date)"
								>
									<span>
										{{ day.date.getDate() }}
									</span>
								</button>
							</div>
						</div>
					</div>
				</div>

				<div
					class="ch-cal__foot"
				>
					<button
						v-for="shortcut in shortcuts"
						:key="shortcut.label"
						type="button"
						class="ch-cal__chip"
						@click="applyShortcut(shortcut)"
					>
						{{ shortcut.label }}
					</button>

					<span
						class="ch-cal__hint"
					>
						{{ hintText }}
					</span>
				</div>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { useFloating } from "@/composables/useFloating";
import { useMediaQuery } from "@/composables/useMediaQuery";
import { MOBILE_MEDIA_QUERY } from "@/constants";
import { addDays, buildMonthGrid, formatDate, getRangeShortcut, getToday, parseDate, shiftMonth } from "@/utils/date";
import { ICONS } from "@/utils/icons";

import type { RangeShortcut } from "@/utils/date";
import type { PickerSide } from "@/types";

interface DatePickerProps {
	modelValue?: string;
	mode?: "date" | "range";
	placeholder?: string;
	disabled?: boolean;
}

interface CalendarDay {
	key: string;
	date: Date;
	isOutside: boolean;
}

interface CalendarMonth {
	key: string;
	title: string;
	days: CalendarDay[];
}

interface DateShortcut {
	label: string;
	offset?: number;
	range?: RangeShortcut;
}

const MONTHS_PER_YEAR = 12;

const WEEKDAY_LABELS = ["一", "二", "三", "四", "五", "六", "日"];

const SINGLE_SHORTCUTS: DateShortcut[] = [
	{
		label: "今天",
		offset: 0,
	},

	{
		label: "昨天",
		offset: -1,
	},

	{
		label: "一周前",
		offset: -7,
	},
];

const RANGE_SHORTCUTS: DateShortcut[] = [
	{
		label: "最近 7 天",
		range: "last7",
	},

	{
		label: "最近 30 天",
		range: "last30",
	},

	{
		label: "本月",
		range: "thisMonth",
	},

	{
		label: "上个月",
		range: "lastMonth",
	},
];

const COMMIT_CLOSE_DELAY_MS = 140;

const PANEL_LEAVE_MS = 260;

const PANEL_GAP = 8;

const props = withDefaults(defineProps<DatePickerProps>(), {
	modelValue: "",
	mode: "date",
	placeholder: "",
	disabled: false,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	change: [value: string];
}>();

const rootRef = ref<HTMLElement | null>(null);
const panelRef = ref<HTMLElement | null>(null);
const isSheet = useMediaQuery(MOBILE_MEDIA_QUERY);
const isOpen = ref(false);
const isRendered = ref(false);
const isShown = ref(false);
const isLeaving = ref(false);
const startDate = ref<Date | null>(null);
const endDate = ref<Date | null>(null);
const hoverDate = ref<Date | null>(null);
const activeSide = ref<PickerSide>(0);
const viewYear = ref(getToday().getFullYear());
const viewMonth = ref(getToday().getMonth());
const viewKey = ref(0);
const slideDirection = ref<"next" | "prev" | "">("");
let leaveTimer: ReturnType<typeof setTimeout> | null = null;
const { floatingStyle, isUp } = useFloating(rootRef, panelRef, () => isRendered.value && !isSheet.value, {
	gap: PANEL_GAP,
});

const isRange = computed(() => props.mode === "range");

const valueParts = computed(() => (props.modelValue || "").split(","));

const placeholderParts = computed(() => {
	const fallback = isRange.value ? "开始,结束" : "请选择";
	const parts = (props.placeholder || fallback).split(",");

	return [parts[0], parts[1] || parts[0]];
});

const shortcuts = computed(() => (isRange.value ? RANGE_SHORTCUTS : SINGLE_SHORTCUTS));

const visibleMonths = computed<CalendarMonth[]>(() => {
	const monthCount = isRange.value && !isSheet.value ? 2 : 1;
	const months: CalendarMonth[] = [];

	for (let offset = 0; offset < monthCount; offset++) {
		const first = shiftMonth(viewYear.value, viewMonth.value, offset);
		const days: CalendarDay[] = [];

		for (const date of buildMonthGrid(first.getFullYear(), first.getMonth())) {
			days.push({
				key: formatDate(date),
				date,
				isOutside: date.getMonth() !== first.getMonth(),
			});
		}

		months.push({
			key: `${first.getFullYear()}-${first.getMonth()}`,
			title: `${first.getFullYear()} 年 ${first.getMonth() + 1} 月`,
			days,
		});
	}

	return months;
});

const previewEnd = computed<Date | null>(() => {
	if (endDate.value) {
		return endDate.value;
	}

	if (isRange.value && startDate.value && hoverDate.value && hoverDate.value >= startDate.value) {
		return hoverDate.value;
	}

	return null;
});

const hintText = computed(() => {
	if (!isRange.value) {
		return "";
	}

	return startDate.value && !endDate.value ? "请选择结束日期" : "请选择开始日期";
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
 * 计算日期格子的选中、范围、今天与预览状态
 * @param day 日期格子
 */
function getDayClasses(day: CalendarDay): Record<string, boolean> {
	const dayKey = day.key;
	const startKey = formatDate(startDate.value);
	const endKey = formatDate(previewEnd.value);

	return {
		"is-out": day.isOutside,
		"is-today": dayKey === formatDate(getToday()),
		"is-start": Boolean(startKey) && dayKey === startKey,
		"is-end": Boolean(endKey) && dayKey === endKey,
		"is-sel": dayKey === startKey || dayKey === endKey,
		"is-in": Boolean(startKey && endKey) && dayKey > startKey && dayKey < endKey,
		"is-preview": !endDate.value && Boolean(hoverDate.value),
	};
}

/**
 * 打开面板并按当前值定位月份
 */
function openPanel(): void {
	const parts = (props.modelValue || "").split(",");
	startDate.value = parseDate(parts[0]);
	endDate.value = isRange.value ? parseDate(parts[1]) : null;
	hoverDate.value = null;
	activeSide.value = 0;
	slideDirection.value = "";
	const base = startDate.value ?? getToday();
	viewYear.value = base.getFullYear();
	viewMonth.value = base.getMonth();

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
 * 切换显示的月份
 * @param offset 偏移月数
 */
function shiftView(offset: number): void {
	const target = shiftMonth(viewYear.value, viewMonth.value, offset);
	viewYear.value = target.getFullYear();
	viewMonth.value = target.getMonth();
	slideDirection.value = offset > 0 ? "next" : "prev";
	viewKey.value++;
}

/**
 * 范围模式下悬停预览结束日期
 * @param date 悬停的日期
 */
function previewDate(date: Date): void {
	if (isRange.value && startDate.value && !endDate.value) {
		hoverDate.value = date;
	}
}

/**
 * 派发选中值并延迟关闭面板
 */
function commitValue(): void {
	const value = isRange.value ? `${formatDate(startDate.value)},${formatDate(endDate.value)}` : formatDate(startDate.value);
	emit("update:modelValue", value);
	emit("change", value);
	setTimeout(closePanel, COMMIT_CLOSE_DELAY_MS);
}

/**
 * 点击日期，范围模式下依次选择开始与结束
 * @param date 点击的日期
 */
function pickDate(date: Date): void {
	if (!isRange.value) {
		startDate.value = date;
		commitValue();

		return;
	}

	if (!startDate.value || endDate.value || date < startDate.value) {
		startDate.value = date;
		endDate.value = null;
		hoverDate.value = null;
		activeSide.value = 1;

		return;
	}

	endDate.value = date;
	activeSide.value = 0;
	commitValue();
}

/**
 * 应用快捷选项
 * @param shortcut 快捷项
 */
function applyShortcut(shortcut: DateShortcut): void {
	const today = getToday();

	if (shortcut.range) {
		const range = getRangeShortcut(shortcut.range, today);
		startDate.value = range.start;
		endDate.value = range.end;
	} else {
		startDate.value = addDays(today, shortcut.offset ?? 0);
	}

	commitValue();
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
