<!--
用宽度与流量成正比的带状连线展示数量从来源到去向的分配，支持商务与手绘两种外观及画布内编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-sankey', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="桑基图"
	>
		<svg
			ref="svgRef"
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-sankey__links"
				>
					<g
						v-for="link in layout.links"
						:key="link.id"
						:class="linkClass(link)"
						:data-edge-id="link.id"
						:data-text-id="link.id"
						:style="linkStyle(link)"
					>
						<path
							class="ch-sankey__link-hit"
							data-part="hit"
							:d="drawings[link.id].hit"
						></path>

						<path
							class="ch-sankey__link-fill"
							data-part="fill"
							:d="drawings[link.id].fill"
						></path>

						<path
							v-if="drawings[link.id].hachure"
							class="ch-sankey__link-hachure"
							data-part="hachure"
							:d="drawings[link.id].hachure"
						></path>

						<path
							class="ch-sankey__link-stroke"
							data-part="stroke"
							:d="drawings[link.id].stroke"
						></path>
					</g>
				</g>

				<g
					class="ch-sankey__nodes"
				>
					<g
						v-for="node in layout.nodes"
						:key="node.id"
						:class="nodeClass(node)"
						:data-node-id="node.id"
						:data-text-id="node.id"
						:transform="`translate(${node.x} ${node.y})`"
						:style="nodeStyle(node)"
					>
						<g
							class="ch-diagram__node-body"
						>
							<rect
								v-if="selection.includes(node.id)"
								class="ch-diagram__selection"
								:x="-SELECTION_GAP"
								:y="-SELECTION_GAP"
								:width="node.width + SELECTION_GAP * HALF"
								:height="node.height + SELECTION_GAP * HALF"
							></rect>

							<path
								class="ch-diagram__shape-fill"
								:d="nodeDrawings[node.id].fill"
							></path>

							<path
								v-if="nodeDrawings[node.id].hachure"
								class="ch-diagram__shape-hachure"
								:d="nodeDrawings[node.id].hachure"
							></path>

							<path
								class="ch-diagram__shape-stroke"
								:d="nodeDrawings[node.id].stroke"
							></path>

							<g
								v-if="editable"
								class="ch-diagram__ports"
							>
								<circle
									class="ch-diagram__port"
									data-port="right"
									:cx="node.width"
									:cy="node.height / HALF"
									:r="PORT_RADIUS"
								></circle>
							</g>

							<g
								class="ch-sankey__label"
								:transform="`translate(${node.labelX} ${node.labelY})`"
							>
								<rect
									class="ch-sankey__label-bg"
									:x="node.anchor === 'start' ? -LABEL_BG_PAD : -(node.labelWidth + LABEL_BG_PAD)"
									:y="-LABEL_BG_PAD"
									:width="node.labelWidth + LABEL_BG_PAD * HALF"
									:height="node.labelHeight + LABEL_BG_PAD * HALF"
									:rx="LABEL_BG_RADIUS"
								></rect>

								<rect
									class="ch-sankey__label-hit"
									:x="node.anchor === 'start' ? 0 : -node.labelWidth"
									:y="0"
									:width="node.labelWidth"
									:height="node.labelHeight"
								></rect>

								<text
									class="ch-sankey__label-name"
									:text-anchor="node.anchor"
								>
									<tspan
										v-for="(line, index) in node.nameBlock.lines"
										:key="index"
										:x="node.anchor === 'end' && node.labelMode === 'inline' ? -node.valueBlock.width - INLINE_GAP : 0"
										:y="LABEL_OPTIONS.lineHeight * (index + 1 / HALF)"
									>
										{{ line }}
									</tspan>
								</text>

								<text
									class="ch-sankey__label-value"
									:text-anchor="node.anchor"
									:x="node.valueX"
									:y="node.valueY"
								>
									{{ node.valueText }}
								</text>
							</g>
						</g>
					</g>
				</g>
			</g>
		</svg>

		<div
			v-if="hoveredLink"
			class="ch-sankey__tip"
			:style="{
				left: `${drawings[hoveredLink.id].midX}px`,
				top: `${drawings[hoveredLink.id].midY}px`,
			}"
		>
			{{ hoveredLink.sourceLabel }} → {{ hoveredLink.targetLabel }}：{{ applyFormatValue(hoveredLink.value) }}
		</div>

		<div
			v-if="!layout.nodes.length"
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
				type="button"
				class="ch-diagram__tool"
				title="新增节点"
				aria-label="新增节点"
				@click="addNode"
			>
				<svg
					viewBox="0 0 20 20"
					fill="none"
					stroke="currentColor"
					stroke-width="1.5"
					stroke-linecap="round"
					aria-hidden="true"
				>
					<circle
						cx="10"
						cy="10"
						r="6.5"
					></circle>

					<path
						d="M10 7v6M7 10h6"
					></path>
				</svg>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onUpdated, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildHachureSegments, buildSketchCurve, buildSketchLine, buildTextBlock, createDiagramId, createRandom, drawShape, filterUniqueById, getColorValue, getHachureGap, hashSeed, normalizeEdgeStyle, normalizeNodeStyle, toggleId, warnOnce } from "@/utils/diagram";

import type { DiagramBox, DiagramEdgeStyle, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, SankeyData, SankeyLink, SankeyNode } from "@/types";

interface SankeyProps {
	data?: SankeyData;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
	formatValue?: (value: number) => string;
}

interface SankNode {
	id: string;
	label: string;
	color?: string;
	y: number | null;
	style: DiagramNodeStyle;
}

interface SankLink {
	id: string;
	source: string;
	target: string;
	value: number;
	style: DiagramEdgeStyle;
}

interface SankeyNodeView {
	id: string;
	x: number;
	y: number;
	width: number;
	height: number;
	column: number;
	labelX: number;
	labelY: number;
	anchor: "start" | "end";
	color: string;
	value: number;
	nameBlock: DiagramTextBlock;
	valueText: string;
	valueBlock: DiagramTextBlock;
	labelMode: "stacked" | "inline";
	labelWidth: number;
	labelHeight: number;
	valueX: number;
	valueY: number;
}

interface SankeyLinkView {
	id: string;
	sourceId: string;
	targetId: string;
	sourceLabel: string;
	targetLabel: string;
	sourceX: number;
	targetX: number;
	column: number;
	sourceY0: number;
	sourceY1: number;
	targetY0: number;
	targetY1: number;
	value: number;
	color: string;
}

