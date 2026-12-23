<!--
直角坐标图表，支持折线、面积与柱状，分组与堆叠之间平滑过渡并带悬停提示与图例开关
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-chart"
		role="img"
		:aria-label="ariaLabel"
	>
		<div
			v-if="legend && series.length > 1"
			class="ch-chart__legend"
		>
			<button
				v-for="(item, seriesIndex) in series"
				:key="item.key"
				type="button"
				:class="[
					getColorClass(seriesIndex),
					{
						'is-off': hiddenKeys.includes(item.key),
					},
				]"
				:style="getColorStyle(item)"
				:aria-pressed="!hiddenKeys.includes(item.key)"
				@click="toggleSeries(item.key)"
				@mouseenter="focusKey = item.key"
				@mouseleave="focusKey = ''"
			>
				<span
					class="ch-chart__sw"
				>
				</span>

				{{ item.name || item.key }}
			</button>
		</div>

		<div
			ref="plotRef"
			class="ch-chart__plot"
			:style="{
				height: `${height}px`,
			}"
			@pointermove="trackPointer"
			@pointerleave="hoverIndex = -1"
		>
			<svg
				v-if="geometry"
				:width="plotWidth"
				:height="height"
				:class="{
					'has-focus': Boolean(focusKey),
				}"
			>
				<defs>
					<linearGradient
						v-for="(item, seriesIndex) in series"
						:id="`${chartId}-${seriesIndex}`"
						:key="item.key"
						x1="0"
						y1="0"
						x2="0"
						y2="1"
						:class="getColorClass(seriesIndex)"
						:style="getColorStyle(item)"
					>
						<stop
							offset="0"
							class="ch-chart__stop0"
						>
						</stop>

						<stop
							offset="1"
							class="ch-chart__stop1"
						>
						</stop>
					</linearGradient>
				</defs>

				<g
					class="ch-chart__grid"
				>
					<line
						v-for="tick in geometry.yTicks"
						:key="tick.label"
						:x1="geometry.padding.left"
						:x2="plotWidth - geometry.padding.right"
						:y1="tick.position"
						:y2="tick.position"
					>
					</line>
				</g>

				<g
					class="ch-chart__axis"
				>
					<text
						v-for="tick in geometry.yTicks"
						:key="`y-${tick.label}`"
						:x="geometry.padding.left - AXIS_LABEL_GAP"
						:y="tick.position"
						text-anchor="end"
						dominant-baseline="middle"
					>
						{{ tick.label }}
					</text>

					<template
						v-for="(tick, tickIndex) in geometry.xTicks"
						:key="`x-${tickIndex}`"
					>
						<text
							v-if="tick.isVisible"
							:x="tick.position"
							:y="height - X_LABEL_OFFSET"
							text-anchor="middle"
						>
							{{ tick.label }}
						</text>
					</template>
				</g>

				<template
					v-if="type === 'bar'"
				>
					<rect
						v-if="hoverIndex > -1"
						class="ch-chart__band"
						:x="geometry.xs[hoverIndex] - geometry.band * HALF + BAND_INSET"
						:y="geometry.padding.top"
						:width="Math.max(0, geometry.band - BAND_INSET_TOTAL)"
						:height="geometry.plotHeight"
						:rx="BAND_RADIUS"
					>
					</rect>

					<g
						v-for="group in geometry.bars"
						:key="group.key"
						class="ch-chart__series"
						:class="getSeriesClass(group.seriesIndex, group.key)"
						:style="getColorStyle(series[group.seriesIndex])"
					>
						<path
							v-for="rect in group.rects"
							:key="rect.index"
							class="ch-chart__bar"
							:class="{
								'is-dim': hoverIndex > -1 && hoverIndex !== rect.index,
							}"
							:d="rect.path"
						>
						</path>
					</g>
				</template>

				<template
					v-else
				>
					<line
						v-if="hoverIndex > -1"
						class="ch-chart__cross"
						:x1="geometry.xs[hoverIndex]"
						:x2="geometry.xs[hoverIndex]"
						:y1="geometry.padding.top"
						:y2="geometry.base"
					>
					</line>

					<g
						v-for="line in geometry.lines"
						:key="line.key"
						class="ch-chart__series"
						:class="getSeriesClass(line.seriesIndex, line.key)"
						:style="getColorStyle(series[line.seriesIndex])"
					>
						<path
							v-if="type === 'area'"
							:d="line.area"
							:fill="`url(#${chartId}-${line.seriesIndex})`"
						>
						</path>

						<path
							class="ch-chart__line"
							:d="line.path"
						>
						</path>

						<template
							v-for="point in line.points"
							:key="point.index"
						>
							<circle
								v-if="dots || hoverIndex === point.index"
								class="ch-chart__dot"
								:cx="point.x"
								:cy="point.y"
								:r="hoverIndex === point.index ? DOT_ACTIVE_RADIUS : DOT_RADIUS"
							>
							</circle>
						</template>
					</g>
				</template>
			</svg>

			<div
				ref="tipRef"
				class="ch-chart__tip"
				:style="tipStyle"
			>
				<template
					v-if="tipDatum"
				>
					<div
						class="ch-chart__tip-title"
					>
						{{ tipDatum[xKey] }}
					</div>

					<div
						v-for="row in tipRows"
						:key="row.key"
						class="ch-chart__tip-row"
						:class="getColorClass(row.seriesIndex)"
						:style="getColorStyle(row.item)"
					>
						<span
							class="ch-chart__sw"
						>
						</span>

						{{ row.item.name || row.item.key }}

						<b>
							{{ formatValue(Number(tipDatum[row.key])) }}
						</b>
					</div>
				</template>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useInView } from "@/composables/useMotion";
