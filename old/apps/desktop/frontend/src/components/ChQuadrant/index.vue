<!--
用两条坐标轴把平面分成四个象限并以散点展示各项位置，支持商务与手绘两种外观及拖动编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-quadrant', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: height === undefined ? `${layout.height}px` : typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="象限图"
	>
		<svg
			ref="svgRef"
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-quadrant__areas"
				>
					<rect
						v-for="index in QUADRANT_INDEXES"
						:key="index"
						class="ch-quadrant__area"
						:data-quadrant="index"
						:x="index === 0 || index === QUADRANT_COUNT - 1 ? plot.x + half : plot.x"
						:y="index < HALF ? plot.y : plot.y + half"
						:width="half"
						:height="half"
						:style="{
							'--quadrant-color': QUADRANT_COLORS[index],
						}"
					>
					</rect>
				</g>

				<path
					class="ch-quadrant__midline"
					:d="axisPaths.midlines"
				>
				</path>

				<path
					class="ch-quadrant__axis"
					:d="axisPaths.axes"
				>
				</path>

				<path
					class="ch-quadrant__axis-head"
					:d="axisPaths.heads"
				>
				</path>

				<g
					class="ch-quadrant__names"
				>
					<g
						v-for="(view, index) in layout.names"
						:key="view.id"
						class="ch-quadrant__name"
						:data-text-id="view.id"
						:style="{
							'--quadrant-color': QUADRANT_COLORS[index],
						}"
					>
						<rect
							class="ch-quadrant__hit"
							:x="view.x"
							:y="view.y"
							:width="Math.max(view.block.width, NAME_INSET * HALF)"
							:height="view.block.height"
						>
						</rect>

						<text
							class="ch-quadrant__name-text"
						>
							<tspan
								v-for="(line, lineIndex) in view.block.lines"
								:key="lineIndex"
								:x="view.x"
								:y="view.y + NAME_OPTIONS.lineHeight * (lineIndex + 1 / HALF)"
							>
								{{ line }}
							</tspan>
						</text>
					</g>
				</g>

				<g
					class="ch-quadrant__axis-labels"
				>
					<g
						v-for="view in layout.axisLabels"
						:key="view.id"
						class="ch-quadrant__axis-label"
						:data-text-id="view.id"
						:transform="view.isVertical ? `translate(${view.x} ${view.y}) rotate(-90)` : `translate(${view.x} ${view.y})`"
					>
						<rect
							class="ch-quadrant__hit"
							:x="view.anchor === 'start' ? 0 : -Math.max(view.block.width, NAME_INSET * HALF)"
							:y="-view.block.height / HALF"
							:width="Math.max(view.block.width, NAME_INSET * HALF)"
							:height="view.block.height"
						>
						</rect>

						<text
							class="ch-quadrant__axis-text"
							:text-anchor="view.anchor"
						>
							{{ view.block.lines[0] || "" }}
						</text>
					</g>
				</g>

				<g
					class="ch-quadrant__points"
				>
					<g
						v-for="view in layout.points"
						:key="view.point.id"
						:class="['ch-quadrant__point', { 'is-selected': selection.includes(view.point.id) }]"
						:data-node-id="view.point.id"
						:data-text-id="view.point.id"
						:transform="`translate(${view.cx - view.radius} ${view.cy - view.radius})`"
						:style="{
							'--dg-order': view.index,
							'--quadrant-point': view.color,
							'--quadrant-label-size': `${view.fontSize}px`,
						}"
					>
						<g
							class="ch-quadrant__dot"
						>
							<circle
								v-if="selection.includes(view.point.id)"
								class="ch-diagram__selection"
								:cx="view.radius"
								:cy="view.radius"
								:r="view.radius + SELECTION_GAP"
							>
							</circle>

							<path
								class="ch-quadrant__dot-fill"
								:d="dots[view.point.id].fill"
							>
							</path>

							<path
								class="ch-quadrant__dot-stroke"
								:d="dots[view.point.id].stroke"
							>
							</path>
						</g>

						<g
							class="ch-quadrant__label"
						>
							<rect
								class="ch-quadrant__hit"
								:x="view.labelBox.x - view.cx + view.radius"
								:y="view.labelBox.y - view.cy + view.radius"
								:width="view.labelBox.width"
								:height="view.labelBox.height"
							>
							</rect>

							<text
								class="ch-quadrant__label-text"
							>
								<tspan
									v-for="(line, lineIndex) in view.block.lines"
									:key="lineIndex"
									:x="view.labelBox.x - view.cx + view.radius"
									:y="view.labelBox.y - view.cy + view.radius + view.block.height / view.block.lines.length * (lineIndex + 1 / HALF)"
								>
									{{ line }}
								</tspan>
							</text>
						</g>
					</g>
				</g>
			</g>
		</svg>

		<div
			v-if="hoverView && hoverValue"
			ref="tipRef"
			class="ch-quadrant__tip"
			:style="{
				left: `${hoverView.cx}px`,
				top: `${hoverView.cy - hoverView.radius - TIP_GAP}px`,
			}"
		>
			<div
				class="ch-quadrant__tip-title"
			>
				{{ hoverView.point.label }}
			</div>

			<div
				class="ch-quadrant__tip-values"
			>
				{{ formatValues(hoverValue.x, hoverValue.y) }}
			</div>
		</div>

		<div
			v-if="!layout.points.length"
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
			aria-label="新增数据点"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				title="新增数据点"
				aria-label="新增数据点"
				@click="addPoint({ x: CENTER_VALUE, y: CENTER_VALUE })"
				v-html="ADD_ICON"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, onUpdated, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildTextBlock, drawArrowHead, drawPolyline, drawShape, filterUniqueById, hashSeed } from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type { QuadrantAxes, QuadrantData, QuadrantPoint, DiagramBox, DiagramLook, DiagramPoint, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock } from "@/types";