interface SankeyLayout {
	nodes: SankeyNodeView[];
	links: SankeyLinkView[];
	boxes: Record<string, DiagramBox>;
	nodeById: Record<string, SankeyNodeView>;
}

interface RibbonDrawing {
	fill: string;
	stroke: string;
	hit: string;
	hachure: string;
	midX: number;
	midY: number;
}

const EMPTY_DATA: SankeyData = {
	nodes: [],
	links: [],
};

const NODE_WIDTH = 14;

const PADDING_X = 24;

const PADDING_TOP = 20;

const PADDING_BOTTOM = 20;

const TOOLBAR_SPACE = 64;

const LABEL_GAP = 6;

const INLINE_GAP = 6;

const LABEL_LINE_GAP = 4;

const LABEL_BG_PAD = 4;

const LABEL_BG_RADIUS = 4;

const COLUMN_GAP = 28;

const NODE_GAP = 8;

const MIN_NODE_HEIGHT = 8;

const LABEL_MAX_WIDTH = 96;

const RELAX_ITERATIONS = 32;

const DEFAULT_HEIGHT = 360;

const DEFAULT_SEED = 1;

const HALF = 2;

const EDITOR_MIN_WIDTH = 96;

const EDITOR_PADDING = 16;

const EDITOR_WIDTH = 120;

const EDITOR_HEIGHT = 28;

const SELECTION_GAP = 4;

const PORT_RADIUS = 4;

const NEW_NODE_LABEL = "新节点";

const CYCLE_WARNING = "桑基图存在环，环上的连线不绘制";

const LABEL_OPTIONS = {
	maxWidth: LABEL_MAX_WIDTH,
	formalSize: 13,
	sketchSize: 16,
	lineHeight: 24,
};

const VALUE_OPTIONS = {
	maxWidth: 96,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 20,
};

const CHART_COLORS = ["var(--ch-chart-1)", "var(--ch-chart-2)", "var(--ch-chart-3)", "var(--ch-chart-4)", "var(--ch-chart-5)", "var(--ch-chart-6)"];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["fill"],
	edge: ["stroke"],
	shapes: [],
};

const DECIMAL_SCALE = 100;

/**
 * 保留两位小数并转为路径文本
 * @param value 数值
 */
function formatNumber(value: number): string {
	return String(Math.round(value * DECIMAL_SCALE) / DECIMAL_SCALE);
}

/**
 * 按千分位格式化数值
 * @param value 数值
 */
function formatThousands(value: number): string {
	const rounded = Math.round(value * DECIMAL_SCALE) / DECIMAL_SCALE;
	const negative = rounded < 0;
	const text = String(Math.abs(rounded));
	const dotIndex = text.indexOf(".");
	const integer = dotIndex === -1 ? text : text.slice(0, dotIndex);
	const decimal = dotIndex === -1 ? "" : text.slice(dotIndex);
	let result = "";

	for (let index = 0; index < integer.length; index++) {
		if (index > 0 && (integer.length - index) % 3 === 0) {
			result += ",";
		}

		result += integer[index];
	}

	return (negative ? "-" : "") + result + decimal;
}

/**
 * 读取节点的最终颜色：style.fill 优先于 color，再回退到调色板
 * @param node 节点
 * @param index 序号
 */
function getNodeColor(node: SankNode, index: number): string {
	const fill = node.style.fill;

	if (fill && fill !== "default" && fill !== "transparent") {
		return getColorValue(fill, "fill");
	}

	if (fill === "transparent") {
		return "transparent";
	}

	if (typeof node.color === "string" && node.color) {
		return node.color;
	}

	return CHART_COLORS[index % CHART_COLORS.length];
}

/**
 * 读取连线的最终颜色：style.stroke 优先于来源节点色
 * @param link 连线
 * @param sourceColor 来源节点色
 */
function getLinkColor(link: SankLink, sourceColor: string): string {
	const stroke = link.style.stroke;

	if (stroke && stroke !== "default") {
		return getColorValue(stroke, "stroke");
	}

	return sourceColor;
}

/**
 * 读取节点顶部坐标，非数字时返回 null
 * @param value 数值
 */
function readY(value: unknown): number | null {
	return typeof value === "number" && Number.isFinite(value) ? value : null;
}

/**
 * 去掉形成环的连线，保证布局得到有向无环图
 * @param nodes 节点
 * @param links 连线
 */
function removeCyclicLinks(nodes: SankNode[], links: SankLink[]): SankLink[] {
	const inDegree: Record<string, number> = {};
	const outEdges: Record<string, SankLink[]> = {};

	for (const node of nodes) {
		inDegree[node.id] = 0;
		outEdges[node.id] = [];
	}

	for (const link of links) {
		inDegree[link.target]++;
		outEdges[link.source].push(link);
	}

	const queue: string[] = [];

	for (const node of nodes) {
		if (inDegree[node.id] === 0) {
			queue.push(node.id);
		}
	}

	const kept = new Set<string>();

	while (queue.length) {
		const id = queue.shift() as string;

		for (const link of outEdges[id]) {
			if (kept.has(link.id)) {
				continue;
			}

			kept.add(link.id);
			inDegree[link.target]--;

			if (inDegree[link.target] === 0) {
				queue.push(link.target);
			}
		}
	}

	if (kept.size < links.length) {
		warnOnce(CYCLE_WARNING);
	}

	const keptLinks: SankLink[] = [];

	for (const link of links) {
		if (kept.has(link.id)) {
			keptLinks.push(link);
		}
	}

	return keptLinks;
}

/**
 * 规范化数据：过滤重复 id、无效引用、非正数与自连的连线，再去掉形成环的连线
 * @param data 桑基图数据
 */
function normalizeData(data: SankeyData): { nodes: SankNode[]; links: SankLink[] } {
	const nodes: SankNode[] = [];
	const nodeIds = new Set<string>();

	for (const node of filterUniqueById(data.nodes || [], "桑基图节点")) {
		nodes.push({
			...node,
			label: node.label === undefined || node.label === null ? "" : String(node.label),
			style: normalizeNodeStyle(node.style),
			y: readY(node.y),
		});
		nodeIds.add(node.id);
	}

	const links: SankLink[] = [];

	for (const link of filterUniqueById(data.links || [], "桑基图连线")) {
		if (!nodeIds.has(link.source) || !nodeIds.has(link.target)) {
			continue;
		}

		if (link.source === link.target) {
			warnOnce(CYCLE_WARNING);
			continue;
		}

		const value = Number(link.value);

		if (!Number.isFinite(value) || value <= 0) {
			continue;
		}

		links.push({
			...link,
			value,
			style: normalizeEdgeStyle(link.style),
		});
	}

	return {
		nodes,
		links: removeCyclicLinks(nodes, links),
	};
}

