<!--
用 2 个或 3 个相交的圆展示集合之间的交集与差异，支持商务与手绘两种外观及区域文字编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-venn', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: height === undefined ? `${isEmpty ? EMPTY_HEIGHT : layout.height}px` : typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="韦恩图"
	>
		<svg
			ref="svgRef"
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<defs>
					<g
						v-for="circle in layout.circles"
						:key="circle.set.id"
					>
						<clipPath
							:id="`${clipPrefix}-in-${circle.index}`"
						>
							<circle
								:cx="circle.cx"
								:cy="circle.cy"
								:r="layout.radius"
							>
							</circle>
						</clipPath>

						<clipPath
							:id="`${clipPrefix}-out-${circle.index}`"
						>
							<path
								:d="buildOutsidePath(circle, layout.radius, layout.width, layout.height)"
								clip-rule="evenodd"
							>
							</path>
						</clipPath>
					</g>
				</defs>

				<g
					class="ch-venn__sets"
				>
					<g
						v-for="circle in layout.circles"
						:key="circle.set.id"
						:class="['ch-venn__set', `is-fill-${circle.fillStyle}`, `is-dash-${circle.strokeStyle}`, { 'is-selected': selection.includes(circle.set.id) }]"
						:data-venn-set="circle.set.id"
						:transform="`translate(${formatNumber(circle.cx - layout.radius)} ${formatNumber(circle.cy - layout.radius)})`"
						:style="{
							'--venn-color': circle.color,
							'--venn-stroke': circle.stroke || undefined,
							'--venn-stroke-width': `${circle.strokeWidth}px`,
							'--venn-from-x': `${formatNumber(layout.centroid.x - circle.cx)}px`,
							'--venn-from-y': `${formatNumber(layout.centroid.y - circle.cy)}px`,
						}"
					>
						<g
							class="ch-venn__set-body"
						>
							<path
								class="ch-venn__fill"
								:d="drawings[circle.set.id].fill"
							>
							</path>

							<path
								v-if="drawings[circle.set.id].hachure"
								class="ch-venn__hachure"
								:d="drawings[circle.set.id].hachure"
							>
							</path>

							<path
								class="ch-venn__stroke"
								:d="drawings[circle.set.id].stroke"
							>
							</path>

							<circle
								v-if="selection.includes(circle.set.id)"
								class="ch-diagram__selection"
								:cx="layout.radius"
								:cy="layout.radius"
								:r="layout.radius + SELECTION_GAP"
							>
							</circle>
						</g>
					</g>
				</g>

				<g
					v-if="hoverRegion"
					class="ch-venn__highlight"
				>
					<g
						:clip-path="highlightClips[0]"
					>
						<rect
							v-if="highlightClips.length === 1"
							x="0"
							y="0"
							:width="layout.width"
							:height="layout.height"
						>
						</rect>

						<g
							v-else
							:clip-path="highlightClips[1]"
						>
							<rect
								v-if="highlightClips.length === 2"
								x="0"
								y="0"
								:width="layout.width"
								:height="layout.height"
							>
							</rect>

							<g
								v-else
								:clip-path="highlightClips[2]"
							>
								<rect
									x="0"
									y="0"
									:width="layout.width"
									:height="layout.height"
								>
								</rect>
							</g>
						</g>
					</g>
				</g>

				<g
					class="ch-venn__regions"
				>
					<text
						v-for="region in regionViews"
						:key="region.key"
						class="ch-venn__region-text"
						:data-region="region.key"
					>
						<tspan
							v-for="(line, index) in region.block.lines"
							:key="index"
							:x="formatNumber(region.point.x)"
							:y="formatNumber(region.point.y - region.block.height / HALF + REGION_OPTIONS.lineHeight * (index + 1 / HALF))"
						>
							{{ line }}
						</tspan>
					</text>
				</g>

				<g
					class="ch-venn__labels"
				>
					<g
						v-for="circle in layout.circles"
						:key="circle.set.id"
						class="ch-venn__label"
						:data-set-id="circle.set.id"
						:data-text-id="circle.set.id"
						:style="{
							'--venn-color': circle.color,
						}"
					>
						<rect
							class="ch-venn__label-hit"
							:x="formatNumber(circle.labelX - circle.label.width / HALF)"
							:y="formatNumber(circle.labelY)"
							:width="formatNumber(circle.label.width)"
							:height="formatNumber(circle.label.height)"
						>
						</rect>

						<text
							class="ch-venn__label-text"
						>
							<tspan
								v-for="(line, index) in circle.label.lines"
								:key="index"
								:x="formatNumber(circle.labelX)"
								:y="formatNumber(circle.labelY + LABEL_OPTIONS.lineHeight * (index + 1 / HALF))"
							>
								{{ line }}
							</tspan>
						</text>
					</g>
				</g>
			</g>
		</svg>

		<div
			v-if="hoverRegion"
			class="ch-venn__tip"
			:style="{
				left: `${hoverRegion.point.x}px`,
				top: `${hoverRegion.point.y}px`,
			}"
		>
			<div
				class="ch-venn__tip-title"
			>
				{{ buildRegionTitle(layout, hoverRegion.setIds) }}
			</div>

			<div
				v-if="hoverRegion.text"
				class="ch-venn__tip-text"
			>
				{{ hoverRegion.text }}
			</div>
		</div>

		<div
			v-if="isEmpty"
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
			aria-label="集合数量"
		>
			<button
				type="button"
				:class="['ch-diagram__tool', { 'is-active': setCount === MIN_SETS }]"
				title="两个集合"
				aria-label="两个集合"
				:aria-pressed="setCount === MIN_SETS"
				@click="changeSetCount(MIN_SETS)"
				v-html="TWO_SETS_ICON"
			>
			</button>

			<button
				type="button"
				:class="['ch-diagram__tool', { 'is-active': setCount === MAX_SETS }]"
				title="三个集合"
				aria-label="三个集合"
				:aria-pressed="setCount === MAX_SETS"
				@click="changeSetCount(MAX_SETS)"
				v-html="THREE_SETS_ICON"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildHachureSegments, buildTextBlock, createRandom, drawShape, filterUniqueById, getHachureGap, getShapeOutline, hashSeed, toggleId } from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type { VennData, VennRegion, VennSet, VennSetStyle, DiagramLook, DiagramPoint, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock } from "@/types";

