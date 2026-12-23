<!--
用逐级收窄的梯形展示各阶段数值与阶段间转化率，支持商务与手绘两种外观及阶段编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-funnel', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{ height }"
		tabindex="0"
		role="group"
		aria-label="漏斗图"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-diagram__nodes"
				>
					<g
						v-for="view in stageViews"
						:key="view.stage.id"
						:class="['ch-diagram__node', 'ch-funnel__stage', view.strokeClass, { 'is-selected': selection.includes(view.stage.id), 'is-hovered': hoveredId === view.stage.id }]"
						:data-node-id="view.stage.id"
						:transform="`translate(0 ${view.row.y})`"
						:style="view.vars"
						@pointerenter="hoveredId = view.stage.id"
						@pointerleave="hoveredId = null"
					>
						<g
							class="ch-diagram__node-body"
						>
							<rect
								class="ch-funnel__hit"
								:data-text-id="`label:${view.stage.id}`"
								:x="PADDING_X"
								y="0"
								:width="Math.max(0, view.row.labelRight - PADDING_X)"
								:height="view.row.height"
							>
							</rect>

							<text
								class="ch-funnel__label"
								:x="view.row.labelRight"
								:y="view.middleY"
								:style="{ fontSize: view.labelSize }"
							>
								{{ view.row.labelText }}

								<title
									v-if="view.row.labelText !== view.stage.label"
								>
									{{ view.stage.label }}
								</title>
							</text>

							<path
								v-if="view.leader"
								class="ch-funnel__leader"
								:d="view.leader"
							>
							</path>

							<g
								class="ch-funnel__segment"
								:data-text-id="`value:${view.stage.id}`"
							>
								<rect
									v-if="selection.includes(view.stage.id)"
									class="ch-diagram__selection"
									:x="view.row.centerX - view.halfWidth - SELECTION_PADDING"
									:y="-SELECTION_PADDING"
									:width="view.halfWidth * HALF + SELECTION_PADDING * HALF"
									:height="view.row.height + SELECTION_PADDING * HALF"
									:rx="SELECTION_RADIUS"
								>
								</rect>

								<path
									class="ch-diagram__shape-fill"
									:d="view.drawing.fill"
								>
								</path>

								<path
									v-if="view.drawing.hachure"
									class="ch-diagram__shape-hachure"
									:d="view.drawing.hachure"
								>
								</path>

								<path
									class="ch-diagram__shape-stroke"
									:d="view.drawing.stroke"
								>
								</path>

								<text
									:class="['ch-funnel__value', { 'is-inverse': view.isInverse && view.row.isValueInside, 'is-outside': !view.row.isValueInside }]"
									:x="view.row.valueX"
									:y="view.middleY + view.row.valueDy"
									:style="{ fontSize: view.valueSize }"
								>
									{{ view.row.valueText }}
								</text>
							</g>

							<text
								v-if="view.row.rateText && view.row.rateMode === 'stacked'"
								class="ch-funnel__rate-text is-stacked"
								:x="view.row.rateX"
								:y="view.middleY + view.row.rateDy"
							>
								{{ view.row.rateText }}
							</text>

							<g
								v-else-if="view.row.rateText"
								class="ch-funnel__rate"
								:transform="`translate(${view.row.rateX} ${view.middleY})`"
							>
								<path
									class="ch-funnel__rate-icon"
									d="M3.5 -5V4.5M0.5 1.5L3.5 4.5L6.5 1.5"
								>
								</path>

								<text
									class="ch-funnel__rate-text"
									:x="RATE_ICON_WIDTH"
									y="0"
								>
									{{ view.row.rateText }}
								</text>
							</g>
						</g>
					</g>
				</g>

				<rect
					ref="dropRef"
					class="ch-funnel__drop"
					:rx="SELECTION_RADIUS"
				>
				</rect>

				<text
					v-if="stages.length > 0"
					class="ch-funnel__total"
					:x="layout.centerX"
					:y="layout.totalY"
				>
					<tspan
						class="ch-funnel__total-label"
					>
						总转化率
					</tspan>

					<tspan
						class="ch-funnel__total-value"
						:dx="6"
					>
						{{ layout.totalText }}
					</tspan>
				</text>
			</g>
		</svg>

		<div
			v-if="stages.length === 0"
			class="ch-diagram__empty"
		>
			暂无内容
		</div>

		<div
			v-if="editable"
			class="ch-diagram__toolbar"
			data-diagram-ui
			data-diagram-toolbar
			role="toolbar"
			aria-label="新增阶段"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				title="新增阶段"
				aria-label="新增阶段"
				@click="addStage"
				v-html="ADD_ICON"
			>
			</button>
		</div>

		<div
			v-if="hoveredRow && hoveredStage"
			class="ch-funnel__tip"
			data-diagram-ui
			role="tooltip"
			:style="{ left: `${hoveredRow.centerX}px`, top: `${hoveredRow.y}px` }"
		>
			<span
				class="ch-funnel__tip-title"
			>
				{{ hoveredStage.label }}
			</span>

			<span
				class="ch-funnel__tip-row"
			>
				数值
				<b>
					{{ hoveredRow.valueText }}
				</b>
			</span>

			<span
				class="ch-funnel__tip-row"
			>
				占首阶段
				<b>
					{{ hoveredRow.shareText }}
				</b>
			</span>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, onUpdated, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildHachureSegments, buildRoundedPolyline, buildSketchLine, buildSketchPolyline, buildStrokeClassNames, buildTextBlock, createRandom, filterUniqueById, getColorValue, getFontSizePx, getHachureGap, getSketchFillStyle, getStrokeWidthPx, hashSeed, normalizeNodeStyle } from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type { DiagramBox, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramShapeDrawing, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextOptions } from "@/types";