/**
 * 计算每个节点的流量：流入与流出中较大的总量
 * @param nodes 节点
 * @param links 连线
 */
function computeNodeValues(nodes: SankNode[], links: SankLink[]): Record<string, number> {
	const inflow: Record<string, number> = {};
	const outflow: Record<string, number> = {};

	for (const node of nodes) {
		inflow[node.id] = 0;
		outflow[node.id] = 0;
	}

	for (const link of links) {
		outflow[link.source] += link.value;
		inflow[link.target] += link.value;
	}

	const result: Record<string, number> = {};

	for (const node of nodes) {
		result[node.id] = Math.max(inflow[node.id], outflow[node.id]);
	}

	return result;
}

/**
 * 按流向给节点分列：来源在第一列，节点深度为最长路径长度
 * @param nodes 节点
 * @param links 连线
 */
function computeColumns(nodes: SankNode[], links: SankLink[]): { depth: Record<string, number>; columnCount: number } {
	const inLinks: Record<string, SankLink[]> = {};
	const outLinks: Record<string, SankLink[]> = {};
	const indegree: Record<string, number> = {};

	for (const node of nodes) {
		inLinks[node.id] = [];
		outLinks[node.id] = [];
		indegree[node.id] = 0;
	}

	for (const link of links) {
		outLinks[link.source].push(link);
		inLinks[link.target].push(link);
		indegree[link.target]++;
	}

	const depth: Record<string, number> = {};
	const queue: string[] = [];

	for (const node of nodes) {
		if (indegree[node.id] === 0) {
			depth[node.id] = 0;
			queue.push(node.id);
		}
	}

	while (queue.length) {
		const id = queue.shift() as string;

		for (const link of outLinks[id]) {
			indegree[link.target]--;
			depth[link.target] = Math.max(depth[link.target] || 0, depth[id] + 1);

			if (indegree[link.target] === 0) {
				queue.push(link.target);
			}
		}
	}

	let columnCount = 1;

	for (const node of nodes) {
		columnCount = Math.max(columnCount, (depth[node.id] || 0) + 1);
	}

	return {
		depth,
		columnCount,
	};
}

/**
 * 按列标签宽度计算各列的横坐标
 * @param columnCount 列数
 * @param labelWidths 各列标签宽度
 * @param rootWidth 容器宽度
 */
function computeColumnX(columnCount: number, labelWidths: number[], rootWidth: number): number[] {
	const available = Math.max(0, rootWidth - PADDING_X * HALF);
	let natural = 0;

	for (const labelWidth of labelWidths) {
		natural += NODE_WIDTH + labelWidth;
	}

	natural += (columnCount - 1) * COLUMN_GAP;
	const scale = natural > available && natural > 0 ? available / natural : 1;
	const gapCount = Math.max(1, columnCount - 1);
	const extraGap = Math.max(0, available - natural * scale) / gapCount;
	const xs: number[] = [];
	let cursor = PADDING_X;

	for (let column = 0; column < columnCount; column++) {
		const isLast = column === columnCount - 1;
		const labelWidth = labelWidths[column] * scale;
		const gap = isLast ? 0 : COLUMN_GAP * scale + extraGap;

		if (isLast) {
			cursor += labelWidth;
		}

		xs[column] = cursor;
		cursor += NODE_WIDTH;

		if (!isLast) {
			cursor += labelWidth + gap;
		}
	}

	return xs;
}

/**
 * 一列内的碰撞处理：固定 y 的节点保持不动，其余节点在剩余区间内依次排布
 * @param states 节点状态
 * @param availableHeight 可用高度
 */
function resolveColumn(states: Array<{ id: string; y: number; dy: number; fixedY: number | null }>, top: number, bottom: number): void {
	const fixed: Array<{ id: string; y: number; dy: number; fixedY: number | null }> = [];
	const free: Array<{ id: string; y: number; dy: number; fixedY: number | null }> = [];

	for (const state of states) {
		if (state.fixedY !== null) {
			fixed.push(state);
		} else {
			free.push(state);
		}
	}

	fixed.sort((left, right) => (left.fixedY as number) - (right.fixedY as number));
	free.sort((left, right) => left.y - right.y);
	if (fixed.length === 0) {
		let cursor = top;

		for (const state of free) {
			state.y = Math.max(state.y, cursor);
			cursor = state.y + state.dy + NODE_GAP;
		}

		cursor = bottom;

		for (let index = free.length - 1; index >= 0; index--) {
			const state = free[index];

			state.y = Math.max(top, Math.min(state.y, cursor - state.dy));
			cursor = state.y - NODE_GAP;
		}

		return;
	}

	const intervals: Array<{ start: number; end: number }> = [];
	let cursor = top;

	for (const state of fixed) {
		intervals.push({
			start: cursor,
			end: (state.fixedY as number) - NODE_GAP,
		});
		cursor = (state.fixedY as number) + state.dy + NODE_GAP;
	}

	intervals.push({
		start: cursor,
		end: bottom,
	});
	let intervalIndex = 0;
	let lastBottom = top;

	for (const state of free) {
		while (intervalIndex < intervals.length && intervals[intervalIndex].end - intervals[intervalIndex].start < state.dy) {
			intervalIndex++;
		}

		if (intervalIndex >= intervals.length) {
			state.y = Math.max(top, lastBottom + NODE_GAP);
			lastBottom = state.y + state.dy;
			continue;
		}

		const interval = intervals[intervalIndex];

		state.y = Math.min(Math.max(state.y, interval.start), interval.end - state.dy);
		interval.start = state.y + state.dy + NODE_GAP;
		lastBottom = Math.max(lastBottom, state.y + state.dy);
	}

	for (const state of states) {
		state.y = Math.min(Math.max(state.y, top), Math.max(top, bottom - state.dy));
	}
}

/**
 * 计算节点标签的排布：节点过矮时名称与数值并为一行
 * @param name 名称文字块
 * @param value 数值文字块
 * @param nodeHeight 节点高度
 */