import { buildCartesian, formatFullNumber, tweenValues } from "@/utils/chart";
import { getMotionSpeed } from "@/utils/dom";
import { createUid } from "@/utils/uid";

import type { CartesianGeometry, CartesianSeries } from "@/utils/chart";
import type { ChartDatum, ChartSeries } from "@/types";

interface ChartProps {
	type?: "line" | "area" | "bar";
	data?: ChartDatum[];
	xKey?: string;
	series?: ChartSeries[];
	height?: number;
	stacked?: boolean;
	curve?: "smooth" | "linear";
	legend?: boolean;
	dots?: boolean;
	format?: (value: number) => string;
}

interface TipRow {
	key: string;
	seriesIndex: number;
	item: ChartSeries;
}

const HALF = 0.5;

const PALETTE_SIZE = 6;

const DEFAULT_WIDTH = 600;

const GROW_MS = 760;

const STACK_MS = 620;

const AXIS_LABEL_GAP = 8;

const X_LABEL_OFFSET = 6;

const BAND_INSET = 2;

const BAND_INSET_TOTAL = 4;

const BAND_RADIUS = 6;

const DOT_RADIUS = 3.5;

const DOT_ACTIVE_RADIUS = 5;

const TIP_GAP = 16;

const TIP_TOP_OFFSET = 6;

const TIP_FALLBACK_WIDTH = 160;

const props = withDefaults(defineProps<ChartProps>(), {
	type: "line",
	data: () => [],
	xKey: "label",
	series: () => [],
	height: 260,
	curve: "smooth",
	legend: true,
	format: undefined,
});

const chartId = createUid("chart");
const rootRef = ref<HTMLElement | null>(null);
const plotRef = ref<HTMLElement | null>(null);
const tipRef = ref<HTMLElement | null>(null);
const plotWidth = ref(DEFAULT_WIDTH);
const hiddenKeys = ref<string[]>([]);
const hoverIndex = ref(-1);
const lastIndex = ref(0);
const focusKey = ref("");
const animatedValues = ref<number[]>([]);
const stackProgress = ref(props.stacked ? 1 : 0);
let hasEntered = false;
let cancelGrow: () => void = () => undefined;
let cancelStack: () => void = () => undefined;
let resizeObserver: ResizeObserver | null = null;