import type { FunnelShape, FunnelStage } from "@/types";

interface FunnelProps {
	data?: FunnelStage[];
	shape?: FunnelShape;
	formatValue?: (value: number) => string;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface FunnelRow {
	id: string;
	index: number;
	y: number;
	height: number;
	points: DiagramPoint[];
	centerX: number;
	topWidth: number;
	bottomWidth: number;
	labelText: string;
	labelRight: number;
	leaderStart: number;
	leaderEnd: number;
	valueText: string;
	isValueInside: boolean;
	valueX: number;
	valueDy: number;
	rateText: string;
	rateMode: "side" | "stacked";
	rateX: number;
	rateDy: number;
	shareText: string;
}

interface FunnelLayout {
	rows: FunnelRow[];
	bodyLeft: number;
	bodyWidth: number;
	centerX: number;
	rowHeight: number;
	gap: number;
	startY: number;
	totalY: number;
	totalText: string;
}

interface StageSizes {
	label: DiagramTextOptions;
	value: DiagramTextOptions;
}

interface StageView {
	stage: FunnelStage;
	row: FunnelRow;
	middleY: number;
	drawing: DiagramShapeDrawing;
	isInverse: boolean;
	vars: Record<string, string>;
	strokeClass: string;
	labelSize: number;
	valueSize: number;
	halfWidth: number;
	leader: string;
}

const EMPTY_DATA: FunnelStage[] = [];

const ADD_ICON = "<svg viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M3 4.5h14l-3.2 5H6.2z\"/><path d=\"M7.4 12.5h5.2\"/><path d=\"M15 13v4M13 15h4\"/></svg>";

const DEFAULT_HEIGHT = 320;

const DEFAULT_WIDTH = 560;

const DEFAULT_SEED = 1;

const PADDING_X = 16;

const PADDING_TOP = 18;

const TOOLBAR_SPACE = 54;

const TOTAL_SPACE = 40;

const STAGE_GAP = 4;

const MAX_ROW_HEIGHT = 64;

const MIN_ROW_HEIGHT = 22;

const COLUMN_GAP = 14;

const MIN_LABEL_COLUMN = 36;

const LABEL_COLUMN_MAX = 84;

const RATE_ICON_WIDTH = 13;

const MIN_SEGMENT = 24;

const MIN_SIDE_BODY = 150;

const VALUE_RATE_GAP = 18;

const LAST_TAPER = 0.8;

const EQUAL_MIN_RATIO = 0.28;

const VALUE_PADDING = 16;

const MIN_VALUE_SLACK = 2;

const LEADER_GAP = 6;

const MIN_LEADER = 10;

const CORNER_RADIUS = 3;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 6;

const MIX_MAX = 100;

const MIX_RANGE = 62;

const HATCH_MAX = 82;

const HATCH_RANGE = 40;

const SOLID_SKETCH_RATIO = 0.45;

const INVERSE_MIX = 58;

const CROSS_HATCH_ANGLE = 49;

const PERCENT = 100;

const RATE_DIGITS = 1;

const MAX_FRACTION_DIGITS = 2;

const LARGE_WIDTH = 100000;

const EDITOR_WIDTH = 104;

const EDITOR_HEIGHT = 30;

const HALF = 2;

const ELLIPSIS = "…";

const LABEL_SIZES = {
	formalSize: 13,
	sketchSize: 15,
};

const RATE_OPTIONS: DiagramTextOptions = {
	maxWidth: LARGE_WIDTH,
	formalSize: 12,
	sketchSize: 14,
	lineHeight: 16,
};

const IDENTITY_VIEWPORT = {
	x: 0,
	y: 0,
	zoom: 1,
};

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize"],
	edge: [],
};

const NUMBER_FORMAT = new Intl.NumberFormat("en-US", {
	maximumFractionDigits: MAX_FRACTION_DIGITS,
});

const props = withDefaults(defineProps<FunnelProps>(), {
	data: undefined,
	shape: "proportional",
	formatValue: undefined,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: FunnelStage[]];
	select: [ids: string[]];
}>();

