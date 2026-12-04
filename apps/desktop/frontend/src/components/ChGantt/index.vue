<!--
用任务表与时间轴展示任务排期、进度、里程碑与依赖，支持拖动调整排期与样式面板
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="rootClasses"
		:style="rootStyle"
		tabindex="0"
		role="group"
		aria-label="甘特图"
		@pointerdown="handlePointerDown"
		@pointermove="handlePointerMove"
		@pointerup="handlePointerUp"
		@pointerleave="handlePointerLeave"
		@keydown="handleKeyDown"
	>
		<div
			class="ch-gantt__topbar"
			data-diagram-ui
		>
			<div
				v-if="editable"
				class="ch-gantt__toolbar"
				role="toolbar"
				aria-label="新增任务与里程碑"
			>
				<button
					type="button"
					class="ch-diagram__tool"
					title="新增任务"
					aria-label="新增任务"
					@click="addTask('task')"
					v-html="ADD_TASK_ICON"
				>
				</button>

				<button
					type="button"
					class="ch-diagram__tool"
					title="新增里程碑"
					aria-label="新增里程碑"
					@click="addTask('milestone')"
					v-html="ADD_MILESTONE_ICON"
				>
				</button>
			</div>

			<div
				class="ch-gantt__scale"
				role="group"
				aria-label="时间刻度"
			>
				<button
					:title="`时间刻度：${item.label}`"
					:aria-label="`时间刻度：${item.label}`"
					v-for="item in scaleItems"
					:key="item.value"
					type="button"
					:class="['ch-gantt__scale-item', { 'is-active': scaleState === item.value }]"
					:aria-pressed="scaleState === item.value"
					@click="changeScale(item.value)"
				>
					{{ item.label }}
				</button>
			</div>
		</div>

		<div
			v-if="isEmpty"
			class="ch-diagram__empty"
		>
			暂无内容
		</div>

		<div
			class="ch-gantt__scroll"
		>
			<div
				class="ch-gantt__content"
				:style="contentStyle"
			>
				<div
					class="ch-gantt__corner"
				>
					<span
						class="ch-gantt__head"
					>
						任务
					</span>

					<span
						class="ch-gantt__head"
					>
						负责人
					</span>

					<span
						class="ch-gantt__head is-days"
					>
						天数
					</span>
				</div>

				<div
					class="ch-gantt__axis"
				>
					<div
						class="ch-gantt__axis-row is-top"
					>
						<div
							v-for="(cell, index) in layout.axis.topCells"
							:key="`top-${index}`"
							class="ch-gantt__axis-cell is-top"
							:style="axisCellStyle(cell)"
						>
							{{ cell.label }}
						</div>
					</div>

					<div
						class="ch-gantt__axis-row is-bottom"
					>
						<div
							v-for="(cell, index) in layout.axis.bottomCells"
							:key="`bottom-${index}`"
							:class="['ch-gantt__axis-cell', 'is-bottom', { 'is-weekend': cell.isWeekend }]"
							:style="axisCellStyle(cell)"
						>
							{{ cell.label }}
						</div>
					</div>
				</div>

				<div
					class="ch-gantt__grid"
				>
					<div
						v-for="view in layout.rows"
						:key="view.task.id"
						:class="['ch-gantt__row', `is-${view.kind}`]"
						:data-task-row="view.task.id"
					>
						<div
							class="ch-gantt__cell is-name"
							:style="{ paddingLeft: `${8 + view.depth * 18}px` }"
							@pointerdown="onRowPointerDown($event, view.task.id)"
							@dblclick="openNameEditor(view.task.id, $event.currentTarget)"
						>
							<button
								:title="collapsed.has(view.task.id) ? '展开分组' : '折叠分组'"
								v-if="view.kind === 'group'"
								type="button"
								class="ch-gantt__fold"
								:aria-label="collapsed.has(view.task.id) ? '展开分组' : '折叠分组'"
								@pointerdown.stop
								@click.stop="toggleCollapse(view.task.id)"
							>
								{{ collapsed.has(view.task.id) ? "▸" : "▾" }}
							</button>

							<span
								class="ch-gantt__name"
								:data-task-name="view.task.id"
							>
								{{ view.name }}
							</span>
						</div>

						<div
							class="ch-gantt__cell"
						>
							{{ view.owner }}
						</div>

						<div
							class="ch-gantt__cell is-days"
						>
							{{ view.days === null ? "-" : view.days }}
						</div>
					</div>
				</div>

				<div
					class="ch-gantt__timeline"
				>
					<svg
						class="ch-gantt__svg"
						:width="layout.timelineWidth"
						:height="layout.rowsHeight"
					>
						<g
							class="ch-gantt__grid-lines"
						>
							<template
								v-for="item in gridLineItems"
								:key="item.key"
							>
								<rect
									v-if="item.isWeekend"
									class="ch-gantt__weekend"
									:x="item.x"
									y="0"
									:width="DAY_WIDTH"
									:height="layout.rowsHeight"
								></rect>

								<line
									class="ch-gantt__grid-line"
									:x1="item.x"
									y1="0"
									:x2="item.x"
									:y2="layout.rowsHeight"
								></line>
							</template>

							<line
								v-for="row in rowLineItems"
								:key="`row-${row}`"
								class="ch-gantt__grid-line is-row"
								x1="0"
								:y1="row * ROW_HEIGHT"
								:x2="layout.timelineWidth"
								:y2="row * ROW_HEIGHT"
							></line>
						</g>

						<line
							v-if="todayX >= 0"
							class="ch-gantt__today"
							:x1="todayX"
							y1="0"
							:x2="todayX"
							:y2="layout.rowsHeight"
						></line>

						<g
							class="ch-gantt__dependencies"
						>
							<GanttDependencyView
								v-for="item in dependencyRenderItems"
								:key="item.dependency.id"
								:dependency="item.dependency"
								:drawing="item.drawing"
								:is-solid="item.isSolid"
								:class-names="item.classNames"
								:style-vars="item.styleVars"
								@dep-down="handleDependencyPointerDown"
							/>
						</g>

						<g
							class="ch-gantt__bars"
						>
							<GanttBar
								v-for="item in barRenderItems"
								:key="item.view.task.id"
								:view="item.view"
								:drawing="item.drawing"
								:width="item.width"
								:progress-width="item.progressWidth"
								:y-translate="item.yTranslate"
								:class-names="item.classNames"
								:style-vars="item.styleVars"
								:is-selected="item.isSelected"
								:is-editable="editable"
								@bar-down="handleBarPointerDown"
								@hover="hoverId = $event"
							/>
						</g>
					</svg>

					<div
						v-if="hoverView"
						class="ch-gantt__tooltip"
						:style="tooltipStyle"
					>
						<div
							class="ch-gantt__tooltip-line is-title"
						>
							{{ hoverView.name }}
						</div>

						<div
							v-if="hoverView.kind === 'milestone'"
							class="ch-gantt__tooltip-line"
						>
							{{ hoverView.startValue }}
						</div>

						<template
							v-else-if="hoverView.start !== null && hoverView.end !== null"
						>
							<div
								class="ch-gantt__tooltip-line"
							>
								{{ formatDate(hoverView.start) }} ~ {{ formatDate(hoverView.end) }}
							</div>

							<div
								class="ch-gantt__tooltip-line"
							>
								天数 {{ hoverView.days }} · 进度 {{ hoverView.progress }}%
							</div>
						</template>
					</div>
				</div>
			</div>
		</div>

		<div
			class="ch-gantt__divider"
			data-diagram-ui
			:style="{ left: `${gridWidth}px` }"
			@pointerdown="startGridResize"
		></div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, watchEffect } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import GanttBar from "@/components/ChGantt/GanttBar.vue";
