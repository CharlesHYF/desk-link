<!--
分页展示智能体数据洞察的卡片，每页包含结论、指标对比、可拖动查看数值的趋势图与追问按钮
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-insight', { 'is-pending': !isShown }]"
	>
		<div
			class="ch-insight__head"
		>
			<span
				class="ch-insight__heading"
			>
				<span
					class="ch-insight__title"
				>
					{{ title }}
				</span>

				<span
					class="ch-insight__count"
				>
					{{ items.length }}
				</span>
			</span>

			<span
				class="ch-insight__nav"
			>
				<button
					type="button"
					class="ch-insight__arrow"
					aria-label="上一条洞察"
					:disabled="page <= 0"
					@click="goToPage(page - 1)"
					v-html="ICONS.left"
				></button>

				<button
					type="button"
					class="ch-insight__arrow"
					aria-label="下一条洞察"
					:disabled="page >= items.length - 1"
					@click="goToPage(page + 1)"
					v-html="ICONS.right"
				></button>
			</span>
		</div>

		<div
			v-if="item"
			:key="item.id"
			class="ch-insight__page"
		>
			<p
				class="ch-insight__summary"
			>
				<template
					v-for="(segment, segmentIndex) in item.summary"
					:key="segmentIndex"
				>
					<span
						v-if="segment.type === 'mention'"
						class="ch-insight__mention"
						:style="buildColorStyle(segment.color)"
					>
						<span
							class="ch-insight__mention-dot"
						></span>

						{{ `@${segment.text}` }}
					</span>

					<code
						v-else-if="segment.type === 'delta'"
						:class="['ch-insight__delta', segment.trend === 'up' ? 'is-up' : 'is-down']"
					>
						{{ segment.text }}
					</code>

					<span
						v-else
					>
						{{ segment.text }}
					</span>
				</template>
			</p>

			<div
				class="ch-insight__panel"
			>
				<div
					class="ch-insight__metrics"
				>
					<div
						v-for="metric in item.metrics"
						:key="metric.label"
						:class="['ch-insight__metric', metric.trend === 'up' ? 'is-up' : 'is-down']"
						:style="buildColorStyle(metric.color)"
					>
						<span
							class="ch-insight__metric-label"
						>
							<span
								class="ch-insight__dot"
							></span>

							{{ metric.label }}
						</span>

						<span
							class="ch-insight__change"
						>
							{{ metric.change }}
						</span>

						<code
							class="ch-insight__amount"
						>
							{{ metric.amount }}
						</code>
					</div>
				</div>

				<div
					class="ch-insight__chart"
				>
					<div
						class="ch-insight__chart-head"
					>
						<span>
							趋势快照
						</span>

						<span
							class="ch-insight__badge"
						>
							快照
						</span>
					</div>

					<div
						ref="stageRef"
						:class="['ch-insight__stage', { 'is-scrubbing': hoverIndex !== null }]"
						@pointerdown="scrubChart"
						@pointermove="scrubChart"
						@pointerup="endScrub"
						@pointerleave="endScrub"
						@pointercancel="endScrub"
					>
						<div
							class="ch-insight__legend"
						>
							<span
								v-for="line in chart.lines"
								:key="line.label"
								class="ch-insight__legend-item"
								:style="buildColorStyle(line.color)"
								:title="line.label"
							>
								<span
									class="ch-insight__dot"
								></span>
							</span>
						</div>

						<svg
							class="ch-insight__svg"
							:width="chart.width"
							:height="STAGE_HEIGHT"
							:viewBox="`0 0 ${chart.width} ${STAGE_HEIGHT}`"
							aria-hidden="true"
						>
							<defs>
								<linearGradient
									:id="`${chartId}-fade`"
									x1="0"
									x2="1"
									y1="0"
									y2="0"
								>
									<stop
										offset="0"
										stop-color="#fff"
										:stop-opacity="FADE_START_OPACITY"
									></stop>

									<stop
										:offset="FADE_END_OFFSET"
										stop-color="#fff"
										stop-opacity="1"
									></stop>
								</linearGradient>

								<mask
									:id="`${chartId}-mask`"
									maskUnits="userSpaceOnUse"
									x="0"
									y="0"
									:width="chart.width"
									:height="STAGE_HEIGHT"
								>
									<rect
										:width="chart.width"
										:height="STAGE_HEIGHT"
										:fill="`url(#${chartId}-fade)`"
									></rect>
								</mask>

								<clipPath
									:id="`${chartId}-clip`"
								>
									<rect
										class="ch-insight__reveal"
										:width="chart.width"
										:height="STAGE_HEIGHT"
									></rect>
								</clipPath>
							</defs>

							<g
								:clip-path="`url(#${chartId}-clip)`"
							>
								<g
									v-for="line in chart.lines"
									:key="line.label"
									:style="buildColorStyle(line.color)"
								>
									<line
										class="ch-insight__base"
										x1="0"
										:x2="chart.width"
										:y1="line.baseY"
										:y2="line.baseY"
									></line>

									<path
										class="ch-insight__line"
										:d="line.path"
										:mask="`url(#${chartId}-mask)`"
									></path>
								</g>
							</g>

							<g
								v-for="line in chart.lines"
								:key="line.label"
								:style="buildColorStyle(line.color)"
							>
								<circle
									class="ch-insight__end"
									:cx="line.points[line.points.length - 1].x"
									:cy="line.points[line.points.length - 1].y"
									r="3"
								></circle>

								<circle
									v-if="hoverIndex !== null"
									class="ch-insight__marker"
									:cx="line.points[Math.min(hoverIndex, line.points.length - 1)].x"
									:cy="line.points[Math.min(hoverIndex, line.points.length - 1)].y"
									r="4"
								></circle>
							</g>
						</svg>

						<template
							v-if="hoverIndex !== null"
						>
							<span
								class="ch-insight__cursor"
								:style="{
									transform: `translateX(${hoverX}px)`,
								}"
							></span>

							<div
								class="ch-insight__tooltip"
								:style="{
									transform: `translateX(${tooltipX}px) translateX(-50%)`,
								}"
							>
								<span
									v-for="line in chart.lines"
									:key="line.label"
									class="ch-insight__tooltip-item"
									:style="buildColorStyle(line.color)"
								>
									<span
										class="ch-insight__dot"
									></span>

									{{ formatPercent(line.values[Math.min(hoverIndex, line.values.length - 1)]) }}
								</span>
							</div>
						</template>
					</div>
				</div>
			</div>

			<button
				v-if="item.question"
				type="button"
				class="ch-insight__ask"
				@click="emit('ask', item)"
			>
				{{ item.question }}
			</button>
		</div>

		<div
			v-else
			class="ch-insight__empty"
		>
			暂无洞察
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";

