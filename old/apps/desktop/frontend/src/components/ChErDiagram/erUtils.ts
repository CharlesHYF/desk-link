/**
 * 实体关系图组件共用的常量、几何与绘制工具函数
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import {
	buildSketchEllipse,
	buildSketchLine,
	createRandom,
	drawEdge,
	filterUniqueById,
	getColorValue,
	getFontSizePx,
	getStrokeWidthPx,
	hashSeed,
	measureTextWidth,
	normalizeEdgeStyle,
	normalizeNodeStyle,
	placeEdgeLabels,
} from "@/utils/diagram";

import type {
	DiagramBox,
	DiagramDirection,
	DiagramEdgeDrawing,
	DiagramEdgeStyle,
	DiagramLabelInput,
	DiagramLook,
	DiagramNodeStyle,
	DiagramPoint,
	DiagramStyleSchema,
	DiagramTextBlock,
	ErDiagramCardinality,
	ErDiagramData,
	ErDiagramEntity,
	ErDiagramField,
	ErDiagramFieldKey,
	ErDiagramRelation,
} from "@/types";

export interface ErEntity extends ErDiagramEntity {
	style: DiagramNodeStyle;
}

export interface ErRelation extends ErDiagramRelation {
	style: DiagramEdgeStyle;
	fromCardinality: ErDiagramCardinality;
	toCardinality: ErDiagramCardinality;
}

export interface ErEntityMeasure {
	title: DiagramTextBlock;
	nameBlocks: Record<string, DiagramTextBlock>;
	typeWidths: Record<string, number>;
	width: number;
	height: number;
}

export interface ErRouteContext {
	parallel?: Record<string, { index: number; count: number }>;
	look: DiagramLook;
	seed: number;
	direction: DiagramDirection;
	entityBoxes: Record<string, DiagramBox>;
	fieldBoxes: Record<string, DiagramBox>;
}

export const CARDINALITY_ORDER: ErDiagramCardinality[] = [
	"one",
	"zero-or-one",
	"many",
	"zero-or-many",
	"one-or-many",
];

export const CARDINALITY_LABELS: Record<ErDiagramCardinality, string> = {
	one: "一",
	"zero-or-one": "零或一",
	many: "多",
	"zero-or-many": "零或多",
	"one-or-many": "一或多",
};

const CARDINALITY_OPTIONS = [
	{
		value: "one",
		label: "一",
	},

	{
		value: "zero-or-one",
		label: "零或一",
	},

	{
		value: "many",
		label: "多",
	},

	{
		value: "zero-or-many",
		label: "零或多",
	},

	{
		value: "one-or-many",
		label: "一或多",
	},
];

export const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "strokeWidth", "strokeStyle", "fontSize", "textAlign"],
	edge: ["fromCardinality", "toCardinality", "identifying", "stroke", "strokeWidth", "strokeStyle", "routing", "reverse"],
	shapes: [],
	options: {
		fromCardinality: CARDINALITY_OPTIONS,
		toCardinality: CARDINALITY_OPTIONS,
		identifying: [
			{
				value: "true",
				label: "实线",
			},

			{
				value: "false",
				label: "虚线",
			},
		],
	},
};

export const MONO_FAMILY = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";

const ICON_ATTRIBUTES =
	'viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true"';

export const TABLE_ICON = `<svg ${ICON_ATTRIBUTES}><rect x="2.5" y="4" width="15" height="12" rx="1.5"/><path d="M2.5 8h15M7 8v8"/></svg>`;

export const HEADER_HEIGHT = 34;

export const FIELD_ROW_HEIGHT = 28;

export const ROW_PAD_X = 12;

export const KEY_BADGE_WIDTH = 26;

export const KEY_BADGE_HEIGHT = 16;

export const KEY_GAP = 6;

export const NAME_TYPE_GAP = 16;

export const MIN_ENTITY_WIDTH = 180;

export const SIZE_STEP = 8;

export const RANK_GAP_LR = 64;

export const NODE_GAP = 48;

export const TITLE_MAX_WIDTH = 200;

export const TITLE_LINE_HEIGHT_RATIO = 1.4;

export const FIELD_FONT_RATIO = 0.82;

export const LABEL_OPTIONS = {
	maxWidth: 120,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

export const LABEL_PADDING_X = 6;

export const LABEL_PADDING_Y = 3;

export const LABEL_RADIUS = 4;

export const SELECTION_PADDING = 5;

export const SELECTION_RADIUS = 8;

export const PORT_RADIUS = 4;

export const ENTITY_RADIUS = 6;

export const CROW_DIST = 11;

export const CROW_SPREAD = 7;

export const BAR_HALF = 6;

export const BAR_FIRST_DIST = 11;

export const BAR_AFTER_CROW_DIST = 20;

export const CIRCLE_DIST = 20;

export const CIRCLE_RADIUS = 4;

export const EDITOR_WIDTH = 140;

export const EDITOR_HEIGHT = 28;

export const DEFAULT_HEIGHT = 460;

export const DEFAULT_SEED = 1;

export const HALF = 2;

const COORDINATE_SCALE = 100;

/**
 * 读取合法的字段键，不合法时返回 undefined
 */