/**
 * 按千分位格式化数值
 */
function formatThousands(value: number): string {
	return NUMBER_FORMAT.format(value);
}

/**
 * 计算两个数值的百分比文字，分母为 0 时显示 -
 */
function formatRate(value: number, base: number): string {
	if (base <= 0) {
		return "-";
	}

	return `${(value / base * PERCENT).toFixed(RATE_DIGITS)}%`;
}

/**
 * 读取合法的非负数值，不合法时按 0 处理
 */
function normalizeValue(value: unknown): number {
	const number = typeof value === "number" ? value : Number(value);

	return Number.isFinite(number) && number > 0 ? number : 0;
}

/**
 * 规范化阶段：过滤重复 id，数值与样式取合法值
 */
function normalizeStages(data: FunnelStage[]): FunnelStage[] {
	const stages: FunnelStage[] = [];

	for (const stage of filterUniqueById(Array.isArray(data) ? data : [], "漏斗图阶段")) {
		stages.push({
			...stage,
			label: stage.label === undefined || stage.label === null ? "" : String(stage.label).replace(/\n/g, " "),
			value: normalizeValue(stage.value),
			style: normalizeNodeStyle(stage.style),
		});
	}

	return stages;
}

/**
 * 读取阶段的文字字号：设置了样式字号时阶段名与数值同号
 */
function getStageSizes(style: DiagramNodeStyle | undefined): StageSizes {
	const fontSize = style ? style.fontSize : undefined;
	const valueFormal = getFontSizePx(fontSize, "formal");
	const valueSketch = getFontSizePx(fontSize, "sketch");

	return {
		label: {
			maxWidth: LARGE_WIDTH,
			formalSize: fontSize ? valueFormal : LABEL_SIZES.formalSize,
			sketchSize: fontSize ? valueSketch : LABEL_SIZES.sketchSize,
			lineHeight: valueSketch,
		},
		value: {
			maxWidth: LARGE_WIDTH,
			formalSize: valueFormal,
			sketchSize: valueSketch,
			lineHeight: valueSketch,
		},
	};
}

/**
 * 测量单行文字在两种外观下的较大宽度
 */
function measureLine(text: string, options: DiagramTextOptions): number {
	return buildTextBlock(text, options).width;
}

/**
 * 截取文字使其不超过最大宽度，超出部分以省略号结尾
 */
function truncateText(text: string, maxWidth: number, options: DiagramTextOptions): string {
	if (measureLine(text, options) <= maxWidth) {
		return text;
	}

	const chars = Array.from(text);

	while (chars.length > 1) {
		chars.pop();
		const candidate = chars.join("").trimEnd() + ELLIPSIS;

		if (measureLine(candidate, options) <= maxWidth) {
			return candidate;
		}
	}

	return ELLIPSIS;
}

/**
 * 计算各段上下边宽度：按数值成比例，最小宽度足以放下各自数值；首阶段为 0 或等差模式时等差收窄
 */
function buildSegmentWidths(stages: FunnelStage[], shape: FunnelShape, maxWidth: number, minWidths: number[]): Array<{ top: number; bottom: number }> {
	const count = stages.length;
	const widths: Array<{ top: number; bottom: number }> = [];
	let maxValue = 0;

	for (const stage of stages) {
		maxValue = Math.max(maxValue, stage.value);
	}

	const isEqual = shape === "equal" || maxValue <= 0 || stages[0].value <= 0;
	const tops: number[] = [];

	for (let index = 0; index <= count; index++) {
		if (isEqual) {
			tops.push(maxWidth * (1 - (1 - EQUAL_MIN_RATIO) * index / count));
		} else if (index < count) {
			tops.push(Math.max(minWidths[index], maxWidth * stages[index].value / maxValue));
		} else {
			tops.push(Math.max(minWidths[count - 1], tops[count - 1] * LAST_TAPER));
		}
	}

	for (let index = 0; index < count; index++) {
		widths.push({
			top: tops[index],
			bottom: tops[index + 1],
		});
	}

	return widths;
}

/**
 * 计算漏斗版式：左列阶段名、中间梯形、右列转化率与底部总转化率；有数值放不进段内时数值改为独立一列
 */
