<!--
迷你趋势图，用平滑曲线展示一组数值的走势
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<svg
		class="ch-spark"
		:width="width"
		:height="height"
		:viewBox="`0 0 ${width} ${height}`"
		:style="color ? { '--c': color } : undefined"
	>
		<defs>
			<linearGradient
				:id="gradientId"
				x1="0"
				y1="0"
				x2="0"
				y2="1"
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

		<template
			v-if="geometry"
		>
			<path
				v-if="area"
				:d="geometry.area"
				:fill="`url(#${gradientId})`"
			>
			</path>

			<path
				class="ch-spark__line"
				:d="geometry.line"
			>
			</path>

			<circle
				class="ch-spark__dot"
				:cx="geometry.lastX"
				:cy="geometry.lastY"
				:r="DOT_RADIUS"
			>
			</circle>
		</template>
	</svg>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { buildMonotonePath, tweenValues } from "@/utils/chart";
import { getMotionSpeed } from "@/utils/dom";
import { createUid } from "@/utils/uid";

interface SparklineProps {
	data?: number[];
	width?: number;
	height?: number;
	color?: string;
	area?: boolean;
}

interface SparkGeometry {
	line: string;
	area: string;
	lastX: number;
	lastY: number;
}

const GROW_MS = 760;

const VERTICAL_PADDING = 3;

const VERTICAL_PADDING_TOTAL = 6;

const DOT_RADIUS = 3;

const MIN_POINTS = 2;

const props = withDefaults(defineProps<SparklineProps>(), {
	data: () => [],
	width: 120,
	height: 36,
	color: "",
	area: true,
});

const gradientId = createUid("spark");
const animatedValues = ref<number[]>([]);
let cancelGrow: () => void = () => undefined;

const geometry = computed<SparkGeometry | null>(() => {
	const values = animatedValues.value;

	if (values.length < MIN_POINTS || props.data.length < MIN_POINTS) {
		return null;
	}

	const minValue = Math.min(...props.data);
	const span = Math.max(...props.data) - minValue || 1;
	const drawHeight = props.height - VERTICAL_PADDING_TOTAL;
	const points: Array<[number, number]> = [];

	for (const [index, value] of values.entries()) {
		points.push([
			(index / (values.length - 1)) * props.width,
			VERTICAL_PADDING + drawHeight * (1 - (value - minValue) / span),
		]);
	}

	const line = buildMonotonePath(points);
	const lastPoint = points[points.length - 1];

	return {
		line,
		area: `${line}L${props.width},${props.height}L0,${props.height}Z`,
		lastX: lastPoint[0],
		lastY: lastPoint[1],
	};
});

watch(() => props.data, growValues, {
	deep: true,
});

onMounted(growValues);

onBeforeUnmount(() => {
	cancelGrow();
});

/**
 * 从最低值或上一帧补间到最新数据
 */
function growValues(): void {
	const target = props.data.slice();

	if (!target.length) {
		animatedValues.value = [];

		return;
	}

	const minValue = Math.min(...target);
	let origin: number[] = animatedValues.value.slice();

	if (origin.length !== target.length) {
		origin = [];

		for (let index = 0; index < target.length; index++) {
			origin.push(minValue);
		}
	}

	animatedValues.value = origin;
	cancelGrow();
	cancelGrow = tweenValues(origin, target, GROW_MS * getMotionSpeed(), (frame) => {
		animatedValues.value = frame;
	});
}
</script>