import GanttDependencyView from "@/components/ChGantt/GanttDependency.vue";
import { useInView } from "@/composables/useMotion";
import { applyStyleChangeToItems, buildEdgeStyleVars, buildNodeStyleVars, buildSketchLine, buildStrokeClassNames, createDiagramId, createHistory, createRandom, buildTextBlock, createStylePanel, drawArrowMarker, drawPolyline, drawShape, filterUniqueById, getArrowMarkerLength, getColorValue, getSketchFillStyle, hashSeed, isSameIds, normalizeEdgeStyle, normalizeNodeStyle, toggleId } from "@/utils/diagram";

import type { BarDrawing, DragState, GanttLayout, GanttTaskView } from "@/components/ChGantt/gantt-types";
import type { DiagramBox, DiagramEdgeStyle, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramStyleChange, DiagramStylePanel, DiagramStyleSchema, DiagramStyleSelection } from "@/types";
import type { GanttData, GanttDependency, GanttScale, GanttTask, GanttTaskKind } from "@/types/modules/gantt";

interface GanttProps {
	data?: GanttData;
	scale?: GanttScale;
	defaultScale?: GanttScale;
	today?: string;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

const props = withDefaults(defineProps<GanttProps>(), {
	data: undefined,
	scale: undefined,
	defaultScale: "day",
	today: undefined,
	look: "formal",
	editable: false,
	seed: 1,
	height: undefined,
});

const emit = defineEmits<{
	change: [data: GanttData];
	select: [ids: string[]];
	scaleChange: [scale: GanttScale];
}>();

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow", "routing"],
	shapes: [],
};

const COLOR_NAMES = ["default", "gray", "red", "orange", "yellow", "green", "blue", "violet"];

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;

const DATE_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/;

const DAY_MS = 86400000;

const DAY_WIDTH = 28;

const HEADER_HEIGHT = 56;

const ROW_HEIGHT = 36;

const TASK_BAR_HEIGHT = 18;

const GROUP_BAR_HEIGHT = 6;

const GROUP_FOLD = 8;

const MILESTONE_SIZE = 12;

const BAR_RADIUS = 5;

const ARROW_SIZE = 9;

const DEPENDENCY_GAP = 0;

const LABEL_GAP = 6;

const PROGRESS_LABEL_OFFSET = 10;

const DEPENDENCY_TEXT_HEIGHT = 20;

const DEPENDENCY_TEXT_OPTIONS = {
	maxWidth: 9999,
	formalSize: 11,
	sketchSize: 11,
	lineHeight: DEPENDENCY_TEXT_HEIGHT,
};

const MIN_ELBOW = 8;
const DEPENDENCY_CLEARANCE = 6;

const DEFAULT_GRID_WIDTH = 240;

const MIN_GRID_WIDTH = 140;

const MAX_GRID_WIDTH = 480;

const PROGRESS_STEP = 5;

const INDENT_THRESHOLD = 40;

const IN_VIEW_MARGIN = "0px 0px -40px 0px";

const HALF = 2;

const PERCENT = 100;

const ADD_TASK_ICON = "<svg viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" aria-hidden=\"true\"><rect x=\"3\" y=\"5\" width=\"14\" height=\"6\" rx=\"1.5\"/><path d=\"M10 2v3M10 11v3M7 13h6\"/></svg>";

const ADD_MILESTONE_ICON = "<svg viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M10 3l7 7-7 7-7-7z\"/><path d=\"M10 7v6M7 10h6\"/></svg>";

/**
 * 解析 YYYY-MM-DD 为 UTC 时间戳，格式或日期不合法时返回 null
 */
function parseDate(value: string): number | null {
	const match = DATE_PATTERN.exec(value);

	if (!match) {
		return null;
	}

	const year = Number(match[1]);
	const month = Number(match[2]);
	const day = Number(match[3]);
	const time = Date.UTC(year, month - 1, day);
	const check = new Date(time);

	if (check.getUTCFullYear() !== year || check.getUTCMonth() !== month - 1 || check.getUTCDate() !== day) {
		return null;
	}

	return time;
}

/**
 * 把时间戳格式化为 YYYY-MM-DD
 */
function formatDate(time: number): string {
	const date = new Date(time);
	const year = date.getUTCFullYear();
	const month = String(date.getUTCMonth() + 1).padStart(2, "0");
	const day = String(date.getUTCDate()).padStart(2, "0");

	return `${year}-${month}-${day}`;
}

/**
 * 增加指定天数
 */
function addDays(time: number, days: number): number {
	return time + days * DAY_MS;
}

/**
 * 计算两个时间戳相差的天数
 */
function diffDays(later: number, earlier: number): number {
	return Math.round((later - earlier) / DAY_MS);
}

/**
 * 读取所在周的周一
 */
function startOfWeek(time: number): number {
	const weekday = (new Date(time).getUTCDay() + 6) % 7;

	return time - weekday * DAY_MS;
}

/**
 * 读取所在月的第一天
 */
function startOfMonth(time: number): number {
	const date = new Date(time);

	return Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), 1);
}

/**
 * 读取所在月的最后一天
 */
function endOfMonth(time: number): number {
	const date = new Date(time);

	return Date.UTC(date.getUTCFullYear(), date.getUTCMonth() + 1, 0);
}

/**
 * 读取是否为周末
 */
function isWeekend(time: number): boolean {
	const weekday = new Date(time).getUTCDay();

	return weekday === 0 || weekday === 6;
}

/**
 * 读取时间刻度，不合法时按天处理
 */
function normalizeScale(value: string | undefined): GanttScale {
	if (value === "week" || value === "month") {
		return value;
	}

	return "day";
}

/**
 * 读取任务类型，不合法时按普通任务处理
 */
function normalizeKind(value: string | undefined): GanttTaskKind {
	if (value === "group" || value === "milestone") {
		return value;
	}

	return "task";
}

/**
 * 读取进度，限制在 0 到 100
 */
function normalizeProgress(value: unknown): number {
	const number = typeof value === "number" ? value : Number(value);

	if (!Number.isFinite(number)) {
		return 0;
	}

	return Math.min(PERCENT, Math.max(0, Math.round(number)));
}

/**
 * 读取任务颜色，只接受预设色名或 #rrggbb
 */
function normalizeColor(value: string | undefined): string | null {
	if (typeof value !== "string" || !value) {
		return null;
	}

	if (value === "default" || COLOR_NAMES.includes(value) || HEX_COLOR_PATTERN.test(value)) {
		return value;
	}

	return null;
}

/**
 * 把颜色映射为描边或填充的 CSS 值，预设色随主题换值
 */
function getBarColorValue(value: string | null, kind: "stroke" | "fill"): string | null {
	if (!value || value === "default") {
		return null;
	}

	return getColorValue(value, kind);
}

/**
 * 规范化数据：过滤重复 id 与引用不存在任务的依赖
 */
function normalizeData(data: GanttData): { tasks: GanttTask[]; dependencies: GanttDependency[] } {
	const tasks: GanttTask[] = [];
	const taskIds = new Set<string>();

	for (const task of filterUniqueById(data.tasks || [], "甘特图任务")) {
		tasks.push({
			...task,
			name: task.name === undefined || task.name === null ? "" : String(task.name),
			start: String(task.start || ""),
			end: task.end === undefined || task.end === null ? "" : String(task.end),
			kind: normalizeKind(task.kind),
			style: normalizeNodeStyle(task.style),
		});
		taskIds.add(task.id);
	}

	const dependencies: GanttDependency[] = [];

	for (const dependency of filterUniqueById(data.dependencies || [], "甘特图依赖")) {
		if (taskIds.has(dependency.from) && taskIds.has(dependency.to)) {
			dependencies.push({
				...dependency,
				style: normalizeEdgeStyle(dependency.style),
			});
		}
	}

	return {
		tasks,
		dependencies,
	};
}

/**
 * 读取任务的有效父分组 id，引用不存在或非分组任务时按根任务处理
 */
function resolveParent(task: GanttTask, kinds: Record<string, GanttTaskKind>): string | null {
	if (!task.parent) {
		return null;
	}

	if (kinds[task.parent] !== "group") {
		return null;
	}

	return task.parent;
}