interface QuadrantProps {
	data?: QuadrantData;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface QuadrantPlot {
	x: number;
	y: number;
	size: number;
}

interface QuadrantPointView {
	point: QuadrantPoint;
	index: number;
	cx: number;
	cy: number;
	radius: number;
	color: string;
	fontSize: number;
	block: DiagramTextBlock;
	labelBox: DiagramBox;
}

interface QuadrantTextView {
	id: string;
	text: string;
	block: DiagramTextBlock;
	x: number;
	y: number;
	anchor: "start" | "end";
	isVertical: boolean;
}

interface QuadrantLayout {
	width: number;
	height: number;
	plot: QuadrantPlot;
	names: QuadrantTextView[];
	axisLabels: QuadrantTextView[];
	points: QuadrantPointView[];
	boxes: Record<string, DiagramBox>;
}

const EMPTY_DATA: QuadrantData = {
	axes: {
		x: {
			low: "",
			high: "",
		},
		y: {
			low: "",
			high: "",
		},
	},
	quadrants: [],
	points: [],
};

const QUADRANT_COUNT = 4;

const MAX_PLOT = 560;

const MIN_PLOT = 160;

const AXIS_BAND_LEFT = 34;

const PLOT_RIGHT = 24;

const PADDING_TOP = 24;

const AXIS_BAND_BOTTOM = 40;

const TOOLBAR_SPACE = 52;

const AXIS_OVERHANG = 12;

const AXIS_ARROW_SIZE = 8;

const AXIS_LABEL_OFFSET = 18;

const NAME_INSET = 12;

const DEFAULT_SEED = 1;

const HALF = 2;

const DECIMAL_SCALE = 100;

const MIN_POINT_SIZE = 1;

const MAX_POINT_SIZE = 5;

const DEFAULT_RADIUS = 6;

const RADIUS_BASE = 5;

const RADIUS_STEP = 3;

const LABEL_GAP = 5;

const LABEL_DIAGONAL = 0.72;

const LABEL_LINE_RATIO = 1.35;

const LABEL_MAX_WIDTH = 120;

const SKETCH_FONT_RATIO = 16 / 14;

const OUTSIDE_PENALTY = 3;

const ORDER_PENALTY = 0.5;

const LABEL_OVERLAP_PENALTY = 2;

const PLACEMENT_PASSES = 3;

const SELECTION_GAP = 4;

const TIP_GAP = 10;

const EDITOR_MIN_WIDTH = 96;

const EDITOR_PADDING = 16;

const EDITOR_MIN_HEIGHT = 28;

const NEW_POINT_LABEL = "新数据点";

const CENTER_VALUE = 0.5;

const FONT_SIZES: Record<string, number> = {
	sm: 12,
	md: 14,
	lg: 18,
};

const NAME_OPTIONS = {
	maxWidth: 200,
	formalSize: 13,
	sketchSize: 16,
	lineHeight: 18,
};

const AXIS_OPTIONS = {
	maxWidth: 240,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const QUADRANT_COLORS = ["var(--ch-chart-1)", "var(--ch-chart-2)", "var(--ch-chart-6)", "var(--ch-chart-3)"];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["fill", "size", "fontSize"],
	edge: [],
};

const DEFAULT_POINT_COLOR = "var(--ch-primary)";

const PRESET_COLORS: Record<string, string> = {
	gray: "var(--dg-stroke-gray, var(--ch-text-3))",
	red: "var(--dg-stroke-red, var(--ch-danger))",
	orange: "var(--dg-stroke-orange, color-mix(in oklch, var(--ch-danger) 45%, var(--ch-warning)))",
	yellow: "var(--dg-stroke-yellow, var(--ch-chart-3))",
	green: "var(--dg-stroke-green, var(--ch-success))",
	blue: "var(--dg-stroke-blue, var(--ch-info))",
	violet: "var(--dg-stroke-violet, var(--ch-chart-5))",
};

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;

const LABEL_PLACEMENTS: Array<[number, number]> = [
	[1, 0],
	[-1, 0],
	[0, -1],
	[0, 1],
	[1, -1],
	[1, 1],
	[-1, -1],
	[-1, 1],
];

const ADD_ICON = "<svg viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" aria-hidden=\"true\"><circle cx=\"10\" cy=\"10\" r=\"6.5\"/><path d=\"M10 7v6M7 10h6\"/></svg>";

const QUADRANT_INDEXES = [0, 1, 2, 3];

/**
 * 保留两位小数
 */
function roundValue(value: number): number {
	return Math.round(value * DECIMAL_SCALE) / DECIMAL_SCALE;
}

/**
 * 把数值限制在 0~1
 */
function clampUnit(value: number): number {
	return Math.min(1, Math.max(0, value));
}

/**
 * 读取合法的数值，不合法时取 0
 */
function readNumber(value: unknown): number {
	return typeof value === "number" && Number.isFinite(value) ? value : 0;
}

/**
 * 读取数据点颜色：style.fill 优先于 color，预设色随主题换值
 */
function getPointColor(point: QuadrantPoint): string {
	const fill = point.style ? point.style.fill : undefined;

	if (typeof fill === "string" && (fill in PRESET_COLORS || HEX_COLOR_PATTERN.test(fill))) {
		return PRESET_COLORS[fill] || fill;
	}

	if (typeof point.color === "string" && point.color) {
		return point.color;
	}

	return DEFAULT_POINT_COLOR;
}

/**
 * 读取数据点半径：size 为 1~5，未设置时为默认大小
 */
function getPointRadius(point: QuadrantPoint): number {
	if (typeof point.size !== "number" || !Number.isFinite(point.size)) {
		return DEFAULT_RADIUS;
	}

	const size = Math.min(MAX_POINT_SIZE, Math.max(MIN_POINT_SIZE, Math.round(point.size)));

	return RADIUS_BASE + (size - 1) * RADIUS_STEP;
}

/**
 * 读取名称字号：小、中、大为 12 / 14 / 18，未设置时为小
 */
function getLabelFontSize(point: QuadrantPoint, look: DiagramLook): number {
	const key = point.style && point.style.fontSize && point.style.fontSize in FONT_SIZES ? point.style.fontSize : "sm";
	const base = FONT_SIZES[key];

	return look === "sketch" ? Math.round(base * SKETCH_FONT_RATIO) : base;
}

/**
 * 规范化数据：补齐坐标轴与象限名，过滤重复 id 的数据点
 */
function normalizeData(data: QuadrantData): { axes: QuadrantAxes; quadrants: string[]; points: QuadrantPoint[] } {
	const source = data.axes || EMPTY_DATA.axes;
	const readText = (value: unknown): string => (value === undefined || value === null ? "" : String(value));
	const axes = {
		x: {
			low: readText(source.x && source.x.low),
			high: readText(source.x && source.x.high),
		},
		y: {
			low: readText(source.y && source.y.low),
			high: readText(source.y && source.y.high),
		},
	};
	const quadrants: string[] = [];

	for (let index = 0; index < QUADRANT_COUNT; index++) {
		quadrants.push(readText((data.quadrants || [])[index]));
	}

	const points: QuadrantPoint[] = [];

	for (const point of filterUniqueById(data.points || [], "象限图数据点")) {
		points.push({
			...point,
			label: readText(point.label),
			x: readNumber(point.x),
			y: readNumber(point.y),
		});
	}

	return {
		axes,
		quadrants,
		points,
	};
}

/**
 * 计算两个矩形的重叠面积
 */
function getOverlapArea(left: DiagramBox, right: DiagramBox): number {
	const width = Math.min(left.x + left.width, right.x + right.width) - Math.max(left.x, right.x);
	const height = Math.min(left.y + left.height, right.y + right.height) - Math.max(left.y, right.y);

	return width > 0 && height > 0 ? width * height : 0;
}

/**
 * 计算矩形超出范围的面积
 */
function getOutsideArea(box: DiagramBox, bounds: DiagramBox): number {
	return box.width * box.height - getOverlapArea(box, bounds);
}

/**
 * 按候选方向组装名称框：水平方向贴在圆点左右，竖直方向居中在圆点上下
 */
function buildLabelBox(cx: number, cy: number, radius: number, block: DiagramTextBlock, placement: [number, number]): DiagramBox {
	const [directionX, directionY] = placement;
	const isDiagonal = directionX !== 0 && directionY !== 0;
	const reach = isDiagonal ? radius * LABEL_DIAGONAL : radius;
	let x = cx - block.width / HALF;
	let y = cy - block.height / HALF;

	if (directionX > 0) {
		x = cx + reach + LABEL_GAP;
	} else if (directionX < 0) {
		x = cx - reach - LABEL_GAP - block.width;
	}

	if (directionY > 0) {
		y = isDiagonal ? cy + reach : cy + radius + LABEL_GAP;
	} else if (directionY < 0) {
		y = isDiagonal ? cy - reach - block.height : cy - radius - LABEL_GAP - block.height;
	}

	return {
		x,
		y,
		width: block.width,
		height: block.height,
	};
}

/**
 * 为单个数据点选择与已有名称、其他圆点、象限名重叠最少且不出绘图区的位置
 */
function pickPlacement(view: QuadrantPointView, points: QuadrantPointView[], obstacles: DiagramBox[], others: DiagramBox[], bounds: DiagramBox): DiagramBox {
	let best = view.labelBox;
	let bestScore = Number.POSITIVE_INFINITY;

	for (const [order, placement] of LABEL_PLACEMENTS.entries()) {
		const box = buildLabelBox(view.cx, view.cy, view.radius, view.block, placement);
		let score = getOutsideArea(box, bounds) * OUTSIDE_PENALTY + order * ORDER_PENALTY;

		for (const obstacle of obstacles) {
			score += getOverlapArea(box, obstacle);
		}

		for (const other of others) {
			score += getOverlapArea(box, other) * LABEL_OVERLAP_PENALTY;
		}

		for (const other of points) {
			if (other !== view) {
				score += getOverlapArea(box, {
					x: other.cx - other.radius,
					y: other.cy - other.radius,
					width: other.radius * HALF,
					height: other.radius * HALF,
				});
			}
		}

		if (score < bestScore) {
			bestScore = score;
			best = box;
		}
	}

	return best;
}

/**
 * 逐个放置数据点名称：先按顺序初排，再迭代数轮把其他名称也作为障碍重新选择，避免相邻点名称重叠
 */
function placeLabels(points: QuadrantPointView[], obstacles: DiagramBox[], bounds: DiagramBox): void {
	for (const view of points) {
		view.labelBox = pickPlacement(view, points, obstacles, [], bounds);
	}

	for (let pass = 0; pass < PLACEMENT_PASSES; pass++) {
		for (const view of points) {
			const others: DiagramBox[] = [];

			for (const other of points) {
				if (other !== view) {
					others.push(other.labelBox);
				}
			}

			view.labelBox = pickPlacement(view, points, obstacles, others, bounds);
		}
	}
}

/**
 * 计算版式：绘图区、象限名、坐标轴文字、数据点与名称位置
 */
function buildLayout(normalized: { axes: QuadrantAxes; quadrants: string[]; points: QuadrantPoint[] }, rootWidth: number, look: DiagramLook, hasToolbar: boolean): QuadrantLayout {
	const available = rootWidth > 0 ? rootWidth - AXIS_BAND_LEFT - PLOT_RIGHT : MAX_PLOT;
	const size = Math.max(MIN_PLOT, Math.min(MAX_PLOT, available));
	const width = rootWidth > 0 ? rootWidth : size + AXIS_BAND_LEFT + PLOT_RIGHT;
	const plot = {
		x: AXIS_BAND_LEFT + Math.max(0, (width - AXIS_BAND_LEFT - PLOT_RIGHT - size) / HALF),
		y: (hasToolbar ? TOOLBAR_SPACE : 0) + PADDING_TOP,
		size,
	};
	const half = size / HALF;
	const nameOptions = {
		...NAME_OPTIONS,
		maxWidth: Math.max(NAME_INSET, half - NAME_INSET * HALF),
	};
	const origins: DiagramPoint[] = [
		{
			x: plot.x + half,
			y: plot.y,
		},

		{
			x: plot.x,
			y: plot.y,
		},

		{
			x: plot.x,
			y: plot.y + half,
		},

		{
			x: plot.x + half,
			y: plot.y + half,
		},
	];
	const names: QuadrantTextView[] = [];
	const obstacles: DiagramBox[] = [];

	for (const [index, text] of normalized.quadrants.entries()) {
		const block = buildTextBlock(text, nameOptions);
		const x = origins[index].x + NAME_INSET;
		const y = origins[index].y + NAME_INSET;

		names.push({
			id: `quadrant:${index}`,
			text,
			block,
			x,
			y,
			anchor: "start",
			isVertical: false,
		});

		if (text) {
			obstacles.push({
				x,
				y,
				width: block.width,
				height: block.height,
			});
		}
	}

	const bottom = plot.y + size;
	const axisLabels: QuadrantTextView[] = [
		{
			id: "axis:x:low",
			text: normalized.axes.x.low,
			block: buildTextBlock(normalized.axes.x.low, AXIS_OPTIONS),
			x: plot.x,
			y: bottom + AXIS_LABEL_OFFSET,
			anchor: "start",
			isVertical: false,
		},

		{
			id: "axis:x:high",
			text: normalized.axes.x.high,
			block: buildTextBlock(normalized.axes.x.high, AXIS_OPTIONS),
			x: plot.x + size,
			y: bottom + AXIS_LABEL_OFFSET,
			anchor: "end",
			isVertical: false,
		},

		{
			id: "axis:y:low",
			text: normalized.axes.y.low,
			block: buildTextBlock(normalized.axes.y.low, AXIS_OPTIONS),
			x: plot.x - AXIS_LABEL_OFFSET,
			y: bottom,
			anchor: "start",
			isVertical: true,
		},

		{
			id: "axis:y:high",
			text: normalized.axes.y.high,
			block: buildTextBlock(normalized.axes.y.high, AXIS_OPTIONS),
			x: plot.x - AXIS_LABEL_OFFSET,
			y: plot.y,
			anchor: "end",
			isVertical: true,
		},
	];
	const points: QuadrantPointView[] = [];
	const boxes: Record<string, DiagramBox> = {};

	for (const [index, point] of normalized.points.entries()) {
		const fontSize = getLabelFontSize(point, look);
		const radius = getPointRadius(point);
		const cx = plot.x + clampUnit(point.x) * size;
		const cy = plot.y + (1 - clampUnit(point.y)) * size;
		const block = buildTextBlock(point.label, {
			maxWidth: LABEL_MAX_WIDTH,
			formalSize: fontSize,
			sketchSize: fontSize,
			lineHeight: Math.round(fontSize * LABEL_LINE_RATIO),
		});

		points.push({
			point,
			index,
			cx,
			cy,
			radius,
			color: getPointColor(point),
			fontSize,
			block,
			labelBox: buildLabelBox(cx, cy, radius, block, LABEL_PLACEMENTS[0]),
		});
		boxes[point.id] = {
			x: cx - radius,
			y: cy - radius,
			width: radius * HALF,
			height: radius * HALF,
		};
	}

	placeLabels(points, obstacles, {
		x: plot.x,
		y: plot.y,
		width: size,
		height: size,
	});

	return {
		width,
		height: bottom + AXIS_BAND_BOTTOM,
		plot,
		names,
		axisLabels,
		points,
		boxes,
	};
}

/**
 * 把圆点中心换算为 0~1 的数值，限制在绘图区内并保留两位小数
 */
function toValue(plot: QuadrantPlot, center: DiagramPoint): { x: number; y: number } {
	return {
		x: roundValue(clampUnit((center.x - plot.x) / plot.size)),
		y: roundValue(clampUnit(1 - (center.y - plot.y) / plot.size)),
	};
}

/**
 * 组装悬停提示中的两轴数值
 */
function formatValues(x: number, y: number): string {
	return `横轴 ${x.toFixed(HALF)} · 纵轴 ${y.toFixed(HALF)}`;
}

const props = withDefaults(defineProps<QuadrantProps>(), {
	data: undefined,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: undefined,
});

const emit = defineEmits<{
	change: [data: QuadrantData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));
const svgRef = ref<SVGSVGElement | null>(null);
const tipRef = ref<HTMLDivElement | null>(null);
const layoutRef = ref<QuadrantLayout | null>(null);
const rootWidth = ref(0);
const hoverId = ref<string | null>(null);

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<QuadrantData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: QuadrantData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => (layoutRef.value ? layoutRef.value.boxes : {}),
	getElementIds: (next: QuadrantData) => {
		const ids: string[] = [];

		for (const point of next.points || []) {
			ids.push(point.id);
		}

		return ids;
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: QuadrantData, positions: Record<string, DiagramPoint>) => {
		const geometry = layoutRef.value;

		if (!geometry) {
			return null;
		}

		const points: QuadrantPoint[] = [];

		for (const point of current.points || []) {
			const position = positions[point.id];
			const box = geometry.boxes[point.id];

			if (!position || !box) {
				points.push(point);
				continue;
			}

			points.push({
				...point,
				...toValue(geometry.plot, {
					x: position.x + box.width / HALF,
					y: position.y + box.height / HALF,
				}),
			});
		}

		return {
			...current,
			points,
		};
	},
	buildDeletedData: (current: QuadrantData, ids: string[]) => {
		const points: QuadrantPoint[] = [];

		for (const point of current.points || []) {
			if (!ids.includes(point.id)) {
				points.push(point);
			}
		}

		return points.length === (current.points || []).length ? null : {
			...current,
			points,
		};
	},
	onEditText: (id: string) => {
		editText(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: QuadrantData, ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		for (const point of current.points || []) {
			if (ids.includes(point.id)) {
				result.nodes.push({
					style: {
						fill: point.style ? point.style.fill : undefined,
						fontSize: point.style ? point.style.fontSize : undefined,
					},
					size: point.size,
				});
			}
		}

		return result;
	},
	buildStyledData: (current: QuadrantData, ids: string[], change: DiagramStyleChange) => {
		if (change.size !== undefined) {
			const points: QuadrantPoint[] = [];

			for (const point of current.points || []) {
				if (ids.includes(point.id)) {
					points.push({
						...point,
						size: change.size,
					});
				} else {
					points.push(point);
				}
			}

			return {
				...current,
				points,
			};
		}

		return {
			...current,
			points: applyStyleChangeToItems(current.points || [], ids, change),
		};
	},
});