const ariaLabel = computed(() => {
	const names: string[] = [];

	for (const item of props.series) {
		names.push(item.name || item.key);
	}

	return names.join("、");
});

const targetValues = computed(() => buildTargetValues());

const geometry = computed<CartesianGeometry | null>(() => {
	const count = props.data.length;

	if (!count || !animatedValues.value.length) {
		return null;
	}

	const labels: string[] = [];

	for (const datum of props.data) {
		labels.push(String(datum[props.xKey] ?? ""));
	}

	const values: number[][] = [];
	const seriesList: CartesianSeries[] = [];

	for (const [seriesIndex, item] of props.series.entries()) {
		const start = 1 + seriesIndex * count;
		values.push(animatedValues.value.slice(start, start + count));
		seriesList.push({
			key: item.key,
			isHidden: hiddenKeys.value.includes(item.key),
		});
	}

	return buildCartesian({
		labels,
		series: seriesList,
		values,
		width: plotWidth.value,
		height: props.height,
		type: props.type === "bar" ? "bar" : "line",
		stackProgress: stackProgress.value,
		curve: props.curve,
		yMax: targetValues.value[0],
	});
});

const tipIndex = computed(() => (hoverIndex.value > -1 ? hoverIndex.value : lastIndex.value));

const tipDatum = computed<ChartDatum | null>(() => props.data[tipIndex.value] ?? null);

const tipRows = computed<TipRow[]>(() => {
	const rows: TipRow[] = [];

	for (const [seriesIndex, item] of props.series.entries()) {
		if (!hiddenKeys.value.includes(item.key)) {
			rows.push({
				key: item.key,
				seriesIndex,
				item,
			});
		}
	}

	return rows;
});

const tipStyle = computed(() => {
	const current = geometry.value;

	if (!current) {
		return {
			opacity: 0,
		};
	}

	const pointX = current.xs[tipIndex.value] || 0;
	const tipWidth = tipRef.value ? tipRef.value.offsetWidth : TIP_FALLBACK_WIDTH;
	let left = pointX + TIP_GAP;

	if (left + tipWidth > plotWidth.value) {
		left = pointX - tipWidth - TIP_GAP;
	}

	return {
		opacity: hoverIndex.value > -1 ? 1 : 0,
		transform: `translate(${Math.max(0, left)}px, ${current.padding.top + TIP_TOP_OFFSET}px)`,
	};
});

animatedValues.value = buildZeroValues(targetValues.value);

watch(() => [props.data, props.series, hiddenKeys.value.length], () => {
	if (hasEntered) {
		animateValues(false);
	}
}, {
	deep: true,
});

watch(() => props.stacked, (isStacked) => {
	cancelStack();
	cancelStack = tweenValues([stackProgress.value], [isStacked ? 1 : 0], STACK_MS * getMotionSpeed(), (frame) => {
		stackProgress.value = frame[0];
	});
	animateValues(false);
});

watch(() => props.type, () => {
	if (hasEntered) {
		animateValues(true);
	}
});

useInView(rootRef, () => {
	hasEntered = true;
	animateValues(true);
});

onMounted(() => {
	measureWidth();

	if (typeof ResizeObserver !== "undefined" && plotRef.value) {
		resizeObserver = new ResizeObserver(measureWidth);
		resizeObserver.observe(plotRef.value);
	}
});

onBeforeUnmount(() => {
	cancelGrow();
	cancelStack();

	if (resizeObserver) {
		resizeObserver.disconnect();
	}
});

/**
 * 计算动画目标值，首位为纵轴最大值，其后按系列依次排列各点数值
 * @returns 扁平化的目标数值
 */