/**
 * 计算任务深度：沿父分组向上计数
 */
function computeDepth(id: string, parents: Record<string, string | null>): number {
	let depth = 0;
	let cursor = parents[id];

	while (cursor) {
		depth++;
		cursor = parents[cursor];
	}

	return depth;
}

/**
 * 计算时间轴起点与终点，按刻度对齐到周或月
 */
function computeAxisRange(dates: number[], today: number, scale: GanttScale): { axisStart: number; axisEnd: number } {
	const all = [...dates, today];
	let minTime = all.length ? all[0] : today;
	let maxTime = minTime;

	for (const time of all) {
		minTime = Math.min(minTime, time);
		maxTime = Math.max(maxTime, time);
	}

	if (scale === "month") {
		return {
			axisStart: startOfMonth(addDays(startOfMonth(minTime), -1)),
			axisEnd: endOfMonth(addDays(startOfMonth(maxTime), 32)),
		};
	}

	if (scale === "week") {
		return {
			axisStart: startOfWeek(minTime) - 7 * DAY_MS,
			axisEnd: startOfWeek(maxTime) + 14 * DAY_MS,
		};
	}

	return {
		axisStart: minTime - 2 * DAY_MS,
		axisEnd: maxTime + 8 * DAY_MS,
	};
}

/**
 * 生成时间轴顶部与底部两行刻度单元
 */
function buildAxis(axisStart: number, totalDays: number, scale: GanttScale): { topCells: Array<{ left: number; width: number; label: string; isWeekend: boolean }>; bottomCells: Array<{ left: number; width: number; label: string; isWeekend: boolean }> } {
	const topCells: Array<{ left: number; width: number; label: string; isWeekend: boolean }> = [];
	const bottomCells: Array<{ left: number; width: number; label: string; isWeekend: boolean }> = [];
	const dayIndex = (time: number): number => diffDays(time, axisStart);
	const axisEndTime = addDays(axisStart, totalDays - 1);

	if (scale === "month") {
		let cursor = axisStart;

		while (cursor <= axisEndTime) {
			const year = new Date(cursor).getUTCFullYear();
			const nextYear = Date.UTC(year + 1, 0, 1);
			const yearEnd = Math.min(nextYear - DAY_MS, axisEndTime);

			topCells.push({
				left: dayIndex(cursor) * DAY_WIDTH,
				width: (diffDays(yearEnd, cursor) + 1) * DAY_WIDTH,
				label: `${year}年`,
				isWeekend: false,
			});
			cursor = addDays(yearEnd, 1);
		}

		let monthCursor = axisStart;

		while (monthCursor <= axisEndTime) {
			const monthEnd = Math.min(endOfMonth(monthCursor), axisEndTime);

			bottomCells.push({
				left: dayIndex(monthCursor) * DAY_WIDTH,
				width: (diffDays(monthEnd, monthCursor) + 1) * DAY_WIDTH,
				label: `${new Date(monthCursor).getUTCMonth() + 1}月`,
				isWeekend: false,
			});
			monthCursor = addDays(monthEnd, 1);
		}
	} else if (scale === "week") {
		let cursor = startOfWeek(axisStart);

		while (cursor <= axisEndTime) {
			const year = new Date(cursor).getUTCFullYear();
			const nextYear = Date.UTC(year + 1, 0, 1);
			const yearEnd = Math.min(nextYear - DAY_MS, axisEndTime);

			topCells.push({
				left: dayIndex(cursor) * DAY_WIDTH,
				width: (diffDays(yearEnd, cursor) + 1) * DAY_WIDTH,
				label: `${year}年`,
				isWeekend: false,
			});
			cursor = addDays(yearEnd, 1);
		}

		let weekCursor = startOfWeek(axisStart);

		while (weekCursor <= axisEndTime) {
			const weekEnd = Math.min(weekCursor + 6 * DAY_MS, axisEndTime);
			const month = new Date(weekCursor).getUTCMonth() + 1;
			const day = new Date(weekCursor).getUTCDate();

			bottomCells.push({
				left: dayIndex(weekCursor) * DAY_WIDTH,
				width: (diffDays(weekEnd, weekCursor) + 1) * DAY_WIDTH,
				label: `${month}/${day}`,
				isWeekend: false,
			});
			weekCursor = addDays(weekEnd, 1);
		}
	} else {
		let cursor = axisStart;

		while (cursor <= axisEndTime) {
			const year = new Date(cursor).getUTCFullYear();
			const month = new Date(cursor).getUTCMonth();
			const nextMonth = Date.UTC(year, month + 1, 1);
			const monthEnd = Math.min(nextMonth - DAY_MS, axisEndTime);

			topCells.push({
				left: dayIndex(cursor) * DAY_WIDTH,
				width: (diffDays(monthEnd, cursor) + 1) * DAY_WIDTH,
				label: `${year}年${month + 1}月`,
				isWeekend: false,
			});
			cursor = addDays(monthEnd, 1);
		}

		for (let day = 0; day < totalDays; day++) {
			const time = addDays(axisStart, day);

			bottomCells.push({
				left: day * DAY_WIDTH,
				width: DAY_WIDTH,
				label: String(new Date(time).getUTCDate()),
				isWeekend: isWeekend(time),
			});
		}
	}

	return {
		topCells,
		bottomCells,
	};
}

/**
 * 组装任务条与里程碑的 CSS 变量：style 优先于 color，默认任务使用主色
 */
function buildBarStyle(style: DiagramNodeStyle, color: string | null, look: DiagramLook): { vars: Record<string, string>; hasColor: boolean } {
	const merged: DiagramNodeStyle = {
		...style,
	};
	const strokeValue = getBarColorValue(color, "stroke");
	const fillValue = getBarColorValue(color, "fill");

	if (!merged.stroke && strokeValue) {
		merged.stroke = strokeValue;
	}

	if (!merged.fill && fillValue) {
		merged.fill = fillValue;
	}

	const hasColor = Boolean(merged.stroke || merged.fill);

	return {
		vars: buildNodeStyleVars(merged, look),
		hasColor,
	};
}

/**
 * 绘制分组任务条：细条两端向下折角
 */
function buildGroupDrawing(width: number, look: DiagramLook, seed: number, fillStyle: "hachure" | "cross-hatch" | "solid" | "none"): BarDrawing {
	const drawing = drawShape("round-rect", width, GROUP_BAR_HEIGHT, look, seed, {
		radius: 3,
		fillStyle,
	});
	const random = createRandom(seed);
	let stubs = "";

	if (look === "sketch") {
		stubs = buildSketchLine({ x: 0, y: GROUP_BAR_HEIGHT }, { x: 0, y: GROUP_BAR_HEIGHT + GROUP_FOLD }, random) + buildSketchLine({ x: width, y: GROUP_BAR_HEIGHT }, { x: width, y: GROUP_BAR_HEIGHT + GROUP_FOLD }, random);
	} else {
		stubs = `M0 ${GROUP_BAR_HEIGHT}V${GROUP_BAR_HEIGHT + GROUP_FOLD}M${width} ${GROUP_BAR_HEIGHT}V${GROUP_BAR_HEIGHT + GROUP_FOLD}`;
	}

	return {
		fill: drawing.fill,
		stroke: drawing.stroke + stubs,
		hachure: drawing.hachure,
	};
}

/**
 * 沿线段方向把端点回退指定长度
 */
function trimPoint(point: DiagramPoint, toward: DiagramPoint, length: number): DiagramPoint {
	const deltaX = toward.x - point.x;
	const deltaY = toward.y - point.y;
	const distance = Math.hypot(deltaX, deltaY);

	if (distance < 0.001) {
		return point;
	}

	return {
		x: point.x + deltaX / distance * length,
		y: point.y + deltaY / distance * length,
	};
}

/**
 * 核验折线每一段是否避开任务条和条后文字
 */