const normalized = computed(() => normalizeData(data.value));

const layout = computed(() => {
	void fontVersion.value;

	return buildLayout(normalized.value, rootWidth.value, currentLook.value, props.editable);
});

const axisPaths = computed(() => {
	const { plot } = layout.value;
	const bottom = plot.y + plot.size;
	const xTip = {
		x: plot.x + plot.size + AXIS_OVERHANG,
		y: bottom,
	};
	const yTip = {
		x: plot.x,
		y: plot.y - AXIS_OVERHANG,
	};
	const origin = {
		x: plot.x,
		y: bottom,
	};
	const middleX = plot.x + plot.size / HALF;
	const middleY = plot.y + plot.size / HALF;

	return {
		axes: drawPolyline([origin, xTip], currentLook.value, hashSeed(props.seed, "axis-x"), false) + drawPolyline([origin, yTip], currentLook.value, hashSeed(props.seed, "axis-y"), false),
		heads: drawArrowHead(xTip, origin, currentLook.value, hashSeed(props.seed, "head-x"), AXIS_ARROW_SIZE) + drawArrowHead(yTip, origin, currentLook.value, hashSeed(props.seed, "head-y"), AXIS_ARROW_SIZE),
		midlines: drawPolyline([
			{
				x: middleX,
				y: plot.y,
			},

			{
				x: middleX,
				y: bottom,
			},
		], currentLook.value, hashSeed(props.seed, "mid-x"), false) + drawPolyline([
			{
				x: plot.x,
				y: middleY,
			},

			{
				x: plot.x + plot.size,
				y: middleY,
			},
		], currentLook.value, hashSeed(props.seed, "mid-y"), false),
	};
});

