<!--
用状态节点与带事件、条件、动作的转移展示对象状态机，支持商务与手绘两种外观、样式面板与画布内编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-state-diagram', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="状态图"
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
					<StateDiagramEdge
						v-for="edge in normalized.transitions"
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
					<StateDiagramNode
						v-for="node in normalized.states"
						:key="node.id"
						:node="node"
						:box="layout.boxes[node.id]"
						:name-block="nameBlocks[node.id]"
						:action-blocks="actionBlocks[node.id] || []"
						:name-line-height="getTextOptions(node.style).lineHeight"
						:rank="layout.ranks[node.id] || 0"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(node.id)"
						:is-editable="editable"
						:is-active="active !== undefined && active === node.id"
					/>
				</g>
			</g>
		</svg>

		<div
			v-if="!normalized.states.length"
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
			aria-label="新增状态"
		>
			<button
				v-for="item in STATE_ITEMS"
				:key="item.kind"
				type="button"
				class="ch-diagram__tool"
				:data-connection-value="item.kind"
				data-connection-property="kind"
				:title="`新增${item.label}`"
				:aria-label="`新增${item.label}`"
				@click="addNode(item.kind)"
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
import StateDiagramEdge from "@/components/ChStateDiagram/StateDiagramEdge.vue";
import StateDiagramNode from "@/components/ChStateDiagram/StateDiagramNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { applyEdgeChangeToItems, applyEdgeDrawing, applyStyleChangeToItems, buildTextBlock, cloneSelection, createDiagramId, DIAGRAM_ICONS, drawEdge, filterUniqueById, findEdgeElement, getFontSizePx, getStrokeWidthPx, hashSeed, layoutLayered, normalizeEdgeStyle, normalizeNodeStyle, placeEdgeLabels, planEdgePorts, snapToGrid } from "@/utils/diagram";

import type { DiagramClipboard } from "@/composables/useDiagram";
import type { DiagramEdgeChange, DiagramBox, DiagramDirection, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLabelInput, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramPortPlan, DiagramShapeKind, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, StateDiagramData, StateDiagramKind, StateDiagramNode as StateDiagramNodeItem, StateDiagramTransition as StateDiagramTransitionItem } from "@/types";

interface StateDiagramProps {
	data?: StateDiagramData;
	active?: string;
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface StateKindItem {
	kind: StateDiagramKind;
	label: string;
	icon: string;
}

interface StateNode extends StateDiagramNodeItem {
	name: string;
	actions: string[];
	style: DiagramNodeStyle;
}

interface StateTransition extends StateDiagramTransitionItem {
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

const EMPTY_DATA: StateDiagramData = {
	states: [],
	transitions: [],
};

const SHAPE_KINDS: Record<StateDiagramKind, DiagramShapeKind> = {
	state: "round-rect",
	initial: "ellipse",
	final: "ellipse",
	choice: "diamond",
};

const ICON_ATTRIBUTES = "viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

const STATE_ITEMS: StateKindItem[] = [
	{
		kind: "state",
		label: "状态",
		icon: `<svg ${ICON_ATTRIBUTES}><rect x="3" y="4" width="14" height="12" rx="2"/></svg>`,
	},

	{
		kind: "initial",
		label: "初始",
		icon: `<svg ${ICON_ATTRIBUTES}><circle cx="10" cy="10" r="4" fill="currentColor" stroke="none"/></svg>`,
	},

	{
		kind: "final",
		label: "终止",
		icon: `<svg ${ICON_ATTRIBUTES}><circle cx="10" cy="10" r="6"/><circle cx="10" cy="10" r="2.5" fill="currentColor" stroke="none"/></svg>`,
	},

	{
		kind: "choice",
		label: "选择",
		icon: `<svg ${ICON_ATTRIBUTES}><path d="M10 3l6.5 7-6.5 7-6.5-7z"/></svg>`,
	},
];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize", "textAlign"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow", "routing", "reverse"],
};

const MAX_TEXT_WIDTH = 160;

const LINE_HEIGHT_RATIO = 1.45;