function verifyDependencyPoints(points: DiagramPoint[], obstacles: DiagramBox[]): boolean {
	for (let index = 1; index < points.length; index++) {
		const start = points[index - 1];
		const end = points[index];

		for (const obstacle of obstacles) {
			const right = obstacle.x + obstacle.width;
			const bottom = obstacle.y + obstacle.height;
			const isHorizontal = start.y === end.y;
			const clearance = isHorizontal && index > 1 && index < points.length - 1 ? DEPENDENCY_CLEARANCE : 0;
			const isBlocked = isHorizontal
				? start.y > obstacle.y - clearance && start.y < bottom + clearance && Math.max(start.x, end.x) > obstacle.x && Math.min(start.x, end.x) < right
				: start.x > obstacle.x && start.x < right && Math.max(start.y, end.y) > obstacle.y && Math.min(start.y, end.y) < bottom;

			if (isBlocked) {
				return false;
			}
		}
	}

	return true;
}

/**
 * 计算依赖线走点，优先从条末右伸后下行，受阻时沿行间空隙绕行
 */
function buildDependencyPoints(from: DiagramPoint, to: DiagramPoint, routing: string, rows: GanttTaskView[]): DiagramPoint[] {
	if (routing === "straight") {
		return [from, to];
	}

	const obstacles: DiagramBox[] = [];
	const corridors = [from.x + MIN_ELBOW, to.x - MIN_ELBOW];

	for (const view of rows) {
		if (view.start === null) {
			continue;
		}

		let height = TASK_BAR_HEIGHT;
		let top = view.centerY - height / HALF;

		if (view.kind === "milestone") {
			height = MILESTONE_SIZE;
			top = view.centerY - height / HALF;
		} else if (view.kind === "group") {
			height = GROUP_BAR_HEIGHT + GROUP_FOLD;
			top = view.centerY - GROUP_BAR_HEIGHT / HALF;
		}

		const width = view.kind === "milestone" ? MILESTONE_SIZE : view.endX - view.startX;

		obstacles.push({
			x: view.startX,
			y: top,
			width,
			height,
		});
		corridors.push(view.startX - MIN_ELBOW, view.startX + width + MIN_ELBOW);

		if (view.kind === "task" || view.kind === "milestone") {
			const text = view.kind === "task" ? `${view.progress}%` : view.name;
			const textWidth = buildTextBlock(text, DEPENDENCY_TEXT_OPTIONS).width;
			const textY = view.centerY - (view.kind === "task" ? PROGRESS_LABEL_OFFSET : 0);

			obstacles.push({
				x: view.startX + width + LABEL_GAP,
				y: textY - DEPENDENCY_TEXT_HEIGHT / HALF,
				width: textWidth,
				height: DEPENDENCY_TEXT_HEIGHT,
			});
			corridors.push(view.startX + width + LABEL_GAP + textWidth + MIN_ELBOW);
		}
	}

	const startX = from.x + MIN_ELBOW;
	const endX = to.x - MIN_ELBOW;
	const direct = [
		from,

		{
			x: startX,
			y: from.y,
		},

		{
			x: startX,
			y: to.y,
		},

		to,
	];

	const direction = to.y >= from.y ? 1 : -1;
	const startGaps = [from.y + direction * ROW_HEIGHT / HALF, from.y - direction * ROW_HEIGHT / HALF];
	const endGaps = [to.y - direction * ROW_HEIGHT / HALF, to.y + direction * ROW_HEIGHT / HALF];
	let bestPoints = direct;
	let bestLength = Infinity;

	for (const startY of startGaps) {
		for (const endY of endGaps) {
			for (const corridorX of corridors) {
				const points = [
					from,

					{
						x: startX,
						y: from.y,
					},

					{
						x: startX,
						y: startY,
					},

					{
						x: corridorX,
						y: startY,
					},

					{
						x: corridorX,
						y: endY,
					},

					{
						x: endX,
						y: endY,
					},

					{
						x: endX,
						y: to.y,
					},

					to,
				];

				if (!verifyDependencyPoints(points, obstacles)) {
					continue;
				}

				let length = 0;

				for (let index = 1; index < points.length; index++) {
					length += Math.abs(points[index].x - points[index - 1].x) + Math.abs(points[index].y - points[index - 1].y);
				}

				if (length < bestLength) {
					bestPoints = points;
					bestLength = length;
				}
			}
		}
	}

	return bestPoints;
}

/**
 * 绘制一条依赖线，返回线条、两端标记与点击区域路径
 */
function buildDependencyDrawing(from: DiagramPoint, to: DiagramPoint, style: DiagramEdgeStyle, look: DiagramLook, seed: number, rows: GanttTaskView[]): { line: string; head: string; headFill: string; hit: string } {
	const routing = style.routing || "orthogonal";
	const points = buildDependencyPoints(from, to, routing, rows);
	const startArrow = style.startArrow || "none";
	const endArrow = style.endArrow || "arrow";
	const endLength = getArrowMarkerLength(endArrow, ARROW_SIZE);
	const startLength = getArrowMarkerLength(startArrow, ARROW_SIZE);
	const first = points[0];
	const second = points[1];
	const last = points[points.length - 1];
	const secondLast = points[points.length - HALF];
	const trimmedStart = trimPoint(first, second, startLength);
	const trimmedEnd = trimPoint(last, secondLast, endLength);
	const linePoints: DiagramPoint[] = [trimmedStart];

	for (let index = 1; index < points.length - 1; index++) {
		linePoints.push(points[index]);
	}

	linePoints.push(trimmedEnd);
	const line = drawPolyline(linePoints, look, seed, routing === "curved");
	const endMarker = drawArrowMarker(endArrow, last, secondLast, look, seed, ARROW_SIZE);
	const startMarker = drawArrowMarker(startArrow, first, second, look, seed, ARROW_SIZE);

	return {
		line,
		head: startMarker.stroke + endMarker.stroke,
		headFill: startMarker.fill + endMarker.fill,
		hit: line,
	};
}

/**
 * 读取连接点的位置，用于依赖线的起止
 */
function getLinkAnchor(view: GanttTaskView, side: "from" | "to"): DiagramPoint | null {
	if (view.start === null) {
		return null;
	}

	const centerY = view.centerY;

	if (view.kind === "milestone") {
		const centerX = view.startX + MILESTONE_SIZE / HALF;

		return {
			x: side === "from" ? centerX + MILESTONE_SIZE / HALF : centerX - MILESTONE_SIZE / HALF,
			y: centerY,
		};
	}

	return {
		x: side === "from" ? view.endX : view.startX,
		y: centerY,
	};
}

const rootRef = ref<HTMLElement | null>(null);
const data = ref<GanttData>(props.data ?? { tasks: [], dependencies: [] });
const scaleState = ref<GanttScale>(props.scale ?? normalizeScale(props.defaultScale));
const selection = ref<string[]>([]);
const isShown = ref(false);
const collapsed = ref<Set<string>>(new Set());
const gridWidth = ref(DEFAULT_GRID_WIDTH);
const hoverId = ref<string | null>(null);
const dragState = ref<DragState | null>(null);
const history = createHistory<GanttData>();
const lastEmitted = ref<GanttData | null>(null);
const pendingEdit = ref<string | null>(null);
const gridResize = ref<{ startClientX: number; startWidth: number } | null>(null);
let panel: DiagramStylePanel | null = null;

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const todayTime = parseDate(props.today || formatDate(Date.now())) || Date.UTC(2026, 9, 14);

const normalized = computed(() => normalizeData(data.value));

