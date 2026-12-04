<!--
展示智能体对表格数据的增删改建议，逐行扫过显示变化并可逐行取舍后应用
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		ref="rootRef"
		class="ch-diff-table"
		:style="{
			'--diff-table-cols': Math.max(columns.length, 1),
		}"
	>
		<div
			class="ch-diff-table__head"
		>
			<span
				class="ch-diff-table__title"
			>
				{{ title }}
			</span>

			<span
				class="ch-diff-table__hint"
			>
				{{ hint }}
			</span>
		</div>

		<div
			class="ch-diff-table__grid ch-diff-table__columns"
		>
			<span
				v-for="column in columns"
				:key="column.key"
				class="ch-diff-table__cell"
			>
				{{ column.title }}
			</span>
		</div>

		<div
			ref="bodyRef"
			class="ch-diff-table__body"
		>
			<div
				ref="sweepRef"
				class="ch-diff-table__sweep"
			>
			</div>

			<div
				v-for="(row, rowIndex) in rows"
				:key="row.id"
				class="ch-diff-table__grid ch-diff-table__row"
				:class="buildRowClass(row, rowIndex)"
				:role="row.change !== 'none' ? 'checkbox' : undefined"
				:aria-checked="row.change !== 'none' ? acceptedIds.has(row.id) : undefined"
				:aria-disabled="row.change !== 'none' && !isRowRevealed(rowIndex) ? true : undefined"
				:tabindex="isRowInteractive(row, rowIndex) ? 0 : undefined"
				@click="clickRow(row, rowIndex)"
				@keydown="handleRowKeydown($event, row, rowIndex)"
			>
				<span
					v-for="(column, columnIndex) in columns"
					:key="column.key"
					class="ch-diff-table__cell"
				>
					<template
						v-if="isCellModified(row, column) && isShowingChange(row, rowIndex)"
					>
						<DiffTableValue
							:column="column"
							:value="getBeforeValue(row, column)"
							class-name="ch-diff-table__old"
						/>

						<DiffTableValue
							:column="column"
							:value="row.cells[column.key]"
							class-name="ch-diff-table__new"
						/>
					</template>

					<DiffTableValue
						v-else
						:column="column"
						:value="isCellModified(row, column) ? getBeforeValue(row, column) : row.cells[column.key]"
						:class-name="isCellStruck(row, rowIndex, column, columnIndex) ? 'is-struck' : ''"
					/>
				</span>

				<span
					class="ch-diff-table__mark"
				>
					<span
						v-if="row.change !== 'none'"
						class="ch-diff-table__check"
						v-html="ICONS.check"
					>
					</span>
				</span>
			</div>
		</div>

		<div
			class="ch-diff-table__foot"
		>
			<span
				class="ch-diff-table__summary"
			>
				{{ summary }}
			</span>

			<button
				type="button"
				class="ch-btn ch-btn--primary ch-btn--sm ch-diff-table__apply"
				:disabled="!acceptedRows.length"
				@click="applyChanges"
			>
				{{ `应用 ${acceptedRows.length} 项变更` }}
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import DiffTableValue from "@/components/ChDiffTable/DiffTableValue/index.vue";
import { useInView } from "@/composables/useMotion";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { DiffTableCellValue, DiffTableChange, DiffTableColumn, DiffTableRow } from "@/types";

interface DiffTableProps {
	title?: string;
	hint?: string;
	columns?: DiffTableColumn[];
	rows?: DiffTableRow[];
}

const SWEEP_ROW_MS = 240;

const SWEEP_FADE_OFFSET = 0.12;

const SUMMARY_LABELS: Array<{ change: DiffTableChange; label: string }> = [
	{
		change: "removed",
		label: "处删除",
	},

	{
		change: "added",
		label: "处新增",
	},

	{
		change: "modified",
		label: "处修改",
	},
];

defineOptions({
	name: "ChDiffTable",
});

const props = withDefaults(defineProps<DiffTableProps>(), {
	title: "",
	hint: "点击变更行切换是否采纳",
	columns: () => [],
	rows: () => [],
});

const emit = defineEmits<{
	apply: [rows: DiffTableRow[]];
	toggle: [row: DiffTableRow, accepted: boolean];
}>();