function buildFunnelLayout(stages: FunnelStage[], shape: FunnelShape, formatValue: (value: number) => string, width: number, height: number, isEditable: boolean): FunnelLayout {
	const count = stages.length;
	const top = isEditable ? TOOLBAR_SPACE : PADDING_TOP;
	const available = Math.max(0, height - TOTAL_SPACE - top);
	const rowHeight = count ? Math.max(MIN_ROW_HEIGHT, Math.min(MAX_ROW_HEIGHT, (available - STAGE_GAP * (count - 1)) / count)) : 0;
	const blockHeight = count ? rowHeight * count + STAGE_GAP * (count - 1) : 0;
	const startY = top + Math.max(0, (available - blockHeight) / HALF);
	const valueTexts: string[] = [];
	const valueWidths: number[] = [];
	let labelColumn = MIN_LABEL_COLUMN;

	for (const stage of stages) {
		const sizes = getStageSizes(stage.style);
		const valueText = formatValue(stage.value);

		labelColumn = Math.max(labelColumn, measureLine(stage.label, sizes.label));
		valueTexts.push(valueText);
		valueWidths.push(measureLine(valueText, sizes.value));
	}

	labelColumn = Math.min(labelColumn, LABEL_COLUMN_MAX);
	const rateColumn = RATE_ICON_WIDTH + measureLine("100.0%", RATE_OPTIONS);
	const bodyLeft = PADDING_X + labelColumn + COLUMN_GAP;
	const sideBodyWidth = width - bodyLeft - rateColumn - COLUMN_GAP - PADDING_X;
	const isRateStacked = sideBodyWidth < MIN_SIDE_BODY;
	const bodyWidth = Math.max(MIN_SEGMENT, isRateStacked ? width - bodyLeft - PADDING_X : sideBodyWidth);
	const centerX = bodyLeft + bodyWidth / HALF;
	const minWidths: number[] = [];

	for (const valueWidth of valueWidths) {
		minWidths.push(valueWidth + VALUE_PADDING + MIN_VALUE_SLACK);
	}

	const firstValue = count ? stages[0].value : 0;
	const widths = count ? buildSegmentWidths(stages, shape, bodyWidth, minWidths) : [];
	const valueColumnX = bodyLeft + bodyWidth + COLUMN_GAP;
	const rateColumnX = bodyLeft + bodyWidth + COLUMN_GAP;
	const rows: FunnelRow[] = [];

	for (let index = 0; index < count; index++) {
		const stage = stages[index];
		const sizes = getStageSizes(stage.style);
		const segment = widths[index];
		const middleWidth = (segment.top + segment.bottom) / HALF;
		const textBand = Math.min(1, sizes.value.lineHeight / Math.max(1, rowHeight));
		const textWidth = middleWidth - Math.abs(segment.top - segment.bottom) * textBand / HALF;
		const isValueInside = valueWidths[index] + VALUE_PADDING <= textWidth;
		const stackedValueInside = isRateStacked && isValueInside;

		rows.push({
			id: stage.id,
			index,
			y: startY + index * (rowHeight + STAGE_GAP),
			height: rowHeight,
			points: [
				{
					x: centerX - segment.top / HALF,
					y: 0,
				},

				{
					x: centerX + segment.top / HALF,
					y: 0,
				},

				{
					x: centerX + segment.bottom / HALF,
					y: rowHeight,
				},

				{
					x: centerX - segment.bottom / HALF,
					y: rowHeight,
				},
			],
			centerX,
			topWidth: segment.top,
			bottomWidth: segment.bottom,
			labelText: truncateText(stage.label, labelColumn, sizes.label),
			labelRight: PADDING_X + labelColumn,
			leaderStart: PADDING_X + labelColumn + LEADER_GAP,
			leaderEnd: centerX - middleWidth / HALF - LEADER_GAP,
			valueText: valueTexts[index],
			isValueInside,
			valueX: isValueInside ? centerX : valueColumnX,
			valueDy: stackedValueInside ? -VALUE_RATE_GAP / HALF : 0,
			rateText: index > 0 ? formatRate(stage.value, stages[index - 1].value) : "",
			rateMode: isRateStacked ? "stacked" : "side",
			rateX: isRateStacked ? (isValueInside ? centerX : valueColumnX) : rateColumnX,
			rateDy: stackedValueInside ? VALUE_RATE_GAP / HALF : 0,
			shareText: formatRate(stage.value, firstValue),
		});
	}

	return {
		rows,
		bodyLeft,
		bodyWidth,
		centerX,
		rowHeight,
		gap: STAGE_GAP,
		startY,
		totalY: height - TOTAL_SPACE / HALF,
		totalText: count ? formatRate(stages[count - 1].value, firstValue) : "-",
	};
}

/**
 * 组装闭合多边形的圆角路径
 */
function buildPolygonPath(points: DiagramPoint[]): string {
	const last = points[points.length - 1];
	const start = {
		x: (last.x + points[0].x) / HALF,
		y: (last.y + points[0].y) / HALF,
	};

	return `${buildRoundedPolyline([start, ...points, start], CORNER_RADIUS)}Z`;
}

/**
 * 组装手绘排线：每条排线只取第一笔，交叉排线再叠一组垂直方向
 */