const computedRanges = computed(() => {
	const kinds: Record<string, GanttTaskKind> = {};
	const parents: Record<string, string | null> = {};
	const starts: Record<string, number | null> = {};
	const ends: Record<string, number | null> = {};

	for (const task of normalized.value.tasks) {
		kinds[task.id] = normalizeKind(task.kind);
		starts[task.id] = parseDate(task.start);
		ends[task.id] = task.end ? parseDate(task.end) : starts[task.id];
	}

	for (const task of normalized.value.tasks) {
		parents[task.id] = resolveParent(task, kinds);
	}

	const collectRange = (id: string): { start: number | null; end: number | null } => {
		let rangeStart = starts[id];
		let rangeEnd = ends[id];

		for (const task of normalized.value.tasks) {
			if (parents[task.id] === id) {
				const child = collectRange(task.id);

				if (rangeStart === null || (child.start !== null && child.start < rangeStart)) {
					rangeStart = child.start;
				}

				if (rangeEnd === null || (child.end !== null && child.end > rangeEnd)) {
					rangeEnd = child.end;
				}
			}
		}

		return {
			start: rangeStart,
			end: rangeEnd,
		};
	};
	const ranges: Record<string, { start: number | null; end: number | null }> = {};

	for (const task of normalized.value.tasks) {
		ranges[task.id] = collectRange(task.id);
	}

	const conflictIds = new Set<string>();

	for (const dependency of normalized.value.dependencies) {
		const fromEnd = ranges[dependency.from] ? ranges[dependency.from].end : null;
		const toStart = ranges[dependency.to] ? ranges[dependency.to].start : null;

		if (fromEnd !== null && toStart !== null && toStart < fromEnd) {
			conflictIds.add(dependency.to);
		}
	}

	return {
		parents,
		ranges,
		conflictIds,
	};
});

const layout = computed<GanttLayout>(() => {
	const visible: GanttTask[] = [];

	for (const task of normalized.value.tasks) {
		let ancestor = computedRanges.value.parents[task.id];
		let isHidden = false;

		while (ancestor) {
			if (collapsed.value.has(ancestor)) {
				isHidden = true;
				break;
			}

			ancestor = computedRanges.value.parents[ancestor];
		}

		if (!isHidden) {
			visible.push(task);
		}
	}

	const validDates: number[] = [];

	for (const task of normalized.value.tasks) {
		const range = computedRanges.value.ranges[task.id];

		if (range.start !== null) {
			validDates.push(range.start);
		}

		if (range.end !== null) {
			validDates.push(range.end);
		}
	}

	const range = computeAxisRange(validDates, todayTime, scaleState.value);
	const totalDays = diffDays(range.axisEnd, range.axisStart) + 1;
	const timelineWidth = totalDays * DAY_WIDTH;
	const rows: GanttTaskView[] = [];
	const viewById: Record<string, GanttTaskView> = {};

	for (const task of visible) {
		const kind = normalizeKind(task.kind);
		const ownStart = parseDate(task.start);
		const ownEnd = task.end ? parseDate(task.end) : ownStart;
		let start = ownStart;
		let end = ownEnd;

		if (kind === "group") {
			start = computedRanges.value.ranges[task.id].start;
			end = computedRanges.value.ranges[task.id].end;
		} else if (kind === "milestone") {
			end = ownStart;
		} else if (end !== null && start !== null && end < start) {
			end = start;
		}

		const startX = start !== null ? diffDays(start, range.axisStart) * DAY_WIDTH : 0;
		const endX = end !== null ? (diffDays(end, range.axisStart) + 1) * DAY_WIDTH : startX;
		const rowIndex = rows.length;
		const days = start !== null && end !== null ? diffDays(end, start) + 1 : null;
		const view: GanttTaskView = {
			task,
			kind,
			name: task.name,
			start,
			end,
			startValue: task.start,
			endValue: task.end || "",
			progress: normalizeProgress(task.progress),
			owner: task.owner === undefined || task.owner === null ? "" : String(task.owner),
			parent: computedRanges.value.parents[task.id],
			depth: computeDepth(task.id, computedRanges.value.parents),
			style: normalizeNodeStyle(task.style),
			color: normalizeColor(task.color),
			days,
			hasConflict: computedRanges.value.conflictIds.has(task.id),
			rowIndex,
			startX,
			endX,
			centerY: rowIndex * ROW_HEIGHT + ROW_HEIGHT / HALF,
		};

		rows.push(view);
		viewById[task.id] = view;
	}

	return {
		rows,
		viewById,
		axisStart: range.axisStart,
		axisEnd: range.axisEnd,
		totalDays,
		timelineWidth,
		rowsHeight: rows.length * ROW_HEIGHT,
		scale: scaleState.value,
		axis: buildAxis(range.axisStart, totalDays, scaleState.value),
	};
});

const previewLayout = computed<GanttLayout>(() => {
	const drag = dragState.value;

	if (!drag) {
		return layout.value;
	}

	const view = layout.value.viewById[drag.taskId];

	if (!view || view.start === null || view.end === null || drag.mode === "connect" || drag.mode === "reorder") {
		return layout.value;
	}

	const deltaDays = Math.round((drag.currentClientX - drag.startClientX) / DAY_WIDTH);
	const rows = [...layout.value.rows];
	const viewById: Record<string, GanttTaskView> = {
		...layout.value.viewById,
	};
	const updateIndex = view.rowIndex;

	if (drag.mode === "move") {
		rows[updateIndex] = {
			...view,
			start: addDays(view.start, deltaDays),
			end: addDays(view.end, deltaDays),
			startX: view.startX + deltaDays * DAY_WIDTH,
			endX: view.endX + deltaDays * DAY_WIDTH,
		};
	} else if (drag.mode === "resize-start") {
		const nextStart = addDays(view.start, deltaDays);

		if (nextStart <= view.end) {
			rows[updateIndex] = {
				...view,
				start: nextStart,
				startX: view.startX + deltaDays * DAY_WIDTH,
			};
		}
	} else if (drag.mode === "resize-end") {
		const nextEnd = addDays(view.end, deltaDays);

		if (nextEnd >= view.start) {
			rows[updateIndex] = {
				...view,
				end: nextEnd,
				endX: view.endX + deltaDays * DAY_WIDTH,
			};
		}
	} else if (drag.mode === "progress") {
		const width = view.endX - view.startX;

		if (width > 0) {
			const delta = (drag.currentClientX - drag.startClientX) / width * PERCENT;
			const nextProgress = Math.min(PERCENT, Math.max(0, Math.round((view.progress + delta) / PROGRESS_STEP) * PROGRESS_STEP));

			rows[updateIndex] = {
				...view,
				progress: nextProgress,
			};
		}
	}

	viewById[drag.taskId] = rows[updateIndex];

	return {
		...layout.value,
		rows,
		viewById,
	};
});

const isEmpty = computed(() => layout.value.rows.length === 0);

const hoverView = computed(() => (hoverId.value ? previewLayout.value.viewById[hoverId.value] : null));

const rootClasses = computed(() => ["ch-diagram", "ch-gantt", `is-${currentLook.value}`, { "is-editable": props.editable, "is-in": isShown.value }]);

const rootStyle = computed(() => ({
	height: typeof props.height === "number" ? `${props.height}px` : props.height,
}));

const contentStyle = computed(() => ({
	gridTemplateColumns: `${gridWidth.value}px ${layout.value.timelineWidth}px`,
	gridTemplateRows: `${HEADER_HEIGHT}px ${layout.value.rowsHeight}px`,
}));

const gridLineItems = computed(() => {
	const items: Array<{ key: string; x: number; isWeekend: boolean }> = [];

	for (let day = 0; day <= layout.value.totalDays; day++) {
		const time = addDays(layout.value.axisStart, day);

		items.push({
			key: `line-${day}`,
			x: day * DAY_WIDTH,
			isWeekend: day < layout.value.totalDays && layout.value.scale === "day" && isWeekend(time),
		});
	}

	return items;
});

const rowLineItems = computed(() => {
	const rows: number[] = [];

	for (let row = 0; row <= layout.value.rows.length; row++) {
		rows.push(row);
	}

	return rows;
});

const todayX = computed(() => diffDays(todayTime, layout.value.axisStart) * DAY_WIDTH + DAY_WIDTH / HALF);