function buildLabelLayout(name: DiagramTextBlock, value: DiagramTextBlock, nodeHeight: number): { mode: "stacked" | "inline"; width: number; height: number; valueX: number; valueY: number } {
	const stackedHeight = name.height + LABEL_LINE_GAP + value.height;

	if (stackedHeight <= nodeHeight) {
		return {
			mode: "stacked",
			width: Math.max(name.width, value.width),
			height: stackedHeight,
			valueX: 0,
			valueY: name.height + LABEL_LINE_GAP + value.height / HALF,
		};
	}

	return {
		mode: "inline",
		width: name.width + INLINE_GAP + value.width,
		height: Math.max(name.height, value.height),
		valueX: name.width + INLINE_GAP,
		valueY: LABEL_OPTIONS.lineHeight / HALF,
	};
}

/**
 * 计算桑基图版式：分列、节点高度、迭代松弛纵向位置与连线两端堆叠位置
 * @param nodes 节点
 * @param links 连线
 * @param values 节点流量
 * @param measures 文字测量
 * @param rootWidth 容器宽度
 * @param rootHeight 容器高度
 * @param hasToolbar 是否显示工具条
 * @param formatValue 数值格式化
 */
function computeLayout(nodes: SankNode[], links: SankLink[], values: Record<string, number>, measures: Record<string, { name: DiagramTextBlock; value: DiagramTextBlock }>, rootWidth: number, rootHeight: number, hasToolbar: boolean, formatValue: (value: number) => string): SankeyLayout {
	const { depth, columnCount } = computeColumns(nodes, links);
	const byColumn: SankNode[][] = [];

	for (let column = 0; column < columnCount; column++) {
		byColumn.push([]);
	}

	for (const node of nodes) {
		byColumn[depth[node.id] || 0].push(node);
	}

	const columnValue: number[] = [];

	for (const column of byColumn) {
		let sum = 0;

		for (const node of column) {
			sum += values[node.id];
		}

		columnValue.push(sum);
	}

	const maxColumnValue = Math.max(0, ...columnValue);
	const top = hasToolbar ? TOOLBAR_SPACE : PADDING_TOP;
	const bottom = rootHeight - PADDING_BOTTOM;
	let maxNodesPerColumn = 0;

	for (const column of byColumn) {
		maxNodesPerColumn = Math.max(maxNodesPerColumn, column.length);
	}

	const gapBudget = Math.max(0, maxNodesPerColumn - 1) * NODE_GAP;
	const span = Math.max(MIN_NODE_HEIGHT, bottom - top - gapBudget);
	const scale = maxColumnValue > 0 ? span / maxColumnValue : 0;
	const inLinks: Record<string, SankLink[]> = {};
	const outLinks: Record<string, SankLink[]> = {};

	for (const node of nodes) {
		inLinks[node.id] = [];
		outLinks[node.id] = [];
	}

	for (const link of links) {
		outLinks[link.source].push(link);
		inLinks[link.target].push(link);
	}

	const states: Array<{ id: string; y: number; dy: number; fixedY: number | null }> = [];

	for (const node of nodes) {
		states.push({
			id: node.id,
			y: node.y === null ? top : node.y,
			dy: values[node.id] > 0 ? values[node.id] * scale : MIN_NODE_HEIGHT,
			fixedY: node.y,
		});
	}
	const stateById: Record<string, { id: string; y: number; dy: number; fixedY: number | null }> = {};

	for (const state of states) {
		stateById[state.id] = state;
	}

	for (let iteration = 0; iteration < RELAX_ITERATIONS; iteration++) {
		const alpha = 1 - iteration / RELAX_ITERATIONS;

		for (let column = columnCount - 1; column >= 0; column--) {
			for (const node of byColumn[column]) {
				const state = stateById[node.id];

				if (state.fixedY !== null || !outLinks[node.id].length) {
					continue;
				}

				let sum = 0;
				let total = 0;

				for (const link of outLinks[node.id]) {
					const target = stateById[link.target];

					sum += link.value * (target.y + target.dy / HALF);
					total += link.value;
				}

				const targetY = sum / total - state.dy / HALF;

				state.y += (targetY - state.y) * alpha;
			}
		}

		for (let column = 0; column < columnCount; column++) {
			for (const node of byColumn[column]) {
				const state = stateById[node.id];

				if (state.fixedY !== null || !inLinks[node.id].length) {
					continue;
				}

				let sum = 0;
				let total = 0;

				for (const link of inLinks[node.id]) {
					const source = stateById[link.source];

					sum += link.value * (source.y + source.dy / HALF);
					total += link.value;
				}

				const targetY = sum / total - state.dy / HALF;

				state.y += (targetY - state.y) * alpha;
			}
		}
	}

	for (let column = 0; column < columnCount; column++) {
		const columnStates: Array<{ id: string; y: number; dy: number; fixedY: number | null }> = [];

		for (const node of byColumn[column]) {
			columnStates.push(stateById[node.id]);
		}

		resolveColumn(columnStates, top, bottom);
	}

	const centerY = (id: string): number => {
		const state = stateById[id];

		return state.y + state.dy / HALF;
	};
	const offsets: Record<string, { sourceY0: number; sourceY1: number; targetY0: number; targetY1: number }> = {};

	for (const link of links) {
		offsets[link.id] = {
			sourceY0: 0,
			sourceY1: 0,
			targetY0: 0,
			targetY1: 0,
		};
	}

	for (const node of nodes) {
		const sortedOut = outLinks[node.id].slice().sort((left, right) => centerY(left.target) - centerY(right.target));
		let accumulate = 0;

		for (const link of sortedOut) {
			offsets[link.id].sourceY0 = accumulate;
			accumulate += link.value * scale;
			offsets[link.id].sourceY1 = accumulate;
		}

		const sortedIn = inLinks[node.id].slice().sort((left, right) => centerY(left.source) - centerY(right.source));

		accumulate = 0;

		for (const link of sortedIn) {
			offsets[link.id].targetY0 = accumulate;
			accumulate += link.value * scale;
			offsets[link.id].targetY1 = accumulate;
		}
	}

	const labelLayouts: Record<string, { mode: "stacked" | "inline"; width: number; height: number; valueX: number; valueY: number }> = {};

	for (const node of nodes) {
		labelLayouts[node.id] = buildLabelLayout(measures[node.id].name, measures[node.id].value, stateById[node.id].dy);
	}

	const labelWidths: number[] = [];

	for (const column of byColumn) {
		let width = 0;

		for (const node of column) {
			width = Math.max(width, labelLayouts[node.id].width);
		}

		labelWidths.push(Math.min(width, LABEL_MAX_WIDTH) + LABEL_GAP);
	}

	const columnXs = computeColumnX(columnCount, labelWidths, rootWidth);
	const nodeViews: SankeyNodeView[] = [];
	const boxes: Record<string, DiagramBox> = {};
	const nodeById: Record<string, SankeyNodeView> = {};

	for (let index = 0; index < nodes.length; index++) {
		const node = nodes[index];
		const column = depth[node.id] || 0;
		const state = stateById[node.id];
		const isLast = column === columnCount - 1;
		const nameBlock = measures[node.id].name;
		const valueBlock = measures[node.id].value;
		const labelLayout = labelLayouts[node.id];
		const view: SankeyNodeView = {
			id: node.id,
			x: columnXs[column],
			y: state.y,
			width: NODE_WIDTH,
			height: state.dy,
			column,
			labelX: isLast ? -LABEL_GAP : NODE_WIDTH + LABEL_GAP,
			labelY: (state.dy - labelLayout.height) / HALF,
			anchor: isLast ? "end" : "start",
			color: getNodeColor(node, index),
			value: values[node.id],
			nameBlock,
			valueText: formatValue(values[node.id]),
			valueBlock,
			labelMode: labelLayout.mode,
			labelWidth: labelLayout.width,
			labelHeight: labelLayout.height,
			valueX: isLast && labelLayout.mode === "inline" ? 0 : labelLayout.valueX,
			valueY: labelLayout.valueY,
		};

		nodeViews.push(view);
		nodeById[node.id] = view;
		boxes[node.id] = {
			x: view.x,
			y: view.y,
			width: view.width,
			height: view.height,
		};
	}

		for (let column = 0; column < columnCount; column++) {
		const columnViews: SankeyNodeView[] = [];

		for (const view of nodeViews) {
			if (view.column === column) {
				columnViews.push(view);
			}
		}

		columnViews.sort((left, right) => left.y - right.y);
		let labelBottom = bottom - LABEL_BG_PAD;

		for (let index = columnViews.length - 1; index >= 0; index--) {
			const view = columnViews[index];
			const labelTop = Math.min(view.y + view.labelY, labelBottom - view.labelHeight);

			view.labelY = labelTop - view.y;
			labelBottom = labelTop - LABEL_BG_PAD * HALF - LABEL_LINE_GAP;
		}

		let labelTop = top + LABEL_BG_PAD;

		for (const view of columnViews) {
			view.labelY = Math.max(view.y + view.labelY, labelTop) - view.y;
			labelTop = view.y + view.labelY + view.labelHeight + LABEL_BG_PAD * HALF + LABEL_LINE_GAP;
		}
	}

	const linkViews: SankeyLinkView[] = [];

	for (const link of links) {
		const source = nodeById[link.source];
		const target = nodeById[link.target];
		const offset = offsets[link.id];

		linkViews.push({
			id: link.id,
			sourceId: link.source,
			targetId: link.target,
			sourceLabel: source.nameBlock.lines.join(" "),
			targetLabel: target.nameBlock.lines.join(" "),
			sourceX: source.x + NODE_WIDTH,
			targetX: target.x,
			column: depth[link.source] || 0,
			sourceY0: offset.sourceY0,
			sourceY1: offset.sourceY1,
			targetY0: offset.targetY0,
			targetY1: offset.targetY1,
			value: link.value,
			color: getLinkColor(link, source.color),
		});
	}

	return {
		nodes: nodeViews,
		links: linkViews,
		boxes,
		nodeById,
	};
}

