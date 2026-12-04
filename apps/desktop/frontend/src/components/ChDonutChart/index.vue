<!--
环形图，中心显示合计或悬停项数值，图例可切换各项
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-donut"
	>
		<div
			class="ch-donut__fig"
			:style="{
				width: `${size}px`,
			}"
		>
			<svg
				:viewBox="`0 0 ${size} ${size}`"
				:class="{
					'has-active': activeIndex > -1,
				}"
				role="img"
				:aria-label="label"
			>
				<path
					v-for="(arc, arcIndex) in arcs"
					:key="arcIndex"
					class="ch-donut__seg"
					:class="[
						getColorClass(arcIndex),
						{
							'is-active': activeIndex === arcIndex,
						},
					]"
					:style="getColorStyle(arcIndex)"
					:d="arc.path"
					@mouseenter="activeIndex = arcIndex"
					@mouseleave="activeIndex = -1"
				>
				</path>
			</svg>

			<div
				class="ch-donut__center"
			>
				<div>
					<div
						class="ch-donut__val"
					>
						{{ formatValue(animatedCenter) }}
					</div>

					<div
						class="ch-donut__lab"
					>
						{{ centerLabel }}
					</div>
				</div>
			</div>
		</div>

		<ul
			v-if="legend"
			class="ch-donut__legend"
		>
			<li
				v-for="(datum, datumIndex) in data"
				:key="datum.label"
				:class="[
					getColorClass(datumIndex),
					{
						'is-off': hiddenIndexes.includes(datumIndex),
						'is-active': activeIndex === datumIndex,
					},
				]"
				:style="getColorStyle(datumIndex)"
				@mouseenter="activeIndex = datumIndex"
				@mouseleave="activeIndex = -1"
				@click="toggleItem(datumIndex)"
			>
				<span
					class="ch-chart__sw"
				>
				</span>

				<span>
					{{ datum.label }}
				</span>

				<b>
					{{ formatFullNumber(datum.value) }}
				</b>

				<small>
					{{ getPercentText(datumIndex) }}
				</small>
			</li>
		</ul>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import { useInView, useTweenNumber } from "@/composables/useMotion";
import { buildDonut, formatFullNumber, tweenValues } from "@/utils/chart";
import { getMotionSpeed } from "@/utils/dom";

import type { DonutDatum } from "@/types";

interface DonutProps {
	data?: DonutDatum[];
	size?: number;
	thickness?: number;
	label?: string;
	legend?: boolean;
	format?: (value: number) => string;
}

const PALETTE_SIZE = 6;

const GROW_MS = 820;

const PERCENT_BASE = 100;

const PERCENT_DECIMALS = 1;

const props = withDefaults(defineProps<DonutProps>(), {
	data: () => [],
	size: 200,
	thickness: 0.26,
	label: "总计",
	legend: true,
	format: undefined,
});

const rootRef = ref<HTMLElement | null>(null);
const activeIndex = ref(-1);
const hiddenIndexes = ref<number[]>([]);
const animatedValues = ref<number[]>(buildZeros(props.data.length));
let hasEntered = false;
let cancelGrow: () => void = () => undefined;

const targetValues = computed(() => {
	const values: number[] = [];

	for (const [datumIndex, datum] of props.data.entries()) {
		values.push(hiddenIndexes.value.includes(datumIndex) ? 0 : Number(datum.value) || 0);
	}

	return values;
});

const total = computed(() => {
	let sum = 0;

	for (const value of targetValues.value) {
		sum += value;
	}

	return sum;
});

const arcs = computed(() => buildDonut(animatedValues.value, {
	size: props.size,
	thickness: props.thickness,
}));

const centerLabel = computed(() => {
	const active = props.data[activeIndex.value];

	return active ? active.label : props.label;
});

const animatedCenter = useTweenNumber(() => {
	const active = props.data[activeIndex.value];

	if (active) {
		return Number(active.value) || 0;
	}

	return total.value;
});

watch(() => [props.data, hiddenIndexes.value.length], () => {
	if (hasEntered) {
		animateValues();
	}
}, {
	deep: true,
});

useInView(rootRef, () => {
	hasEntered = true;
	animateValues();
});

onBeforeUnmount(() => {
	cancelGrow();
});

/**
 * 生成指定长度的零值数组
 * @param length 长度
 */
function buildZeros(length: number): number[] {
	const zeros: number[] = [];

	for (let index = 0; index < length; index++) {
		zeros.push(0);
	}

	return zeros;
}

/**
 * 补间扇区数值到最新目标
 */
function animateValues(): void {
	const target = targetValues.value;
	const origin = animatedValues.value.length === target.length ? animatedValues.value.slice() : buildZeros(target.length);
	cancelGrow();
	cancelGrow = tweenValues(origin, target, GROW_MS * getMotionSpeed(), (frame) => {
		animatedValues.value = frame;
	});
}

/**
 * 切换图例项显示，至少保留一项
 * @param datumIndex 数据序号
 */
function toggleItem(datumIndex: number): void {
	if (hiddenIndexes.value.includes(datumIndex)) {
		const remaining: number[] = [];

		for (const hiddenIndex of hiddenIndexes.value) {
			if (hiddenIndex !== datumIndex) {
				remaining.push(hiddenIndex);
			}
		}

		hiddenIndexes.value = remaining;

		return;
	}

	if (hiddenIndexes.value.length + 1 >= props.data.length) {
		return;
	}

	hiddenIndexes.value = [...hiddenIndexes.value, datumIndex];
}

/**
 * 计算图例项占比文本
 * @param datumIndex 数据序号
 */
function getPercentText(datumIndex: number): string {
	if (hiddenIndexes.value.includes(datumIndex) || !total.value) {
		return "--";
	}

	const value = Number(props.data[datumIndex].value) || 0;

	return `${((value / total.value) * PERCENT_BASE).toFixed(PERCENT_DECIMALS)}%`;
}

/**
 * 获取调色板类名
 * @param datumIndex 数据序号
 */
function getColorClass(datumIndex: number): string {
	return `ch-c-${(datumIndex % PALETTE_SIZE) + 1}`;
}

/**
 * 获取自定义颜色样式
 * @param datumIndex 数据序号
 */
function getColorStyle(datumIndex: number): Record<string, string> | undefined {
	const datum = props.data[datumIndex];

	if (datum && datum.color) {
		return {
			"--c": datum.color,
		};
	}

	return undefined;
}

/**
 * 格式化中心数值
 * @param value 数值
 */
function formatValue(value: number): string {
	if (props.format) {
		return props.format(value);
	}

	return formatFullNumber(Math.round(value));
}
</script>