interface VennProps {
	data?: VennData;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	size?: number;
	height?: number | string;
}

interface VennCircle {
	set: VennSet;
	index: number;
	cx: number;
	cy: number;
	color: string;
	stroke: string;
	fillStyle: "hachure" | "cross-hatch" | "solid" | "none";
	strokeWidth: number;
	strokeStyle: "solid" | "dashed" | "dotted";
	label: DiagramTextBlock;
	labelX: number;
	labelY: number;
}

interface VennRegionView {
	key: string;
	setIds: string[];
	point: DiagramPoint;
	text: string;
	block: DiagramTextBlock | null;
}

interface VennLayout {
	width: number;
	height: number;
	radius: number;
	centroid: DiagramPoint;
	circles: VennCircle[];
	regions: VennRegionView[];
}

const EMPTY_DATA: VennData = {
	sets: [],
	regions: [],
};

const MAX_SETS = 3;

const MIN_SETS = 2;

const DEFAULT_SIZE = 360;

const DEFAULT_SEED = 1;

const EMPTY_HEIGHT = 240;

const MIN_DIAGRAM_WIDTH = 180;

const RADIUS_SPAN = 3;

const SIDE_PADDING = 16;

const PADDING_Y = 18;

const TOOLBAR_SPACE = 52;

const LABEL_GAP = 8;

const LABEL_SHIFT_RATIO = 0.3;

const LABEL_WIDTH_RATIO = 1.4;

const TRIANGLE_HEIGHT = Math.sqrt(3) / 2;

const REGION_SEARCH_STEPS = 80;

const REGION_SEARCH_RANGE = 2;

const REGION_WIDTH_RATIO = 2.4;

const REGION_MIN_WIDTH = 56;

const DIRECTION_EPSILON = 0.001;

const HALF = 2;

const LABEL_OPTIONS = {
	maxWidth: 160,
	formalSize: 14,
	sketchSize: 18,
	lineHeight: 20,
};