function buildTargetValues(): number[] {
	const rows: number[][] = [];

	for (const item of props.series) {
		const row: number[] = [];

		for (const datum of props.data) {
			row.push(hiddenKeys.value.includes(item.key) ? 0 : Number(datum[item.key]) || 0);
		}

		rows.push(row);
	}

	let maxValue = 0;

	if (props.stacked) {
		for (let index = 0; index < props.data.length; index++) {
			let sum = 0;

			for (const row of rows) {
				sum += row[index];
			}

			maxValue = Math.max(maxValue, sum);
		}
	} else {
		for (const row of rows) {
			for (const value of row) {
				maxValue = Math.max(maxValue, value);
			}
		}
	}

	const flat: number[] = [maxValue || 1];

	for (const row of rows) {
		for (const value of row) {
			flat.push(value);
		}
	}

	return flat;
}

/**
 * 保留纵轴最大值，其余数值归零，作为生长动画的起点
 * @param values 目标数值
 */
function buildZeroValues(values: number[]): number[] {
	const zeros: number[] = [values[0]];

	for (let index = 1; index < values.length; index++) {
		zeros.push(0);
	}

	return zeros;
}

/**
 * 补间到最新目标数值
 * @param isFromZero 是否从零开始生长
 */
function animateValues(isFromZero: boolean): void {
	const target = targetValues.value;
	const isLengthChanged = animatedValues.value.length !== target.length;
	const origin = isFromZero || isLengthChanged ? buildZeroValues(target) : animatedValues.value.slice();
	cancelGrow();
	cancelGrow = tweenValues(origin, target, GROW_MS * getMotionSpeed(), (frame) => {
		animatedValues.value = frame;
	});
}

/**
 * 测量绘图区宽度
 */
function measureWidth(): void {
	if (plotRef.value) {
		plotWidth.value = plotRef.value.clientWidth || DEFAULT_WIDTH;
	}
}

/**
 * 根据指针横坐标选中最近的数据点
 * @param event 指针事件
 */
function trackPointer(event: PointerEvent): void {
	const current = geometry.value;

	if (!current || !plotRef.value) {
		return;
	}

	const pointerX = event.clientX - plotRef.value.getBoundingClientRect().left;
	let nearestIndex = 0;
	let nearestDistance = Number.POSITIVE_INFINITY;

	for (const [index, positionX] of current.xs.entries()) {
		const distance = Math.abs(positionX - pointerX);

		if (distance < nearestDistance) {
			nearestDistance = distance;
			nearestIndex = index;
		}
	}

	hoverIndex.value = nearestIndex;
	lastIndex.value = nearestIndex;
}

/**
 * 切换系列显示，至少保留一个可见系列
 * @param key 系列键
 */
function toggleSeries(key: string): void {
	if (hiddenKeys.value.includes(key)) {
		const remaining: string[] = [];

		for (const hiddenKey of hiddenKeys.value) {
			if (hiddenKey !== key) {
				remaining.push(hiddenKey);
			}
		}

		hiddenKeys.value = remaining;

		return;
	}

	if (hiddenKeys.value.length + 1 >= props.series.length) {
		return;
	}

	hiddenKeys.value = [...hiddenKeys.value, key];
}

/**
 * 获取系列的调色板类名
 * @param seriesIndex 系列序号
 */
function getColorClass(seriesIndex: number): string {
	return `ch-c-${(seriesIndex % PALETTE_SIZE) + 1}`;
}

/**
 * 获取系列的自定义颜色样式
 * @param item 系列
 */
function getColorStyle(item: ChartSeries | undefined): Record<string, string> | undefined {
	if (item && item.color) {
		return {
			"--c": item.color,
		};
	}

	return undefined;
}

/**
 * 获取系列组的类名
 * @param seriesIndex 系列序号
 * @param key 系列键
 */
function getSeriesClass(seriesIndex: number, key: string): Array<string | Record<string, boolean>> {
	return [
		getColorClass(seriesIndex),
		{
			"is-off": hiddenKeys.value.includes(key),
			"is-focus": focusKey.value === key,
		},
	];
}

/**
 * 格式化提示中的数值
 * @param value 数值
 */
function formatValue(value: number): string {
	if (props.format) {
		return props.format(value);
	}

	return formatFullNumber(value);
}
</script>