const dots = computed(() => {
	const result: Record<string, { fill: string; stroke: string }> = {};

	for (const view of layout.value.points) {
		const diameter = view.radius * HALF;
		const shape = drawShape("ellipse", diameter, diameter, currentLook.value, hashSeed(props.seed, view.point.id));

		result[view.point.id] = {
			fill: shape.fill,
			stroke: shape.stroke,
		};
	}

	return result;
});

const hoverView = computed(() => {
	if (!hoverId.value) {
		return null;
	}

	return layout.value.points.find((view) => view.point.id === hoverId.value) || null;
});

const hoverValue = computed(() => {
	if (!hoverView.value) {
		return null;
	}

	return toValue(layout.value.plot, {
		x: hoverView.value.cx,
		y: hoverView.value.cy,
	});
});

const plot = computed(() => layout.value.plot);
const half = computed(() => layout.value.plot.size / HALF);

watch(layout, (value) => {
	layoutRef.value = value;
}, {
	immediate: true,
});

/**
 * 把客户端坐标换算为画布世界坐标
 */
function toWorld(clientX: number, clientY: number): DiagramPoint {
	const root = rootRef.value;
	const controller = getController();
	const rect = root ? root.getBoundingClientRect() : null;
	const viewport = controller ? controller.getViewport() : {
		x: 0,
		y: 0,
		zoom: 1,
	};

	return {
		x: ((clientX - (rect ? rect.left : 0)) - viewport.x) / viewport.zoom,
		y: ((clientY - (rect ? rect.top : 0)) - viewport.y) / viewport.zoom,
	};
}