const REGION_OPTIONS = {
	maxWidth: 120,
	formalSize: 13,
	sketchSize: 16,
	lineHeight: 18,
};

const EDITOR_MIN_WIDTH = 96;

const EDITOR_PADDING = 16;

const EDITOR_MIN_HEIGHT = 30;

const SELECTION_GAP = 5;

const DEFAULT_COLORS = ["var(--ch-chart-1)", "var(--ch-chart-2)", "var(--ch-chart-3)"];

const SET_LETTERS = ["A", "B", "C"];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle"],
	edge: [],
};

const HACHURE_ANGLES = [-41, 41, 90];

const CROSS_HATCH_TURN = 90;

const HACHURE_BOW_RATIO = 0.012;

const HACHURE_BOW_MAX = 1.6;

const HACHURE_JITTER = 0.8;

const HACHURE_MIN_LENGTH = 2;

const DECIMAL_SCALE = 100;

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

const FILL_STYLES = ["hachure", "cross-hatch", "solid"];

const STROKE_STYLES = ["solid", "dashed", "dotted"];

const FORMAL_WIDTHS: Record<string, number> = {
	thin: 1,
	regular: 1.5,
	bold: 2.5,
};

const SKETCH_WIDTHS: Record<string, number> = {
	thin: 1,
	regular: 2,
	bold: 4,
};

const ICON_ATTRIBUTES = "viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" aria-hidden=\"true\"";

const TWO_SETS_ICON = `<svg ${ICON_ATTRIBUTES}><circle cx="7.5" cy="10" r="5"/><circle cx="12.5" cy="10" r="5"/></svg>`;

const THREE_SETS_ICON = `<svg ${ICON_ATTRIBUTES}><circle cx="7.5" cy="8" r="4.5"/><circle cx="12.5" cy="8" r="4.5"/><circle cx="10" cy="12.5" r="4.5"/></svg>`;

/**
 * 保留两位小数并转为路径文本
 */
function formatNumber(value: number): string {
	return String(Math.round(value * DECIMAL_SCALE) / DECIMAL_SCALE);
}

/**
 * 判断颜色取值是否合法：预设色名或 #rrggbb，背景色另可为 transparent
 */
function isValidColor(value: unknown, isFill: boolean): boolean {
	if (typeof value !== "string") {
		return false;
	}

	if (isFill && value === "transparent") {
		return true;
	}

	return value === "default" || value in PRESET_COLORS || HEX_COLOR_PATTERN.test(value);
}

/**
 * 把颜色取值转换为 CSS 值：预设色随主题换值，default 使用集合默认色
 */
function getColorValue(value: string, fallback: string): string {
	if (value === "default") {
		return fallback;
	}

	return PRESET_COLORS[value] || value;
}

/**
 * 规范化集合样式：去掉不合法的字段
 */
function normalizeSetStyle(style: unknown): VennSetStyle {
	const source = (style && typeof style === "object" ? style : {}) as Record<string, unknown>;
	const result: VennSetStyle = {};

	if (isValidColor(source.fill, true)) {
		result.fill = source.fill as string;
	}

	if (isValidColor(source.stroke, false)) {
		result.stroke = source.stroke as string;
	}

	if (typeof source.fillStyle === "string" && FILL_STYLES.includes(source.fillStyle)) {
		result.fillStyle = source.fillStyle as VennSetStyle["fillStyle"];
	}

	if (typeof source.strokeWidth === "string" && source.strokeWidth in FORMAL_WIDTHS) {
		result.strokeWidth = source.strokeWidth as VennSetStyle["strokeWidth"];
	}

	if (typeof source.strokeStyle === "string" && STROKE_STYLES.includes(source.strokeStyle)) {
		result.strokeStyle = source.strokeStyle as VennSetStyle["strokeStyle"];
	}

	return result;
}

/**
 * 规范化数据：集合去重并只取前 3 个，过滤引用不存在集合的区域与重复区域
 */