export function normalizeFieldKey(key: string | undefined): ErDiagramFieldKey | undefined {
	return key === "PK" || key === "FK" || key === "UK" ? key : undefined;
}

/**
 * 读取合法的基数，不合法时按一处理
 */
export function normalizeCardinality(value: string | undefined): ErDiagramCardinality {
	for (const item of CARDINALITY_ORDER) {
		if (item === value) {
			return item;
		}
	}

	return "one";
}

/**
 * 按步长向上取整，实体宽度与 8px 网格对齐
 */
export function ceilToStep(value: number): number {
	return Math.ceil(value / SIZE_STEP) * SIZE_STEP;
}

/**
 * 读取标题文字测量参数
 */
export function getTitleOptions(style: DiagramNodeStyle): {
	maxWidth: number;
	formalSize: number;
	sketchSize: number;
	lineHeight: number;
} {
	const formalSize = getFontSizePx(style.fontSize, "formal");
	const sketchSize = getFontSizePx(style.fontSize, "sketch");

	return {
		maxWidth: TITLE_MAX_WIDTH,
		formalSize,
		sketchSize,
		lineHeight: Math.round(sketchSize * TITLE_LINE_HEIGHT_RATIO),
	};
}

/**
 * 读取字段文字在当前外观下的字号
 */
export function getFieldFontSize(style: DiagramNodeStyle, look: DiagramLook): number {
	return Math.round(getFontSizePx(style.fontSize, look) * FIELD_FONT_RATIO * 10) / 10;
}

/**
 * 测量字段类型文字在两种外观下的较大宽度
 */
export function measureTypeWidth(text: string, formalSize: number, sketchSize: number): number {
	const formal = measureTextWidth(text, formalSize, MONO_FAMILY);
	const sketch = measureTextWidth(text, sketchSize, MONO_FAMILY);

	return Math.ceil(Math.max(formal, sketch));
}

/**
 * 读取实体标题栏的填充色
 */
export function buildHeaderFill(style: DiagramNodeStyle, look: DiagramLook): string {
	if (!style.fill) {
		return "";
	}

	if (style.fill === "transparent") {
		return "transparent";
	}

	const presetNames = ["default", "gray", "red", "orange", "yellow", "green", "blue", "violet"];

	if (presetNames.includes(style.fill)) {
		return getColorValue(style.fill, "fill");
	}

	return look !== "sketch"
		? `color-mix(in oklch, ${style.fill} 14%, var(--ch-surface))`
		: style.fill;
}

/**
 * 规范化数据：过滤重复 id，校验字段键、基数与样式，引用不存在实体的关系不渲染
 */