/**
 * 组装一条带状连线的填充路径
 * @param sx 来源右边缘横坐标
 * @param sy0 来源上边缘纵坐标
 * @param sy1 来源下边缘纵坐标
 * @param tx 去向左边缘横坐标
 * @param ty0 去向上边缘纵坐标
 * @param ty1 去向下边缘纵坐标
 */
function buildRibbonPath(sx: number, sy0: number, sy1: number, tx: number, ty0: number, ty1: number): string {
	const mx = (sx + tx) / HALF;

	return `M${formatNumber(sx)} ${formatNumber(sy0)}C${formatNumber(mx)} ${formatNumber(sy0)},${formatNumber(mx)} ${formatNumber(ty0)},${formatNumber(tx)} ${formatNumber(ty0)}L${formatNumber(tx)} ${formatNumber(ty1)}C${formatNumber(mx)} ${formatNumber(ty1)},${formatNumber(mx)} ${formatNumber(sy1)},${formatNumber(sx)} ${formatNumber(sy1)}Z`;
}

/**
 * 采样带状连线的一条边，用于手绘轮廓与排线
 * @param x0 起点横坐标
 * @param y0 起点纵坐标
 * @param x1 终点横坐标
 * @param y1 终点纵坐标
 * @param steps 采样数
 */
function sampleRibbonEdge(x0: number, y0: number, x1: number, y1: number, steps = 8): DiagramPoint[] {
	const mx = (x0 + x1) / HALF;
	const points: DiagramPoint[] = [];

	for (let index = 0; index <= steps; index++) {
		const t = index / steps;
		const inverse = 1 - t;
		const x = inverse * inverse * inverse * x0 + 3 * inverse * inverse * t * mx + 3 * inverse * t * t * mx + t * t * t * x1;
		const y = inverse * inverse * inverse * y0 + 3 * inverse * inverse * t * y0 + 3 * inverse * t * t * y1 + t * t * t * y1;

		points.push({
			x,
			y,
		});
	}

	return points;
}

/**
 * 生成一笔手绘排线：两端轻微偏移，中段轻微弯曲
 * @param from 起点
 * @param to 终点
 * @param random 随机函数
 */
function buildHachureStroke(from: DiagramPoint, to: DiagramPoint, random: () => number): string {
	const length = Math.hypot(to.x - from.x, to.y - from.y);

	if (length < 1) {
		return "";
	}

	const bow = (random() * HALF - 1) * Math.min(1.4, length * 0.012);
	const normalX = -(to.y - from.y) / length;
	const normalY = (to.x - from.x) / length;
	const startX = from.x + (random() * HALF - 1) * 0.8;
	const startY = from.y + (random() * HALF - 1) * 0.8;
	const endX = to.x + (random() * HALF - 1) * 0.8;
	const endY = to.y + (random() * HALF - 1) * 0.8;
	const controlX = (startX + endX) / HALF + normalX * bow;
	const controlY = (startY + endY) / HALF + normalY * bow;

	return `M${formatNumber(startX)} ${formatNumber(startY)}Q${formatNumber(controlX)} ${formatNumber(controlY)} ${formatNumber(endX)} ${formatNumber(endY)}`;
}