const scaleItems: Array<{ value: GanttScale; label: string }> = [
	{
		value: "day",
		label: "日",
	},

	{
		value: "week",
		label: "周",
	},

	{
		value: "month",
		label: "月",
	},
];

const barRenderItems = computed(() => {
	const items: Array<{
		view: GanttTaskView;
		drawing: BarDrawing;
		width: number;
		progressWidth: number;
		yTranslate: number;
		classNames: string[];
		styleVars: Record<string, string | number>;
		isSelected: boolean;
	}> = [];

	for (const view of previewLayout.value.rows) {
		if (view.start === null) {
			continue;
		}

		const barStyle = buildBarStyle(view.style, view.color, currentLook.value);
		const fillStyle = getSketchFillStyle(view.style, Boolean(view.color));
		const classNames = ["ch-diagram__node", "ch-gantt__bar", `is-${view.kind}`];

		if (!barStyle.hasColor) {
			classNames.push("is-tone-primary");
		}

		classNames.push(buildStrokeClassNames(view.style.strokeWidth, view.style.strokeStyle));

		if (selection.value.includes(view.task.id)) {
			classNames.push("is-selected");
		}

		if (view.hasConflict) {
			classNames.push("is-conflict");
		}

		const styleVars: Record<string, string | number> = {
			"--dg-order": view.rowIndex,
			...barStyle.vars,
		};
		const width = view.endX - view.startX;

		if (view.kind === "milestone") {
			items.push({
				view,
				drawing: drawShape("diamond", MILESTONE_SIZE, MILESTONE_SIZE, currentLook.value, hashSeed(props.seed, view.task.id), {
					fillStyle,
				}),
				width: MILESTONE_SIZE,
				progressWidth: 0,
				yTranslate: view.centerY - MILESTONE_SIZE / HALF,
				classNames,
				styleVars,
				isSelected: selection.value.includes(view.task.id),
			});
		} else if (view.kind === "group") {
			items.push({
				view,
				drawing: buildGroupDrawing(width, currentLook.value, hashSeed(props.seed, view.task.id), fillStyle),
				width,
				progressWidth: 0,
				yTranslate: view.centerY - GROUP_BAR_HEIGHT / HALF,
				classNames,
				styleVars,
				isSelected: selection.value.includes(view.task.id),
			});
		} else {
			items.push({
				view,
				drawing: drawShape("round-rect", width, TASK_BAR_HEIGHT, currentLook.value, hashSeed(props.seed, view.task.id), {
					radius: BAR_RADIUS,
					fillStyle,
				}),
				width,
				progressWidth: width * view.progress / PERCENT,
				yTranslate: view.centerY - TASK_BAR_HEIGHT / HALF,
				classNames,
				styleVars,
				isSelected: selection.value.includes(view.task.id),
			});
		}
	}

	return items;
});

const dependencyRenderItems = computed(() => {
	const items: Array<{
		dependency: GanttDependency;
		drawing: { line: string; head: string; headFill: string; hit: string };
		isSolid: boolean;
		classNames: string[];
		styleVars: Record<string, string | number>;
	}> = [];

	for (const dependency of normalized.value.dependencies) {
		const from = previewLayout.value.viewById[dependency.from];
		const to = previewLayout.value.viewById[dependency.to];

		if (!from || !to) {
			continue;
		}

		const fromAnchor = getLinkAnchor(from, "from");
		const toAnchor = getLinkAnchor(to, "to");

		if (!fromAnchor || !toAnchor) {
			continue;
		}

		const style = normalizeEdgeStyle(dependency.style);
		const fromPoint = {
			x: fromAnchor.x + DEPENDENCY_GAP,
			y: fromAnchor.y,
		};
		const toPoint = {
			x: toAnchor.x - DEPENDENCY_GAP,
			y: toAnchor.y,
		};
		const isSolid = !style.strokeStyle || style.strokeStyle === "solid";
		const classNames = ["ch-diagram__edge", buildStrokeClassNames(style.strokeWidth, style.strokeStyle)];

		if (selection.value.includes(dependency.id)) {
			classNames.push("is-selected");
		}

		items.push({
			dependency,
			drawing: buildDependencyDrawing(fromPoint, toPoint, style, currentLook.value, hashSeed(props.seed, dependency.id), previewLayout.value.rows),
			isSolid,
			classNames,
			styleVars: {
				"--dg-order": 0,
				...buildEdgeStyleVars(style),
			},
		});
	}

	return items;
});

const tooltipStyle = computed(() => {
	if (!hoverView.value) {
		return {};
	}

	return {
		left: `${hoverView.value.startX + DAY_WIDTH}px`,
		top: `${hoverView.value.centerY - ROW_HEIGHT / HALF}px`,
	};
});

/**
 * 读取刻度单元样式
 * @param cell 刻度单元
 * @return 位置样式
 */
function axisCellStyle(cell: { left: number; width: number }): Record<string, string> {
	return {
		left: `${cell.left}px`,
		width: `${cell.width}px`,
	};
}

/**
 * 更新选择并通知外部
 * @param ids 选中 id
 */
function setSelection(ids: string[]): void {
	if (isSameIds(ids, selection.value)) {
		return;
	}

	selection.value = ids;
	emit("select", ids);
}

/**
 * 写入新数据并触发变更事件，不记录历史
 * @param next 新数据
 */
function applyData(next: GanttData): void {
	lastEmitted.value = next;
	data.value = next;
	emit("change", next);
	const normalizedNext = normalizeData(next);
	const existing: string[] = [];

	for (const id of selection.value) {
		let isKept = false;

		for (const task of normalizedNext.tasks) {
			if (task.id === id) {
				isKept = true;
				break;
			}
		}

		for (const dependency of normalizedNext.dependencies) {
			if (dependency.id === id) {
				isKept = true;
				break;
			}
		}

		if (isKept) {
			existing.push(id);
		}
	}

	setSelection(existing);
}

/**
 * 提交一次编辑：记录修改前的数据用于撤销
 * @param next 新数据
 * @param mergeKey 合并键
 */
function commit(next: GanttData, mergeKey: string | null = null): void {
	history.push(data.value, mergeKey);
	applyData(next);
}

/**
 * 撤销上一步编辑
 */
function undo(): void {
	const previous = history.undo(data.value);

	if (previous !== null) {
		applyData(previous);
	}
}

/**
 * 重做被撤销的编辑
 */
function redo(): void {
	const next = history.redo(data.value);

	if (next !== null) {
		applyData(next);
	}
}

/**
 * 读取样式面板需要的选中元素样式
 * @param current 当前数据
 * @param ids 选中 id
 * @return 样式面板选择
 */