function buildSketchHatch(points: DiagramPoint[], fillStyle: string, random: () => number): string {
	let minX = Number.POSITIVE_INFINITY;
	let maxX = Number.NEGATIVE_INFINITY;
	let maxY = 0;

	for (const point of points) {
		minX = Math.min(minX, point.x);
		maxX = Math.max(maxX, point.x);
		maxY = Math.max(maxY, point.y);
	}

	const gap = getHachureGap(maxX - minX, maxY);
	const segments = buildHachureSegments(points, gap);

	if (fillStyle === "cross-hatch") {
		for (const segment of buildHachureSegments(points, gap, CROSS_HATCH_ANGLE)) {
			segments.push(segment);
		}
	}

	let path = "";

	for (const [from, to] of segments) {
		const strokes = buildSketchLine(from, to, random);
		const secondIndex = strokes.indexOf("M", 1);

		path += secondIndex > 0 ? strokes.slice(0, secondIndex) : strokes;
	}

	return path;
}

/**
 * 绘制梯形：商务为圆角多边形，手绘为双笔画描边与排线
 */
function drawPolygon(points: DiagramPoint[], look: DiagramLook, seed: number, fillStyle: string): DiagramShapeDrawing {
	const fill = buildPolygonPath(points);

	if (look !== "sketch") {
		return {
			fill,
			stroke: fill,
			hachure: "",
		};
	}

	const random = createRandom(seed);
	const stroke = buildSketchPolyline(points, random, true);
	const hachure = fillStyle === "hachure" || fillStyle === "cross-hatch" ? buildSketchHatch(points, fillStyle, random) : "";

	return {
		fill,
		stroke,
		hachure,
	};
}

/**
 * 组装阶段的颜色变量：默认按位置从主色由深到浅，设置样式时使用样式颜色
 */
function buildStageVars(stage: FunnelStage, index: number, count: number, look: DiagramLook): { vars: Record<string, string>; isInverse: boolean } {
	const style = stage.style || {};
	const hue = stage.color || "var(--ch-primary)";
	const ratio = count > 1 ? index / (count - 1) : 0;
	const mix = Math.round(MIX_MAX - MIX_RANGE * ratio);
	const hatch = Math.round(HATCH_MAX - HATCH_RANGE * ratio);
	const vars: Record<string, string> = {};
	let isInverse = false;

	if (look === "sketch") {
		vars["--dg-node-stroke"] = `color-mix(in oklch, ${hue} 62%, var(--ch-text))`;
		vars["--dg-node-hachure"] = `color-mix(in oklch, ${hue} ${hatch}%, var(--ch-surface))`;

		if (style.fillStyle === "solid") {
			vars["--dg-node-fill"] = `color-mix(in oklch, ${hue} ${Math.round(hatch * SOLID_SKETCH_RATIO)}%, var(--ch-surface))`;
		}
	} else {
		const fill = `color-mix(in oklch, ${hue} ${mix}%, var(--ch-surface))`;

		vars["--dg-node-fill"] = fill;
		vars["--dg-node-stroke"] = `color-mix(in oklch, ${fill} 84%, var(--ch-text))`;
		isInverse = mix >= INVERSE_MIX;
	}

	if (style.fill === "transparent") {
		vars["--dg-node-fill"] = "transparent";
		vars["--dg-node-hachure"] = "transparent";
		isInverse = false;
	} else if (style.fill) {
		const fillColor = getColorValue(style.fill, "fill");
		const strokeColor = getColorValue(style.fill, "stroke");

		isInverse = false;
		vars["--dg-node-stroke"] = strokeColor;

		if (look !== "sketch") {
			vars["--dg-node-fill"] = style.fill.startsWith("#") ? `color-mix(in oklch, ${style.fill} 16%, var(--ch-surface))` : fillColor;
		} else if (style.fillStyle === "solid") {
			vars["--dg-node-fill"] = fillColor;
		} else {
			vars["--dg-node-hachure"] = style.fill.startsWith("#") ? style.fill : `color-mix(in oklch, ${strokeColor} 55%, var(--ch-surface))`;
		}
	}

	if (style.stroke) {
		vars["--dg-node-stroke"] = getColorValue(style.stroke, "stroke");
	}

	if (style.strokeWidth) {
		vars["--dg-stroke-width"] = `${getStrokeWidthPx(style.strokeWidth, look)}px`;
	}

	return {
		vars,
		isInverse,
	};
}

/**
 * 组装引导线：商务为直线，手绘为单笔手绘线
 */
function buildLeaderPath(from: DiagramPoint, to: DiagramPoint, look: DiagramLook, seed: number): string {
	if (look !== "sketch") {
		return `M${from.x} ${from.y}H${to.x}`;
	}

	const strokes = buildSketchLine(from, to, createRandom(seed));
	const secondIndex = strokes.indexOf("M", 1);

	return secondIndex > 0 ? strokes.slice(0, secondIndex) : strokes;
}

/**
 * 方向键调整顺序：向上或向下把选中阶段各移动一位
 */
