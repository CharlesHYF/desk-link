<!--
按泳道分组展示跨角色流程，节点在泳道内自动分层，支持拖动换泳道、泳道重命名与排序
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-swimlane', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="泳道图"
		@keydown="handleLaneKeyDown"
		@pointermove="handleLanePointerMove"
		@pointerup="handleLanePointerUp"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-diagram__lanes"
				>
					<g
						v-for="lane in layout.lanes"
						:key="lane.id"
						class="ch-diagram__lane-group"
					>
						<rect
							:class="laneClassNames(lane)"
							:x="lane.bandBox.x"
							:y="lane.bandBox.y"
							:width="lane.bandBox.width"
							:height="lane.bandBox.height"
						></rect>

						<line
							v-if="lane.index > 0"
							class="ch-diagram__lane-divider"
							:x1="currentDirection === 'LR' ? lane.bandBox.x : lane.crossStart"
							:y1="currentDirection === 'LR' ? lane.crossStart : lane.bandBox.y"
							:x2="currentDirection === 'LR' ? lane.bandBox.x + lane.bandBox.width : lane.crossStart"
							:y2="currentDirection === 'LR' ? lane.crossStart : lane.bandBox.y + lane.bandBox.height"
						></line>

						<g
							class="ch-diagram__lane-title"
							:data-lane-title="lane.id"
							data-diagram-ui
							@pointerdown="handleLanePointerDown(lane.id, $event)"
							@dblclick.prevent="editLaneTitle(lane.id)"
						>
							<rect
								class="ch-diagram__lane-title-bg"
								:x="lane.titleBox.x"
								:y="lane.titleBox.y"
								:width="lane.titleBox.width"
								:height="lane.titleBox.height"
							></rect>

							<text
								class="ch-diagram__lane-title-text"
								text-anchor="middle"
								:transform="currentDirection === 'LR' ? `rotate(-90 ${laneTitleX(lane)} ${laneTitleY(lane)})` : undefined"
								:x="laneTitleX(lane)"
								:y="laneTitleY(lane)"
							>
								{{ lane.title }}
							</text>
						</g>
					</g>
				</g>

				<g
					class="ch-diagram__edges"
				>
					<SwimlaneEdge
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
					<SwimlaneNode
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
			v-if="!layout.lanes.length"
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
			aria-label="新增节点与泳道"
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

			<button
				type="button"
				class="ch-diagram__tool"
				title="新增泳道"
				aria-label="新增泳道"
				@click="addLane()"
				v-html="LANE_ICON"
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
import { computed, nextTick, onMounted, onUpdated, ref, shallowRef, watch, watchEffect } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import SwimlaneEdge from "@/components/ChSwimlane/SwimlaneEdge.vue";
import SwimlaneNode from "@/components/ChSwimlane/SwimlaneNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { applyEdgeChangeToItems, applyEdgeDrawing, applyStyleChangeToItems, buildTextBlock, cloneSelection, createDiagramId, DIAGRAM_ICONS, drawEdge, filterUniqueById, findEdgeElement, fitViewport, getBoundsOfBoxes, getFontSizePx, getShapeContentBox, getShapeSize, getStrokeWidthPx, hashSeed, layoutLayered, normalizeEdgeStyle, normalizeNodeStyle, placeEdgeLabels, planEdgePorts, snapToGrid } from "@/utils/diagram";

import type { DiagramClipboard } from "@/composables/useDiagram";
import type { DiagramEdgeChange, DiagramBox, DiagramController, DiagramDirection, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLabelInput, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramPortPlan, DiagramShapeKind, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, SwimlaneData, SwimlaneEdge as SwimlaneEdgeItem, SwimlaneLane, SwimlaneNode as SwimlaneNodeItem, SwimlaneShape } from "@/types";

