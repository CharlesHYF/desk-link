<!--
用标准流程图形状和带箭头的连线展示业务逻辑，支持商务与手绘两种外观、样式面板与画布内编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-flowchart', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="流程图"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-diagram__edges"
				>
					<FlowchartEdge
						v-for="edge in normalized.edges"
						:key="edge.id"
						:edge="edge"
						:drawing="routed.drawings[edge.id]"
						:label="labels[edge.id] || null"
						:label-point="routed.labelPoints[edge.id] || routed.drawings[edge.id].labelPoint"
						:line-height="LABEL_OPTIONS.lineHeight"
						:order="(layout.ranks[edge.from] || 0) + 1"
						:is-selected="selection.includes(edge.id)"
					/>
				</g>

				<g
					class="ch-diagram__nodes"
				>
					<FlowchartNode
						v-for="node in normalized.nodes"
						:key="node.id"
						:node="node"
						:box="layout.boxes[node.id]"
						:block="measures[node.id]"
						:line-height="getTextOptions(node.style).lineHeight"
						:rank="layout.ranks[node.id] || 0"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(node.id)"
						:is-editable="editable"
					/>
				</g>
			</g>
		</svg>

		<div
			v-if="!normalized.nodes.length"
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
			aria-label="新增节点"
		>
			<button
				v-for="item in SHAPE_ITEMS"
				:key="item.shape"
				type="button"
				class="ch-diagram__tool"
				:data-connection-value="item.shape"
				data-connection-property="shape"
				:title="`新增${item.label}节点`"
				:aria-label="`新增${item.label}节点`"
				@click="addNode(item.shape)"
				v-html="item.icon"
			>
			</button>
		</div>

		<div
			class="ch-diagram__zoom"
			data-diagram-ui
			role="toolbar"
			aria-label="缩放"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="out"
				title="缩小"
				aria-label="缩小"
				v-html="DIAGRAM_ICONS.zoomOut"
			>
			</button>

			<span
				class="ch-diagram__zoom-label"
				title="当前缩放"
				data-zoom-label
			>
			</span>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="in"
				title="放大"
				aria-label="放大"
				v-html="DIAGRAM_ICONS.zoomIn"
			>
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="fit"
				title="适应画布"
				aria-label="适应画布"
				v-html="DIAGRAM_ICONS.fit"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import FlowchartEdge from "@/components/ChFlowchart/FlowchartEdge.vue";
import FlowchartNode from "@/components/ChFlowchart/FlowchartNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { applyEdgeChangeToItems, applyEdgeDrawing, applyStyleChangeToItems, buildTextBlock, cloneSelection, createDiagramId, DIAGRAM_ICONS, drawEdge, filterUniqueById, findEdgeElement, getFontSizePx, getShapeContentBox, getShapeSize, getStrokeWidthPx, hashSeed, layoutLayered, normalizeEdgeStyle, normalizeNodeStyle, placeEdgeLabels, planEdgePorts, snapToGrid } from "@/utils/diagram";

import type { DiagramClipboard } from "@/composables/useDiagram";
import type { DiagramEdgeChange, DiagramBox, DiagramDirection, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLabelInput, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramPortPlan, DiagramShapeKind, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, FlowchartData, FlowchartEdge as FlowchartEdgeItem, FlowchartNode as FlowchartNodeItem, FlowchartShape } from "@/types";