function normalizeData(data: VennData): { sets: VennSet[]; regions: VennRegion[] } {
	const sets: VennSet[] = [];

	for (const set of filterUniqueById(data.sets || [], "韦恩图集合")) {
		if (sets.length >= MAX_SETS) {
			break;
		}

		sets.push({
			...set,
			label: set.label === undefined || set.label === null ? "" : String(set.label),
		});
	}

	const regions: VennRegion[] = [];
	const keys = new Set<string>();

	for (const region of data.regions || []) {
		const key = buildRegionKey(sets, region && Array.isArray(region.sets) ? region.sets : []);

		if (!key || keys.has(key)) {
			continue;
		}

		keys.add(key);
		regions.push({
			sets: key.split("&"),
			text: region.text === undefined || region.text === null ? "" : String(region.text),
		});
	}

	return {
		sets,
		regions,
	};
}

/**
 * 按集合顺序组装区域键，引用了不存在的集合时返回空字符串
 */
function buildRegionKey(sets: VennSet[], setIds: string[]): string {
	const ids: string[] = [];

	for (const setId of setIds) {
		if (!sets.some((set) => set.id === setId)) {
			return "";
		}
	}

	for (const set of sets) {
		if (setIds.includes(set.id)) {
			ids.push(set.id);
		}
	}

	return ids.join("&");
}

/**
 * 计算点到区域边界的最小距离：在所属圆内且在其余圆外时为正
 */
function getClearance(point: DiagramPoint, circles: VennCircle[], setIds: string[], radius: number): number {
	let clearance = Number.POSITIVE_INFINITY;

	for (const circle of circles) {
		const distance = Math.hypot(point.x - circle.cx, point.y - circle.cy);
		const value = setIds.includes(circle.set.id) ? radius - distance : distance - radius;

		clearance = Math.min(clearance, value);
	}

	return clearance;
}

/**
 * 查找区域文字位置：沿重心指向所属圆心的方向，取离区域边界最远的点
 */
function findRegionPoint(circles: VennCircle[], setIds: string[], centroid: DiagramPoint, radius: number): { point: DiagramPoint; clearance: number } {
	let directionX = 0;
	let directionY = 0;

	for (const circle of circles) {
		if (setIds.includes(circle.set.id)) {
			directionX += circle.cx - centroid.x;
			directionY += circle.cy - centroid.y;
		}
	}

	const length = Math.hypot(directionX, directionY);

	if (length < DIRECTION_EPSILON) {
		return {
			point: centroid,
			clearance: getClearance(centroid, circles, setIds, radius),
		};
	}

	let best = {
		point: centroid,
		clearance: Number.NEGATIVE_INFINITY,
	};

	for (let step = 0; step <= REGION_SEARCH_STEPS; step++) {
		const distance = radius * REGION_SEARCH_RANGE * step / REGION_SEARCH_STEPS;
		const point = {
			x: centroid.x + directionX / length * distance,
			y: centroid.y + directionY / length * distance,
		};
		const clearance = getClearance(point, circles, setIds, radius);

		if (clearance > best.clearance) {
			best = {
				point,
				clearance,
			};
		}
	}

	return best;
}

/**
 * 读取点所在区域的键，不在任何圆内时返回 null
 */
function getRegionKeyAt(point: DiagramPoint, layout: VennLayout): string | null {
	const ids: string[] = [];

	for (const circle of layout.circles) {
		if (Math.hypot(point.x - circle.cx, point.y - circle.cy) <= layout.radius) {
			ids.push(circle.set.id);
		}
	}

	return ids.length ? ids.join("&") : null;
}

/**
 * 读取点所在的集合：重叠处取圆心最近的集合
 */
function getSetIdAt(point: DiagramPoint, layout: VennLayout): string | null {
	let result: string | null = null;
	let nearest = Number.POSITIVE_INFINITY;

	for (const circle of layout.circles) {
		const distance = Math.hypot(point.x - circle.cx, point.y - circle.cy);

		if (distance <= layout.radius && distance < nearest) {
			nearest = distance;
			result = circle.set.id;
		}
	}

	return result;
}

/**
 * 组装全部非空的集合组合，按集合顺序
 */
function buildCombinations(sets: VennSet[]): string[][] {
	const combinations: string[][] = [];
	const total = 1 << sets.length;

	for (let mask = 1; mask < total; mask++) {
		const ids: string[] = [];

		for (let index = 0; index < sets.length; index++) {
			if (mask & (1 << index)) {
				ids.push(sets[index].id);
			}
		}

		combinations.push(ids);
	}

	return combinations;
}

