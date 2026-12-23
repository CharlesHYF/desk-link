<!--
排行榜，前三名领奖台与进度条列表，数据更新时整行平滑换位并标出名次变化
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		ref="rootRef"
		class="ch-lb"
	>
		<div
			class="ch-lb__podium"
		>
			<div
				v-for="podium in podiumEntries"
				:key="`pod-${podium.entry.name}`"
				class="ch-lb__pod"
				:class="`is-${podium.rank}`"
				:data-key="`pod-${podium.entry.name}`"
			>
				<ChAvatar
					:name="podium.entry.name"
					:size="podium.rank === 1 ? CHAMPION_AVATAR_SIZE : PODIUM_AVATAR_SIZE"
				/>

				<b>
					{{ podium.entry.name }}
				</b>

				<span>
					{{ formatScore(podium.entry.score) }}
				</span>

				<div
					class="ch-lb__step"
				>
					<i>
						{{ podium.rank }}
					</i>
				</div>
			</div>
		</div>

		<ol
			class="ch-lb__list"
		>
			<li
				v-for="(entry, entryIndex) in sortedEntries"
				:key="entry.name"
				class="ch-lb__row"
				:class="{
					'is-top': entryIndex < PODIUM_SIZE,
				}"
				:data-key="entry.name"
			>
				<span
					class="ch-lb__rank"
				>
					{{ entryIndex + 1 }}
				</span>

				<ChAvatar
					:name="entry.name"
					:size="ROW_AVATAR_SIZE"
				/>

				<div
					class="ch-lb__main"
				>
					<b>
						{{ entry.name }}
					</b>

					<span
						class="ch-lb__bar"
					>
						<i
							:style="{
								width: `${getBarPercent(entry.score)}%`,
							}"
						>
						</i>
					</span>
				</div>

				<span
					class="ch-lb__score"
				>
					{{ formatScore(entry.score) }}
				</span>

				<span
					class="ch-lb__d"
					:class="getDeltaClass(entry.name)"
				>
					{{ getDeltaText(entry.name) }}
				</span>
			</li>
		</ol>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import ChAvatar from "@/components/ChAvatar/index.vue";
import { getMotionSpeed } from "@/utils/dom";

import type { LeaderboardEntry } from "@/types";

interface LeaderboardProps {
	data?: LeaderboardEntry[];
	unit?: string;
}

interface PodiumEntry {
	entry: LeaderboardEntry;
	rank: number;
}

const PODIUM_SIZE = 3;

const CHAMPION_AVATAR_SIZE = 56;

const PODIUM_AVATAR_SIZE = 44;

const ROW_AVATAR_SIZE = 30;

const FULL_PERCENT = 100;

const BAR_PRECISION = 1;

const PODIUM_DISPLAY_ORDER = [1, 0, 2];

const props = withDefaults(defineProps<LeaderboardProps>(), {
	data: () => [],
	unit: "",
});

const rootRef = ref<HTMLElement | null>(null);
const rankDeltas = ref<Record<string, number>>({});
let previousRanks: Record<string, number> = {};

const sortedEntries = computed<LeaderboardEntry[]>(() => sortEntries(props.data));

const podiumEntries = computed<PodiumEntry[]>(() => {
	const podium: PodiumEntry[] = [];

	for (const rankIndex of PODIUM_DISPLAY_ORDER) {
		const entry = sortedEntries.value[rankIndex];

		if (entry) {
			podium.push({
				entry,
				rank: rankIndex + 1,
			});
		}
	}

	return podium;
});

const topScore = computed(() => {
	const first = sortedEntries.value[0];

	return first ? first.score : 1;
});

previousRanks = buildRankMap(sortedEntries.value);

watch(() => props.data, (nextData) => {
	const beforeRects = captureRects();
	const nextSorted = sortEntries(nextData);
	const deltas: Record<string, number> = {};

	for (const [rankIndex, entry] of nextSorted.entries()) {
		const previousRank = previousRanks[entry.name];

		if (previousRank !== undefined) {
			deltas[entry.name] = previousRank - rankIndex;
		}
	}

	rankDeltas.value = deltas;
	previousRanks = buildRankMap(nextSorted);
	void nextTick(() => {
		playFlip(beforeRects);
	});
}, {
	deep: true,
});

/**
 * 按分数从高到低排序
 * @param entries 排行数据
 */
function sortEntries(entries: LeaderboardEntry[]): LeaderboardEntry[] {
	return entries.slice().sort((first, second) => second.score - first.score);
}

/**
 * 记录每个名字对应的名次序号
 * @param entries 已排序数据
 */
function buildRankMap(entries: LeaderboardEntry[]): Record<string, number> {
	const ranks: Record<string, number> = {};

	for (const [rankIndex, entry] of entries.entries()) {
		ranks[entry.name] = rankIndex;
	}

	return ranks;
}

/**
 * 格式化分数并追加单位
 * @param score 分数
 */
function formatScore(score: number): string {
	return `${score.toLocaleString()}${props.unit}`;
}

/**
 * 计算分数相对第一名的进度条百分比
 * @param score 分数
 */
function getBarPercent(score: number): string {
	return ((score / topScore.value) * FULL_PERCENT).toFixed(BAR_PRECISION);
}

/**
 * 计算名次变化的样式类
 * @param name 名字
 */
function getDeltaClass(name: string): string {
	const delta = rankDeltas.value[name] ?? 0;

	if (delta > 0) {
		return "is-up";
	}

	if (delta < 0) {
		return "is-down";
	}

	return "";
}

/**
 * 生成名次变化文案，未变化时显示短横
 * @param name 名字
 */
function getDeltaText(name: string): string {
	const delta = rankDeltas.value[name] ?? 0;

	if (delta > 0) {
		return `▲${delta}`;
	}

	if (delta < 0) {
		return `▼${-delta}`;
	}

	return "--";
}

/**
 * 记录更新前各行的位置
 */
function captureRects(): Map<string, DOMRect> {
	const rects = new Map<string, DOMRect>();
	const root = rootRef.value;

	if (!root) {
		return rects;
	}

	for (const element of root.querySelectorAll<HTMLElement>("[data-key]")) {
		rects.set(element.dataset.key ?? "", element.getBoundingClientRect());
	}

	return rects;
}

/**
 * 从旧位置平滑移动到新位置
 * @param beforeRects 更新前的位置
 */
function playFlip(beforeRects: Map<string, DOMRect>): void {
	const root = rootRef.value;

	if (!root || !getMotionSpeed()) {
		return;
	}

	for (const element of root.querySelectorAll<HTMLElement>("[data-key]")) {
		const before = beforeRects.get(element.dataset.key ?? "");

		if (!before) {
			continue;
		}

		const after = element.getBoundingClientRect();
		const deltaX = before.left - after.left;
		const deltaY = before.top - after.top;

		if (!deltaX && !deltaY) {
			continue;
		}

		element.style.transition = "none";
		element.style.transform = `translate(${deltaX}px, ${deltaY}px)`;
		void element.offsetWidth;
		element.style.transition = "transform var(--ch-d-slow) var(--ch-ease)";
		element.style.transform = "";
	}
}
</script>