const rootRef = ref<HTMLElement | null>(null);

const bodyRef = ref<HTMLElement | null>(null);

const sweepRef = ref<HTMLElement | null>(null);

const acceptedIds = ref<Set<string>>(buildDefaultAccepted(props.rows));

const revealedCount = ref(0);

let hasSwept = false;

let stopSweep: (() => void) | null = null;

const acceptedRows = computed(() => {
	const result: DiffTableRow[] = [];

	for (const row of props.rows) {
		if (row.change !== "none" && acceptedIds.value.has(row.id)) {
			result.push(row);
		}
	}

	return result;
});

const summary = computed(() => buildSummary(props.rows, acceptedIds.value));

useInView(rootRef, startSweep);

watch(() => props.rows, (rows) => {
	acceptedIds.value = buildDefaultAccepted(rows);

	// 扫过结束后行数据变化直接显示全部变化
	if (hasSwept && !stopSweep) {
		revealedCount.value = rows.length;
	}
});

onBeforeUnmount(() => {
	if (stopSweep) {
		stopSweep();
	}
});

/**
 * 收集默认采纳的变更行，所有变更行默认采纳
 * @param rows 行数据
 */
function buildDefaultAccepted(rows: DiffTableRow[]): Set<string> {
	const ids = new Set<string>();

	for (const row of rows) {
		if (row.change !== "none") {
			ids.add(row.id);
		}
	}

	return ids;
}

/**
 * 读取单元格的显示文本
 * @param value 单元格值
 */
function getCellText(value: DiffTableCellValue | undefined): string {
	if (value === undefined || value === null) {
		return "";
	}

	return typeof value === "string" ? value : value.text;
}

/**
 * 组装已采纳变更的统计文案，没有变更行时提示没有变更
 * @param rows 行数据
 * @param ids 已采纳的行标识
 */
function buildSummary(rows: DiffTableRow[], ids: Set<string>): string {
	const counts: Record<string, number> = {};
	let changedCount = 0;

	for (const row of rows) {
		if (row.change === "none") {
			continue;
		}

		changedCount += 1;

		if (ids.has(row.id)) {
			counts[row.change] = (counts[row.change] || 0) + 1;
		}
	}

	if (!changedCount) {
		return "没有变更";
	}

	const parts: string[] = [];

	for (const item of SUMMARY_LABELS) {
		if (counts[item.change]) {
			parts.push(`${counts[item.change]} ${item.label}`);
		}
	}

	return parts.length ? parts.join(" · ") : "未采纳任何变更";
}

/**
 * 判断某行是否已被扫过
 * @param rowIndex 行下标
 */
function isRowRevealed(rowIndex: number): boolean {
	return rowIndex < revealedCount.value;
}

/**
 * 判断某行是否可切换采纳
 * @param row 行数据
 * @param rowIndex 行下标
 */
function isRowInteractive(row: DiffTableRow, rowIndex: number): boolean {
	return row.change !== "none" && isRowRevealed(rowIndex);
}

/**
 * 判断某行是否显示变化着色
 * @param row 行数据
 * @param rowIndex 行下标
 */
function isShowingChange(row: DiffTableRow, rowIndex: number): boolean {
	return isRowInteractive(row, rowIndex) && acceptedIds.value.has(row.id);
}

/**
 * 读取修改行某列的旧值
 * @param row 行数据
 * @param column 列定义
 */
function getBeforeValue(row: DiffTableRow, column: DiffTableColumn): DiffTableCellValue | undefined {
	return row.before ? row.before[column.key] : undefined;
}

/**
 * 判断修改行的某列是否被修改
 * @param row 行数据
 * @param column 列定义
 */
function isCellModified(row: DiffTableRow, column: DiffTableColumn): boolean {
	const beforeValue = getBeforeValue(row, column);

	return row.change === "modified" && beforeValue !== undefined && getCellText(beforeValue) !== getCellText(row.cells[column.key]);
}

/**
 * 判断删除行的某列是否加删除线，首列与标签列不加
 * @param row 行数据
 * @param rowIndex 行下标
 * @param column 列定义
 * @param columnIndex 列下标
 */