function getStyleSelection(current: GanttData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};

	for (const task of current.tasks || []) {
		if (ids.includes(task.id)) {
			result.nodes.push({
				style: normalizeNodeStyle(task.style),
			});
		}
	}

	for (const dependency of current.dependencies || []) {
		if (ids.includes(dependency.id)) {
			result.edges.push(normalizeEdgeStyle(dependency.style));
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中元素
 * @param current 当前数据
 * @param ids 选中 id
 * @param change 样式修改
 * @return 新数据
 */
function buildStyledData(current: GanttData, ids: string[], change: DiagramStyleChange): GanttData | null {
	if (change.target === "node") {
		return {
			...current,
			tasks: applyStyleChangeToItems(current.tasks || [], ids, change),
		};
	}

	return {
		...current,
		dependencies: applyStyleChangeToItems(current.dependencies || [], ids, change),
	};
}

/**
 * 处理指针按下：空白处取消选择
 * @param event 指针事件
 */
function handlePointerDown(event: PointerEvent): void {
	const target = event.target as Element | null;

	if (!target || target.closest("[data-diagram-ui]") || target.closest(".ch-diagram__editor")) {
		return;
	}

	if (event.button !== 0 || !props.editable) {
		return;
	}

	const nodeTarget = target.closest("[data-node-id]");
	const edgeTarget = target.closest("[data-edge-id]");

	if (nodeTarget || edgeTarget) {
		return;
	}

	setSelection([]);
}

/**
 * 处理拖动手柄按下：记录拖动状态
 * @param taskId 任务 id
 * @param mode 拖动模式
 * @param clientX 指针横坐标
 * @param clientY 指针纵坐标
 */
function handleBarPointerDown(taskId: string, mode: string, clientX: number, clientY: number): void {
	if (!props.editable) {
		return;
	}

	if (!selection.value.includes(taskId)) {
		setSelection([taskId]);
	}

	dragState.value = {
		mode: mode as DragState["mode"],
		taskId,
		startClientX: clientX,
		startClientY: clientY,
		currentClientX: clientX,
		currentClientY: clientY,
	};
}

/**
 * 处理依赖按下：选中或切换该依赖
 * @param dependencyId 依赖 id
 * @param shiftKey 是否按住 Shift
 */
function handleDependencyPointerDown(dependencyId: string, shiftKey: boolean): void {
	if (!props.editable) {
		return;
	}

	if (shiftKey) {
		setSelection(toggleId(selection.value, dependencyId));
	} else if (!selection.value.includes(dependencyId)) {
		setSelection([dependencyId]);
	}
}

/**
 * 处理指针移动：更新拖动预览
 * @param event 指针事件
 */
function handlePointerMove(event: PointerEvent): void {
	if (!dragState.value) {
		return;
	}

	dragState.value = {
		...dragState.value,
		currentClientX: event.clientX,
		currentClientY: event.clientY,
	};
}

/**
 * 读取拖动结束时命中的行
 * @param drag 拖动状态
 * @return 目标行索引
 */
function getTargetRowIndex(drag: DragState): number {
	const view = layout.value.viewById[drag.taskId];

	if (!view) {
		return -1;
	}

	const deltaRows = Math.round((drag.currentClientY - drag.startClientY) / ROW_HEIGHT);

	return Math.min(layout.value.rows.length - 1, Math.max(0, view.rowIndex + deltaRows));
}

/**
 * 提交一次拖动编辑
 */
function handlePointerUp(): void {
	const drag = dragState.value;

	if (!drag) {
		return;
	}

	const view = layout.value.viewById[drag.taskId];

	dragState.value = null;

	if (drag.mode === "connect") {
		const targetIndex = getTargetRowIndex(drag);
		const target = layout.value.rows[targetIndex];

		if (view && target && target.task.id !== drag.taskId) {
			const dependencyId = createDiagramId("dep");

			commit({
				...data.value,
				dependencies: [...(data.value.dependencies || []), {
					id: dependencyId,
					from: drag.taskId,
					to: target.task.id,
				}],
			});
		}

		return;
	}

	if (drag.mode === "reorder") {
		commitReorder(drag);

		return;
	}

	if (!view || view.start === null || view.end === null) {
		return;
	}

	const deltaDays = Math.round((drag.currentClientX - drag.startClientX) / DAY_WIDTH);

	if (drag.mode === "move") {
		if (deltaDays === 0) {
			return;
		}

		commit({
			...data.value,
			tasks: updateTaskDates(data.value.tasks || [], drag.taskId, view.start, view.end, deltaDays, deltaDays),
		});
	} else if (drag.mode === "resize-start") {
		const nextStart = addDays(view.start, deltaDays);

		if (nextStart <= view.end && deltaDays !== 0) {
			commit({
				...data.value,
				tasks: updateTaskDates(data.value.tasks || [], drag.taskId, view.start, view.end, deltaDays, 0),
			});
		}
	} else if (drag.mode === "resize-end") {
		const nextEnd = addDays(view.end, deltaDays);

		if (nextEnd >= view.start && deltaDays !== 0) {
			commit({
				...data.value,
				tasks: updateTaskDates(data.value.tasks || [], drag.taskId, view.start, view.end, 0, deltaDays),
			});
		}
	} else if (drag.mode === "progress") {
		const width = view.endX - view.startX;

		if (width > 0) {
			const delta = (drag.currentClientX - drag.startClientX) / width * PERCENT;
			const nextProgress = Math.min(PERCENT, Math.max(0, Math.round((view.progress + delta) / PROGRESS_STEP) * PROGRESS_STEP));

			if (nextProgress !== view.progress) {
				commit({
					...data.value,
					tasks: updateTaskProgress(data.value.tasks || [], drag.taskId, nextProgress),
				});
			}
		}
	}
}

/**
 * 结束拖动，指针离开组件也提交
 */
function handlePointerLeave(): void {
	if (dragState.value) {
		handlePointerUp();
	}
}

/**
 * 写入任务起止日期的偏移，返回新任务数组
 * @param tasks 任务数组
 * @param id 任务 id
 * @param start 原开始时间戳
 * @param end 原结束时间戳
 * @param startDelta 开始偏移天数
 * @param endDelta 结束偏移天数
 * @return 新任务数组
 */
function updateTaskDates(tasks: GanttTask[], id: string, start: number, end: number, startDelta: number, endDelta: number): GanttTask[] {
	const result: GanttTask[] = [];

	for (const task of tasks) {
		if (task.id !== id) {
			result.push(task);
			continue;
		}

		const next: GanttTask = {
			...task,
			start: formatDate(addDays(start, startDelta)),
		};

		if (task.kind !== "milestone") {
			next.end = formatDate(addDays(end, endDelta));
		} else {
			delete next.end;
		}

		result.push(next);
	}

	return result;
}

/**
 * 写入任务进度，返回新任务数组
 * @param tasks 任务数组
 * @param id 任务 id
 * @param progress 进度
 * @return 新任务数组
 */
function updateTaskProgress(tasks: GanttTask[], id: string, progress: number): GanttTask[] {
	const result: GanttTask[] = [];

	for (const task of tasks) {
		result.push(task.id === id ? {
			...task,
			progress,
		} : task);
	}

	return result;
}

/**
 * 提交任务行的排序或缩进
 * @param drag 拖动状态
 */
function commitReorder(drag: DragState): void {
	const targetIndex = getTargetRowIndex(drag);
	const target = layout.value.rows[targetIndex];

	if (!target || target.task.id === drag.taskId) {
		return;
	}

	const tasks = data.value.tasks || [];
	const deltaX = drag.currentClientX - drag.startClientX;
	let next: GanttTask[] = [];

	if (deltaX > INDENT_THRESHOLD && target.task.kind === "group") {
		for (const task of tasks) {
			next.push(task.id === drag.taskId ? {
				...task,
				parent: target.task.id,
			} : task);
		}
	} else {
		const dragged = tasks.find((task) => task.id === drag.taskId);

		if (!dragged) {
			return;
		}

		const moved: GanttTask[] = [];

		for (const task of tasks) {
			if (task.id !== drag.taskId) {
				moved.push(task);
			}
		}

		let originalIndex = -1;
		let targetOriginalIndex = -1;

		for (let index = 0; index < tasks.length; index++) {
			if (tasks[index].id === drag.taskId) {
				originalIndex = index;
			}

			if (tasks[index].id === target.task.id) {
				targetOriginalIndex = index;
			}
		}

		let insertIndex = moved.length;

		for (let index = 0; index < moved.length; index++) {
			if (moved[index].id === target.task.id) {
				insertIndex = originalIndex < targetOriginalIndex ? index + 1 : index;
				break;
			}
		}

		next = [...moved.slice(0, insertIndex), dragged, ...moved.slice(insertIndex)];
	}

	commit({
		...data.value,
		tasks: next,
	});
}

/**
 * 处理行拖动的指针按下
 * @param event 指针事件
 * @param taskId 任务 id
 */
function onRowPointerDown(event: PointerEvent, taskId: string): void {
	if (!props.editable || event.button !== 0) {
		return;
	}

	dragState.value = {
		mode: "reorder",
		taskId,
		startClientX: event.clientX,
		startClientY: event.clientY,
		currentClientX: event.clientX,
		currentClientY: event.clientY,
	};
}

/**
 * 处理键盘：删除、撤销重做与取消选择
 * @param event 键盘事件
 */
function handleKeyDown(event: KeyboardEvent): void {
	const target = event.target as Element | null;

	if (target && target.closest("textarea, input")) {
		return;
	}

	const isModifier = event.ctrlKey || event.metaKey;

	if (isModifier && (event.key === "z" || event.key === "Z")) {
		event.preventDefault();

		if (event.shiftKey) {
			redo();
		} else {
			undo();
		}

		return;
	}

	if (isModifier && (event.key === "y" || event.key === "Y")) {
		event.preventDefault();
		redo();

		return;
	}

	if (event.key === "Delete" || event.key === "Backspace") {
		if (selection.value.length) {
			event.preventDefault();
			deleteSelection();
		}

		return;
	}

	if (event.key === "Escape") {
		setSelection([]);
	}
}

/**
 * 删除选中任务与依赖
 */
function deleteSelection(): void {
	const ids = selection.value;
	const tasks: GanttTask[] = [];
	const dependencies: GanttDependency[] = [];
	const deletedIds = new Set<string>();

	for (const task of data.value.tasks || []) {
		if (ids.includes(task.id)) {
			deletedIds.add(task.id);
		}
	}

	for (const task of data.value.tasks || []) {
		if (ids.includes(task.id)) {
			continue;
		}

		const next: GanttTask = {
			...task,
		};

		if (next.parent && deletedIds.has(next.parent)) {
			delete next.parent;
		}

		tasks.push(next);
	}

	for (const dependency of data.value.dependencies || []) {
		if (!ids.includes(dependency.id) && !ids.includes(dependency.from) && !ids.includes(dependency.to)) {
			dependencies.push(dependency);
		}
	}

	commit({
		...data.value,
		tasks,
		dependencies,
	});
	setSelection([]);
}

/**
 * 双击任务名进入编辑
 * @param taskId 任务 id
 * @param cell 名称单元
 */
function openNameEditor(taskId: string, cell: EventTarget | null): void {
	if (!props.editable || !cell) {
		return;
	}

	const cellElement = cell as HTMLElement;
	const task = data.value.tasks?.find((item) => item.id === taskId);

	if (!task) {
		return;
	}

	const rect = cellElement.getBoundingClientRect();
	const editor = document.createElement("textarea");
	let isClosed = false;

	editor.className = currentLook.value === "sketch" ? "ch-diagram__editor is-sketch" : "ch-diagram__editor";
	editor.value = task.name || "";
	editor.setAttribute("aria-label", "编辑任务名");
	editor.style.left = `${rect.left}px`;
	editor.style.top = `${rect.top}px`;
	editor.style.width = `${Math.max(96, rect.width)}px`;
	editor.style.height = `${Math.max(28, rect.height)}px`;
	editor.style.fontSize = "13px";

	const close = (): void => {
		if (isClosed) {
			return;
		}

		isClosed = true;
		editor.remove();
		rootRef.value?.focus({
			preventScroll: true,
		});
	};

	editor.addEventListener("keydown", (event: KeyboardEvent) => {
		event.stopPropagation();

		if (event.isComposing) {
			return;
		}

		if (event.key === "Enter" && !event.shiftKey) {
			event.preventDefault();
			const value = editor.value;

			close();
			commitName(taskId, value);
		} else if (event.key === "Escape") {
			event.preventDefault();
			close();
		}
	});
	editor.addEventListener("blur", () => {
		if (isClosed) {
			return;
		}

		const value = editor.value;

		close();
		commitName(taskId, value);
	});
	editor.addEventListener("pointerdown", (event: PointerEvent) => {
		event.stopPropagation();
	});
	document.body.appendChild(editor);
	editor.focus({
		preventScroll: true,
	});
	editor.select();
}

/**
 * 提交任务名修改，内容未变化时不提交
 * @param taskId 任务 id
 * @param name 新名称
 */
function commitName(taskId: string, name: string): void {
	const trimmed = name.trim();
	const task = data.value.tasks?.find((item) => item.id === taskId);

	if (!task || (task.name || "") === trimmed) {
		return;
	}

	const tasks: GanttTask[] = [];

	for (const item of data.value.tasks || []) {
		tasks.push(item.id === taskId ? {
			...item,
			name: trimmed,
		} : item);
	}

	commit({
		...data.value,
		tasks,
	});
}

/**
 * 新增任务或里程碑并进入名称编辑
 * @param kind 任务类型
 */
function addTask(kind: GanttTaskKind): void {
	const id = createDiagramId(kind === "milestone" ? "milestone" : "task");
	const start = formatDate(todayTime);
	const name = kind === "milestone" ? "里程碑" : "任务";
	const nextTask: GanttTask = {
		id,
		name,
		start,
		kind,
	};

	if (kind !== "milestone") {
		nextTask.end = formatDate(addDays(todayTime, 5));
		nextTask.progress = 0;
	}

	pendingEdit.value = id;
	commit({
		...data.value,
		tasks: [...(data.value.tasks || []), nextTask],
	});
	setSelection([id]);
	void nextTick(() => {
		if (pendingEdit.value) {
			const cell = rootRef.value?.querySelector(`[data-task-name="${pendingEdit.value}"]`) as HTMLElement | null;

			pendingEdit.value = null;
			openNameEditor(id, cell);
		}
	});
}

/**
 * 切换时间刻度
 * @param next 新刻度
 */
function changeScale(next: GanttScale): void {
	const value = normalizeScale(next);

	if (value === scaleState.value) {
		return;
	}

	scaleState.value = value;
	emit("scaleChange", value);
}

/**
 * 折叠或展开分组
 * @param taskId 分组 id
 */
function toggleCollapse(taskId: string): void {
	const next = new Set(collapsed.value);

	if (next.has(taskId)) {
		next.delete(taskId);
	} else {
		next.add(taskId);
	}

	collapsed.value = next;
}

/**
 * 开始拖动任务表分隔线
 * @param event 指针事件
 */
function startGridResize(event: PointerEvent): void {
	if (event.button !== 0) {
		return;
	}

	gridResize.value = {
		startClientX: event.clientX,
		startWidth: gridWidth.value,
	};

	const handleMove = (moveEvent: PointerEvent): void => {
		const resize = gridResize.value;

		if (!resize) {
			return;
		}

		const nextWidth = Math.min(MAX_GRID_WIDTH, Math.max(MIN_GRID_WIDTH, resize.startWidth + moveEvent.clientX - resize.startClientX));

		gridWidth.value = nextWidth;
	};
	const handleUp = (): void => {
		gridResize.value = null;
		window.removeEventListener("pointermove", handleMove);
		window.removeEventListener("pointerup", handleUp);
	};

	window.addEventListener("pointermove", handleMove);
	window.addEventListener("pointerup", handleUp);
}

useInView(rootRef, () => {
	isShown.value = true;
}, IN_VIEW_MARGIN);

watch(() => props.data, (next) => {
	if (next !== undefined && next !== lastEmitted.value) {
		history.clear();
		data.value = next;
	}
});

watch(() => props.scale, (next) => {
	if (next !== undefined) {
		scaleState.value = normalizeScale(next);
	}
});

watch(() => props.editable, (next) => {
	if (!next && selection.value.length) {
		setSelection([]);
	}
});

watchEffect(() => {
	if (!panel) {
		return;
	}

	panel.update({
		nodes: props.editable ? getStyleSelection(data.value, selection.value).nodes : [],
		edges: props.editable ? getStyleSelection(data.value, selection.value).edges : [],
		look: currentLook.value,
	});
});

onMounted(() => {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	panel = createStylePanel(root, STYLE_SCHEMA, (change: DiagramStyleChange) => {
		const next = buildStyledData(data.value, selection.value, change);

		if (next) {
			commit(next);
		}
	});
});

onBeforeUnmount(() => {
	if (panel) {
		panel.destroy();
		panel = null;
	}
});

defineExpose(useDiagramExport(rootRef, "甘特图"));
</script>