/**
 * 计算版式：圆心、半径、集合名位置与各区域文字位置
 */
function buildLayout(sets: VennSet[], regions: VennRegion[], rootWidth: number, size: number, look: DiagramLook, hasToolbar: boolean): VennLayout {
	const available = rootWidth > 0 ? rootWidth - SIDE_PADDING * HALF : size;
	const diagramWidth = Math.max(MIN_DIAGRAM_WIDTH, Math.min(size, available));
	const radius = diagramWidth / RADIUS_SPAN;
	const width = rootWidth > 0 ? rootWidth : diagramWidth + SIDE_PADDING * HALF;
	const originX = (width - diagramWidth) / HALF;
	const labelOptions = {
		...LABEL_OPTIONS,
		maxWidth: radius * LABEL_WIDTH_RATIO,
	};
	const labels: DiagramTextBlock[] = [];
	let topLabelHeight = 0;

	for (const [index, set] of sets.entries()) {
		const block = buildTextBlock(set.label, labelOptions);

		labels.push(block);

		if (index < MIN_SETS) {
			topLabelHeight = Math.max(topLabelHeight, block.height);
		}
	}

	const top = (hasToolbar ? TOOLBAR_SPACE : 0) + PADDING_Y + topLabelHeight + LABEL_GAP;
	const centers: DiagramPoint[] = [
		{
			x: originX + radius,
			y: top + radius,
		},

		{
			x: originX + radius * HALF,
			y: top + radius,
		},

		{
			x: originX + radius * RADIUS_SPAN / HALF,
			y: top + radius + radius * TRIANGLE_HEIGHT,
		},
	];
	const circles: VennCircle[] = [];
	let bottom = top + radius * HALF;
	let centroidX = 0;
	let centroidY = 0;

	for (const [index, set] of sets.entries()) {
		const style = normalizeSetStyle(set.style);
		const fallback = typeof set.color === "string" && set.color ? set.color : DEFAULT_COLORS[index];
		const center = centers[index];
		const label = labels[index];
		const isBelow = index === MIN_SETS;
		let labelX = center.x;

		if (index === 0) {
			labelX = center.x - radius * LABEL_SHIFT_RATIO;
		} else if (index === 1) {
			labelX = center.x + radius * LABEL_SHIFT_RATIO;
		}

		const labelY = isBelow ? center.y + radius + LABEL_GAP : center.y - radius - LABEL_GAP - label.height;
		let fillStyle: VennCircle["fillStyle"] = style.fillStyle || "hachure";

		if (style.fill === "transparent") {
			fillStyle = "none";
		}

		circles.push({
			set,
			index,
			cx: center.x,
			cy: center.y,
			color: style.fill && style.fill !== "transparent" ? getColorValue(style.fill, fallback) : fallback,
			stroke: style.stroke ? getColorValue(style.stroke, "") : "",
			fillStyle,
			strokeWidth: (look === "sketch" ? SKETCH_WIDTHS : FORMAL_WIDTHS)[style.strokeWidth || "regular"],
			strokeStyle: style.strokeStyle || "solid",
			label,
			labelX,
			labelY,
		});
		centroidX += center.x / sets.length;
		centroidY += center.y / sets.length;

		if (isBelow) {
			bottom = labelY + label.height;
		}
	}

	const centroid = {
		x: centroidX,
		y: centroidY,
	};
	const texts: Record<string, string> = {};

	for (const region of regions) {
		texts[region.sets.join("&")] = region.text;
	}

	const views: VennRegionView[] = [];

	for (const setIds of buildCombinations(sets)) {
		const key = setIds.join("&");
		const found = findRegionPoint(circles, setIds, centroid, radius);
		const text = texts[key] || "";
		const maxWidth = Math.min(radius, Math.max(REGION_MIN_WIDTH, found.clearance * REGION_WIDTH_RATIO));

		views.push({
			key,
			setIds,
			point: found.point,
			text,
			block: text ? buildTextBlock(text, {
				...REGION_OPTIONS,
				maxWidth,
			}) : null,
		});
	}

	return {
		width,
		height: bottom + PADDING_Y,
		radius,
		centroid,
		circles,
		regions: views,
	};
}