const LABEL_OPTIONS = {
	maxWidth: 160,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const ACTION_OPTIONS = {
	maxWidth: 150,
	formalSize: 11,
	sketchSize: 14,
	lineHeight: 17,
};

const MIN_WIDTH = 96;

const MIN_HEIGHT = 40;

const PADDING_X = 16;

const PADDING_Y = 10;

const DIVIDER_GAP = 8;

const INITIAL_SIZE = 20;

const FINAL_SIZE = 30;

const CHOICE_SIZE = 36;

const SIZE_STEP = 8;

const RANK_GAP_TB = 56;

const RANK_GAP_LR = 72;

const LABEL_RANK_ROOM = 28;

const NODE_GAP = 40;

const LABEL_PADDING_X = 6;

const LABEL_PADDING_Y = 3;

const EDGE_EDITOR_WIDTH = 140;

const EDGE_EDITOR_HEIGHT = 28;

const HALF = 2;

/**
 * 读取合法的状态类型，不合法时按普通状态绘制
 * @param kind 状态类型
 */
function normalizeKind(kind: string): StateDiagramKind {
	return kind in SHAPE_KINDS ? kind as StateDiagramKind : "state";
}

/**
 * 读取合法的动作列表，非数组时返回空数组
 * @param actions 动作列表
 */
function normalizeActions(actions: unknown): string[] {
	if (!Array.isArray(actions)) {
		return [];
	}

	const result: string[] = [];

	for (const action of actions) {
		result.push(String(action));
	}

	return result;
}

/**
 * 按步长向上取整，节点尺寸与 8px 网格对齐
 * @param value 数值
 */
function ceilToStep(value: number): number {
	return Math.ceil(value / SIZE_STEP) * SIZE_STEP;
}

/**
 * 按节点字号组装状态名文字测量参数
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
 * 按状态名与动作文字计算普通状态节点尺寸
 * @param nameBlock 状态名文字块
 * @param actionBlocks 动作文字块
 */
function measureState(nameBlock: DiagramTextBlock, actionBlocks: DiagramTextBlock[]): { width: number; height: number } {
	let contentWidth = nameBlock.width;
	let actionHeight = 0;

	for (const block of actionBlocks) {
		contentWidth = Math.max(contentWidth, block.width);
		actionHeight += block.height;
	}

	const width = Math.max(MIN_WIDTH, ceilToStep(contentWidth + PADDING_X * HALF));
	const dividerRoom = actionBlocks.length > 0 ? DIVIDER_GAP * HALF : 0;
	const height = Math.max(MIN_HEIGHT, ceilToStep(nameBlock.height + dividerRoom + actionHeight + PADDING_Y * HALF));

	return {
		width,
		height,
	};
}

/**
 * 读取固定形状节点的尺寸
 * @param kind 状态类型
 */
function measureFixedKind(kind: StateDiagramKind): { width: number; height: number } {
	if (kind === "initial") {
		return {
			width: INITIAL_SIZE,
			height: INITIAL_SIZE,
		};
	}

	if (kind === "final") {
		return {
			width: FINAL_SIZE,
			height: FINAL_SIZE,
		};
	}

	return {
		width: CHOICE_SIZE,
		height: CHOICE_SIZE,
	};
}

/**
 * 组装转移标签：事件 [条件] / 动作，三部分都可选
 * @param transition 转移
 */
function getTransitionLabel(transition: StateDiagramTransitionItem): string {
	let label = "";

	if (transition.event) {
		label += transition.event;
	}

	if (transition.guard) {
		label += ` [${transition.guard}]`;
	}

	if (transition.action) {
		label += ` / ${transition.action}`;
	}

	return label;
}

/**
 * 把转移标签解析回事件、条件与动作
 * @param value 标签文字
 */
function parseTransitionLabel(value: string): { event: string; guard: string; action: string } {
	let text = value.trim();
	let event = "";
	let guard = "";
	let action = "";
	const slashIndex = text.indexOf(" / ");

	if (slashIndex >= 0) {
		action = text.slice(slashIndex + 3).trim();
		text = text.slice(0, slashIndex).trim();
	}

	const guardMatch = /\[(.*)\]$/.exec(text);

	if (guardMatch) {
		guard = guardMatch[1].trim();
		text = text.slice(0, guardMatch.index).trim();
	}

	event = text;

	return {
		event,
		guard,
		action,
	};
}

/**
 * 规范化数据：过滤重复 id 与引用不存在状态的转移，校验样式
 * @param data 状态图数据
 */
function normalizeData(data: StateDiagramData): { states: StateNode[]; transitions: StateTransition[] } {
	const states: StateNode[] = [];
	const stateIds = new Set<string>();

	for (const node of filterUniqueById(data.states || [], "状态图状态")) {
		states.push({
			...node,
			kind: normalizeKind(node.kind),
			name: node.name === undefined || node.name === null ? "" : String(node.name),
			actions: normalizeActions(node.actions),
			style: normalizeNodeStyle(node.style),
		});
		stateIds.add(node.id);
	}

	const transitions: StateTransition[] = [];

	for (const edge of filterUniqueById(data.transitions || [], "状态图转移")) {
		if (stateIds.has(edge.from) && stateIds.has(edge.to)) {
			transitions.push({
				...edge,
				style: normalizeEdgeStyle(edge.style),
			});
		}
	}

	return {
		states,
		transitions,
	};
}

/**
 * 绘制一条转移
 * @param edge 转移
 * @param context 节点矩形、障碍物、端口与外观
 */
function buildEdgeDrawing(edge: StateTransition, context: EdgeContext): DiagramEdgeDrawing {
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
 * 计算转移标签底框尺寸
 * @param block 标签文字块
 */
function getLabelSize(block: DiagramTextBlock): { width: number; height: number } {
	return {
		width: block.width + LABEL_PADDING_X * HALF,
		height: block.height + LABEL_PADDING_Y * HALF,
	};
}

/**
 * 为带标签的转移计算标签位置，避开状态、其他标签与其他转移
 * @param edges 转移
 * @param drawings 走线结果
 * @param labels 标签文字
 * @param kinds 形状
 * @param obstacles 节点矩形
 * @param lines 全部转移
 */
function buildLabelPoints(edges: StateTransition[], drawings: Record<string, DiagramEdgeDrawing>, labels: Record<string, DiagramTextBlock>, kinds: Record<string, DiagramShapeKind>, obstacles: DiagramBox[], lines: Array<{ id: string; points: DiagramPoint[] }>): Record<string, DiagramPoint> {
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

const props = withDefaults(defineProps<StateDiagramProps>(), {
	data: undefined,
	active: undefined,
	direction: "LR",
	look: "formal",
	editable: false,
	seed: 1,
	height: 480,
});

const emit = defineEmits<{
	change: [data: StateDiagramData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentDirection = computed<DiagramDirection>(() => (props.direction === "LR" ? "LR" : "TB"));

let pendingEditId: string | null = null;

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<StateDiagramData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: StateDiagramData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getEdgeDrawing: (id: string): DiagramEdgeDrawing | null => routed.value.drawings[id] || null,
	buildAdjustedData: (current: StateDiagramData, id: string, change: DiagramEdgeChange) => ({
		...current,
		transitions: applyEdgeChangeToItems(current.transitions || [], id, change),
	}),
	getNodeBoxes: () => layout.value.boxes,
	getElementIds: (next: StateDiagramData) => {
		const ids: string[] = [];

		for (const node of next.states || []) {
			ids.push(node.id);
		}

		for (const edge of next.transitions || []) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];

		for (const node of normalized.value.states) {
			ids.push(node.id);
		}

		for (const edge of normalized.value.transitions) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => getAnchorPoint(id),
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: StateDiagramData, positions: Record<string, DiagramPoint>) => {
		const states: StateDiagramNodeItem[] = [];

		for (const node of current.states || []) {
			states.push(positions[node.id] ? {
				...node,
				position: positions[node.id],
			} : node);
		}

		return {
			...current,
			states,
		};
	},
	buildConnectedData: (current: StateDiagramData, fromId: string, toId: string) => ({
		...current,
		transitions: [...(current.transitions || []), {
			id: createDiagramId("transition"),
			from: fromId,
			to: toId,
		}],
	}),
	buildDeletedData: (current: StateDiagramData, ids: string[]) => {
		const states: StateDiagramNodeItem[] = [];
		const transitions: StateDiagramTransitionItem[] = [];

		for (const node of current.states || []) {
			if (!ids.includes(node.id)) {
				states.push(node);
			}
		}

		for (const edge of current.transitions || []) {
			if (!ids.includes(edge.id) && !ids.includes(edge.from) && !ids.includes(edge.to)) {
				transitions.push(edge);
			}
		}

		return {
			...current,
			states,
			transitions,
		};
	},
	buildClonedData: (current: StateDiagramData, source: DiagramClipboard<StateDiagramData>, offset: DiagramPoint) => {
		const cloned = cloneSelection(source.data.states || [], source.data.transitions || [], source.ids, source.boxes, offset);

		if (!cloned.nodes.length) {
			return null;
		}

		return {
			data: {
				...current,
				states: [...(current.states || []), ...cloned.nodes],
				transitions: [...(current.transitions || []), ...cloned.edges],
			},
			ids: cloned.ids,
		};
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: StateDiagramData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: StateDiagramData, ids: string[], change: DiagramStyleChange) => buildStyledData(current, ids, change),
	onEditText: (id: string) => {
		editText(id);
	},
});

const normalized = computed(() => normalizeData(data.value));

const nameBlocks = computed(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value.states) {
		result[node.id] = buildTextBlock(node.name, getTextOptions(node.style));
	}

	return result;
});