interface SwimlaneProps {
	data?: SwimlaneData;
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface SwimlaneShapeItem {
	shape: SwimlaneShape;
	label: string;
	icon: string;
}

interface FlowNode extends SwimlaneNodeItem {
	style: DiagramNodeStyle;
}

interface FlowEdge extends SwimlaneEdgeItem {
	style: DiagramEdgeStyle;
}

interface SwimLaneGeometry {
	id: string;
	title: string;
	index: number;
	crossStart: number;
	crossSize: number;
	crossCenter: number;
	titleBox: DiagramBox;
	bandBox: DiagramBox;
}

interface SwimlaneLayout {
	boxes: Record<string, DiagramBox>;
	ranks: Record<string, number>;
	lanes: SwimLaneGeometry[];
	bounds: DiagramBox | null;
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

interface LaneDrag {
	id: string;
	index: number;
	startClientCross: number;
	crossCenter: number;
	currentCross: number;
	isMoved: boolean;
}

const EMPTY_DATA: SwimlaneData = {
	lanes: [],
	nodes: [],
	edges: [],
};

const SHAPE_KINDS: Record<SwimlaneShape, DiagramShapeKind> = {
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

const SHAPE_ITEMS: SwimlaneShapeItem[] = [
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

const NODE_GAP_CROSS = 24;

const LABEL_PADDING_X = 6;

const LABEL_PADDING_Y = 3;

const DEFAULT_HEIGHT = 440;

const DEFAULT_SEED = 1;

const EDGE_EDITOR_WIDTH = 120;

const EDGE_EDITOR_HEIGHT = 28;

const LANE_TITLE_SIZE_LR = 40;

const LANE_TITLE_SIZE_TB = 36;

const LANE_PADDING = 16;

const LANE_MIN_CROSS = 64;

const LANE_EDITOR_WIDTH = 120;

const LANE_EDITOR_HEIGHT = 28;

const HALF = 2;

const DRAG_THRESHOLD = 3;

const TOOLBAR_GAP = 8;

const LANE_ICON = `<svg ${ICON_ATTRIBUTES}><path d="M3 4h14v3.4H3zM3 9.6h14V13H3zM3 15.4h14v.6H3z"/></svg>`;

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
function normalizeShape(shape: string): SwimlaneShape {
	return shape in SHAPE_KINDS ? shape as SwimlaneShape : "process";
}

/**
 * 读取连线样式：兼容旧字段 dashed 与 arrow，新样式字段优先
 * @param edge 连线
 */
function readEdgeStyle(edge: SwimlaneEdgeItem): DiagramEdgeStyle {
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
function getShapeLabel(shape: SwimlaneShape): string {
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
function measureNode(shape: SwimlaneShape, block: DiagramTextBlock): { width: number; height: number } {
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
 * @param data 泳道图数据
 */
function normalizeData(data: SwimlaneData): { lanes: SwimlaneLane[]; nodes: FlowNode[]; edges: FlowEdge[] } {
	const lanes: SwimlaneLane[] = [];

	for (const lane of filterUniqueById(data.lanes || [], "泳道图泳道")) {
		lanes.push({
			id: lane.id,
			title: lane.title === undefined || lane.title === null ? "" : String(lane.title),
		});
	}

	const nodes: FlowNode[] = [];
	const nodeIds = new Set<string>();

	for (const node of filterUniqueById(data.nodes || [], "泳道图节点")) {
		nodes.push({
			...node,
			shape: normalizeShape(node.shape),
			text: node.text === undefined || node.text === null ? "" : String(node.text),
			style: normalizeNodeStyle(node.style),
		});
		nodeIds.add(node.id);
	}

	const edges: FlowEdge[] = [];

	for (const edge of filterUniqueById(data.edges || [], "泳道图连线")) {
		if (nodeIds.has(edge.from) && nodeIds.has(edge.to)) {
			edges.push({
				...edge,
				style: readEdgeStyle(edge),
			});
		}
	}

	return {
		lanes,
		nodes,
		edges,
	};
}

/**
 * 计算泳道布局：全局分层得到层号，节点按层在泳道内对齐，同层同泳道节点沿交叉轴堆叠
 * @param lanes 泳道
 * @param nodes 节点
 * @param edges 连线
 * @param measures 文字块
 * @param direction 泳道方向
 * @param rankGap 层间距
 */
function layoutSwimlane(lanes: SwimlaneLane[], nodes: FlowNode[], edges: FlowEdge[], measures: Record<string, DiagramTextBlock>, direction: DiagramDirection, rankGap: number): SwimlaneLayout {
	const empty: SwimlaneLayout = {
		boxes: {},
		ranks: {},
		lanes: [],
		bounds: null,
	};

	if (!lanes.length) {
		return empty;
	}

	const isLR = direction === "LR";
	const flowKey = isLR ? "x" : "y";
	const crossKey = isLR ? "y" : "x";
	const titleSize = isLR ? LANE_TITLE_SIZE_LR : LANE_TITLE_SIZE_TB;
	const laneOrder: string[] = [];

	for (const lane of lanes) {
		laneOrder.push(lane.id);
	}

	const sizes = new Map<string, { width: number; height: number }>();

	for (const node of nodes) {
		sizes.set(node.id, measureNode(node.shape, measures[node.id]));
	}

	const layoutNodes: Array<{ id: string; width: number; height: number; position: null }> = [];

	for (const node of nodes) {
		const size = sizes.get(node.id) as { width: number; height: number };

		layoutNodes.push({
			id: node.id,
			width: size.width,
			height: size.height,
			position: null,
		});
	}
	const result = layoutLayered(layoutNodes, edges, {
		direction,
		rankGap,
		nodeGap: NODE_GAP_CROSS,
	});

	const laneRanks = new Map<string, Map<number, FlowNode[]>>();

	for (const id of laneOrder) {
		laneRanks.set(id, new Map());
	}

	for (const node of nodes) {
		const laneId = laneOrder.includes(node.lane) ? node.lane : laneOrder[0];
		const rank = result.ranks[node.id] || 0;
		const byRank = laneRanks.get(laneId) as Map<number, FlowNode[]>;

		if (!byRank.has(rank)) {
			byRank.set(rank, []);
		}

		byRank.get(rank)?.push(node);
	}

	for (const byRank of laneRanks.values()) {
		for (const list of byRank.values()) {
			list.sort((left, right) => result.positions[left.id][crossKey] - result.positions[right.id][crossKey]);
		}
	}

	const laneCrossSizes = new Map<string, number>();

	for (const id of laneOrder) {
		const byRank = laneRanks.get(id) as Map<number, FlowNode[]>;
		let maxRankCross = 0;

		for (const list of byRank.values()) {
			let total = 0;

			for (const node of list) {
				const size = sizes.get(node.id) as { width: number; height: number };

				total += isLR ? size.height : size.width;
			}

			total += NODE_GAP_CROSS * Math.max(0, list.length - 1);
			maxRankCross = Math.max(maxRankCross, total);
		}

		laneCrossSizes.set(id, Math.max(LANE_MIN_CROSS, maxRankCross + LANE_PADDING * HALF));
	}

	const laneCrossStart = new Map<string, number>();
	let crossCursor = 0;

	for (const id of laneOrder) {
		laneCrossStart.set(id, crossCursor);
		crossCursor += laneCrossSizes.get(id) as number;
	}

	const boxes: Record<string, DiagramBox> = {};

	for (const id of laneOrder) {
		const byRank = laneRanks.get(id) as Map<number, FlowNode[]>;
		const bandStart = laneCrossStart.get(id) as number;
		const bandSize = laneCrossSizes.get(id) as number;
		const bandCenter = bandStart + bandSize / HALF;

		for (const list of byRank.values()) {
			let total = 0;

			for (const node of list) {
				const size = sizes.get(node.id) as { width: number; height: number };

				total += isLR ? size.height : size.width;
			}

			total += NODE_GAP_CROSS * Math.max(0, list.length - 1);
			let crossCoord = bandCenter - total / HALF;

			for (const node of list) {
				const size = sizes.get(node.id) as { width: number; height: number };
				let flowCoord = result.positions[node.id][flowKey] + titleSize;
				const fixed = node.position;

				if (fixed && Number.isFinite(fixed[flowKey])) {
					flowCoord = fixed[flowKey];
				}

				boxes[node.id] = isLR ? {
					x: flowCoord,
					y: crossCoord,
					width: size.width,
					height: size.height,
				} : {
					x: crossCoord,
					y: flowCoord,
					width: size.width,
					height: size.height,
				};
				crossCoord += (isLR ? size.height : size.width) + NODE_GAP_CROSS;
			}
		}
	}

	let maxFlowEnd = titleSize;

	for (const node of nodes) {
		const box = boxes[node.id];

		maxFlowEnd = Math.max(maxFlowEnd, isLR ? box.x + box.width : box.y + box.height);
	}

	maxFlowEnd += LANE_PADDING;

	const laneGeometry: SwimLaneGeometry[] = [];

	for (let index = 0; index < laneOrder.length; index++) {
		const id = laneOrder[index];
		const lane = lanes.find((item) => item.id === id);
		const crossStart = laneCrossStart.get(id) as number;
		const crossSize = laneCrossSizes.get(id) as number;

		laneGeometry.push({
			id,
			title: lane ? lane.title : "",
			index,
			crossStart,
			crossSize,
			crossCenter: crossStart + crossSize / HALF,
			titleBox: isLR ? {
				x: 0,
				y: crossStart,
				width: titleSize,
				height: crossSize,
			} : {
				x: crossStart,
				y: 0,
				width: crossSize,
				height: titleSize,
			},
			bandBox: isLR ? {
				x: 0,
				y: crossStart,
				width: maxFlowEnd,
				height: crossSize,
			} : {
				x: crossStart,
				y: 0,
				width: crossSize,
				height: maxFlowEnd,
			},
		});
	}

	const bandBoxes: DiagramBox[] = [];

	for (const lane of laneGeometry) {
		bandBoxes.push(lane.bandBox);
	}

	return {
		boxes,
		ranks: result.ranks,
		lanes: laneGeometry,
		bounds: getBoundsOfBoxes(bandBoxes),
	};
}

/**
 * 读取节点中心所在泳道，越界时归入首条或末条泳道
 * @param cross 交叉轴坐标
 * @param laneGeometry 泳道几何
 */
function findLaneAtCross(cross: number, laneGeometry: SwimLaneGeometry[]): string | null {
	if (!laneGeometry.length) {
		return null;
	}

	for (const lane of laneGeometry) {
		if (cross >= lane.crossStart && cross < lane.crossStart + lane.crossSize) {
			return lane.id;
		}
	}

	return cross < laneGeometry[0].crossStart ? laneGeometry[0].id : laneGeometry[laneGeometry.length - 1].id;
}

/**
 * 按包含泳道的内容适应画布，让出顶部工具条与右下缩放条
 * @param controller 控制器
 * @param root 根元素
 * @param bounds 内容矩形
 */
function fitSwimlane(controller: DiagramController, root: HTMLElement, bounds: DiagramBox): void {
	const toolbar = root.querySelector<HTMLElement>("[data-diagram-toolbar]");
	const topInset = toolbar ? toolbar.offsetTop + toolbar.offsetHeight + TOOLBAR_GAP : 0;
	let fitted = fitViewport(bounds, root.clientWidth, root.clientHeight - topInset);
	const zoomBar = root.querySelector<HTMLElement>(".ch-diagram__zoom");

	if (zoomBar && (bounds.x + bounds.width) * fitted.zoom + fitted.x > zoomBar.offsetLeft) {
		const bottomInset = Math.max(0, root.clientHeight - zoomBar.offsetTop) + TOOLBAR_GAP;

		fitted = fitViewport(bounds, root.clientWidth, root.clientHeight - topInset - bottomInset);
	}

	controller.setViewport({
		x: fitted.x,
		y: fitted.y + topInset,
		zoom: fitted.zoom,
	});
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

const props = withDefaults(defineProps<SwimlaneProps>(), {
	data: undefined,
	direction: "LR",
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: SwimlaneData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentDirection = computed<DiagramDirection>(() => (props.direction === "TB" ? "TB" : "LR"));

const laneSelection = ref<string[]>([]);

const dropIndex = ref<number | null>(null);

const pendingEditRef = ref<string | null>(null);

const pendingLaneEditRef = ref<string | null>(null);

const laneDragRef: { value: LaneDrag | null } = {
	value: null,
};

const shouldFitRef = ref(true);

const geometryRef = shallowRef<{ boxes: Record<string, DiagramBox>; lanes: SwimLaneGeometry[] }>({
	boxes: {},
	lanes: [],
});

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<SwimlaneData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: SwimlaneData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getEdgeDrawing: (id: string): DiagramEdgeDrawing | null => routed.value.drawings[id] || null,
	buildAdjustedData: (current: SwimlaneData, id: string, change: DiagramEdgeChange) => ({
		...current,
		edges: applyEdgeChangeToItems(current.edges || [], id, change),
	}),
	getNodeBoxes: () => geometryRef.value.boxes,
	getElementIds: (next: SwimlaneData) => {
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
	buildMovedData: (current: SwimlaneData, positions: Record<string, DiagramPoint>) => {
		const isLR = currentDirection.value === "LR";
		const crossKey = isLR ? "y" : "x";
		const nodes: SwimlaneNodeItem[] = [];

		for (const node of current.nodes || []) {
			const position = positions[node.id];

			if (!position) {
				nodes.push(node);
				continue;
			}

			const box = geometryRef.value.boxes[node.id];
			const crossSize = box ? (isLR ? box.height : box.width) : 0;
			const crossCenter = position[crossKey] + crossSize / HALF;
			const nextLane = findLaneAtCross(crossCenter, geometryRef.value.lanes);

			nodes.push({
				...node,
				lane: nextLane || node.lane,
				position: isLR ? {
					x: position.x,
					y: 0,
				} : {
					x: 0,
					y: position.y,
				},
			});
		}

		return {
			...current,
			nodes,
		};
	},
	buildConnectedData: (current: SwimlaneData, fromId: string, toId: string) => ({
		...current,
		edges: [...(current.edges || []), {
			id: createDiagramId("edge"),
			from: fromId,
			to: toId,
		}],
	}),
	buildDeletedData: (current: SwimlaneData, ids: string[]) => {
		const nodes: SwimlaneNodeItem[] = [];
		const edges: SwimlaneEdgeItem[] = [];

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
	buildClonedData: (current: SwimlaneData, source: DiagramClipboard<SwimlaneData>, offset: DiagramPoint) => {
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
	getStyleSelection: (current: SwimlaneData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: SwimlaneData, ids: string[], change: DiagramStyleChange) => buildStyledData(current, ids, change),
	onEditText: (id: string) => {
		editText(id);
	},
});

const normalized = computed<{ lanes: SwimlaneLane[]; nodes: FlowNode[]; edges: FlowEdge[] }>(() => normalizeData(data.value));

const measures = computed<Record<string, DiagramTextBlock>>(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value.nodes) {
		result[node.id] = buildTextBlock(node.text, getTextOptions(node.style));
	}

	return result;
});

const labels = computed<Record<string, DiagramTextBlock>>(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const edge of normalized.value.edges) {
		if (edge.label) {
			result[edge.id] = buildTextBlock(edge.label, LABEL_OPTIONS);
		}
	}

	return result;
});

const layout = computed<SwimlaneLayout>(() => {
	let labelRoom = 0;

	for (const edge of normalized.value.edges) {
		const block = labels.value[edge.id];

		if (block) {
			const size = getLabelSize(block);

			labelRoom = Math.max(labelRoom, (currentDirection.value === "LR" ? size.width : size.height) + LABEL_RANK_ROOM);
		}
	}

	const rankGap = Math.max(currentDirection.value === "LR" ? RANK_GAP_LR : RANK_GAP_TB, labelRoom);

	return layoutSwimlane(normalized.value.lanes, normalized.value.nodes, normalized.value.edges, measures.value, currentDirection.value, rankGap);
});

const kinds = computed<Record<string, DiagramShapeKind>>(() => {
	const result: Record<string, DiagramShapeKind> = {};

	for (const node of normalized.value.nodes) {
		result[node.id] = SHAPE_KINDS[node.shape];
	}

	return result;
});

const routed = computed<{ drawings: Record<string, DiagramEdgeDrawing>; ports: Record<string, DiagramPortPlan>; labelPoints: Record<string, DiagramPoint> }>(() => {
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const obstacles = getObstacles(layout.value.boxes);
	const ports = planEdgePorts(normalized.value.edges, layout.value.boxes, kinds.value, currentDirection.value);
	const context: EdgeContext = {
		boxes: layout.value.boxes,
		obstacles,
		kinds: kinds.value,
		ports,
		waypoints: {},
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
 * 把最新布局写入几何引用，供拖动换泳道回调读取
 */
watchEffect(() => {
	geometryRef.value = {
		boxes: layout.value.boxes,
		lanes: layout.value.lanes,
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
function getStyleSelection(current: SwimlaneData, ids: string[]): DiagramStyleSelection {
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
function buildStyledData(current: SwimlaneData, ids: string[], change: DiagramStyleChange): SwimlaneData | null {
	if (change.target === "node") {
		return {
			...current,
			nodes: applyStyleChangeToItems(current.nodes || [], ids, change),
		};
	}

	const migrated: SwimlaneEdgeItem[] = [];

	for (const edge of current.edges || []) {
		if (!ids.includes(edge.id)) {
			migrated.push(edge);
			continue;
		}

		const next: SwimlaneEdgeItem = {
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
function updateNode(id: string, patch: Partial<SwimlaneNodeItem>): void {
	const nodes: SwimlaneNodeItem[] = [];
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
	const edges: SwimlaneEdgeItem[] = [];
	let isChanged = false;

	for (const edge of data.value.edges || []) {
		if (edge.id !== id) {
			edges.push(edge);
			continue;
		}

		const next: SwimlaneEdgeItem = {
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
function addNode(shape: SwimlaneShape): void {
	const controller = getController();

	if (!controller || !layout.value.lanes.length) {
		return;
	}

	const text = getShapeLabel(shape);
	const size = measureNode(shape, buildTextBlock(text, getTextOptions({})));
	const center = controller.getWorldCenter();
	const firstLane = layout.value.lanes[0];
	const id = createDiagramId("node");

	pendingEditRef.value = id;
	commit({
		...data.value,
		nodes: [...(data.value.nodes || []), {
			id,
			shape,
			text,
			lane: firstLane.id,
			position: currentDirection.value === "LR" ? {
				x: snapToGrid(center.x - size.width / HALF),
				y: 0,
			} : {
				x: 0,
				y: snapToGrid(center.y - size.height / HALF),
			},
		}],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

/**
 * 在末尾新增泳道并进入标题编辑
 */
function addLane(): void {
	const id = createDiagramId("lane");

	pendingLaneEditRef.value = id;
	commit({
		...data.value,
		lanes: [...(data.value.lanes || []), {
			id,
			title: "新建泳道",
		}],
	});
	void nextTick(() => {
		editLaneTitle(id);
	});
}

/**
 * 读取泳道几何，供标题交互使用
 * @param id 泳道 id
 */
function getLaneGeometry(id: string): SwimLaneGeometry | undefined {
	for (const lane of layout.value.lanes) {
		if (lane.id === id) {
			return lane;
		}
	}

	return undefined;
}

/**
 * 按指针位置计算泳道重排的目标序号
 * @param drag 拖动状态
 */
function findReorderTarget(drag: LaneDrag): number {
	const others: SwimLaneGeometry[] = [];

	for (const lane of layout.value.lanes) {
		if (lane.id !== drag.id) {
			others.push(lane);
		}
	}

	let target = 0;

	for (const lane of others) {
		if (lane.crossCenter < drag.currentCross) {
			target++;
		}
	}

	return target;
}

/**
 * 调整泳道顺序并提交
 * @param fromIndex 原序号
 * @param toIndex 目标序号
 */
function reorderLane(fromIndex: number, toIndex: number): void {
	if (fromIndex === toIndex) {
		return;
	}

	const lanes = [...(data.value.lanes || [])];
	const moved = lanes.splice(fromIndex, 1)[0];

	lanes.splice(toIndex, 0, moved);
	commit({
		...data.value,
		lanes,
	});
}

/**
 * 选择泳道，并清除节点与连线的选择
 * @param ids 泳道 id
 */
function selectLanes(ids: string[]): void {
	laneSelection.value = ids;

	if (ids.length) {
		setSelection([]);
	}
}

/**
 * 切换单条泳道的选中状态
 * @param id 泳道 id
 */
function toggleLaneSelection(id: string): void {
	const next: string[] = [];

	for (const item of laneSelection.value) {
		if (item !== id) {
			next.push(item);
		}
	}

	selectLanes(laneSelection.value.includes(id) ? next : [id]);
}

/**
 * 删除泳道及其中的节点，连带删除与这些节点相连的连线
 * @param ids 泳道 id
 */
function deleteLanes(ids: string[]): void {
	const laneIds = new Set(ids);
	const lanes: SwimlaneLane[] = [];
	const nodes: SwimlaneNodeItem[] = [];
	const removedNodeIds = new Set<string>();

	for (const lane of data.value.lanes || []) {
		if (!laneIds.has(lane.id)) {
			lanes.push(lane);
		}
	}

	for (const node of data.value.nodes || []) {
		if (laneIds.has(node.lane)) {
			removedNodeIds.add(node.id);
		} else {
			nodes.push(node);
		}
	}

	const edges: SwimlaneEdgeItem[] = [];

	for (const edge of data.value.edges || []) {
		if (!removedNodeIds.has(edge.from) && !removedNodeIds.has(edge.to)) {
			edges.push(edge);
		}
	}

	commit({
		lanes,
		nodes,
		edges,
	});
	laneSelection.value = [];
}

/**
 * 双击泳道标题进入原地编辑
 * @param id 泳道 id
 */
function editLaneTitle(id: string): void {
	const lane = getLaneGeometry(id);

	if (!lane) {
		return;
	}

	openEditor({
		box: {
			x: lane.titleBox.x + lane.titleBox.width / HALF - LANE_EDITOR_WIDTH / HALF,
			y: lane.titleBox.y + lane.titleBox.height / HALF - LANE_EDITOR_HEIGHT / HALF,
			width: LANE_EDITOR_WIDTH,
			height: LANE_EDITOR_HEIGHT,
		},
		value: lane.title,
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateLaneTitle(id, value.trim());
		},
	});
}

/**
 * 修改泳道标题，内容未变化时不提交
 * @param id 泳道 id
 * @param title 标题文字
 */
function updateLaneTitle(id: string, title: string): void {
	const lanes: SwimlaneLane[] = [];
	let isChanged = false;

	for (const lane of data.value.lanes || []) {
		if (lane.id === id) {
			lanes.push({
				...lane,
				title,
			});
			isChanged = isChanged || lane.title !== title;
		} else {
			lanes.push(lane);
		}
	}

	if (isChanged) {
		commit({
			...data.value,
			lanes,
		});
	}
}

/**
 * 处理泳道标题按下，开始一次可能的重排拖动
 * @param id 泳道 id
 * @param event 指针事件
 */
function handleLanePointerDown(id: string, event: PointerEvent): void {
	if (!props.editable) {
		return;
	}

	const lane = getLaneGeometry(id);

	if (!lane) {
		return;
	}

	event.preventDefault();
	const clientCross = currentDirection.value === "LR" ? event.clientY : event.clientX;

	laneDragRef.value = {
		id,
		index: lane.index,
		startClientCross: clientCross,
		crossCenter: lane.crossCenter,
		currentCross: lane.crossCenter,
		isMoved: false,
	};
}

/**
 * 处理泳道标题拖动，按指针跨越的泳道中心计算目标位置
 * @param event 指针事件
 */
function handleLanePointerMove(event: PointerEvent): void {
	const drag = laneDragRef.value;

	if (!drag) {
		return;
	}

	const clientCross = currentDirection.value === "LR" ? event.clientY : event.clientX;
	const delta = clientCross - drag.startClientCross;

	if (!drag.isMoved && Math.abs(delta) < DRAG_THRESHOLD) {
		return;
	}

	drag.isMoved = true;
	const zoom = getController()?.getViewport().zoom ?? 1;

	drag.currentCross = drag.crossCenter + delta / zoom;
	dropIndex.value = findReorderTarget(drag);
}

/**
 * 处理泳道标题松开：拖动时重排泳道，未移动时切换选中
 */
function handleLanePointerUp(): void {
	const drag = laneDragRef.value;

	laneDragRef.value = null;
	dropIndex.value = null;

	if (!drag) {
		return;
	}

	if (drag.isMoved) {
		const target = findReorderTarget(drag);

		if (target !== drag.index) {
			reorderLane(drag.index, target);
		}
	} else {
		toggleLaneSelection(drag.id);
	}
}

/**
 * 处理泳道选中的删除与取消快捷键
 * @param event 键盘事件
 */
function handleLaneKeyDown(event: KeyboardEvent): void {
	if (!props.editable) {
		return;
	}

	const target = event.target as Element | null;

	if (target && target.closest("input, textarea, select, [contenteditable=\"true\"]")) {
		return;
	}

	if ((event.key === "Delete" || event.key === "Backspace") && laneSelection.value.length) {
		event.preventDefault();
		deleteLanes(laneSelection.value);

		return;
	}

	if (event.key === "Escape" && laneSelection.value.length) {
		event.preventDefault();
		laneSelection.value = [];
	}
}

/**
 * 选中节点或连线时清除泳道选中
 * @param ids 选中元素
 */
watch(selection, (ids) => {
	if (ids.length) {
		laneSelection.value = [];
	}
});

/**
 * 外部整体替换数据时重新适应画布
 * @param value 新数据
 */
watch(() => props.data, (value) => {
	if (value === undefined || value === data.value) {
		return;
	}

	shouldFitRef.value = true;
});

/**
 * 同步画布视口：首次渲染与外部整体替换数据后按包含泳道的内容适应画布
 */
function syncViewportForSwimlane(): void {
	const controller = getController();
	const root = rootRef.value;

	if (!controller || !root) {
		return;
	}

	if (shouldFitRef.value && layout.value.bounds) {
		shouldFitRef.value = false;
		fitSwimlane(controller, root, layout.value.bounds);
	} else {
		controller.applyViewport();
	}
}

onMounted(() => {
	syncViewportForSwimlane();
});

onUpdated(() => {
	syncViewportForSwimlane();
});

/**
 * 读取泳道标题文字的中心横坐标
 * @param lane 泳道几何
 */
function laneTitleX(lane: SwimLaneGeometry): number {
	return lane.titleBox.x + lane.titleBox.width / HALF;
}

/**
 * 读取泳道标题文字的中心纵坐标
 * @param lane 泳道几何
 */
function laneTitleY(lane: SwimLaneGeometry): number {
	return lane.titleBox.y + lane.titleBox.height / HALF;
}

/**
 * 组装泳道背景的样式类名
 * @param lane 泳道几何
 */
function laneClassNames(lane: SwimLaneGeometry): string[] {
	const names = ["ch-diagram__lane"];

	if (lane.index % HALF === 1) {
		names.push("is-alt");
	}

	if (laneSelection.value.includes(lane.id)) {
		names.push("is-selected");
	}

	if (dropIndex.value === lane.index) {
		names.push("is-drop-target");
	}

	return names;
}

defineExpose(useDiagramExport(rootRef, "泳道图"));
</script>