/**
 * 拖动中把圆点限制在绘图区内，并同步悬停提示的位置与数值
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const geometry = layoutRef.value;
	const root = rootRef.value;

	if (!geometry || !root) {
		return;
	}

	for (const element of root.querySelectorAll("[data-node-id]")) {
		const id = element.getAttribute("data-node-id") || "";
		const box = geometry.boxes[id];

		if (!offsets[id] || !box) {
			continue;
		}

		const radius = box.width / HALF;
		const cx = Math.min(geometry.plot.x + geometry.plot.size, Math.max(geometry.plot.x, box.x + radius + offsets[id].x));
		const cy = Math.min(geometry.plot.y + geometry.plot.size, Math.max(geometry.plot.y, box.y + radius + offsets[id].y));

		element.setAttribute("transform", `translate(${cx - radius} ${cy - radius})`);

		if (tipRef.value && hoverId.value === id) {
			const value = toValue(geometry.plot, {
				x: cx,
				y: cy,
			});
			const values = tipRef.value.querySelector(".ch-quadrant__tip-values");

			tipRef.value.style.left = `${cx}px`;
			tipRef.value.style.top = `${cy - radius - TIP_GAP}px`;

			if (values) {
				values.textContent = formatValues(value.x, value.y);
			}
		}
	}
}

/**
 * 读取文字所在的世界坐标框
 */