import { useInView } from "@/composables/useMotion";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";
import { createUid } from "@/utils/uid";

import type { InsightItem, InsightSeries } from "@/types";

interface InsightProps {
	items?: InsightItem[];
	title?: string;
	page?: number;
	defaultPage?: number;
}

interface ChartPoint {
	x: number;
	y: number;
}

interface ChartLine {
	label: string;
	color: string;
	path: string;
	baseY: number;
	points: ChartPoint[];
	values: number[];
}

interface ChartLayout {
	width: number;
	lines: ChartLine[];
	pointCount: number;
}

const STAGE_HEIGHT = 166;

const PAD_TOP = 40;

const PAD_BOTTOM = 22;

const PAD_RIGHT = 8;

const FALLBACK_WIDTH = 300;

const RANGE_MARGIN = 0.08;

const CURVE_SMOOTHING = 6;

const MIN_POINTS = 2;

const TOOLTIP_MIN_RATIO = 0.28;

const TOOLTIP_MAX_RATIO = 0.72;

const VALUE_DIGITS = 2;

const SLIDE_DISTANCE = 28;

const SLIDE_MS = 360;

const REVEAL_MS = 900;

const END_DOT_MS = 240;

const END_DOT_DELAY_RATIO = 0.85;

const MOTION_EASING = "cubic-bezier(0.16, 1, 0.3, 1)";

const FADE_START_OPACITY = 0.2;

const FADE_END_OFFSET = 0.18;

defineOptions({
	name: "ChInsight",
});

const props = withDefaults(defineProps<InsightProps>(), {
	items: () => [],
	title: "Insights",
	page: undefined,
	defaultPage: 0,
});

const emit = defineEmits<{
	pageChange: [page: number];
	ask: [item: InsightItem];
}>();