const actionBlocks = computed(() => {
	const result: Record<string, DiagramTextBlock[]> = {};

	void fontVersion.value;

	for (const node of normalized.value.states) {
		const blocks: DiagramTextBlock[] = [];

		for (const action of node.actions) {
			blocks.push(buildTextBlock(action, ACTION_OPTIONS));
		}

		result[node.id] = blocks;
	}

	return result;
});

const labels = computed(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const edge of normalized.value.transitions) {
		const label = getTransitionLabel(edge);

		if (label) {
			result[edge.id] = buildTextBlock(label, LABEL_OPTIONS);
		}
	}

	return result;
});

const layout = computed(() => {
	const layoutNodes: Array<{ id: string; width: number; height: number; position: DiagramPoint | null }> = [];
	let labelRoom = 0;

	for (const node of normalized.value.states) {
		const size = node.kind === "state" ? measureState(nameBlocks.value[node.id], actionBlocks.value[node.id]) : measureFixedKind(node.kind);

		layoutNodes.push({
			id: node.id,
			width: size.width,
			height: size.height,
			position: node.position || null,
		});
	}

	for (const edge of normalized.value.transitions) {
		const block = labels.value[edge.id];

		if (block) {
			const size = getLabelSize(block);

			labelRoom = Math.max(labelRoom, (currentDirection.value === "LR" ? size.width : size.height) + LABEL_RANK_ROOM);
		}
	}

	const result = layoutLayered(layoutNodes, normalized.value.transitions, {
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

	for (const [index, edge] of normalized.value.transitions.entries()) {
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

	for (const node of normalized.value.states) {
		result[node.id] = SHAPE_KINDS[node.kind];
	}

	return result;
});

const routed = computed(() => {
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const obstacles = getObstacles(layout.value.boxes);
	const ports = planEdgePorts(normalized.value.transitions, layout.value.boxes, kinds.value, currentDirection.value);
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

	for (const edge of normalized.value.transitions) {
		drawings[edge.id] = buildEdgeDrawing(edge, context);
		lines.push({
			id: edge.id,
			points: drawings[edge.id].points,
		});
	}

	return {
		drawings,
		ports,
		labelPoints: buildLabelPoints(normalized.value.transitions, drawings, labels.value, kinds.value, obstacles, lines),
	};
});

/**
 * 拖动中重新分配端口，只重绘与被拖动状态相连或端口发生变化的转移
 * @param offsets 被拖动状态的位移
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

	const ports = planEdgePorts(normalized.value.transitions, boxes, kinds.value, currentDirection.value);
	const waypoints: Record<string, DiagramPoint[]> = {};

	for (const edge of normalized.value.transitions) {
		if (layout.value.waypoints[edge.id] && !offsets[edge.from] && !offsets[edge.to]) {
			waypoints[edge.id] = layout.value.waypoints[edge.id];
		}
	}

	const context: EdgeContext = {
		boxes,
		obstacles: getObstacles(boxes),
		kinds: kinds.value,
		ports,
		waypoints,
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
	};
	const changed: StateTransition[] = [];
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const edge of normalized.value.transitions) {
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

	const labelPoints = buildLabelPoints(changed, drawings, labels.value, kinds.value, getObstacles(boxes), lines);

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
function getStyleSelection(current: StateDiagramData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};
	const normalizedCurrent = normalizeData(current);

	for (const node of normalizedCurrent.states) {
		if (ids.includes(node.id)) {
			result.nodes.push({
				style: node.style,
				shape: node.kind,
			});
		}
	}

	for (const edge of normalizedCurrent.transitions) {
		if (ids.includes(edge.id)) {
			result.edges.push(edge.style);
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中元素
 * @param current 当前数据
 * @param ids 选中元素
 * @param change 样式修改
 */
function buildStyledData(current: StateDiagramData, ids: string[], change: DiagramStyleChange): StateDiagramData | null {
	if (change.target === "node") {
		return {
			...current,
			states: applyStyleChangeToItems(current.states || [], ids, change),
		};
	}

	return {
		...current,
		transitions: applyStyleChangeToItems(current.transitions || [], ids, change),
	};
}

/**
 * 读取视口锚点：状态为上边中点，转移为标签位置
 * @param id 状态或转移 id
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
 * 打开状态名或转移标签的原地编辑
 * @param id 状态或转移 id
 */
function editText(id: string): void {
	const box = layout.value.boxes[id];
	const node = normalized.value.states.find((item) => item.id === id);

	if (box && node && node.kind === "state") {
		const nameBlock = nameBlocks.value[id];

		openEditor({
			box: {
				x: box.x + PADDING_X,
				y: box.y + PADDING_Y,
				width: box.width - PADDING_X * HALF,
				height: nameBlock ? nameBlock.height : getTextOptions(node.style).lineHeight,
			},
			value: node.name,
			fontSize: getFontSizePx(node.style.fontSize, currentLook.value),
			isSketch: currentLook.value === "sketch",
			onCommit: (value: string) => {
				updateStateName(id, value.trim());
			},
		});

		return;
	}

	const edge = normalized.value.transitions.find((item) => item.id === id);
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
		value: getTransitionLabel(edge),
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateTransitionLabel(id, value.trim());
		},
	});
}