function getTextBox(view: QuadrantTextView): DiagramBox {
	if (view.isVertical) {
		const offset = view.anchor === "start" ? -view.block.width : 0;

		return {
			x: view.x - view.block.height / HALF,
			y: view.y + offset,
			width: view.block.height,
			height: view.block.width,
		};
	}

	return {
		x: view.anchor === "start" ? view.x : view.x - view.block.width,
		y: view.id.startsWith("axis") ? view.y - view.block.height / HALF : view.y,
		width: view.block.width,
		height: view.block.height,
	};
}

/**
 * 打开数据点名称、象限名或坐标轴文字的原地编辑
 */
function editText(id: string): void {
	const geometry = layoutRef.value;

	if (!geometry) {
		return;
	}

	const isSketch = currentLook.value === "sketch";
	const pointView = geometry.points.find((view) => view.point.id === id);

	if (pointView) {
		const width = Math.max(EDITOR_MIN_WIDTH, pointView.labelBox.width + EDITOR_PADDING);

		openEditor({
			box: {
				x: pointView.labelBox.x + pointView.labelBox.width / HALF - width / HALF,
				y: pointView.labelBox.y,
				width,
				height: Math.max(EDITOR_MIN_HEIGHT, pointView.labelBox.height),
			},
			value: pointView.point.label,
			fontSize: pointView.fontSize,
			isSketch,
			onCommit: (value: string) => {
				updateData(id, value.trim());
			},
		});

		return;
	}

	let textView: QuadrantTextView | null = null;

	for (const view of [...geometry.names, ...geometry.axisLabels]) {
		if (view.id === id) {
			textView = view;
		}
	}

	if (!textView) {
		return;
	}

	const box = getTextBox(textView);
	const isName = id.startsWith("quadrant");
	const options = isName ? NAME_OPTIONS : AXIS_OPTIONS;
	const width = Math.max(EDITOR_MIN_WIDTH, textView.block.width + EDITOR_PADDING);
	const boxHeight = Math.max(EDITOR_MIN_HEIGHT, textView.block.height);
	let left = box.x + box.width / HALF - width / HALF;

	if (isName) {
		left = box.x;
	}

	openEditor({
		box: {
			x: left,
			y: box.y + box.height / HALF - boxHeight / HALF,
			width,
			height: boxHeight,
		},
		value: textView.text,
		fontSize: isSketch ? options.sketchSize : options.formalSize,
		isSketch,
		onCommit: (value: string) => {
			updateData(id, value.trim());
		},
	});
}