interface FlowchartProps {
	data?: FlowchartData;
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface FlowchartShapeItem {
	shape: FlowchartShape;
	label: string;
	icon: string;
}

interface FlowNode extends FlowchartNodeItem {
	style: DiagramNodeStyle;
}

interface FlowEdge extends FlowchartEdgeItem {
	style: DiagramEdgeStyle;
}

interface EdgeContext {
	boxes: Record<string, DiagramBox>;
	obstacles: DiagramBox[];
	kinds: Record<string, DiagramShapeKind>;
	ports: Record<string, DiagramPortPlan>;
	waypoints: Record<string, DiagramPoint[]>;
	look: DiagramLook;
	seed: number;
	direction: DiagramDirection;
}

const EMPTY_DATA: FlowchartData = {
	nodes: [],
	edges: [],
};

const SHAPE_KINDS: Record<FlowchartShape, DiagramShapeKind> = {
	start: "pill",
	end: "pill",
	process: "round-rect",
	decision: "diamond",
	io: "parallelogram",
	subprocess: "framed-rect",
	database: "cylinder",
	document: "wave-rect",
};

const ICON_ATTRIBUTES = "viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

const SHAPE_ITEMS: FlowchartShapeItem[] = [
	{
		shape: "start",
		label: "开始",
		icon: `<svg ${ICON_ATTRIBUTES}><rect x="2" y="6" width="16" height="8" rx="4"/></svg>`,
	},

	{
		shape: "process",
		label: "处理",
		icon: `<svg ${ICON_ATTRIBUTES}><rect x="2.5" y="5" width="15" height="10" rx="1.5"/></svg>`,
	},

	{
		shape: "decision",
		label: "判断",
		icon: `<svg ${ICON_ATTRIBUTES}><path d="M10 3l7.5 7-7.5 7-7.5-7z"/></svg>`,
	},

	{
		shape: "io",
		label: "输入输出",
		icon: `<svg ${ICON_ATTRIBUTES}><path d="M5.5 5h12l-3 10h-12z"/></svg>`,
	},

	{
		shape: "subprocess",
		label: "子流程",
		icon: `<svg ${ICON_ATTRIBUTES}><rect x="2.5" y="5" width="15" height="10"/><path d="M5 5v10M15 5v10"/></svg>`,
	},

	{
		shape: "database",
		label: "数据存储",
		icon: `<svg ${ICON_ATTRIBUTES}><ellipse cx="10" cy="5.5" rx="6" ry="2.2"/><path d="M4 5.5v9c0 1.2 2.7 2.2 6 2.2s6-1 6-2.2v-9"/></svg>`,
	},

	{
		shape: "document",
		label: "文档",
		icon: `<svg ${ICON_ATTRIBUTES}><path d="M3 4h14v10.5c-2.3-1.6-4.7 1.6-7 0s-4.7 1.6-7 0z"/></svg>`,
	},

	{
		shape: "end",
		label: "结束",
		icon: `<svg ${ICON_ATTRIBUTES}><rect x="2" y="6" width="16" height="8" rx="4"/><rect x="5" y="8.5" width="10" height="3" rx="1.5" fill="currentColor" stroke="none"/></svg>`,
	},
];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize", "textAlign", "shape"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow", "routing", "reverse"],
	shapes: [],
};

const MAX_TEXT_WIDTH = 160;

const LINE_HEIGHT_RATIO = 1.45;