export function normalizeData(data: ErDiagramData): {
	entities: ErEntity[];
	relations: ErRelation[];
} {
	const entities: ErEntity[] = [];
	const entityIds = new Set<string>();
	const fieldIds = new Set<string>();

	for (const entity of filterUniqueById(data.entities || [], "实体关系图实体")) {
		const fields: ErDiagramField[] = [];

		for (const field of filterUniqueById(entity.fields || [], "实体关系图字段")) {
			fields.push({
				id: field.id,
				name: field.name === undefined || field.name === null ? "" : String(field.name),
				type: field.type === undefined || field.type === null ? "" : String(field.type),
				key: normalizeFieldKey(field.key),
				nullable: Boolean(field.nullable),
			});
			fieldIds.add(field.id);
		}

		entities.push({
			id: entity.id,
			name: entity.name === undefined || entity.name === null ? "" : String(entity.name),
			fields,
			position: entity.position || undefined,
			style: normalizeNodeStyle(entity.style),
		});
		entityIds.add(entity.id);
	}

	const relations: ErRelation[] = [];

	for (const relation of filterUniqueById(data.relations || [], "实体关系图关系")) {
		if (!entityIds.has(relation.from) || !entityIds.has(relation.to)) {
			continue;
		}

		const next: ErRelation = {
			...relation,
			fromCardinality: normalizeCardinality(relation.fromCardinality),
			toCardinality: normalizeCardinality(relation.toCardinality),
			style: normalizeEdgeStyle(relation.style),
		};

		if (relation.fromField && !fieldIds.has(relation.fromField)) {
			delete next.fromField;
		}

		if (relation.toField && !fieldIds.has(relation.toField)) {
			delete next.toField;
		}

		relations.push(next);
	}

	return {
		entities,
		relations,
	};
}

/**
 * 保留两位小数输出坐标
 */
function formatNumber(value: number): string {
	return String(Math.round(value * COORDINATE_SCALE) / COORDINATE_SCALE);
}

/**
 * 组装一条直线：手绘为两笔，商务为直线
 */
function buildMarkerLine(
	from: DiagramPoint,
	to: DiagramPoint,
	look: DiagramLook,
	random: () => number,
): string {
	if (look === "sketch") {
		return buildSketchLine(from, to, random);
	}

	return `M${formatNumber(from.x)} ${formatNumber(from.y)}L${formatNumber(to.x)} ${formatNumber(to.y)}`;
}

/**
 * 绘制关系端点的基数标记：鸟足、竖线与圆圈
 */
export function buildCardinalityMarker(
	cardinality: ErDiagramCardinality,
	tip: DiagramPoint,
	toward: DiagramPoint,
	look: DiagramLook,
	seed: number,
): string {
	const angle = Math.atan2(tip.y - toward.y, tip.x - toward.x);
	const unitX = Math.cos(angle);
	const unitY = Math.sin(angle);
	const pointAt = (back: number, side: number): DiagramPoint => ({
		x: tip.x - unitX * back - unitY * side,
		y: tip.y - unitY * back + unitX * side,
	});
	const random = createRandom(seed);
	const hasMany = cardinality.includes("many");
	const hasOne =
		cardinality === "one" || cardinality === "zero-or-one" || cardinality === "one-or-many";
	const hasZero = cardinality === "zero-or-one" || cardinality === "zero-or-many";
	let stroke = "";

	if (hasMany) {
		const fork = pointAt(CROW_DIST, 0);
		const center = pointAt(0, 0);
		const top = pointAt(0, CROW_SPREAD);
		const bottom = pointAt(0, -CROW_SPREAD);

		stroke += buildMarkerLine(fork, center, look, random);
		stroke += buildMarkerLine(fork, top, look, random);
		stroke += buildMarkerLine(fork, bottom, look, random);
	}

	if (hasOne) {
		const distance = hasMany ? BAR_AFTER_CROW_DIST : BAR_FIRST_DIST;
		const top = pointAt(distance, BAR_HALF);
		const bottom = pointAt(distance, -BAR_HALF);

		stroke += buildMarkerLine(top, bottom, look, random);
	}

	if (hasZero) {
		const center = pointAt(CIRCLE_DIST, 0);
		const radius = CIRCLE_RADIUS;
		const radiusText = formatNumber(radius);

		if (look === "sketch") {
			stroke += buildSketchEllipse(center.x, center.y, radius * HALF, radius * HALF, random);
		} else {
			stroke += `M${formatNumber(center.x - radius)} ${formatNumber(center.y)}A${radiusText} ${radiusText} 0 1 0 ${formatNumber(center.x + radius)} ${formatNumber(center.y)}A${radiusText} ${radiusText} 0 1 0 ${formatNumber(center.x - radius)} ${formatNumber(center.y)}`;
		}
	}

	return stroke;
}

/**
 * 读取关系的起点与终点矩形，字段级关系使用字段行矩形
 */
function getRelationBoxes(
	relation: ErRelation,
	context: ErRouteContext,
): { fromBox: DiagramBox; toBox: DiagramBox } {
	return {
		fromBox:
			(relation.fromField ? context.fieldBoxes[relation.fromField] : null) ||
			context.entityBoxes[relation.from],
		toBox:
			(relation.toField ? context.fieldBoxes[relation.toField] : null) ||
			context.entityBoxes[relation.to],
	};
}