/**
 * 写入编辑后的文字：数据点名称、象限名或坐标轴文字，内容未变化时不提交
 */
function updateData(id: string, text: string): void {
	const current = data.value;
	const source = normalizeData(current);

	if (id.startsWith("quadrant:")) {
		const index = Number(id.slice("quadrant:".length));

		if (source.quadrants[index] === text) {
			return;
		}

		const quadrants = [...source.quadrants];

		quadrants[index] = text;
		commit({
			...current,
			quadrants,
		});

		return;
	}

	if (id.startsWith("axis:")) {
		const parts = id.split(":");
		const axisKey = parts[1] as "x" | "y";
		const end = parts[2] as "low" | "high";

		if (source.axes[axisKey][end] === text) {
			return;
		}

		commit({
			...current,
			axes: {
				...source.axes,
				[axisKey]: {
					...source.axes[axisKey],
					[end]: text,
				},
			},
		});

		return;
	}

	const points: QuadrantPoint[] = [];
	let isChanged = false;

	for (const point of current.points || []) {
		if (point.id === id && point.label !== text) {
			isChanged = true;
			points.push({
				...point,
				label: text,
			});
			continue;
		}

		points.push(point);
	}

	if (isChanged) {
		commit({
			...current,
			points,
		});
	}
}

/**
 * 新增数据点并进入名称编辑
 */