const LABEL_OPTIONS = {
	maxWidth: 120,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const MIN_WIDTH = 96;

const MIN_HEIGHT = 40;

const PADDING_X = 16;

const PADDING_Y = 10;

const DIAMOND_PADDING = 6;

const PILL_EXTRA = 16;

const SIZE_STEP = 8;

const RANK_GAP_TB = 48;

const RANK_GAP_LR = 72;

const LABEL_RANK_ROOM = 28;

const NODE_GAP = 40;

const LABEL_PADDING_X = 6;

const LABEL_PADDING_Y = 3;

const DEFAULT_HEIGHT = 420;

const DEFAULT_SEED = 1;

const EDGE_EDITOR_WIDTH = 120;

const EDGE_EDITOR_HEIGHT = 28;

const HALF = 2;

for (const item of SHAPE_ITEMS) {
	STYLE_SCHEMA.shapes?.push({
		value: item.shape,
		label: item.label,
		icon: item.icon,
	});
}

/**
 * 读取合法的形状，不合法时按处理节点绘制
 * @param shape 形状
 */
function normalizeShape(shape: string): FlowchartShape {
	return shape in SHAPE_KINDS ? shape as FlowchartShape : "process";
}

/**
 * 读取连线样式：兼容旧字段 dashed 与 arrow，新样式字段优先
 * @param edge 连线
 */
function readEdgeStyle(edge: FlowchartEdgeItem): DiagramEdgeStyle {
	const style = normalizeEdgeStyle(edge.style);

	if (!style.strokeStyle && edge.dashed) {
		style.strokeStyle = "dashed";
	}

	if (edge.arrow === "both") {
		style.startArrow = style.startArrow || "arrow";
		style.endArrow = style.endArrow || "arrow";
	} else if (edge.arrow === "none") {
		style.startArrow = style.startArrow || "none";
		style.endArrow = style.endArrow || "none";
	}

	return style;
}

/**
 * 按步长向上取整，节点尺寸与 8px 网格对齐
 * @param value 数值
 */
function ceilToStep(value: number): number {
	return Math.ceil(value / SIZE_STEP) * SIZE_STEP;
}

/**
 * 读取形状的中文名称
 * @param shape 形状
 */
function getShapeLabel(shape: FlowchartShape): string {
	for (const item of SHAPE_ITEMS) {
		if (item.shape === shape) {
			return item.label;
		}
	}

	return shape;
}

/**
 * 按节点字号组装文字测量参数
 * @param style 节点样式
 */
function getTextOptions(style: DiagramNodeStyle): { maxWidth: number; formalSize: number; sketchSize: number; lineHeight: number } {
	const formalSize = getFontSizePx(style.fontSize, "formal");
	const sketchSize = getFontSizePx(style.fontSize, "sketch");

	return {
		maxWidth: MAX_TEXT_WIDTH,
		formalSize,
		sketchSize,
		lineHeight: Math.round(sketchSize * LINE_HEIGHT_RATIO),
	};
}

/**
 * 按文字计算节点尺寸：最小宽 96，文字超过 160 换行，菱形按文字外接尺寸放大
 * @param shape 形状
 * @param block 文字块
 */
function measureNode(shape: FlowchartShape, block: DiagramTextBlock): { width: number; height: number } {
	const kind = SHAPE_KINDS[shape];
	let contentWidth = block.width + PADDING_X * HALF;
	let contentHeight = Math.max(MIN_HEIGHT, block.height + PADDING_Y * HALF);

	if (kind === "diamond") {
		contentWidth = block.width + DIAMOND_PADDING * HALF;
		contentHeight = block.height + DIAMOND_PADDING;
	}

	if (kind === "pill") {
		contentWidth += PILL_EXTRA;
	}

	const size = getShapeSize(kind, contentWidth, contentHeight);

	return {
		width: Math.max(MIN_WIDTH, ceilToStep(size.width)),
		height: Math.max(MIN_HEIGHT, ceilToStep(size.height)),
	};
}

/**
 * 规范化数据：过滤重复 id 与引用不存在节点的连线，校验样式并把旧字段并入样式
 * @param data 流程图数据
 */
function normalizeData(data: FlowchartData): { nodes: FlowNode[]; edges: FlowEdge[] } {
	const nodes: FlowNode[] = [];
	const nodeIds = new Set<string>();

	for (const node of filterUniqueById(data.nodes || [], "流程图节点")) {
		nodes.push({
			...node,
			shape: normalizeShape(node.shape),
			text: node.text === undefined || node.text === null ? "" : String(node.text),
			style: normalizeNodeStyle(node.style),
		});
		nodeIds.add(node.id);
	}

	const edges: FlowEdge[] = [];

	for (const edge of filterUniqueById(data.edges || [], "流程图连线")) {
		if (nodeIds.has(edge.from) && nodeIds.has(edge.to)) {
			edges.push({
				...edge,
				style: readEdgeStyle(edge),
			});
		}
	}

	return {
		nodes,
		edges,
	};
}

/**
 * 绘制一条连线
 * @param edge 连线
 * @param context 节点矩形、障碍物、端口与外观
 */
function buildEdgeDrawing(edge: FlowEdge, context: EdgeContext): DiagramEdgeDrawing {
	return drawEdge({
		fromBox: context.boxes[edge.from],
		toBox: context.boxes[edge.to],
		fromShape: context.kinds[edge.from],
		toShape: context.kinds[edge.to],
		obstacles: context.obstacles,
		direction: context.direction,
		look: context.look,
		seed: hashSeed(context.seed, edge.id),
		parallelIndex: 0,
		parallelCount: 1,
		isSelfLoop: edge.from === edge.to,
		labelPosition: context.kinds[edge.from] === "diamond" ? "start" : "middle",
		ports: context.ports[edge.id] || null,
		waypoints: context.waypoints[edge.id] || null,
		manualWaypoints: edge.waypoints,
		fromPort: edge.fromPort,
		toPort: edge.toPort,
		controlPoints: edge.controlPoints,
		labelOffset: edge.labelOffset,
		routing: edge.style.routing,
		startArrow: edge.style.startArrow || "none",
		endArrow: edge.style.endArrow || "arrow",
		strokeWidth: getStrokeWidthPx(edge.style.strokeWidth, context.look),
	});
}

/**
 * 读取全部矩形组成的障碍物列表
 * @param boxes 节点矩形
 */
function getObstacles(boxes: Record<string, DiagramBox>): DiagramBox[] {
	const obstacles: DiagramBox[] = [];

	for (const id of Object.keys(boxes)) {
		obstacles.push(boxes[id]);
	}

	return obstacles;
}

/**
 * 计算连线标签底框尺寸
 * @param block 标签文字块
 */
function getLabelSize(block: DiagramTextBlock): { width: number; height: number } {
	return {
		width: block.width + LABEL_PADDING_X * HALF,
		height: block.height + LABEL_PADDING_Y * HALF,
	};
}

/**
 * 为带标签的连线计算标签位置，避开节点、其他标签与其他连线
 * @param edges 连线
 * @param drawings 走线结果
 * @param labels 标签文字
 * @param kinds 形状
 * @param obstacles 节点矩形
 * @param lines 全部连线
 */
function buildLabelPoints(edges: FlowEdge[], drawings: Record<string, DiagramEdgeDrawing>, labels: Record<string, DiagramTextBlock>, kinds: Record<string, DiagramShapeKind>, obstacles: DiagramBox[], lines: Array<{ id: string; points: DiagramPoint[] }>): Record<string, DiagramPoint> {
	const inputs: DiagramLabelInput[] = [];

	for (const edge of edges) {
		const block = labels[edge.id];
		const drawing = drawings[edge.id];

		if (!block || !drawing) {
			continue;
		}

		const size = getLabelSize(block);

		inputs.push({
			id: edge.id,
			points: drawing.points,
			width: size.width,
			height: size.height,
			isNearStart: kinds[edge.from] === "diamond",
		});
	}

	const positions = placeEdgeLabels(inputs, obstacles, lines);

	for (const edge of edges) {
		const drawing = drawings[edge.id];

		if (Number.isFinite(edge.labelOffset) && drawing) {
			positions[edge.id] = drawing.labelPoint;
		}
	}

	return positions;
}

const props = withDefaults(defineProps<FlowchartProps>(), {
	data: undefined,
	direction: "TB",
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: FlowchartData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentDirection = computed<DiagramDirection>(() => (props.direction === "LR" ? "LR" : "TB"));

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<FlowchartData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: FlowchartData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getEdgeDrawing: (id: string): DiagramEdgeDrawing | null => routed.value.drawings[id] || null,
	buildAdjustedData: (current: FlowchartData, id: string, change: DiagramEdgeChange) => ({
		...current,
		edges: applyEdgeChangeToItems(current.edges || [], id, change),
	}),
	getNodeBoxes: () => layout.value.boxes,
	getElementIds: (next: FlowchartData) => {
		const ids: string[] = [];

		for (const node of next.nodes || []) {
			ids.push(node.id);
		}

		for (const edge of next.edges || []) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];

		for (const node of normalized.value.nodes) {
			ids.push(node.id);
		}

		for (const edge of normalized.value.edges) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => getAnchorPoint(id),
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: FlowchartData, positions: Record<string, DiagramPoint>) => {
		const nodes: FlowchartNodeItem[] = [];

		for (const node of current.nodes || []) {
			nodes.push(positions[node.id] ? {
				...node,
				position: positions[node.id],
			} : node);
		}

		return {
			...current,
			nodes,
		};
	},
	buildConnectedData: (current: FlowchartData, fromId: string, toId: string) => ({
		...current,
		edges: [...(current.edges || []), {
			id: createDiagramId("edge"),
			from: fromId,
			to: toId,
		}],
	}),
	buildDeletedData: (current: FlowchartData, ids: string[]) => {
		const nodes: FlowchartNodeItem[] = [];
		const edges: FlowchartEdgeItem[] = [];

		for (const node of current.nodes || []) {
			if (!ids.includes(node.id)) {
				nodes.push(node);
			}
		}

		for (const edge of current.edges || []) {
			if (!ids.includes(edge.id) && !ids.includes(edge.from) && !ids.includes(edge.to)) {
				edges.push(edge);
			}
		}

		return {
			...current,
			nodes,
			edges,
		};
	},
	buildClonedData: (current: FlowchartData, source: DiagramClipboard<FlowchartData>, offset: DiagramPoint) => {
		const cloned = cloneSelection(source.data.nodes || [], source.data.edges || [], source.ids, source.boxes, offset);

		if (!cloned.nodes.length) {
			return null;
		}

		return {
			data: {
				...current,
				nodes: [...(current.nodes || []), ...cloned.nodes],
				edges: [...(current.edges || []), ...cloned.edges],
			},
			ids: cloned.ids,
		};
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: FlowchartData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: FlowchartData, ids: string[], change: DiagramStyleChange) => buildStyledData(current, ids, change),
	onEditText: (id: string) => {
		editText(id);
	},
});