/**
 * 生成一笔手绘排线：两端轻微偏移，中段轻微弯曲
 */
function buildHachureStroke(from: DiagramPoint, to: DiagramPoint, random: () => number): string {
	const length = Math.hypot(to.x - from.x, to.y - from.y);

	if (length < HACHURE_MIN_LENGTH) {
		return "";
	}

	const bow = (random() * HALF - 1) * Math.min(HACHURE_BOW_MAX, length * HACHURE_BOW_RATIO);
	const normalX = -(to.y - from.y) / length;
	const normalY = (to.x - from.x) / length;
	const startX = from.x + (random() * HALF - 1) * HACHURE_JITTER;
	const startY = from.y + (random() * HALF - 1) * HACHURE_JITTER;
	const endX = to.x + (random() * HALF - 1) * HACHURE_JITTER;
	const endY = to.y + (random() * HALF - 1) * HACHURE_JITTER;
	const controlX = (startX + endX) / HALF + normalX * bow;
	const controlY = (startY + endY) / HALF + normalY * bow;

	return `M${formatNumber(startX)} ${formatNumber(startY)}Q${formatNumber(controlX)} ${formatNumber(controlY)} ${formatNumber(endX)} ${formatNumber(endY)}`;
}

/**
 * 生成圆的手绘排线：按集合序号选择方向，交叉排线再加一组垂直方向
 */
function buildCircleHachure(diameter: number, angle: number, isCross: boolean, seed: number): string {
	const random = createRandom(seed);
	const outline = getShapeOutline("ellipse", diameter, diameter);
	const gap = getHachureGap(diameter, diameter);
	const angles = isCross ? [angle, angle + CROSS_HATCH_TURN] : [angle];
	let path = "";

	for (const current of angles) {
		for (const [from, to] of buildHachureSegments(outline, gap, current)) {
			path += buildHachureStroke(from, to, random);
		}
	}

	return path;
}

/**
 * 组装排除某个圆的裁剪路径：整张画布减去该圆
 */
function buildOutsidePath(circle: VennCircle, radius: number, width: number, height: number): string {
	const diameter = radius * HALF;

	return `M0 0H${formatNumber(width)}V${formatNumber(height)}H0Z M${formatNumber(circle.cx - radius)} ${formatNumber(circle.cy)}a${formatNumber(radius)} ${formatNumber(radius)} 0 1 0 ${formatNumber(diameter)} 0a${formatNumber(radius)} ${formatNumber(radius)} 0 1 0 ${formatNumber(-diameter)} 0Z`;
}

/**
 * 组装区域的悬停说明：所属集合名
 */
function buildRegionTitle(layout: VennLayout, setIds: string[]): string {
	const names: string[] = [];

	for (const circle of layout.circles) {
		if (setIds.includes(circle.set.id)) {
			names.push(circle.set.label || SET_LETTERS[circle.index]);
		}
	}

	return setIds.length === 1 && layout.circles.length > 1 ? `只属于 ${names[0]}` : names.join(" ∩ ");
}

const props = withDefaults(defineProps<VennProps>(), {
	data: undefined,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	size: DEFAULT_SIZE,
	height: undefined,
});

const emit = defineEmits<{
	change: [data: VennData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));
const clipPrefix = createUid("venn");
const svgRef = ref<SVGSVGElement | null>(null);
const layoutRef = ref<VennLayout | null>(null);
const rootWidth = ref(0);
const hoverKey = ref<string | null>(null);

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<VennData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: VennData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => ({}),
	getElementIds: (next: VennData) => {
		const ids: string[] = [];

		for (const set of next.sets || []) {
			ids.push(set.id);
		}

		return ids;
	},
	buildDeletedData: (current: VennData, ids: string[]) => {
		const sets = normalizeData(current).sets;
		const kept: VennSet[] = [];

		for (const set of sets) {
			if (!ids.includes(set.id)) {
				kept.push(set);
			}
		}

		return kept.length >= MIN_SETS && kept.length < sets.length ? buildDataWithSets(current, kept) : null;
	},
	onEditText: (id: string) => {
		editSetLabel(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: VennData, ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		for (const set of current.sets || []) {
			if (ids.includes(set.id)) {
				result.nodes.push({
					style: normalizeSetStyle(set.style),
				});
			}
		}

		return result;
	},
	buildStyledData: (current: VennData, ids: string[], change: DiagramStyleChange) => ({
		...current,
		sets: applyStyleChangeToItems(current.sets || [], ids, change),
	}),
});