function addPoint(value: { x: number; y: number }): void {
	const id = createUid("point");

	commit({
		...data.value,
		points: [...(data.value.points || []), {
			id,
			label: NEW_POINT_LABEL,
			x: value.x,
			y: value.y,
		}],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

onMounted(() => {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const measure = (): void => {
		rootWidth.value = root.clientWidth;
	};

	measure();

	if (typeof ResizeObserver !== "undefined") {
		const observer = new ResizeObserver(measure);

		observer.observe(root);

		onBeforeUnmount(() => {
			observer.disconnect();
		});
	}

	const svg = svgRef.value;

	if (svg) {
		/**
		 * 拦截画布按下：只把数据点拖动与 Shift 框选交给画布控制器，其余不平移画布
		 */
		const handlePointerDown = (event: PointerEvent): void => {
			const target = event.target as Element | null;

			if (!target || event.button !== 0) {
				return;
			}

			const isEditable = props.editable;

			if (isEditable && (target.closest("[data-node-id]") || event.shiftKey)) {
				return;
			}

			event.stopPropagation();
			event.preventDefault();
			root.focus({
				preventScroll: true,
			});

			if (isEditable) {
				setSelection([]);
			}
		};

		/**
		 * 按指针所在的数据点更新悬停提示，拖动中保持不变
		 */
		const handlePointerMove = (event: PointerEvent): void => {
			if (root.classList.contains("is-dragging")) {
				return;
			}

			const target = event.target as Element | null;
			const pointElement = target ? target.closest("[data-node-id]") : null;

			hoverId.value = pointElement ? pointElement.getAttribute("data-node-id") : null;
		};

		/**
		 * 指针离开画布时取消悬停
		 */
		const handlePointerLeave = (): void => {
			hoverId.value = null;
		};

		/**
		 * 双击绘图区空白处新增数据点
		 */
		const handleDoubleClick = (event: MouseEvent): void => {
			const target = event.target as Element | null;
			const geometry = layoutRef.value;

			if (!target || !geometry || !props.editable || target.closest("[data-text-id], [data-node-id]")) {
				return;
			}

			const point = toWorld(event.clientX, event.clientY);
			const { plot: currentPlot } = geometry;

			if (point.x < currentPlot.x || point.x > currentPlot.x + currentPlot.size || point.y < currentPlot.y || point.y > currentPlot.y + currentPlot.size) {
				return;
			}

			event.preventDefault();
			addPoint(toValue(currentPlot, point));
		};

		/**
		 * 阻止 Ctrl 滚轮缩放画布
		 */
		const handleWheel = (event: WheelEvent): void => {
			if (event.ctrlKey || event.metaKey) {
				event.stopPropagation();
			}
		};

		svg.addEventListener("pointerdown", handlePointerDown);
		svg.addEventListener("pointermove", handlePointerMove);
		svg.addEventListener("pointerleave", handlePointerLeave);
		svg.addEventListener("dblclick", handleDoubleClick);
		svg.addEventListener("wheel", handleWheel);

		onBeforeUnmount(() => {
			svg.removeEventListener("pointerdown", handlePointerDown);
			svg.removeEventListener("pointermove", handlePointerMove);
			svg.removeEventListener("pointerleave", handlePointerLeave);
			svg.removeEventListener("dblclick", handleDoubleClick);
			svg.removeEventListener("wheel", handleWheel);
		});
	}
});

onUpdated(() => {
	const controller = getController();

	if (controller) {
		const viewport = controller.getViewport();

		if (viewport.x !== 0 || viewport.y !== 0 || viewport.zoom !== 1) {
			controller.setViewport({
				x: 0,
				y: 0,
				zoom: 1,
			});
		}
	}
});

defineExpose(useDiagramExport(rootRef, "象限图"));
</script>