const normalized = computed(() => normalizeData(data.value));

const measures = computed(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value.nodes) {
		result[node.id] = buildTextBlock(node.text, getTextOptions(node.style));
	}

	return result;
});

const labels = computed(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const edge of normalized.value.edges) {
		if (edge.label) {
			result[edge.id] = buildTextBlock(edge.label, LABEL_OPTIONS);
		}
	}

	return result;
});

const layout = computed(() => {
	const layoutNodes: Array<{ id: string; width: number; height: number; position: DiagramPoint | null }> = [];
	let labelRoom = 0;

	for (const node of normalized.value.nodes) {
		const size = measureNode(node.shape, measures.value[node.id]);

		layoutNodes.push({
			id: node.id,
			width: size.width,
			height: size.height,
			position: node.position || null,
		});
	}

	for (const edge of normalized.value.edges) {
		const block = labels.value[edge.id];

		if (block) {
			const size = getLabelSize(block);

			labelRoom = Math.max(labelRoom, (currentDirection.value === "LR" ? size.width : size.height) + LABEL_RANK_ROOM);
		}
	}

	const result = layoutLayered(layoutNodes, normalized.value.edges, {
		direction: currentDirection.value,
		rankGap: Math.max(currentDirection.value === "LR" ? RANK_GAP_LR : RANK_GAP_TB, labelRoom),
		nodeGap: NODE_GAP,
	});
	const boxes: Record<string, DiagramBox> = {};
	const waypoints: Record<string, DiagramPoint[]> = {};

	for (const node of layoutNodes) {
		boxes[node.id] = {
			x: result.positions[node.id].x,
			y: result.positions[node.id].y,
			width: node.width,
			height: node.height,
		};
	}

	for (const [index, edge] of normalized.value.edges.entries()) {
		if (result.waypoints[index]) {
			waypoints[edge.id] = result.waypoints[index];
		}
	}

	return {
		boxes,
		ranks: result.ranks,
		waypoints,
	};
});