const normalized = computed(() => normalizeData(data.value));
const isEmpty = computed(() => normalized.value.sets.length < MIN_SETS);

const layout = computed(() => {
	void fontVersion.value;

	return buildLayout(isEmpty.value ? [] : normalized.value.sets, normalized.value.regions, rootWidth.value, props.size, currentLook.value, props.editable);
});

const drawings = computed(() => {
	const diameter = layout.value.radius * HALF;
	const result: Record<string, { fill: string; stroke: string; hachure: string }> = {};

	for (const circle of layout.value.circles) {
		const circleSeed = hashSeed(props.seed, circle.set.id);
		const shape = drawShape("ellipse", diameter, diameter, currentLook.value, circleSeed);
		const hasHachure = currentLook.value === "sketch" && (circle.fillStyle === "hachure" || circle.fillStyle === "cross-hatch");

		result[circle.set.id] = {
			fill: shape.fill,
			stroke: shape.stroke,
			hachure: hasHachure ? buildCircleHachure(diameter, HACHURE_ANGLES[circle.index], circle.fillStyle === "cross-hatch", circleSeed) : "",
		};
	}

	return result;
});

const hoverRegion = computed(() => {
	if (!hoverKey.value) {
		return null;
	}

	return layout.value.regions.find((region) => region.key === hoverKey.value) || null;
});

const regionViews = computed(() => {
	const views: Array<{ key: string; point: DiagramPoint; block: DiagramTextBlock }> = [];

	for (const region of layout.value.regions) {
		if (region.block) {
			views.push({
				key: region.key,
				point: region.point,
				block: region.block,
			});
		}
	}

	return views;
});

const highlightClips = computed(() => {
	const current = hoverRegion.value;

	if (!current) {
		return [];
	}

	const clips: string[] = [];

	for (const circle of layout.value.circles) {
		const side = current.setIds.includes(circle.set.id) ? "in" : "out";

		clips.push(`url(#${clipPrefix}-${side}-${circle.index})`);
	}

	return clips;
});

const setCount = computed(() => normalized.value.sets.length);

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
 * 打开集合名的原地编辑
 */
function editSetLabel(id: string): void {
	const current = layoutRef.value;
	const circle = current ? current.circles.find((item) => item.set.id === id) : null;

	if (!circle) {
		return;
	}

	const width = Math.max(EDITOR_MIN_WIDTH, circle.label.width + EDITOR_PADDING);

	openEditor({
		box: {
			x: circle.labelX - width / HALF,
			y: circle.labelY,
			width,
			height: Math.max(EDITOR_MIN_HEIGHT, circle.label.height),
		},
		value: circle.set.label,
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateSetLabel(id, value.trim());
		},
	});
}

/**
 * 打开区域文字的原地编辑
 */
function editRegion(key: string): void {
	const current = layoutRef.value;
	const region = current ? current.regions.find((item) => item.key === key) : null;

	if (!region) {
		return;
	}

	const blockWidth = region.block ? region.block.width : 0;
	const blockHeight = region.block ? region.block.height : 0;
	const width = Math.max(EDITOR_MIN_WIDTH, blockWidth + EDITOR_PADDING);
	const boxHeight = Math.max(EDITOR_MIN_HEIGHT, blockHeight);

	openEditor({
		box: {
			x: region.point.x - width / HALF,
			y: region.point.y - boxHeight / HALF,
			width,
			height: boxHeight,
		},
		value: region.text,
		fontSize: currentLook.value === "sketch" ? REGION_OPTIONS.sketchSize : REGION_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateRegionText(region.setIds, value.trim());
		},
	});
}

/**
 * 修改集合名，内容未变化时不提交
 */