/**
 * 绘制一条带状连线：商务为填充路径，手绘为手绘轮廓加排线
 * @param view 连线视图
 * @param sourceY 来源节点顶部纵坐标
 * @param targetY 去向节点顶部纵坐标
 * @param look 外观
 * @param seed 种子
 */
function buildRibbonDrawing(view: SankeyLinkView, sourceY: number, targetY: number, look: DiagramLook, seed: number): RibbonDrawing {
	const sx = view.sourceX;
	const tx = view.targetX;
	const sy0 = sourceY + view.sourceY0;
	const sy1 = sourceY + view.sourceY1;
	const ty0 = targetY + view.targetY0;
	const ty1 = targetY + view.targetY1;
	const fill = buildRibbonPath(sx, sy0, sy1, tx, ty0, ty1);
	const midX = (sx + tx) / HALF;
	const midY = (sy0 + sy1 + ty0 + ty1) / 4;

	if (look !== "sketch") {
		return {
			fill,
			stroke: fill,
			hit: fill,
			hachure: "",
			midX,
			midY,
		};
	}

	const random = createRandom(seed);
	const top = sampleRibbonEdge(sx, sy0, tx, ty0);
	const bottom = sampleRibbonEdge(sx, sy1, tx, ty1);
	const stroke = buildSketchCurve(top, random) + buildSketchCurve(bottom, random) + buildSketchLine({
		x: sx,
		y: sy1,
	}, {
		x: sx,
		y: sy0,
	}, random) + buildSketchLine({
		x: tx,
		y: ty0,
	}, {
		x: tx,
		y: ty1,
	}, random);
	const polygon = [...top, ...bottom.slice().reverse()];
	const gap = getHachureGap(Math.max(1, Math.abs(tx - sx)), Math.max(1, Math.max(sy1 - sy0, ty1 - ty0)));
	let hachure = "";

	for (const [from, to] of buildHachureSegments(polygon, gap)) {
		hachure += buildHachureStroke(from, to, random);
	}

	return {
		fill,
		stroke,
		hit: fill,
		hachure,
		midX,
		midY,
	};
}

/**
 * 把带状连线的绘制结果写回连线元素
 * @param element 连线元素
 * @param drawing 绘制结果
 */
function applyRibbonDrawing(element: Element, drawing: RibbonDrawing): void {
	for (const part of element.querySelectorAll("[data-part]")) {
		const name = part.getAttribute("data-part");

		if (name === "fill" || name === "hit" || name === "stroke") {
			part.setAttribute("d", drawing[name as keyof RibbonDrawing] as string);
		} else if (name === "hachure") {
			part.setAttribute("d", drawing.hachure);
		}
	}
}