const innerPage = ref(props.defaultPage);
const isShown = ref(false);
const stageWidth = ref(0);
const hoverIndex = ref<number | null>(null);
const rootRef = ref<HTMLDivElement | null>(null);
const stageRef = ref<HTMLDivElement | null>(null);
const chartId = createUid("ch-insight").replace(/[^a-zA-Z0-9]/g, "");
let shownPage: number | null = null;
let resizeObserver: ResizeObserver | null = null;

const page = computed<number>(() => clampPage(props.page !== undefined ? props.page : innerPage.value, props.items.length));

const item = computed<InsightItem | null>(() => (props.items.length > 0 ? props.items[page.value] : null));

const chart = computed<ChartLayout>(() => buildChartLayout(item.value ? item.value.series : [], stageWidth.value || FALLBACK_WIDTH));

const hoverX = computed<number>(() => {
	if (hoverIndex.value === null || chart.value.pointCount < MIN_POINTS) {
		return 0;
	}

	return hoverIndex.value / (chart.value.pointCount - 1) * (chart.value.width - PAD_RIGHT);
});

const tooltipX = computed<number>(() => Math.min(Math.max(hoverX.value, chart.value.width * TOOLTIP_MIN_RATIO), chart.value.width * TOOLTIP_MAX_RATIO));

watch(() => item.value?.id, () => {
	void nextTick(observeStage);
}, {
	immediate: true,
});

watch([isShown, page, item], playPageMotion, {
	flush: "post",
});

useInView(rootRef, () => {
	isShown.value = true;
});

onBeforeUnmount(() => {
	resizeObserver?.disconnect();
});

/**
 * 把页码限制在洞察数量范围内
 * @param value 页码
 * @param count 洞察数量
 */
function clampPage(value: number, count: number): number {
	if (count <= 0) {
		return 0;
	}

	return Math.min(Math.max(Math.round(value), 0), count - 1);
}

/**
 * 把数值格式化为带正负号的百分比
 * @param value 数值
 */
function formatPercent(value: number): string {
	const sign = value > 0 ? "+" : "";

	return `${sign}${value.toFixed(VALUE_DIGITS)}%`;
}

/**
 * 按相邻点组装经过全部数据点的平滑曲线路径
 * @param points 曲线坐标
 */
function buildSmoothPath(points: ChartPoint[]): string {
	let path = `M ${points[0].x} ${points[0].y}`;

	for (let index = 0; index < points.length - 1; index += 1) {
		const previous = points[Math.max(0, index - 1)];
		const start = points[index];
		const end = points[index + 1];
		const next = points[Math.min(points.length - 1, index + 2)];
		const controlStartX = start.x + (end.x - previous.x) / CURVE_SMOOTHING;
		const controlStartY = start.y + (end.y - previous.y) / CURVE_SMOOTHING;
		const controlEndX = end.x - (next.x - start.x) / CURVE_SMOOTHING;
		const controlEndY = end.y - (next.y - start.y) / CURVE_SMOOTHING;

		path += ` C ${controlStartX} ${controlStartY}, ${controlEndX} ${controlEndY}, ${end.x} ${end.y}`;
	}

	return path;
}

/**
 * 按舞台宽度计算各曲线坐标，所有曲线共用纵轴范围，点数少于 2 的曲线不绘制
 * @param seriesList 曲线数据
 * @param width 舞台宽度
 */
function buildChartLayout(seriesList: InsightSeries[], width: number): ChartLayout {
	let minValue = Infinity;
	let maxValue = -Infinity;
	let pointCount = 0;

	for (const series of seriesList) {
		if (series.points.length < MIN_POINTS) {
			continue;
		}

		pointCount = Math.max(pointCount, series.points.length);

		for (const value of series.points) {
			minValue = Math.min(minValue, value);
			maxValue = Math.max(maxValue, value);
		}
	}

	const lines: ChartLine[] = [];

	if (pointCount < MIN_POINTS) {
		return {
			width,
			lines,
			pointCount: 0,
		};
	}

	const span = maxValue - minValue || 1;
	const lowest = minValue - span * RANGE_MARGIN;
	const highest = maxValue + span * RANGE_MARGIN;
	const plotWidth = width - PAD_RIGHT;
	const plotHeight = STAGE_HEIGHT - PAD_TOP - PAD_BOTTOM;
	const getY = (value: number): number => PAD_TOP + (highest - value) / (highest - lowest) * plotHeight;

	for (const series of seriesList) {
		if (series.points.length < MIN_POINTS) {
			continue;
		}

		const points: ChartPoint[] = [];

		for (const [index, value] of series.points.entries()) {
			points.push({
				x: index / (series.points.length - 1) * plotWidth,
				y: getY(value),
			});
		}

		lines.push({
			label: series.label,
			color: series.color,
			path: buildSmoothPath(points),
			baseY: getY(series.points[0]),
			points,
			values: series.points,
		});
	}

	return {
		width,
		lines,
		pointCount,
	};
}