/**
 * 修改状态名，清空时移除该字段
 * @param id 状态 id
 * @param name 状态名
 */
function updateStateName(id: string, name: string): void {
	const states: StateDiagramNodeItem[] = [];
	let isChanged = false;

	for (const node of data.value.states || []) {
		if (node.id !== id) {
			states.push(node);
			continue;
		}

		const next: StateDiagramNodeItem = {
			...node,
			name,
		};

		if (!name) {
			delete next.name;
		}

		isChanged = isChanged || (node.name || "") !== name;
		states.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			states,
		});
	}
}

/**
 * 修改转移标签，按事件 [条件] / 动作解析回三个字段
 * @param id 转移 id
 * @param label 标签文字
 */
function updateTransitionLabel(id: string, label: string): void {
	const parsed = parseTransitionLabel(label);
	const transitions: StateDiagramTransitionItem[] = [];
	let isChanged = false;

	for (const edge of data.value.transitions || []) {
		if (edge.id !== id) {
			transitions.push(edge);
			continue;
		}

		const next: StateDiagramTransitionItem = {
			...edge,
		};

		delete next.event;
		delete next.guard;
		delete next.action;

		if (parsed.event) {
			next.event = parsed.event;
		}

		if (parsed.guard) {
			next.guard = parsed.guard;
		}

		if (parsed.action) {
			next.action = parsed.action;
		}

		isChanged = isChanged || getTransitionLabel(edge) !== label;
		transitions.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			transitions,
		});
	}
}

/**
 * 在可见区域中央新增状态并进入状态名编辑
 * @param kind 状态类型
 */
function addNode(kind: StateDiagramKind): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const center = controller.getWorldCenter();
	const id = createDiagramId("state");
	const node: StateDiagramNodeItem = {
		id,
		kind,
		position: {
			x: 0,
			y: 0,
		},
	};
	let size: { width: number; height: number };

	if (kind === "state") {
		node.name = "新状态";
		size = measureState(buildTextBlock("新状态", getTextOptions({})), []);
		pendingEditId = id;
	} else {
		size = measureFixedKind(kind);
	}

	node.position = {
		x: snapToGrid(center.x - size.width / HALF),
		y: snapToGrid(center.y - size.height / HALF),
	};
	commit({
		...data.value,
		states: [...(data.value.states || []), node],
	});
	setSelection([id]);
	void nextTick(() => {
		if (pendingEditId === id) {
			pendingEditId = null;
			editText(id);
		}
	});
}


defineExpose(useDiagramExport(rootRef, "状态图"));
</script>
