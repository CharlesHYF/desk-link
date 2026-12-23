<!--
贡献热力图，按周排列每日次数并逐列浮现
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-heatmap"
	>
		<div
			class="ch-heatmap__grid"
			:style="{
				'--w': weeks,
			}"
		>
			<i
				v-for="cell in cells"
				:key="cell.date"
				:class="`l${cell.level}`"
				:style="{
					gridColumn: cell.column,
					gridRow: cell.row,
					animationDelay: `${(cell.column - 1) * COLUMN_STAGGER_MS}ms`,
				}"
				:title="`${cell.date} · ${cell.count} 次`"
			>
			</i>
		</div>

		<div
			class="ch-heatmap__foot"
		>
			<span>
				近 {{ weeks }} 周共 {{ totalCount }} 次提交
			</span>

			<span
				class="ch-heatmap__legend"
			>
				<span>
					少
				</span>

				<i
					v-for="level in LEGEND_LEVELS"
					:key="level"
					:class="`l${level}`"
				>
				</i>

				<span>
					多
				</span>
			</span>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { addDays, formatDate, getToday } from "@/utils/date";

import type { HeatmapCell } from "@/types";

interface HeatmapProps {
	weeks?: number;
	data?: Record<string, number> | null;
	seed?: number;
}

const DAYS_PER_WEEK = 7;

const COLUMN_STAGGER_MS = 14;

const MAX_LEVEL = 4;

const LEGEND_LEVELS = [0, 1, 2, 3, 4];

const RANDOM_MULTIPLIER = 16807;

const RANDOM_MODULUS = 2147483647;

const RANDOM_SCALE = 6;

const WEEKEND_START = 5;

const WEEKEND_PENALTY = 3;

const props = withDefaults(defineProps<HeatmapProps>(), {
	weeks: 26,
	data: null,
	seed: 7,
});

const cells = computed<HeatmapCell[]>(() => buildCells());

const totalCount = computed(() => {
	let total = 0;

	for (const cell of cells.value) {
		total += cell.count;
	}

	return total;
});

/**
 * 按周生成每日格子，没有数据时用固定种子生成稳定的演示次数
 */
function buildCells(): HeatmapCell[] {
	const end = getToday();
	const start = addDays(end, -(props.weeks * DAYS_PER_WEEK - 1));
	let state = props.seed;
	const result: HeatmapCell[] = [];

	for (let week = 0; week < props.weeks; week++) {
		for (let day = 0; day < DAYS_PER_WEEK; day++) {
			const date = addDays(start, week * DAYS_PER_WEEK + day);

			if (date > end) {
				continue;
			}

			state = (state * RANDOM_MULTIPLIER) % RANDOM_MODULUS;
			const key = formatDate(date);
			const penalty = day >= WEEKEND_START ? WEEKEND_PENALTY : 1;
			const generated = Math.max(0, Math.round((state / RANDOM_MODULUS) * RANDOM_SCALE - penalty));
			const count = props.data ? props.data[key] ?? 0 : generated;
			result.push({
				date: key,
				count,
				level: Math.min(MAX_LEVEL, count),
				column: week + 1,
				row: day + 1,
			});
		}
	}

	return result;
}
</script>