/**
 * 组装使用指定颜色的样式变量
 * @param color 颜色
 */
function buildColorStyle(color: string): Record<string, string> {
	return {
		"--insight-color": color,
	};
}

/**
 * 观察当前页趋势图舞台的宽度
 */
function observeStage(): void {
	const stage = stageRef.value;

	resizeObserver?.disconnect();
	resizeObserver = null;

	if (!stage) {
		return;
	}

	stageWidth.value = stage.clientWidth;

	if (typeof ResizeObserver === "undefined") {
		return;
	}

	resizeObserver = new ResizeObserver(() => {
		if (stage.isConnected) {
			stageWidth.value = stage.clientWidth;
		}
	});
	resizeObserver.observe(stage);
}

/**
 * 播放翻页时内容横向滑入
 * @param pageElement 页面元素
 * @param direction 翻页方向
 * @param speed 动效速度
 */
function playSlide(pageElement: HTMLElement, direction: number, speed: number): void {
	pageElement.animate([
		{
			opacity: 0,
			transform: `translateX(${direction * SLIDE_DISTANCE}px)`,
		},

		{
			opacity: 1,
			transform: "translateX(0px)",
		},
	], {
		duration: SLIDE_MS * speed,
		easing: MOTION_EASING,
	});
}

/**
 * 播放曲线从左到右绘出，末端圆点随后淡入
 * @param root 组件根元素
 * @param speed 动效速度
 */
function playReveal(root: HTMLElement, speed: number): void {
	const reveal = root.querySelector(".ch-insight__reveal");

	if (reveal) {
		reveal.animate([
			{
				transform: "scaleX(0)",
			},

			{
				transform: "scaleX(1)",
			},
		], {
			duration: REVEAL_MS * speed,
			easing: MOTION_EASING,
		});
	}

	for (const dot of root.querySelectorAll(".ch-insight__end")) {
		dot.animate([
			{
				opacity: 0,
			},

			{
				opacity: 1,
			},
		], {
			duration: END_DOT_MS * speed,
			delay: REVEAL_MS * END_DOT_DELAY_RATIO * speed,
			fill: "backwards",
		});
	}
}

/**
 * 首次进入视口或翻页后播放滑入与曲线绘出
 */
function playPageMotion(): void {
	const root = rootRef.value;

	if (!isShown.value || !root || !item.value) {
		return;
	}

	const previousPage = shownPage;

	if (previousPage === page.value) {
		return;
	}

	shownPage = page.value;

	const speed = getMotionSpeed();

	if (speed <= 0 || typeof root.animate !== "function") {
		return;
	}

	const pageElement = root.querySelector<HTMLElement>(".ch-insight__page");

	if (pageElement && previousPage !== null) {
		playSlide(pageElement, page.value > previousPage ? 1 : -1, speed);
	}

	playReveal(root, speed);
}

/**
 * 翻到指定页并派发翻页事件
 * @param nextPage 目标页码
 */
function goToPage(nextPage: number): void {
	const target = clampPage(nextPage, props.items.length);

	if (target === page.value) {
		return;
	}

	hoverIndex.value = null;
	innerPage.value = target;
	emit("pageChange", target);
}

/**
 * 按指针横向位置选中最近的数据点
 * @param event 指针事件
 */
function scrubChart(event: PointerEvent): void {
	if (chart.value.pointCount < MIN_POINTS) {
		return;
	}

	const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
	const plotWidth = rect.width - PAD_RIGHT;
	const progress = plotWidth > 0 ? Math.min(Math.max((event.clientX - rect.left) / plotWidth, 0), 1) : 0;

	hoverIndex.value = Math.round(progress * (chart.value.pointCount - 1));
}

/**
 * 指针移出或触摸结束时隐藏参考线，鼠标松开时保留
 * @param event 指针事件
 */
function endScrub(event: PointerEvent): void {
	if (event.type === "pointerup" && event.pointerType === "mouse") {
		return;
	}

	hoverIndex.value = null;
}
</script>