const kinds = computed(() => {
	const result: Record<string, DiagramShapeKind> = {};

	for (const node of normalized.value.nodes) {
		result[node.id] = SHAPE_KINDS[node.shape];
	}

	return result;
});

const routed = computed(() => {
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const obstacles = getObstacles(layout.value.boxes);
	const ports = planEdgePorts(normalized.value.edges, layout.value.boxes, kinds.value, currentDirection.value);
	const context: EdgeContext = {
		boxes: layout.value.boxes,
		obstacles,
		kinds: kinds.value,
		ports,
		waypoints: layout.value.waypoints,
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
	};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const edge of normalized.value.edges) {
		drawings[edge.id] = buildEdgeDrawing(edge, context);
		lines.push({
			id: edge.id,
			points: drawings[edge.id].points,
		});
	}

	return {
		drawings,
		ports,
		labelPoints: buildLabelPoints(normalized.value.edges, drawings, labels.value, kinds.value, obstacles, lines),
	};
});

/**
 * 拖动中重新分配端口，只重绘与被拖动节点相连或端口发生变化的连线
 * @param offsets 被拖动节点的位移
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const boxes: Record<string, DiagramBox> = {
		...layout.value.boxes,
	};

	for (const id of Object.keys(offsets)) {
		const box = layout.value.boxes[id];

		if (box) {
			boxes[id] = {
				...box,
				x: box.x + offsets[id].x,
				y: box.y + offsets[id].y,
			};
		}
	}

	const ports = planEdgePorts(normalized.value.edges, boxes, kinds.value, currentDirection.value);
	const waypoints: Record<string, DiagramPoint[]> = {};

	for (const edge of normalized.value.edges) {
		if (layout.value.waypoints[edge.id] && !offsets[edge.from] && !offsets[edge.to]) {
			waypoints[edge.id] = layout.value.waypoints[edge.id];
		}
	}

	const obstacles = getObstacles(boxes);
	const context: EdgeContext = {
		boxes,
		obstacles,
		kinds: kinds.value,
		ports,
		waypoints,
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
	};
	const changed: FlowEdge[] = [];
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const edge of normalized.value.edges) {
		const before = routed.value.ports[edge.id];
		const after = ports[edge.id];
		const isPortChanged = Boolean(before && after) && (before.channelOffset !== after.channelOffset || before.fromOffset !== after.fromOffset || before.toOffset !== after.toOffset || before.fromSide !== after.fromSide || before.toSide !== after.toSide);

		if (!offsets[edge.from] && !offsets[edge.to] && !isPortChanged) {
			continue;
		}

		changed.push(edge);
		drawings[edge.id] = buildEdgeDrawing(edge, context);
		lines.push({
			id: edge.id,
			points: drawings[edge.id].points,
		});
	}

	const labelPoints = buildLabelPoints(changed, drawings, labels.value, kinds.value, obstacles, lines);

	for (const edge of changed) {
		const element = findEdgeElement(root, edge.id);

		if (element) {
			applyEdgeDrawing(element, {
				...drawings[edge.id],
				labelPoint: labelPoints[edge.id] || drawings[edge.id].labelPoint,
			});
		}
	}
}

/**
 * 读取样式面板需要的选中元素样式
 * @param current 当前数据
 * @param ids 选中元素
 */