function updateSetLabel(id: string, label: string): void {
	const sets: VennSet[] = [];
	let isChanged = false;

	for (const set of data.value.sets || []) {
		if (set.id === id && set.label !== label) {
			isChanged = true;
			sets.push({
				...set,
				label,
			});
			continue;
		}

		sets.push(set);
	}

	if (isChanged) {
		commit({
			...data.value,
			sets,
		});
	}
}

/**
 * 修改区域文字：区域不存在时新增，清空时删除该区域
 */
function updateRegionText(setIds: string[], text: string): void {
	const sets = normalizeData(data.value).sets;
	const key = setIds.join("&");
	const regions: VennRegion[] = [];
	let isFound = false;
	let isChanged = false;

	for (const region of data.value.regions || []) {
		const regionKey = buildRegionKey(sets, region && Array.isArray(region.sets) ? region.sets : []);

		if (regionKey !== key || isFound) {
			regions.push(region);
			continue;
		}

		isFound = true;
		isChanged = region.text !== text;

		if (text) {
			regions.push({
				...region,
				text,
			});
		}
	}

	if (!isFound && text) {
		isChanged = true;
		regions.push({
			sets: setIds,
			text,
		});
	}

	if (isChanged) {
		commit({
			...data.value,
			regions,
		});
	}
}

/**
 * 组装替换集合后的数据，同时删除引用已移除集合的区域
 */
function buildDataWithSets(current: VennData, sets: VennSet[]): VennData {
	const regions: VennRegion[] = [];

	for (const region of current.regions || []) {
		if (buildRegionKey(sets, region && Array.isArray(region.sets) ? region.sets : [])) {
			regions.push(region);
		}
	}

	return {
		...current,
		sets,
		regions,
	};
}

/**
 * 切换集合数量：增加时补足集合并编辑新集合名，减少时删除多出的集合及相关区域
 */
function changeSetCount(count: number): void {
	const sets = [...normalized.value.sets];

	if (sets.length === count) {
		return;
	}

	if (sets.length > count) {
		commit(buildDataWithSets(data.value, sets.slice(0, count)));

		return;
	}

	let lastId = "";

	while (sets.length < count) {
		lastId = createUid("set");
		sets.push({
			id: lastId,
			label: `集合 ${SET_LETTERS[sets.length]}`,
		});
	}

	commit(buildDataWithSets(data.value, sets));
	void nextTick(() => {
		editSetLabel(lastId);
	});
}

watch(layout, (value) => {
	layoutRef.value = value;
}, {
	immediate: true,
});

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
		 * 拦截画布按下：不平移画布，按位置选择集合
		 */
		const handlePointerDown = (event: PointerEvent): void => {
			const target = event.target as Element | null;

			if (!target || event.button !== 0) {
				return;
			}

			event.stopPropagation();
			event.preventDefault();
			root.focus({
				preventScroll: true,
			});

			if (!props.editable || !layoutRef.value) {
				return;
			}

			const labelElement = target.closest("[data-set-id]");
			const setId = labelElement ? labelElement.getAttribute("data-set-id") : getSetIdAt(toWorld(event.clientX, event.clientY), layoutRef.value);

			if (event.shiftKey) {
				if (setId) {
					setSelection(toggleId(selection.value, setId));
				}

				return;
			}

			setSelection(setId ? [setId] : []);
		};

		/**
		 * 按指针位置更新悬停区域
		 */
		const handlePointerMove = (event: PointerEvent): void => {
			const current = layoutRef.value;

			hoverKey.value = current ? getRegionKeyAt(toWorld(event.clientX, event.clientY), current) : null;
		};

		/**
		 * 指针离开画布时取消悬停
		 */
		const handlePointerLeave = (): void => {
			hoverKey.value = null;
		};

		/**
		 * 双击区域编辑区域文字，集合名的双击由画布控制器处理
		 */
		const handleDoubleClick = (event: MouseEvent): void => {
			const target = event.target as Element | null;
			const current = layoutRef.value;

			if (!target || !current || !props.editable || target.closest("[data-text-id]")) {
				return;
			}

			const key = getRegionKeyAt(toWorld(event.clientX, event.clientY), current);

			if (key) {
				event.preventDefault();
				editRegion(key);
			}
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

defineExpose(useDiagramExport(rootRef, "韦恩图"));
</script>
