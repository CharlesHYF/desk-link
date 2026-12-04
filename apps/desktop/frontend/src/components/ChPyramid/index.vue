<!--
把内容按层级堆叠成金字塔并在右侧列出各层说明，支持商务与手绘两种外观及层级编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-pyramid', `is-${currentLook}`, { 'is-editable': editable, 'is-stacked': layout.isStacked, 'is-in': isShown }]"
		:style="{
			height: layout.items.length ? `${layout.totalHeight}px` : (typeof height === 'number' ? `${height}px` : height),
		}"
		tabindex="0"
		role="group"
		aria-label="金字塔图"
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
						v-for="view in levelViews"
						:key="view.level.id"
						:class="['ch-diagram__node', 'ch-pyramid__level', view.strokeClass, { 'is-selected': isSelected(view.level.id) }]"
						:data-node-id="view.level.id"
						:transform="`translate(0 ${view.row.y})`"
						:style="{
							...view.colors.vars,
							'--dg-order': String(levels.length - 1 - view.row.index),
						}"
					>
						<g
							class="ch-diagram__node-body"
						>
							<g
								class="ch-pyramid__shape"
								:data-text-id="`label:${view.level.id}`"
							>
								<rect
									v-if="isSelected(view.level.id)"
									class="ch-diagram__selection"
									:x="view.row.box.x - SELECTION_PADDING"
									:y="-SELECTION_PADDING"
									:width="view.row.box.width + SELECTION_PADDING * HALF"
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
									:class="['ch-pyramid__label', { 'is-inverse': view.colors.isInverse }]"
									:style="{
										fontSize: `${view.labelSize}px`,
									}"
								>
									<tspan
										v-for="(line, lineIndex) in view.row.labelLines"
										:key="lineIndex"
										:x="view.row.box.x + view.row.box.width / HALF"
										:y="view.row.labelY + (lineIndex - (view.row.labelLines.length - 1) / HALF) * view.labelLineHeight"
									>
										{{ line }}
									</tspan>

									<title
										v-if="view.row.labelLines.join('') !== view.level.label"
									>
										{{ view.level.label }}
									</title>
								</text>
							</g>

							<g
								v-if="view.row.descriptionBox"
								class="ch-pyramid__note"
								:data-text-id="`description:${view.level.id}`"
							>
								<path
									class="ch-pyramid__leader"
									:d="view.leader"
								>
								</path>

								<circle
									class="ch-pyramid__leader-dot"
									:cx="view.row.leaderStart"
									:cy="view.middleY"
									:r="2"
								>
								</circle>

								<rect
									class="ch-pyramid__hit"
									:x="view.row.descriptionBox.x"
									:y="view.row.descriptionBox.y"
									:width="view.row.descriptionBox.width"
									:height="view.row.descriptionBox.height"
								>
								</rect>

								<text
									class="ch-pyramid__description"
								>
									<tspan
										v-for="(line, lineIndex) in view.row.descriptionLines"
										:key="lineIndex"
										:x="view.row.descriptionBox.x"
										:y="view.row.descriptionBox.y + DESCRIPTION_OPTIONS.lineHeight * (lineIndex + 1 / HALF)"
									>
										{{ line }}
									</tspan>

									<title
										v-if="view.row.descriptionLines.join('') !== view.level.description"
									>
										{{ view.level.description }}
									</title>
								</text>
							</g>
						</g>
					</g>
				</g>

				<rect
					ref="dropRef"
					class="ch-pyramid__drop"
					:rx="SELECTION_RADIUS"
				>
				</rect>

				<g
					v-if="layout.items.length > 0"
					class="ch-pyramid__list"
				>
					<g
						v-for="item in layout.items"
						:key="item.id"
						class="ch-pyramid__item"
						:data-text-id="`description:${item.id}`"
						:style="buildLevelVars(levels[item.index], item.index, levels.length, currentLook).vars"
					>
						<rect
							class="ch-pyramid__marker"
							:x="PADDING_X"
							:y="item.y + (DESCRIPTION_OPTIONS.lineHeight - MARKER_SIZE) / HALF"
							:width="MARKER_SIZE"
							:height="MARKER_SIZE"
							:rx="2"
						>
						</rect>

						<rect
							class="ch-pyramid__hit"
							:x="PADDING_X"
							:y="item.y"
							:width="frame.width - PADDING_X * HALF"
							:height="item.height"
						>
						</rect>

						<text
							class="ch-pyramid__description"
						>
							<tspan
								v-for="(line, lineIndex) in item.lines"
								:key="lineIndex"
								:x="PADDING_X + MARKER_SIZE + MARKER_GAP"
								:y="item.y + DESCRIPTION_OPTIONS.lineHeight * (lineIndex + 1 / HALF)"
							>
								<tspan
									v-if="lineIndex === 0 && line.startsWith(item.label)"
									class="ch-pyramid__item-label"
								>
									{{ item.label }}
								</tspan>{{ lineIndex === 0 && line.startsWith(item.label) ? line.slice(item.label.length) : line }}
							</tspan>
						</text>
					</g>
				</g>
			</g>
		</svg>

		<div
			v-if="levels.length === 0"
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
			aria-label="新增层"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				title="新增层"
				aria-label="新增层"
				@click="addLevel"
				v-html="ADD_ICON"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildHachureSegments, buildRoundedPolyline, buildSketchLine, buildSketchPolyline, buildStrokeClassNames, buildTextBlock, createRandom, filterUniqueById, getColorValue, getFontSizePx, getHachureGap, getSketchFillStyle, getStrokeWidthPx, hashSeed, normalizeNodeStyle } from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type { DiagramBox, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramShapeDrawing, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextOptions, PyramidLevel } from "@/types";