const props = withDefaults(defineProps<SankeyProps>(), {
	data: undefined,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

/**
 * 读取数值格式化函数，未传入时按千分位格式化
 */
const applyFormatValue = (value: number): string => (props.formatValue ? props.formatValue(value) : formatThousands(value));

const emit = defineEmits<{
	change: [data: SankeyData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const svgRef = ref<SVGSVGElement | null>(null);

const rootSize = ref({
	width: 0,
	height: 0,
});

const hover = ref<{ node: string | null; link: string | null }>({
	node: null,
	link: null,
});

let pendingEdit: { kind: "node" | "link"; id: string } | null = null;

const layoutRef = ref<SankeyLayout | null>(null);

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<SankeyData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: SankeyData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => (layoutRef.value ? layoutRef.value.boxes : {}),
	getElementIds: (next: SankeyData) => {
		const ids: string[] = [];

		for (const node of next.nodes || []) {
			ids.push(node.id);
		}

		for (const link of next.links || []) {
			ids.push(link.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];
		const current = layoutRef.value;

		for (const node of current ? current.nodes : []) {
			ids.push(node.id);
		}

		for (const link of current ? current.links : []) {
			ids.push(link.id);
		}

		return ids;
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: SankeyData, positions: Record<string, DiagramPoint>) => {
		const nodes: SankeyNode[] = [];

		for (const node of current.nodes || []) {
			nodes.push(positions[node.id] ? {
				...node,
				y: positions[node.id].y,
			} : node);
		}

		return {
			...current,
			nodes,
		};
	},
	buildConnectedData: (current: SankeyData, fromId: string, toId: string) => {
		const id = createDiagramId("link");

		pendingEdit = {
			kind: "link",
			id,
		};

		return {
			...current,
			links: [...(current.links || []), {
				id,
				source: fromId,
				target: toId,
				value: 1,
			}],
		};
	},
	buildDeletedData: (current: SankeyData, ids: string[]) => {
		const nodes: SankeyNode[] = [];
		const links: SankeyLink[] = [];

		for (const node of current.nodes || []) {
			if (!ids.includes(node.id)) {
				nodes.push(node);
			}
		}

		for (const link of current.links || []) {
			if (!ids.includes(link.id) && !ids.includes(link.source) && !ids.includes(link.target)) {
				links.push(link);
			}
		}

		return {
			...current,
			nodes,
			links,
		};
	},
	onEditText: (id: string) => {
		editText(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: SankeyData, ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};
		const normalized = normalizeData(current);

		for (const node of normalized.nodes) {
			if (ids.includes(node.id)) {
				result.nodes.push({
					style: {
						fill: node.style.fill,
					},
				});
			}
		}

		for (const link of normalized.links) {
			if (ids.includes(link.id)) {
				result.edges.push(link.style);
			}
		}

		return result;
	},
	buildStyledData: (current: SankeyData, ids: string[], change: DiagramStyleChange) => {
		if (change.target === "node") {
			return {
				...current,
				nodes: applyStyleChangeToItems(current.nodes || [], ids, change),
			};
		}

		return {
			...current,
			links: applyStyleChangeToItems(current.links || [], ids, change),
		};
	},
});

const normalized = computed(() => normalizeData(data.value));

const nodeValues = computed(() => computeNodeValues(normalized.value.nodes, normalized.value.links));

const measures = computed(() => {
	const result: Record<string, { name: DiagramTextBlock; value: DiagramTextBlock }> = {};

	void fontVersion.value;

	for (const node of normalized.value.nodes) {
		result[node.id] = {
			name: buildTextBlock(node.label, LABEL_OPTIONS),
			value: buildTextBlock(applyFormatValue(nodeValues.value[node.id]), VALUE_OPTIONS),
		};
	}

	return result;
});

const effectiveWidth = computed(() => (rootSize.value.width > 0 ? rootSize.value.width : 720));

const effectiveHeight = computed(() => (rootSize.value.height > 0 ? rootSize.value.height : typeof props.height === "number" ? props.height : DEFAULT_HEIGHT));

const layout = computed(() => computeLayout(normalized.value.nodes, normalized.value.links, nodeValues.value, measures.value, effectiveWidth.value, effectiveHeight.value, props.editable, applyFormatValue));

watch(layout, (value) => {
	layoutRef.value = value;
}, {
	immediate: true,
});

const drawings = computed(() => {
	const result: Record<string, RibbonDrawing> = {};
	const yById: Record<string, number> = {};

	for (const node of layout.value.nodes) {
		yById[node.id] = node.y;
	}

	for (const link of layout.value.links) {
		result[link.id] = buildRibbonDrawing(link, yById[link.sourceId], yById[link.targetId], currentLook.value, hashSeed(props.seed, link.id));
	}

	return result;
});

const nodeDrawings = computed(() => {
	const result: Record<string, { fill: string; stroke: string; hachure: string }> = {};

	for (const node of layout.value.nodes) {
		const drawing = drawShape("rect", node.width, node.height, currentLook.value, hashSeed(props.seed, node.id), {
			fillStyle: currentLook.value === "sketch" ? "hachure" : "solid",
		});

		result[node.id] = drawing;
	}

	return result;
});

const connectedLinks = computed(() => {
	const set = new Set<string>();
	const id = hover.value.node;

	if (!id) {
		return set;
	}

	for (const link of layout.value.links) {
		if (link.sourceId === id || link.targetId === id) {
			set.add(link.id);
		}
	}

	return set;
});

const connectedNodes = computed(() => {
	const set = new Set<string>();
	const id = hover.value.node;

	if (!id) {
		return set;
	}

	set.add(id);

	for (const link of layout.value.links) {
		if (link.sourceId === id) {
			set.add(link.targetId);
		} else if (link.targetId === id) {
			set.add(link.sourceId);
		}
	}

	return set;
});

const hoveredLink = computed(() => {
	const id = hover.value.link;

	return id ? layout.value.links.find((link) => link.id === id) || null : null;
});

/**
 * 组装节点颜色对应的 CSS 变量
 * @param color 颜色
 */
function nodeStyle(node: SankeyNodeView): Record<string, string> {
	const vars: Record<string, string> = {
		"--dg-order": String(node.column),
		"--sankey-node-color": node.color,
	};

	if (currentLook.value === "sketch") {
		vars["--dg-node-stroke"] = node.color;
		vars["--dg-node-fill"] = `color-mix(in oklch, ${node.color} 12%, var(--ch-surface))`;
		vars["--dg-node-hachure"] = `color-mix(in oklch, ${node.color} 60%, var(--ch-surface))`;
	} else {
		vars["--dg-node-stroke"] = node.color;
		vars["--dg-node-fill"] = node.color;
	}

	return vars;
}

/**
 * 组装连线颜色对应的 CSS 变量
 * @param link 连线
 */
function linkStyle(link: SankeyLinkView): Record<string, string> {
	return {
		"--dg-order": String(link.column),
		"--sankey-link-color": link.color,
	};
}

/**
 * 读取节点分组的类名
 * @param node 节点
 */
function nodeClass(node: SankeyNodeView): string[] {
	const names = ["ch-sankey__node"];

	if (selection.value.includes(node.id)) {
		names.push("is-selected");
	}

	if (hover.value.node !== null && connectedNodes.value.has(node.id)) {
		names.push("is-hovered");
	}

	return names;
}

/**
 * 读取连线分组的类名
 * @param link 连线
 */
function linkClass(link: SankeyLinkView): string[] {
	const names = ["ch-sankey__link"];

	if (selection.value.includes(link.id)) {
		names.push("is-selected");
	}

	if (hover.value.link === link.id || (hover.value.node !== null && connectedLinks.value.has(link.id))) {
		names.push("is-hovered");
	}

	if (hover.value.node !== null && !connectedLinks.value.has(link.id)) {
		names.push("is-dimmed");
	}

	return names;
}

/**
 * 拖动中只更新被拖动节点的纵向位置，并重绘相连的带状连线
 * @param offsets 被拖动节点的位移
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const yById: Record<string, number> = {};

	for (const node of layout.value.nodes) {
		yById[node.id] = node.y;
	}

	for (const element of root.querySelectorAll("[data-node-id]")) {
		const id = element.getAttribute("data-node-id") as string;
		const node = layout.value.nodeById[id];

		if (!node || !offsets[id]) {
			continue;
		}

		yById[id] = node.y + offsets[id].y;
		element.setAttribute("transform", `translate(${node.x} ${yById[id]})`);
	}

	for (const element of root.querySelectorAll("[data-edge-id]")) {
		const id = element.getAttribute("data-edge-id") as string;
		const link = layout.value.links.find((item) => item.id === id);

		if (!link || (!offsets[link.sourceId] && !offsets[link.targetId])) {
			continue;
		}

		applyRibbonDrawing(element, buildRibbonDrawing(link, yById[link.sourceId], yById[link.targetId], currentLook.value, hashSeed(props.seed, link.id)));
	}
}

/**
 * 打开节点名称或连线数值的原地编辑
 * @param id 节点或连线 id
 */
function editText(id: string): void {
	const node = layout.value.nodeById[id];

	if (node) {
		let rawLabel = "";

		for (const item of data.value.nodes || []) {
			if (item.id === id) {
				rawLabel = String(item.label);
			}
		}

		const width = Math.max(EDITOR_MIN_WIDTH, node.nameBlock.width + EDITOR_PADDING);
		const centerX = (node.anchor === "start" ? node.x + node.labelX + node.nameBlock.width / HALF : node.x + node.labelX - node.nameBlock.width / HALF) + (node.anchor === "end" && node.labelMode === "inline" ? -node.valueBlock.width - INLINE_GAP : 0);

		openEditor({
			box: {
				x: centerX - width / HALF,
				y: node.y + node.labelY,
				width,
				height: Math.max(EDITOR_HEIGHT, node.nameBlock.height),
			},
			value: rawLabel,
			fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
			isSketch: currentLook.value === "sketch",
			onCommit: (value: string) => {
				updateNodeLabel(id, value.trim());
			},
		});

		return;
	}

	const link = layout.value.links.find((item) => item.id === id);

	if (!link) {
		return;
	}

	const drawing = drawings.value[id];

	openEditor({
		box: {
			x: drawing.midX - EDITOR_WIDTH / HALF,
			y: drawing.midY - EDITOR_HEIGHT / HALF,
			width: EDITOR_WIDTH,
			height: EDITOR_HEIGHT,
		},
		value: String(link.value),
		fontSize: currentLook.value === "sketch" ? VALUE_OPTIONS.sketchSize : VALUE_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateLinkValue(id, Number(value.trim()));
		},
	});
}

/**
 * 修改节点名称，内容未变化时不提交
 * @param id 节点 id
 * @param label 新名称
 */
function updateNodeLabel(id: string, label: string): void {
	const nodes: SankeyNode[] = [];
	let isChanged = false;

	for (const node of data.value.nodes || []) {
		if (node.id === id && String(node.label) !== label) {
			isChanged = true;
			nodes.push({
				...node,
				label,
			});
			continue;
		}

		nodes.push(node);
	}

	if (isChanged) {
		commit({
			...data.value,
			nodes,
		});
	}
}

/**
 * 修改连线数值，非正数不提交
 * @param id 连线 id
 * @param value 新数值
 */
function updateLinkValue(id: string, value: number): void {
	if (!Number.isFinite(value) || value <= 0) {
		return;
	}

	const links: SankeyLink[] = [];
	let isChanged = false;

	for (const link of data.value.links || []) {
		if (link.id === id && link.value !== value) {
			isChanged = true;
			links.push({
				...link,
				value,
			});
			continue;
		}

		links.push(link);
	}

	if (isChanged) {
		commit({
			...data.value,
			links,
		});
	}
}

/**
 * 新增一个无连线的节点并进入名称编辑
 */
function addNode(): void {
	const id = createDiagramId("node");

	pendingEdit = {
		kind: "node",
		id,
	};
	commit({
		...data.value,
		nodes: [...(data.value.nodes || []), {
			id,
			label: NEW_NODE_LABEL,
		}],
	});
	setSelection([id]);
}

/**
 * 把画布视口重置为初始值，桑基图不平移缩放
 */
function resetViewport(): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const viewport = controller.getViewport();

	if (viewport.x !== 0 || viewport.y !== 0 || viewport.zoom !== 1) {
		controller.setViewport({
			x: 0,
			y: 0,
			zoom: 1,
		});
	}
}

onMounted(() => {
	const root = rootRef.value;

	if (root) {
		const measure = (): void => {
			rootSize.value = {
				width: root.clientWidth,
				height: root.clientHeight,
			};
		};

		measure();

		if (typeof ResizeObserver !== "undefined") {
			const observer = new ResizeObserver(measure);

			observer.observe(root);

			onBeforeUnmount(() => {
				observer.disconnect();
			});
		}
	}

	const svg = svgRef.value;

	if (svg && root) {
		/**
		 * 拦截画布按下：只把节点拖动、连接点与 Shift 框选交给控制器，不平移画布
		 * @param event 指针事件
		 */
		const handlePointerDown = (event: PointerEvent): void => {
			const target = event.target as Element | null;

			if (!target || event.button !== 0) {
				return;
			}

			const nodeId = target.closest("[data-node-id]")?.getAttribute("data-node-id");

			if (props.editable && (nodeId || event.shiftKey)) {
				return;
			}

			event.stopPropagation();
			event.preventDefault();
			root.focus({
				preventScroll: true,
			});

			if (!props.editable) {
				return;
			}

			const linkId = target.closest("[data-edge-id]")?.getAttribute("data-edge-id");

			if (linkId) {
				setSelection(event.shiftKey ? toggleId(selection.value, linkId) : [linkId]);
			} else {
				setSelection([]);
			}
		};

		/**
		 * 按指针位置更新节点或连线悬停
		 * @param event 指针事件
		 */
		const handlePointerMove = (event: PointerEvent): void => {
			if (root.classList.contains("is-dragging") || root.classList.contains("is-connecting")) {
				return;
			}

			const target = event.target as Element | null;
			const nodeElement = target ? target.closest("[data-node-id]") : null;
			const linkElement = target ? target.closest("[data-edge-id]") : null;

			if (nodeElement) {
				hover.value = {
					node: nodeElement.getAttribute("data-node-id"),
					link: null,
				};
			} else if (linkElement) {
				hover.value = {
					node: null,
					link: linkElement.getAttribute("data-edge-id"),
				};
			} else {
				hover.value = {
					node: null,
					link: null,
				};
			}
		};

		/**
		 * 指针离开画布时取消悬停
		 */
		const handlePointerLeave = (): void => {
			hover.value = {
				node: null,
				link: null,
			};
		};

		/**
		 * 阻止 Ctrl 滚轮缩放画布
		 * @param event 滚轮事件
		 */
		const handleWheel = (event: WheelEvent): void => {
			if (event.ctrlKey || event.metaKey) {
				event.stopPropagation();
			}
		};

		svg.addEventListener("pointerdown", handlePointerDown);
		svg.addEventListener("pointermove", handlePointerMove);
		svg.addEventListener("pointerleave", handlePointerLeave);
		svg.addEventListener("wheel", handleWheel);

		onBeforeUnmount(() => {
			svg.removeEventListener("pointerdown", handlePointerDown);
			svg.removeEventListener("pointermove", handlePointerMove);
			svg.removeEventListener("pointerleave", handlePointerLeave);
			svg.removeEventListener("wheel", handleWheel);
		});
	}

	resetViewport();
});

onUpdated(() => {
	resetViewport();

	const pending = pendingEdit;

	if (!pending) {
		return;
	}

	const exists = pending.kind === "node" ? layout.value.nodes.some((node) => node.id === pending.id) : layout.value.links.some((link) => link.id === pending.id);

	pendingEdit = null;

	if (exists) {
		editText(pending.id);
	}
});

defineExpose(useDiagramExport(rootRef, "桑基图"));
</script>