function isCellStruck(row: DiffTableRow, rowIndex: number, column: DiffTableColumn, columnIndex: number): boolean {
	return row.change === "removed" && isShowingChange(row, rowIndex) && columnIndex > 0 && column.type !== "tag";
}

/**
 * 组装行的状态类名
 * @param row 行数据
 * @param rowIndex 行下标
 */
function buildRowClass(row: DiffTableRow, rowIndex: number): string[] {
	const classNames = [`is-${row.change}`];
	const isInteractive = isRowInteractive(row, rowIndex);

	if (isRowRevealed(rowIndex)) {
		classNames.push("is-revealed");
	}

	if (isShowingChange(row, rowIndex)) {
		classNames.push("is-accepted");
	}

	if (isInteractive && !acceptedIds.value.has(row.id)) {
		classNames.push("is-declined");
	}

	if (isInteractive) {
		classNames.push("is-interactive");
	}

	return classNames;
}

/**
 * 进入视口后播放从上到下扫过表格的高亮条，扫过每一行时显示该行变化
 */
function startSweep(): void {
	const body = bodyRef.value;
	const sweep = sweepRef.value;
	const rowCount = props.rows.length;
	const speed = getMotionSpeed();
	const firstRow = body ? body.querySelector<HTMLElement>(".ch-diff-table__row") : null;
	hasSwept = true;

	if (!body || !sweep || !firstRow || speed <= 0 || typeof sweep.animate !== "function") {
		revealedCount.value = rowCount;

		return;
	}

	const rowHeight = firstRow.offsetHeight;
	const timers: Array<ReturnType<typeof setTimeout>> = [];
	sweep.style.height = `${rowHeight}px`;
	const animation = sweep.animate([
		{
			transform: `translateY(${-rowHeight}px)`,
			opacity: 0,
		},

		{
			opacity: 1,
			offset: SWEEP_FADE_OFFSET,
		},

		{
			opacity: 1,
			offset: 1 - SWEEP_FADE_OFFSET,
		},

		{
			transform: `translateY(${body.offsetHeight}px)`,
			opacity: 0,
		},
	], {
		duration: (rowCount + 1) * SWEEP_ROW_MS * speed,
		easing: "linear",
		fill: "forwards",
	});

	for (let rowIndex = 0; rowIndex < rowCount; rowIndex += 1) {
		timers.push(setTimeout(() => {
			revealedCount.value = Math.max(revealedCount.value, rowIndex + 1);

			if (rowIndex === rowCount - 1) {
				stopSweep = null;
			}
		}, (rowIndex + 1) * SWEEP_ROW_MS * speed));
	}

	stopSweep = () => {
		for (const timer of timers) {
			clearTimeout(timer);
		}

		animation.cancel();
	};
}

/**
 * 切换某一变更行的采纳状态
 * @param row 行数据
 */
function toggleRow(row: DiffTableRow): void {
	const nextAccepted = !acceptedIds.value.has(row.id);
	const nextIds = new Set(acceptedIds.value);

	if (nextAccepted) {
		nextIds.add(row.id);
	} else {
		nextIds.delete(row.id);
	}

	acceptedIds.value = nextIds;
	emit("toggle", row, nextAccepted);
}

/**
 * 点击可切换的行时切换采纳
 * @param row 行数据
 * @param rowIndex 行下标
 */
function clickRow(row: DiffTableRow, rowIndex: number): void {
	if (!isRowInteractive(row, rowIndex)) {
		return;
	}

	toggleRow(row);
}

/**
 * 按 Enter 或空格切换聚焦行的采纳状态
 * @param event 键盘事件
 * @param row 行数据
 * @param rowIndex 行下标
 */
function handleRowKeydown(event: KeyboardEvent, row: DiffTableRow, rowIndex: number): void {
	if (!isRowInteractive(row, rowIndex) || (event.key !== "Enter" && event.key !== " ")) {
		return;
	}

	event.preventDefault();
	toggleRow(row);
}

/**
 * 应用全部已采纳的变更
 */
function applyChanges(): void {
	if (!acceptedRows.value.length) {
		return;
	}

	emit("apply", acceptedRows.value);
}
</script>