interface PyramidProps {
	data?: PyramidLevel[];
	inverted?: boolean;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface PyramidRow {
	id: string;
	index: number;
	y: number;
	height: number;
	points: DiagramPoint[];
	box: DiagramBox;
	labelLines: string[];
	isLabelSmall: boolean;
	labelY: number;
	labelWidth: number;
	descriptionLines: string[];
	descriptionBox: DiagramBox | null;
	leaderStart: number;
}

interface PyramidListItem {
	id: string;
	index: number;
	label: string;
	y: number;
	height: number;
	lines: string[];
}

interface PyramidLayout {
	rows: PyramidRow[];
	items: PyramidListItem[];
	isStacked: boolean;
	pyramidLeft: number;
	pyramidWidth: number;
	gap: number;
	startY: number;
	descriptionX: number;
	totalHeight: number;
}

interface LevelView {
	level: PyramidLevel;
	row: PyramidRow;
	drawing: DiagramShapeDrawing;
	colors: { vars: Record<string, string>; isInverse: boolean };
	strokeClass: string;
	labelSize: number;
	labelLineHeight: number;
	leader: string;
	middleY: number;
}

const ADD_ICON = "<svg viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M8 3.5L2.5 14h11z\"/><path d=\"M5 9.5h6\"/><path d=\"M16 12v5M13.5 14.5h5\"/></svg>";

const DEFAULT_HEIGHT = 320;

const DEFAULT_WIDTH = 560;

const DEFAULT_SEED = 1;

const STACK_BREAKPOINT = 480;

const PADDING_X = 16;

const PADDING_TOP = 18;

const PADDING_BOTTOM = 18;

const TOOLBAR_SPACE = 54;

const LEVEL_GAP = 4;

const MIN_ROW_HEIGHT = 22;

const BASE_RATIO = 1.5;

const PYRAMID_RATIO = 0.5;

const MIN_DESCRIPTION_WIDTH = 140;

const DESCRIPTION_GAP = 40;

const LEADER_GAP = 6;

const LEADER_END_GAP = 10;

const LABEL_PADDING = 10;

const MIN_LABEL_FORMAL = 12;

const LABEL_LINE_EXTRA = 2;

const LIST_GAP = 18;

const LIST_ITEM_GAP = 10;

const MARKER_SIZE = 10;

const MARKER_GAP = 10;

const APEX_EPSILON = 0.5;

const APEX_POINTS = 3;

const APEX_WEIGHT = 1.4;

const APEX_EDGE_GAP = 5;

const APEX_LABEL_PADDING = 4;

const MAX_LABEL_LINES = 2;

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

const LARGE_WIDTH = 100000;

const EDITOR_WIDTH = 120;

const EDITOR_HEIGHT = 30;

const HALF = 2;

const ELLIPSIS = "…";

const DESCRIPTION_OPTIONS = {
	formalSize: 13,
	sketchSize: 15,
	lineHeight: 18,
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

const props = withDefaults(defineProps<PyramidProps>(), {
	data: undefined,
	inverted: false,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: PyramidLevel[]];
	select: [ids: string[]];
}>();

/**
 * 规范化层：过滤重复 id，文字与样式取合法值
 */
function normalizeLevels(data: PyramidLevel[]): PyramidLevel[] {
	const levels: PyramidLevel[] = [];

	for (const level of filterUniqueById(Array.isArray(data) ? data : [], "金字塔图层")) {
		levels.push({
			...level,
			label: level.label === undefined || level.label === null ? "" : String(level.label).replace(/\n/g, " "),
			description: level.description ? String(level.description) : "",
			style: normalizeNodeStyle(level.style),
		});
	}

	return levels;
}

/**
 * 读取层名字号：默认按样式字号，放不下时缩小到 12px
 */
function getLabelOptions(style: DiagramNodeStyle | undefined, isSmall: boolean): DiagramTextOptions {
	const fontSize = style ? style.fontSize : undefined;
	const formalSize = getFontSizePx(fontSize, "formal");
	const sketchSize = getFontSizePx(fontSize, "sketch");
	const ratio = isSmall ? Math.min(1, MIN_LABEL_FORMAL / formalSize) : 1;

	return {
		maxWidth: LARGE_WIDTH,
		formalSize: Math.round(formalSize * ratio * 10) / 10,
		sketchSize: Math.round(sketchSize * ratio * 10) / 10,
		lineHeight: Math.ceil(sketchSize * ratio) + LABEL_LINE_EXTRA,
	};
}

/**
 * 截取说明文字：超过可用行数时最后一行以省略号结尾
 */
function limitLines(lines: string[], maxLines: number, maxWidth: number): string[] {
	if (lines.length <= maxLines) {
		return lines;
	}

	const kept = lines.slice(0, maxLines);

	kept[maxLines - 1] = truncateText(`${kept[maxLines - 1]}${ELLIPSIS}${ELLIPSIS}`, maxWidth, {
		...DESCRIPTION_OPTIONS,
		maxWidth: LARGE_WIDTH,
	});

	return kept;
}

/**
 * 计算层名的排布：依次尝试默认字号、12px 单行、12px 两行，仍放不下时省略号截断；顶层文字靠近底边
 */
function fitLabel(level: PyramidLevel, rowY: number, rowHeight: number, isApex: boolean, isInverted: boolean, getWidthAt: (y: number) => number): { lines: string[]; isSmall: boolean; centerY: number; available: number } {
	const padding = isApex ? APEX_LABEL_PADDING : LABEL_PADDING;

	/**
	 * 读取指定行数的文字块中心与最窄处可用宽度
	 */
	const measureSlot = (blockHeight: number): { centerY: number; available: number } => {
		let centerY = rowHeight / HALF;

		if (isApex) {
			centerY = isInverted ? Math.min(centerY, APEX_EDGE_GAP + blockHeight / HALF) : Math.max(centerY, rowHeight - APEX_EDGE_GAP - blockHeight / HALF);
		}

		const narrowY = isInverted ? rowY + centerY + blockHeight / HALF : rowY + centerY - blockHeight / HALF;

		return {
			centerY,
			available: Math.max(0, getWidthAt(narrowY) - padding * HALF),
		};
	};

	const normalOptions = getLabelOptions(level.style, false);
	const smallOptions = getLabelOptions(level.style, true);
	const normalSlot = measureSlot(normalOptions.lineHeight);

	if (measureLine(level.label, normalOptions) <= normalSlot.available) {
		return {
			lines: [level.label],
			isSmall: false,
			...normalSlot,
		};
	}

	const smallSlot = measureSlot(smallOptions.lineHeight);

	if (measureLine(level.label, smallOptions) <= smallSlot.available) {
		return {
			lines: [level.label],
			isSmall: true,
			...smallSlot,
		};
	}

	const wrapSlot = measureSlot(smallOptions.lineHeight * MAX_LABEL_LINES);
	const block = buildTextBlock(level.label, {
		...smallOptions,
		maxWidth: wrapSlot.available,
	});

	if (block.lines.length <= MAX_LABEL_LINES && block.width <= wrapSlot.available && block.height <= rowHeight) {
		return {
			lines: block.lines,
			isSmall: true,
			...wrapSlot,
		};
	}

	return {
		lines: [truncateText(level.label, smallSlot.available, smallOptions)],
		isSmall: true,
		...smallSlot,
	};
}

/**
 * 计算金字塔版式：层宽沿斜边线性变化，宽容器说明在右侧，窄容器说明在下方
 */
function buildPyramidLayout(levels: PyramidLevel[], isInverted: boolean, width: number, height: number, isEditable: boolean): PyramidLayout {
	const count = levels.length;
	const top = isEditable ? TOOLBAR_SPACE : PADDING_TOP;
	const pyramidHeight = Math.max(MIN_ROW_HEIGHT, height - top - PADDING_BOTTOM);
	const isStacked = width < STACK_BREAKPOINT;
	let hasDescription = false;

	for (const level of levels) {
		hasDescription = hasDescription || Boolean(level.description);
	}

	const isSideBySide = hasDescription && !isStacked;
	const maxPyramidWidth = isSideBySide ? Math.min(width * PYRAMID_RATIO, width - PADDING_X * HALF - DESCRIPTION_GAP - MIN_DESCRIPTION_WIDTH) : width - PADDING_X * HALF;
	const pyramidWidth = Math.max(MIN_ROW_HEIGHT, Math.min(pyramidHeight * BASE_RATIO, maxPyramidWidth));
	let descriptionTextWidth = 0;

	for (const level of levels) {
		if (isSideBySide && level.description) {
			descriptionTextWidth = Math.max(descriptionTextWidth, buildTextBlock(level.description, {
				...DESCRIPTION_OPTIONS,
				maxWidth: LARGE_WIDTH,
			}).width);
		}
	}

	const descriptionWidth = Math.max(MIN_DESCRIPTION_WIDTH, Math.min(descriptionTextWidth, width - PADDING_X * HALF - pyramidWidth - DESCRIPTION_GAP));
	const contentWidth = isSideBySide ? pyramidWidth + DESCRIPTION_GAP + descriptionWidth : pyramidWidth;
	const pyramidLeft = Math.max(PADDING_X, (width - contentWidth) / HALF);
	const centerX = pyramidLeft + pyramidWidth / HALF;
	const descriptionX = pyramidLeft + pyramidWidth + DESCRIPTION_GAP;
	const apexIndex = count > 1 ? (isInverted ? count - 1 : 0) : -1;
	const unitHeight = count ? Math.max(MIN_ROW_HEIGHT, (pyramidHeight - LEVEL_GAP * (count - 1)) / (count - 1 + (apexIndex >= 0 ? APEX_WEIGHT : 1))) : 0;
	const spanHeight = count ? unitHeight * (count - 1 + (apexIndex >= 0 ? APEX_WEIGHT : 1)) + LEVEL_GAP * (count - 1) : 0;

	/**
	 * 读取纵坐标处的金字塔宽度
	 */
	const getWidthAt = (y: number): number => {
		const ratio = Math.min(1, Math.max(0, (y - top) / Math.max(1, spanHeight)));

		return pyramidWidth * (isInverted ? 1 - ratio : ratio);
	};

	const rows: PyramidRow[] = [];
	let y = top;

	for (let index = 0; index < count; index++) {
		const level = levels[index];
		const rowHeight = index === apexIndex ? unitHeight * APEX_WEIGHT : unitHeight;
		const topWidth = getWidthAt(y);
		const bottomWidth = getWidthAt(y + rowHeight);
		const points: DiagramPoint[] = [];

		if (topWidth < APEX_EPSILON) {
			points.push({
				x: centerX,
				y: 0,
			});
		} else {
			points.push({
				x: centerX - topWidth / HALF,
				y: 0,
			}, {
				x: centerX + topWidth / HALF,
				y: 0,
			});
		}

		if (bottomWidth < APEX_EPSILON) {
			points.push({
				x: centerX,
				y: rowHeight,
			});
		} else {
			points.push({
				x: centerX + bottomWidth / HALF,
				y: rowHeight,
			}, {
				x: centerX - bottomWidth / HALF,
				y: rowHeight,
			});
		}

		const label = fitLabel(level, y, rowHeight, points.length === APEX_POINTS, isInverted, getWidthAt);
		const middleWidth = getWidthAt(y + rowHeight / HALF);
		let descriptionLines: string[] = [];
		let descriptionBox: DiagramBox | null = null;

		if (isSideBySide && level.description) {
			const block = buildTextBlock(level.description, {
				...DESCRIPTION_OPTIONS,
				maxWidth: descriptionWidth,
			});
			const maxLines = Math.max(1, Math.floor((rowHeight + LEVEL_GAP) / DESCRIPTION_OPTIONS.lineHeight));

			descriptionLines = limitLines(block.lines, maxLines, descriptionWidth);
			descriptionBox = {
				x: descriptionX,
				y: (rowHeight - descriptionLines.length * DESCRIPTION_OPTIONS.lineHeight) / HALF,
				width: descriptionWidth,
				height: descriptionLines.length * DESCRIPTION_OPTIONS.lineHeight,
			};
		}

		rows.push({
			id: level.id,
			index,
			y,
			height: rowHeight,
			points,
			box: {
				x: centerX - Math.max(topWidth, bottomWidth) / HALF,
				y: 0,
				width: Math.max(topWidth, bottomWidth),
				height: rowHeight,
			},
			labelLines: label.lines,
			isLabelSmall: label.isSmall,
			labelY: label.centerY,
			labelWidth: label.available,
			descriptionLines,
			descriptionBox,
			leaderStart: centerX + middleWidth / HALF + LEADER_GAP,
		});
		y += rowHeight + LEVEL_GAP;
	}

	const items: PyramidListItem[] = [];
	let listY = top + spanHeight + LIST_GAP;

	if (isStacked && hasDescription) {
		const textWidth = width - PADDING_X * HALF - MARKER_SIZE - MARKER_GAP;

		for (let index = 0; index < count; index++) {
			const level = levels[index];

			if (!level.description) {
				continue;
			}

			const block = buildTextBlock(`${level.label}  ${level.description}`, {
				...DESCRIPTION_OPTIONS,
				maxWidth: textWidth,
			});

			items.push({
				id: level.id,
				index,
				label: level.label,
				y: listY,
				height: block.height,
				lines: block.lines,
			});
			listY += block.height + LIST_ITEM_GAP;
		}
	}

	return {
		rows,
		items,
		isStacked,
		pyramidLeft,
		pyramidWidth,
		gap: LEVEL_GAP,
		startY: top,
		descriptionX,
		totalHeight: items.length ? listY - LIST_ITEM_GAP + PADDING_BOTTOM : height,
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
 * 组装层的颜色变量：默认按位置从主色由深到浅，设置样式时使用样式颜色
 */
function buildLevelVars(level: PyramidLevel, index: number, count: number, look: DiagramLook): { vars: Record<string, string>; isInverse: boolean } {
	const style = level.style || {};
	const hue = level.color || "var(--ch-primary)";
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
 * 方向键调整顺序：向上或向下把选中层各移动一位
 */
function buildNudgedOrder(ids: string[], positions: Record<string, DiagramPoint>, rows: Array<{ id: string; y: number }>): string[] {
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
 * 在根元素内查找层分组元素
 */
function findLevelElement(root: HTMLElement, id: string): Element | null {
	const escaped = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(id) : id.replace(/["\\]/g, "\\$&");

	return root.querySelector(`[data-node-id="${escaped}"]`);
}

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const dragState = shallowRef({
	isDragging: false,
});
const dropRef = shallowRef<SVGRectElement | null>(null);
const pendingEditId = shallowRef<string | null>(null);
const frame = ref({
	width: DEFAULT_WIDTH,
	height: typeof props.height === "number" ? props.height : DEFAULT_HEIGHT,
});

const {
	rootRef,
	data,
	selection,
	isShown,
	fontVersion,
	setSelection,
	commit,
	openEditor,
	getController,
} = useDiagram<PyramidLevel[]>({
	getData: () => props.data,
	emptyData: [],
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: PyramidLevel[]) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => getLevelBoxes(),
	getElementIds: (next: PyramidLevel[]) => {
		const ids: string[] = [];

		for (const level of next || []) {
			ids.push(level.id);
		}

		return ids;
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: PyramidLevel[], positions: Record<string, DiagramPoint>) => buildMovedLevels(current, positions),
	buildDeletedData: (current: PyramidLevel[], ids: string[]) => {
		const levels: PyramidLevel[] = [];

		for (const level of current || []) {
			if (!ids.includes(level.id)) {
				levels.push(level);
			}
		}

		return levels;
	},
	onEditText: (id: string) => {
		editText(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: PyramidLevel[], ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		for (const level of current || []) {
			if (ids.includes(level.id)) {
				result.nodes.push({
					style: level.style || {},
				});
			}
		}

		return result;
	},
	buildStyledData: (current: PyramidLevel[], ids: string[], change: DiagramStyleChange) => applyStyleChangeToItems(current || [], ids, change),
});

const levels = computed(() => normalizeLevels(data.value));

const layout = computed(() => {
	void fontVersion.value;

	return buildPyramidLayout(levels.value, props.inverted, frame.value.width, frame.value.height, props.editable);
});

const levelViews = computed<LevelView[]>(() => {
	const views: LevelView[] = [];
	const rows = layout.value.rows;

	for (let index = 0; index < levels.value.length; index++) {
		const level = levels.value[index];
		const row = rows[index];
		const style = level.style || {};
		const fillStyle = currentLook.value === "sketch" ? getSketchFillStyle(style, true) : "solid";
		const elementSeed = hashSeed(props.seed, level.id);
		const drawing = drawPolygon(row.points, currentLook.value, elementSeed, fillStyle);
		const colors = buildLevelVars(level, row.index, levels.value.length, currentLook.value);
		const labelOptions = getLabelOptions(level.style, row.isLabelSmall);
		const labelSize = currentLook.value === "sketch" ? labelOptions.sketchSize : labelOptions.formalSize;
		const middleY = row.height / HALF;
		const leader = row.descriptionBox ? buildLeaderPath({
			x: row.leaderStart,
			y: middleY,
		}, {
			x: layout.value.descriptionX - LEADER_END_GAP,
			y: middleY,
		}, currentLook.value, elementSeed) : "";

		views.push({
			level,
			row,
			drawing,
			colors,
			strokeClass: buildStrokeClassNames(style.strokeWidth, style.strokeStyle),
			labelSize,
			labelLineHeight: labelOptions.lineHeight,
			leader,
			middleY,
		});
	}

	return views;
});

/**
 * 判断层是否选中
 * @param id 层 id
 */
function isSelected(id: string): boolean {
	return selection.value.includes(id);
}

/**
 * 读取各层的整行矩形，供拖动排序与框选使用
 */
function getLevelBoxes(): Record<string, DiagramBox> {
	const boxes: Record<string, DiagramBox> = {};

	for (const row of layout.value.rows) {
		boxes[row.id] = {
			x: 0,
			y: row.y,
			width: frame.value.width,
			height: row.height,
		};
	}

	return boxes;
}

/**
 * 按拖动后的行中心重新排序层 id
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

	const row = current.rows[slot];

	drop.setAttribute("x", String(current.pyramidLeft - SELECTION_PADDING));
	drop.setAttribute("y", String(row.y));
	drop.setAttribute("width", String(current.pyramidWidth + SELECTION_PADDING * HALF));
	drop.setAttribute("height", String(row.height));
	drop.classList.add("is-visible");
}

/**
 * 拖动中只沿纵向移动被拖动的层，并显示松开后的落点
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const current = layout.value;
	const root = rootRef.value;

	if (!current || !root) {
		return;
	}

	const offsetsY: Record<string, number> = {};
	let isMoved = false;
	const lastRow = current.rows[current.rows.length - 1];
	const minY = current.startY - lastRow.height / HALF;
	const maxY = lastRow.y + lastRow.height / HALF;

	for (const row of current.rows) {
		const offset = offsets[row.id];

		if (!offset) {
			continue;
		}

		const nextY = Math.min(maxY, Math.max(minY, row.y + offset.y));
		const element = findLevelElement(root, row.id);

		offsetsY[row.id] = nextY - row.y;
		isMoved = isMoved || offset.x !== 0 || offset.y !== 0;

		if (element) {
			element.setAttribute("transform", `translate(0 ${nextY})`);
		}
	}

	if (!isMoved) {
		dragState.value.isDragging = false;
		showDropSlot(null);

		return;
	}

	dragState.value.isDragging = true;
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
 * 把层元素放回布局位置，排序未变化时撤销拖动预览
 */
function resetLevelElements(): void {
	const current = layout.value;
	const root = rootRef.value;

	if (!current || !root) {
		return;
	}

	for (const row of current.rows) {
		findLevelElement(root, row.id)?.setAttribute("transform", `translate(0 ${row.y})`);
	}
}

/**
 * 计算移动后的层顺序：拖动按松开位置排序，方向键上下各移动一位
 */
function buildMovedLevels(current: PyramidLevel[], positions: Record<string, DiagramPoint>): PyramidLevel[] | null {
	const rows = layout.value.rows;
	const isDragging = dragState.value.isDragging;
	const ids: string[] = [];

	dragState.value.isDragging = false;
	showDropSlot(null);

	for (const row of rows) {
		ids.push(row.id);
	}

	let order: string[] = ids;

	if (isDragging) {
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
		resetLevelElements();

		return null;
	}

	const byId: Record<string, PyramidLevel> = {};
	const next: PyramidLevel[] = [];

	for (const level of current || []) {
		byId[level.id] = level;
	}

	for (const id of order) {
		if (byId[id]) {
			next.push(byId[id]);
		}
	}

	return next;
}

/**
 * 打开层名或说明的原地编辑
 */
function editText(textId: string): void {
	const current = layout.value;
	const separator = textId.indexOf(":");
	const part = textId.slice(0, separator);
	const id = textId.slice(separator + 1);
	let row: PyramidRow | null = null;
	let level: PyramidLevel | null = null;

	for (const item of current.rows) {
		if (item.id === id) {
			row = item;
		}
	}

	for (const item of levels.value) {
		if (item.id === id) {
			level = item;
		}
	}

	if (!current || !row || !level) {
		return;
	}

	const isSketch = currentLook.value === "sketch";

	if (part === "label") {
		const options = getLabelOptions(level.style, false);
		const width = Math.max(EDITOR_WIDTH, row.labelWidth);

		openEditor({
			box: {
				x: row.box.x + row.box.width / HALF - width / HALF,
				y: row.y + (row.height - EDITOR_HEIGHT) / HALF,
				width,
				height: EDITOR_HEIGHT,
			},
			value: level.label,
			fontSize: isSketch ? options.sketchSize : options.formalSize,
			isSketch,
			onCommit: (value: string) => {
				const label = value.replace(/\n/g, " ").trim();

				if (label) {
					updateLevel(id, {
						label,
					});
				}
			},
		});

		return;
	}

	let item: PyramidListItem | null = null;

	for (const entry of current.items) {
		if (entry.id === id) {
			item = entry;
		}
	}

	let box: DiagramBox = {
		x: current.descriptionX,
		y: row.y + (row.height - EDITOR_HEIGHT) / HALF,
		width: Math.max(EDITOR_WIDTH, row.descriptionBox ? row.descriptionBox.width : EDITOR_WIDTH),
		height: Math.max(EDITOR_HEIGHT, row.descriptionBox ? row.descriptionBox.height : 0),
	};

	if (item) {
		box = {
			x: PADDING_X + MARKER_SIZE + MARKER_GAP,
			y: item.y,
			width: frame.value.width - PADDING_X * HALF - MARKER_SIZE - MARKER_GAP,
			height: Math.max(EDITOR_HEIGHT, item.height),
		};
	}

	openEditor({
		box,
		value: level.description || "",
		fontSize: isSketch ? DESCRIPTION_OPTIONS.sketchSize : DESCRIPTION_OPTIONS.formalSize,
		isSketch,
		onCommit: (value: string) => {
			updateLevel(id, {
				description: value.trim(),
			});
		},
	});
}

/**
 * 修改一个层的字段，内容未变化时不提交，说明清空时移除该字段
 */
function updateLevel(id: string, patch: Partial<PyramidLevel>): void {
	const next: PyramidLevel[] = [];
	let isChanged = false;

	for (const level of data.value || []) {
		if (level.id !== id) {
			next.push(level);
			continue;
		}

		const updated: PyramidLevel = {
			...level,
			...patch,
		};

		if (!updated.description) {
			delete updated.description;
		}

		isChanged = isChanged || updated.label !== level.label || (updated.description || "") !== (level.description || "");
		next.push(updated);
	}

	if (isChanged) {
		commit(next);
	}
}

/**
 * 在底部新增层并进入层名编辑
 */
function addLevel(): void {
	const current = data.value || [];
	const id = createUid("level");

	pendingEditId.value = `label:${id}`;
	commit([...current, {
		id,
		label: "新层级",
	}]);
	setSelection([id]);
	void nextTick(() => {
		if (pendingEditId.value) {
			const editId = pendingEditId.value;

			pendingEditId.value = null;
			editText(editId);
		}
	});
}

/**
 * 重置视口为原始状态，金字塔图不平移缩放
 */
function resetViewport(): void {
	const controller = getController();

	if (controller) {
		const viewport = controller.getViewport();

		if (viewport.x !== 0 || viewport.y !== 0 || viewport.zoom !== 1) {
			controller.setViewport(IDENTITY_VIEWPORT);
		}
	}
}

let stopObserver: (() => void) | null = null;
let stopPointerDown: (() => void) | null = null;
let stopWheel: (() => void) | null = null;

onMounted(() => {
	resetViewport();

	const root = rootRef.value;

	if (!root) {
		return;
	}

	/**
	 * 读取容器尺寸，环境不支持测量时使用默认值；说明移到下方时高度由内容决定
	 */
	const measure = (): void => {
		const nextWidth = root.clientWidth || DEFAULT_WIDTH;
		const isStacked = nextWidth < STACK_BREAKPOINT;
		const nextHeight = typeof props.height === "number" ? props.height : (!isStacked && root.clientHeight) || DEFAULT_HEIGHT;

		frame.value = frame.value.width === nextWidth && frame.value.height === nextHeight ? frame.value : {
			width: nextWidth,
			height: nextHeight,
		};
	};

	/**
	 * 拦截空白处按下，金字塔图不平移
	 */
	const handlePointerDown = (event: PointerEvent): void => {
		const target = event.target as Element | null;

		if (!target || target.closest("[data-node-id], [data-diagram-ui], .ch-diagram__editor")) {
			return;
		}

		event.stopImmediatePropagation();

		if (props.editable) {
			root.focus({
				preventScroll: true,
			});
			setSelection([]);
		}
	};

	/**
	 * 拦截 Ctrl 或 Cmd 滚轮，交给页面默认处理
	 */
	const handleWheel = (event: WheelEvent): void => {
		if (event.ctrlKey || event.metaKey) {
			event.stopImmediatePropagation();
		}
	};

	measure();
	root.addEventListener("pointerdown", handlePointerDown, true);
	root.addEventListener("wheel", handleWheel, true);
	stopPointerDown = () => {
		root.removeEventListener("pointerdown", handlePointerDown, true);
	};
	stopWheel = () => {
		root.removeEventListener("wheel", handleWheel, true);
	};

	const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);

	if (observer) {
		observer.observe(root);
		stopObserver = () => {
			observer.disconnect();
		};
	}
});

onBeforeUnmount(() => {
	if (stopObserver) {
		stopObserver();
	}

	if (stopPointerDown) {
		stopPointerDown();
	}

	if (stopWheel) {
		stopWheel();
	}
});

defineExpose(useDiagramExport(rootRef, "金字塔图"));
</script>