function getStyleSelection(current: FlowchartData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};
	const normalizedCurrent = normalizeData(current);

	for (const node of normalizedCurrent.nodes) {
		if (ids.includes(node.id)) {
			result.nodes.push({
				style: node.style,
				shape: node.shape,
			});
		}
	}

	for (const edge of normalizedCurrent.edges) {
		if (ids.includes(edge.id)) {
			result.edges.push(edge.style);
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中元素；连线的旧字段并入 style 后移除
 * @param current 当前数据
 * @param ids 选中元素
 * @param change 样式修改
 */
function buildStyledData(current: FlowchartData, ids: string[], change: DiagramStyleChange): FlowchartData | null {
	if (change.target === "node") {
		return {
			...current,
			nodes: applyStyleChangeToItems(current.nodes || [], ids, change),
		};
	}

	const migrated: FlowchartEdgeItem[] = [];

	for (const edge of current.edges || []) {
		if (!ids.includes(edge.id)) {
			migrated.push(edge);
			continue;
		}

		const next: FlowchartEdgeItem = {
			...edge,
			style: readEdgeStyle(edge),
		};

		delete next.dashed;
		delete next.arrow;

		if (!Object.keys(next.style || {}).length) {
			delete next.style;
		}

		migrated.push(next);
	}

	return {
		...current,
		edges: applyStyleChangeToItems(migrated, ids, change),
	};
}

/**
 * 读取视口锚点：节点为上边中点，连线为标签位置
 * @param id 节点或连线 id
 */
function getAnchorPoint(id: string): DiagramPoint | null {
	const box = layout.value.boxes[id];

	if (box) {
		return {
			x: box.x + box.width / HALF,
			y: box.y,
		};
	}

	return routed.value.labelPoints[id] || (routed.value.drawings[id] ? routed.value.drawings[id].labelPoint : null);
}

/**
 * 打开节点文字或连线标签的原地编辑
 * @param id 节点或连线 id
 */
function editText(id: string): void {
	const box = layout.value.boxes[id];
	const node = normalized.value.nodes.find((item) => item.id === id);

	if (box && node) {
		const content = getShapeContentBox(SHAPE_KINDS[node.shape], box.width, box.height);

		openEditor({
			box: {
				x: box.x + content.x,
				y: box.y + content.y,
				width: content.width,
				height: content.height,
			},
			value: node.text,
			fontSize: getFontSizePx(node.style.fontSize, currentLook.value),
			isSketch: currentLook.value === "sketch",
			onCommit: (value: string) => {
				updateNode(id, {
					text: value.trim(),
				});
			},
		});

		return;
	}

	const edge = normalized.value.edges.find((item) => item.id === id);
	const point = getAnchorPoint(id);

	if (!edge || !point) {
		return;
	}

	openEditor({
		box: {
			x: point.x - EDGE_EDITOR_WIDTH / HALF,
			y: point.y - EDGE_EDITOR_HEIGHT / HALF,
			width: EDGE_EDITOR_WIDTH,
			height: EDGE_EDITOR_HEIGHT,
		},
		value: edge.label || "",
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateEdgeLabel(id, value.trim());
		},
	});
}

/**
 * 修改一个节点的文字，内容未变化时不提交
 * @param id 节点 id
 * @param patch 修改的字段
 */
function updateNode(id: string, patch: Partial<FlowchartNodeItem>): void {
	const nodes: FlowchartNodeItem[] = [];
	let isChanged = false;

	for (const node of data.value.nodes || []) {
		if (node.id !== id) {
			nodes.push(node);
			continue;
		}

		const next = {
			...node,
			...patch,
		};

		isChanged = isChanged || next.text !== node.text;
		nodes.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			nodes,
		});
	}
}

/**
 * 修改连线标签，清空时移除该字段
 * @param id 连线 id
 * @param label 标签文字
 */
function updateEdgeLabel(id: string, label: string): void {
	const edges: FlowchartEdgeItem[] = [];
	let isChanged = false;

	for (const edge of data.value.edges || []) {
		if (edge.id !== id) {
			edges.push(edge);
			continue;
		}

		const next: FlowchartEdgeItem = {
			...edge,
			label,
		};

		if (!label) {
			delete next.label;
		}

		isChanged = isChanged || (edge.label || "") !== label;
		edges.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			edges,
		});
	}
}

/**
 * 在可见区域中央新增节点并进入文字编辑
 * @param shape 形状
 */
function addNode(shape: FlowchartShape): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const text = getShapeLabel(shape);
	const size = measureNode(shape, buildTextBlock(text, getTextOptions({})));
	const center = controller.getWorldCenter();
	const id = createDiagramId("node");

	commit({
		...data.value,
		nodes: [...(data.value.nodes || []), {
			id,
			shape,
			text,
			position: {
				x: snapToGrid(center.x - size.width / HALF),
				y: snapToGrid(center.y - size.height / HALF),
			},
		}],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

defineExpose(useDiagramExport(rootRef, "流程图"));
</script>