/**
 * 读取关系的障碍物列表，排除两端实体
 */
function getRelationObstacles(
	relation: ErRelation,
	entityBoxes: Record<string, DiagramBox>,
): DiagramBox[] {
	const obstacles: DiagramBox[] = [];

	for (const id of Object.keys(entityBoxes)) {
		if (id === relation.from || id === relation.to) {
			continue;
		}

		obstacles.push(entityBoxes[id]);
	}

	return obstacles;
}

/**
 * 读取全部实体矩形
 */
export function getAllEntityBoxes(entityBoxes: Record<string, DiagramBox>): DiagramBox[] {
	const result: DiagramBox[] = [];

	for (const id of Object.keys(entityBoxes)) {
		result.push(entityBoxes[id]);
	}

	return result;
}

/**
 * 绘制一条关系连线：走线、命中区域与两端基数标记
 */
export function buildRelationDrawing(
	relation: ErRelation,
	context: ErRouteContext,
): DiagramEdgeDrawing {
	const boxes = getRelationBoxes(relation, context);
	const drawing = drawEdge({
		fromBox: boxes.fromBox,
		toBox: boxes.toBox,
		fromShape: "rect",
		toShape: "rect",
		obstacles: getRelationObstacles(relation, context.entityBoxes),
		direction: context.direction,
		look: context.look,
		seed: hashSeed(context.seed, relation.id),
		parallelIndex: context.parallel?.[relation.id]?.index || 0,
		parallelCount: context.parallel?.[relation.id]?.count || 1,
		isSelfLoop: relation.from === relation.to,
		labelPosition: "middle",
		manualWaypoints: relation.waypoints,
		fromPort: relation.fromPort,
		toPort: relation.toPort,
		controlPoints: relation.controlPoints,
		labelOffset: relation.labelOffset,
		routing: relation.style.routing,
		startArrow: "none",
		endArrow: "none",
		strokeWidth: getStrokeWidthPx(relation.style.strokeWidth, context.look),
	});
	const decorate = (nextDrawing: DiagramEdgeDrawing): DiagramEdgeDrawing => {
		const seed = hashSeed(context.seed, relation.id);
		let head = "";

		if (nextDrawing.points.length >= HALF) {
			const last = nextDrawing.points.length - 1;

			head += buildCardinalityMarker(
				relation.fromCardinality,
				nextDrawing.points[0],
				nextDrawing.points[1],
				context.look,
				seed + 1,
			);
			head += buildCardinalityMarker(
				relation.toCardinality,
				nextDrawing.points[last],
				nextDrawing.points[last - 1],
				context.look,
				seed + HALF,
			);
		}

		return {
			...nextDrawing,
			head,
			headFill: "",
		};
	};

	return {
		...decorate(drawing),
		decorate,
	};
}

/**
 * 计算关系标签底框尺寸
 */
export function getLabelSize(block: DiagramTextBlock): { width: number; height: number } {
	return {
		width: block.width + LABEL_PADDING_X * HALF,
		height: block.height + LABEL_PADDING_Y * HALF,
	};
}

/**
 * 为带标签的关系计算标签位置，避开实体与其他关系
 */
export function buildLabelPoints(
	relations: ErRelation[],
	drawings: Record<string, DiagramEdgeDrawing>,
	labels: Record<string, DiagramTextBlock>,
	obstacles: DiagramBox[],
	lines: Array<{ id: string; points: DiagramPoint[] }>,
): Record<string, DiagramPoint> {
	const inputs: DiagramLabelInput[] = [];

	for (const relation of relations) {
		const block = labels[relation.id];
		const drawing = drawings[relation.id];

		if (!block || !drawing) {
			continue;
		}

		const size = getLabelSize(block);

		inputs.push({
			id: relation.id,
			points: drawing.points,
			width: size.width,
			height: size.height,
		});
	}

	const positions = placeEdgeLabels(inputs, obstacles, lines);

	for (const relation of relations) {
		const drawing = drawings[relation.id];

		if (Number.isFinite(relation.labelOffset) && drawing) {
			positions[relation.id] = drawing.labelPoint;
		}
	}

	return positions;
}