function buildNudgedOrder(ids: string[], positions: Record<string, DiagramPoint>, rows: FunnelRow[]): string[] {
	const order = [...ids];
	let direction = 0;

	for (const row of rows) {
		const position = positions[row.id];

		if (position && position.y !== row.y) {
			direction = position.y < row.y ? -1 : 1;
		}
	}

	if (direction === 0) {
		return order;
	}

	if (direction < 0) {
		for (let index = 1; index < order.length; index++) {
			if (positions[order[index]] && !positions[order[index - 1]]) {
				const moved = order[index];

				order[index] = order[index - 1];
				order[index - 1] = moved;
			}
		}

		return order;
	}

	for (let index = order.length - 2; index >= 0; index--) {
		if (positions[order[index]] && !positions[order[index + 1]]) {
			const moved = order[index];

			order[index] = order[index + 1];
			order[index + 1] = moved;
		}
	}

	return order;
}

/**
 * 读取各阶段整行的矩形，供拖动排序与框选使用
 */
function getStageBoxes(): Record<string, DiagramBox> {
	const boxes: Record<string, DiagramBox> = {};
	const current = layout.value;

	if (!current) {
		return boxes;
	}

	for (const row of current.rows) {
		boxes[row.id] = {
			x: 0,
			y: row.y,
			width: frame.value.width,
			height: row.height,
		};
	}

	return boxes;
}

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentShape = computed<FunnelShape>(() => (props.shape === "equal" ? "equal" : "proportional"));

const formatValue = (value: number): string => (props.formatValue ? props.formatValue(value) : formatThousands(value));

const frame = ref({
	width: DEFAULT_WIDTH,
	height: typeof props.height === "number" ? props.height : DEFAULT_HEIGHT,
});

const hoveredId = ref<string | null>(null);

const dropRef = ref<SVGRectElement | null>(null);

let isDragging = false;

let pendingEditId: string | null = null;

let resizeObserver: ResizeObserver | null = null;

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<FunnelStage[]>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: FunnelStage[]) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => getStageBoxes(),
	getElementIds: (next: FunnelStage[]) => {
		const ids: string[] = [];

		for (const stage of next || []) {
			ids.push(stage.id);
		}

		return ids;
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: FunnelStage[], positions: Record<string, DiagramPoint>) => buildMovedStages(current, positions),
	buildDeletedData: (current: FunnelStage[], ids: string[]) => {
		const stages: FunnelStage[] = [];

		for (const stage of current || []) {
			if (!ids.includes(stage.id)) {
				stages.push(stage);
			}
		}

		return stages;
	},
	onEditText: (id: string) => {
		editText(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: FunnelStage[], ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		for (const stage of current || []) {
			if (ids.includes(stage.id)) {
				result.nodes.push({
					style: stage.style || {},
				});
			}
		}

		return result;
	},
	buildStyledData: (current: FunnelStage[], ids: string[], change: DiagramStyleChange) => applyStyleChangeToItems(current || [], ids, change),
});

const stages = computed(() => normalizeStages(data.value));

const layout = computed(() => {
	void fontVersion.value;

	return buildFunnelLayout(stages.value, currentShape.value, formatValue, frame.value.width, frame.value.height, props.editable);
});

const stageViews = computed(() => {
	const views: StageView[] = [];
	const rows = layout.value.rows;

	for (let index = 0; index < stages.value.length; index++) {
		const stage = stages.value[index];
		const row = rows[index];

		if (!row) {
			continue;
		}

		const style = stage.style || {};
		const fillStyle = currentLook.value === "sketch" ? getSketchFillStyle(style, true) : "solid";
		const elementSeed = hashSeed(props.seed, stage.id);
		const drawing = drawPolygon(row.points, currentLook.value, elementSeed, fillStyle);
		const colors = buildStageVars(stage, row.index, stages.value.length, currentLook.value);
		const sizes = getStageSizes(stage.style);
		const middleY = row.height / HALF;
		const hasLeader = row.leaderEnd - row.leaderStart >= MIN_LEADER;
		const leader = hasLeader ? buildLeaderPath({
			x: row.leaderStart,
			y: middleY,
		}, {
			x: row.leaderEnd,
			y: middleY,
		}, currentLook.value, elementSeed) : "";

		views.push({
			stage,
			row,
			middleY,
			drawing,
			isInverse: colors.isInverse,
			vars: {
				...colors.vars,
				"--dg-order": String(row.index),
			},
			strokeClass: buildStrokeClassNames(style.strokeWidth, style.strokeStyle),
			labelSize: currentLook.value === "sketch" ? sizes.label.sketchSize : sizes.label.formalSize,
			valueSize: currentLook.value === "sketch" ? sizes.value.sketchSize : sizes.value.formalSize,
			halfWidth: Math.max(row.topWidth, row.bottomWidth) / HALF,
			leader,
		});
	}

	return views;
});

const hoveredRow = computed(() => (hoveredId.value ? layout.value.rows.find((row) => row.id === hoveredId.value) || null : null));

const hoveredStage = computed(() => (hoveredId.value ? stages.value.find((stage) => stage.id === hoveredId.value) || null : null));

/**
 * 在根元素内查找阶段分组元素
 */
function findStageElement(id: string): Element | null {
	const root = rootRef.value;

	if (!root) {
		return null;
	}

	const escaped = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(id) : id.replace(/["\\]/g, "\\$&");

	return root.querySelector(`[data-node-id="${escaped}"]`);
}

/**
 * 按拖动后的行中心重新排序阶段 id
 */
function buildDraggedOrder(offsets: Record<string, number>): string[] {
	const entries: Array<{ id: string; center: number }> = [];

	for (const row of layout.value.rows) {
		const offset = offsets[row.id];

		entries.push({
			id: row.id,
			center: row.y + row.height / HALF + (offset === undefined ? 0 : offset),
		});
	}

	entries.sort((left, right) => left.center - right.center);
	const ids: string[] = [];

	for (const entry of entries) {
		ids.push(entry.id);
	}

	return ids;
}

/**
 * 显示或隐藏拖动落点的占位框
 */
function showDropSlot(slot: number | null): void {
	const current = layout.value;
	const drop = dropRef.value;

	if (!current || !drop) {
		return;
	}

	if (slot === null) {
		drop.classList.remove("is-visible");

		return;
	}

	drop.setAttribute("x", String(current.bodyLeft - SELECTION_PADDING));
	drop.setAttribute("y", String(current.startY + slot * (current.rowHeight + current.gap)));
	drop.setAttribute("width", String(current.bodyWidth + SELECTION_PADDING * HALF));
	drop.setAttribute("height", String(current.rowHeight));
	drop.classList.add("is-visible");
}

/**
 * 拖动中只沿纵向移动被拖动的阶段，并显示松开后的落点
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const current = layout.value;

	if (!current) {
		return;
	}

	const offsetsY: Record<string, number> = {};
	let isMoved = false;
	const minY = current.startY - current.rowHeight / HALF;
	const maxY = current.startY + (current.rows.length - 1) * (current.rowHeight + current.gap) + current.rowHeight / HALF;

	for (const row of current.rows) {
		const offset = offsets[row.id];

		if (!offset) {
			continue;
		}

		const nextY = Math.min(maxY, Math.max(minY, row.y + offset.y));
		const element = findStageElement(row.id);

		offsetsY[row.id] = nextY - row.y;
		isMoved = isMoved || offset.x !== 0 || offset.y !== 0;

		if (element) {
			element.setAttribute("transform", `translate(0 ${nextY})`);
		}
	}

	if (!isMoved) {
		isDragging = false;
		showDropSlot(null);

		return;
	}

	isDragging = true;
	const order = buildDraggedOrder(offsetsY);
	let slot: number | null = null;

	for (let index = 0; index < order.length; index++) {
		if (offsetsY[order[index]] !== undefined && slot === null) {
			slot = index;
		}
	}

	showDropSlot(slot);
}

/**
 * 把阶段元素放回布局位置，排序未变化时撤销拖动预览
 */
function resetStageElements(): void {
	const current = layout.value;

	if (!current) {
		return;
	}

	for (const row of current.rows) {
		findStageElement(row.id)?.setAttribute("transform", `translate(0 ${row.y})`);
	}
}

/**
 * 计算移动后的阶段顺序：拖动按松开位置排序，方向键上下各移动一位
 */
function buildMovedStages(current: FunnelStage[], positions: Record<string, DiagramPoint>): FunnelStage[] | null {
	const rows = layout.value ? layout.value.rows : [];
	const wasDragging = isDragging;
	const ids: string[] = [];

	isDragging = false;
	showDropSlot(null);

	for (const row of rows) {
		ids.push(row.id);
	}

	let order: string[] = ids;

	if (wasDragging) {
		const offsetsY: Record<string, number> = {};

		for (const row of rows) {
			if (positions[row.id]) {
				offsetsY[row.id] = positions[row.id].y - row.y;
			}
		}

		order = buildDraggedOrder(offsetsY);
	} else {
		order = buildNudgedOrder(ids, positions, rows);
	}

	if (order.join("\n") === ids.join("\n")) {
		resetStageElements();

		return null;
	}

	const byId: Record<string, FunnelStage> = {};
	const next: FunnelStage[] = [];

	for (const stage of current || []) {
		byId[stage.id] = stage;
	}

	for (const id of order) {
		if (byId[id]) {
			next.push(byId[id]);
		}
	}

	return next;
}

/**
 * 打开阶段名或数值的原地编辑，数值只接受非负数
 */
function editText(textId: string): void {
	const current = layout.value;
	const separator = textId.indexOf(":");
	const part = textId.slice(0, separator);
	const id = textId.slice(separator + 1);
	const row = current ? current.rows.find((item) => item.id === id) : null;
	const stage = stages.value.find((item) => item.id === id);

	if (!current || !row || !stage) {
		return;
	}

	const sizes = getStageSizes(stage.style);
	const isSketch = currentLook.value === "sketch";

	if (part === "label") {
		openEditor({
			box: {
				x: PADDING_X,
				y: row.y + (row.height - EDITOR_HEIGHT) / HALF,
				width: Math.max(EDITOR_WIDTH, row.labelRight - PADDING_X),
				height: EDITOR_HEIGHT,
			},
			value: stage.label,
			fontSize: isSketch ? sizes.label.sketchSize : sizes.label.formalSize,
			isSketch,
			onCommit: (value: string) => {
				updateStage(id, {
					label: value.replace(/\n/g, " ").trim(),
				});
			},
		});

		return;
	}

	openEditor({
		box: {
			x: row.centerX - EDITOR_WIDTH / HALF,
			y: row.y + (row.height - EDITOR_HEIGHT) / HALF,
			width: EDITOR_WIDTH,
			height: EDITOR_HEIGHT,
		},
		value: String(stage.value),
		fontSize: isSketch ? sizes.value.sketchSize : sizes.value.formalSize,
		isSketch,
		onCommit: (value: string) => {
			const number = Number(value.replace(/[,\s]/g, ""));

			if (value.trim() && Number.isFinite(number) && number >= 0) {
				updateStage(id, {
					value: number,
				});
			}
		},
	});
}

/**
 * 修改一个阶段的字段，内容未变化或阶段名为空时不提交
 */
function updateStage(id: string, patch: Partial<FunnelStage>): void {
	const next: FunnelStage[] = [];
	let isChanged = false;

	for (const stage of data.value || []) {
		if (stage.id !== id) {
			next.push(stage);
			continue;
		}

		const updated = {
			...stage,
			...patch,
		};

		isChanged = isChanged || (Boolean(updated.label) && updated.label !== stage.label) || updated.value !== stage.value;
		next.push(updated.label ? updated : stage);
	}

	if (isChanged) {
		commit(next);
	}
}

/**
 * 在末尾新增阶段并进入阶段名编辑
 */
function addStage(): void {
	const current = data.value || [];
	const last = current.length ? current[current.length - 1] : null;
	const id = createUid("stage");

	pendingEditId = `label:${id}`;
	commit([...current, {
		id,
		label: "新阶段",
		value: last ? Math.round(normalizeValue(last.value) / HALF) : PERCENT,
	}]);
	setSelection([id]);
}

/**
 * 读取容器尺寸，环境不支持测量时使用默认值
 */
function measure(): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const nextWidth = root.clientWidth || DEFAULT_WIDTH;
	const nextHeight = typeof props.height === "number" ? props.height : root.clientHeight || DEFAULT_HEIGHT;

	if (frame.value.width !== nextWidth || frame.value.height !== nextHeight) {
		frame.value = {
			width: nextWidth,
			height: nextHeight,
		};
	}
}

/**
 * 拦截空白处按下与 Ctrl 滚轮，漏斗图不平移缩放
 */
function handlePointerDown(event: PointerEvent): void {
	const target = event.target as Element | null;

	if (!target || target.closest("[data-node-id], [data-diagram-ui], .ch-diagram__editor")) {
		return;
	}

	event.stopImmediatePropagation();

	if (props.editable) {
		rootRef.value?.focus({
			preventScroll: true,
		});
		setSelection([]);
	}
}

/**
 * 拦截 Ctrl 或 Cmd 滚轮，交给页面默认处理
 */
function handleWheel(event: WheelEvent): void {
	if (event.ctrlKey || event.metaKey) {
		event.stopImmediatePropagation();
	}
}

/**
 * 画布不平移缩放时保持视口为单位变换
 */
function resetViewport(): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const viewport = controller.getViewport();

	if (viewport.x !== 0 || viewport.y !== 0 || viewport.zoom !== 1) {
		controller.setViewport(IDENTITY_VIEWPORT);
	}
}

watch(data, () => {
	void nextTick(() => {
		if (pendingEditId) {
			const editId = pendingEditId;

			pendingEditId = null;

			if (layout.value.rows.some((row) => `label:${row.id}` === editId)) {
				editText(editId);
			}
		}
	});
});

onMounted(() => {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	root.addEventListener("pointerdown", handlePointerDown, true);
	root.addEventListener("wheel", handleWheel, true);
	measure();

	if (typeof ResizeObserver !== "undefined") {
		resizeObserver = new ResizeObserver(measure);
		resizeObserver.observe(root);
	}

	resetViewport();
});

onUpdated(() => {
	resetViewport();
});

onBeforeUnmount(() => {
	const root = rootRef.value;

	if (root) {
		root.removeEventListener("pointerdown", handlePointerDown, true);
		root.removeEventListener("wheel", handleWheel, true);
	}

	if (resizeObserver) {
		resizeObserver.disconnect();
		resizeObserver = null;
	}
});

defineExpose(useDiagramExport(rootRef, "漏斗图"));
</script>
