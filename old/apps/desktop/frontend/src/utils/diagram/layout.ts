/**
 * 图示的自动布局：节点图的分层布局与思维导图、组织结构图使用的树布局
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramLayeredEdge, DiagramLayeredNode, DiagramLayeredOptions, DiagramLayeredResult, DiagramPoint, DiagramTreeDirection, DiagramTreeNode, DiagramTreeOptions, DiagramTreeResult } from "@/types";

interface LayerItem {
	id: string;
	isDummy: boolean;
	crossSize: number;
	mainSize: number;
	rank: number;
}

interface LayerLink {
	upper: string;
	lower: string;
}

interface PoolBlock {
	value: number;
	weight: number;
	count: number;
}

const HALF = 2;

const ORDER_SWEEPS = 12;

const COORDINATE_ROUNDS = 8;

const TRANSPOSE_PASSES = 4;

// 长连线经过的虚拟节点之间对齐权重，使长连线成直线
const DUMMY_CHAIN_WEIGHT = 8;

const DUMMY_LINK_WEIGHT = 2;

const DUMMY_WEIGHT = 0.5;

const AVOID_ROUNDS = 4;

const DUMMY_PREFIX = "\u0000dummy:";

/**
 * 用深度优先遍历找出构成环的回边，返回需要反转的连线序号
 */
function findBackEdges(ids: string[], links: Array<{ from: string; to: string; index: number }>): Set<number> {
	const outgoing = new Map<string, Array<{ to: string; index: number }>>();
	const states = new Map<string, number>();
	const reversed = new Set<number>();
	const STATE_ACTIVE = 1;
	const STATE_DONE = 2;

	for (const id of ids) {
		outgoing.set(id, []);
	}

	for (const link of links) {
		outgoing.get(link.from)?.push({
			to: link.to,
			index: link.index,
		});
	}

	for (const startId of ids) {
		if (states.has(startId)) {
			continue;
		}

		const stack: Array<{ id: string; cursor: number }> = [
			{
				id: startId,
				cursor: 0,
			},
		];

		states.set(startId, STATE_ACTIVE);

		while (stack.length) {
			const frame = stack[stack.length - 1];
			const targets = outgoing.get(frame.id) || [];

			if (frame.cursor >= targets.length) {
				states.set(frame.id, STATE_DONE);
				stack.pop();
				continue;
			}

			const target = targets[frame.cursor];
			frame.cursor++;
			const targetState = states.get(target.to);

			if (targetState === STATE_ACTIVE) {
				reversed.add(target.index);
				continue;
			}

			if (targetState === undefined) {
				states.set(target.to, STATE_ACTIVE);
				stack.push({
					id: target.to,
					cursor: 0,
				});
			}
		}
	}

	return reversed;
}

/**
 * 按最长路径分层，没有前驱的节点再下移到紧挨其后继的上一层
 */
function assignRanks(ids: string[], links: LayerLink[]): Map<string, number> {
	const predecessors = new Map<string, string[]>();
	const successors = new Map<string, string[]>();
	const inDegree = new Map<string, number>();
	const ranks = new Map<string, number>();

	for (const id of ids) {
		predecessors.set(id, []);
		successors.set(id, []);
		inDegree.set(id, 0);
	}

	for (const link of links) {
		successors.get(link.upper)?.push(link.lower);
		predecessors.get(link.lower)?.push(link.upper);
		inDegree.set(link.lower, (inDegree.get(link.lower) || 0) + 1);
	}

	const queue: string[] = [];
	const order: string[] = [];

	for (const id of ids) {
		if (inDegree.get(id) === 0) {
			queue.push(id);
			ranks.set(id, 0);
		}
	}

	for (let cursor = 0; cursor < queue.length; cursor++) {
		const id = queue[cursor];
		order.push(id);

		for (const next of successors.get(id) || []) {
			ranks.set(next, Math.max(ranks.get(next) || 0, (ranks.get(id) || 0) + 1));
			inDegree.set(next, (inDegree.get(next) || 0) - 1);

			if (inDegree.get(next) === 0) {
				queue.push(next);
			}
		}
	}

	for (let index = order.length - 1; index >= 0; index--) {
		const id = order[index];
		const nextIds = successors.get(id) || [];

		if ((predecessors.get(id) || []).length || !nextIds.length) {
			continue;
		}

		let nearest = Number.POSITIVE_INFINITY;

		for (const next of nextIds) {
			nearest = Math.min(nearest, ranks.get(next) || 0);
		}

		ranks.set(id, Math.max(0, nearest - 1));
	}

	return ranks;
}

/**
 * 用树状数组统计两层之间的连线交叉数
 */
function countCrossings(links: LayerLink[], upperIndex: Map<string, number>, lowerIndex: Map<string, number>, lowerCount: number): number {
	const pairs: Array<[number, number]> = [];

	for (const link of links) {
		pairs.push([upperIndex.get(link.upper) || 0, lowerIndex.get(link.lower) || 0]);
	}

	pairs.sort((left, right) => left[0] - right[0] || left[1] - right[1]);
	const tree = new Array<number>(lowerCount + 1).fill(0);
	let crossings = 0;
	let seen = 0;

	for (const pair of pairs) {
		let notGreater = 0;

		for (let position = pair[1] + 1; position > 0; position -= position & -position) {
			notGreater += tree[position];
		}

		crossings += seen - notGreater;
		seen++;

		for (let position = pair[1] + 1; position <= lowerCount; position += position & -position) {
			tree[position]++;
		}
	}

	return crossings;
}

/**
 * 建立每层节点 id 到序号的索引
 */
function buildIndex(layer: LayerItem[]): Map<string, number> {
	const index = new Map<string, number>();

	for (const [position, item] of layer.entries()) {
		index.set(item.id, position);
	}

	return index;
}

/**
 * 统计全部相邻层之间的交叉总数
 */
function countAllCrossings(layers: LayerItem[][], linksByRank: LayerLink[][]): number {
	let total = 0;

	for (let rank = 0; rank + 1 < layers.length; rank++) {
		total += countCrossings(linksByRank[rank], buildIndex(layers[rank]), buildIndex(layers[rank + 1]), layers[rank + 1].length);
	}

	return total;
}

/**
 * 按相邻层邻居序号的平均值重排一层，没有邻居的节点保持原位置
 */
function sortLayerByBarycenter(layer: LayerItem[], neighbors: Map<string, string[]>, neighborIndex: Map<string, number>): LayerItem[] {
	const scored: Array<{ item: LayerItem; score: number; position: number }> = [];

	for (const [position, item] of layer.entries()) {
		const ids = neighbors.get(item.id) || [];
		let sum = 0;
		let count = 0;

		for (const id of ids) {
			const index = neighborIndex.get(id);

			if (index === undefined) {
				continue;
			}

			sum += index;
			count++;
		}

		scored.push({
			item,
			score: count ? sum / count : position,
			position,
		});
	}

	scored.sort((left, right) => left.score - right.score || left.position - right.position);
	const sorted: LayerItem[] = [];

	for (const entry of scored) {
		sorted.push(entry.item);
	}

	return sorted;
}

/**
 * 保序回归：在不改变顺序的前提下求与期望值平方误差最小的非降序列
 */
function poolAdjacentViolators(values: number[], weights: number[]): number[] {
	const blocks: PoolBlock[] = [];

	for (const [index, value] of values.entries()) {
		blocks.push({
			value,
			weight: weights[index],
			count: 1,
		});

		while (blocks.length > 1 && blocks[blocks.length - HALF].value > blocks[blocks.length - 1].value) {
			const last = blocks.pop() as PoolBlock;
			const previous = blocks[blocks.length - 1];
			const weight = previous.weight + last.weight;
			previous.value = (previous.value * previous.weight + last.value * last.weight) / weight;
			previous.weight = weight;
			previous.count += last.count;
		}
	}

	const result: number[] = [];

	for (const block of blocks) {
		for (let step = 0; step < block.count; step++) {
			result.push(block.value);
		}
	}

	return result;
}

/**
 * 计算一层内相邻两项的最小中心距，虚拟节点之间使用半个间距
 */
function getSeparation(left: LayerItem, right: LayerItem, nodeGap: number): number {
	const gap = left.isDummy || right.isDummy ? nodeGap / HALF : nodeGap;

	return (left.crossSize + right.crossSize) / HALF + gap;
}

/**
 * 按期望中心放置一层，保持顺序与最小间距
 */
function placeLayer(layer: LayerItem[], desired: number[], nodeGap: number): number[] {
	const offsets: number[] = [];
	const targets: number[] = [];
	const weights: number[] = [];
	let offset = 0;

	for (const [index, item] of layer.entries()) {
		if (index > 0) {
			offset += getSeparation(layer[index - 1], item, nodeGap);
		}

		offsets.push(offset);
		targets.push(desired[index] - offset);
		weights.push(item.isDummy ? DUMMY_WEIGHT : 1);
	}

	const fitted = poolAdjacentViolators(targets, weights);
	const placed: number[] = [];

	for (const [index, value] of fitted.entries()) {
		placed.push(value + offsets[index]);
	}

	return placed;
}

/**
 * 读取一层每项按相邻层邻居中心的加权期望位置：虚拟节点之间权重最高，使长连线拉直；没有邻居时保持当前位置
 */
function getDesiredCenters(layer: LayerItem[], neighborMaps: Array<Map<string, string[]>>, centers: Map<string, number>, itemById: Map<string, LayerItem>): number[] {
	const desired: number[] = [];

	for (const item of layer) {
		let sum = 0;
		let total = 0;

		for (const neighbors of neighborMaps) {
			for (const id of neighbors.get(item.id) || []) {
				const center = centers.get(id);
				const neighbor = itemById.get(id);

				if (center === undefined || !neighbor) {
					continue;
				}

				let weight = 1;

				if (item.isDummy && neighbor.isDummy) {
					weight = DUMMY_CHAIN_WEIGHT;
				} else if (item.isDummy || neighbor.isDummy) {
					weight = DUMMY_LINK_WEIGHT;
				}

				sum += center * weight;
				total += weight;
			}
		}

		desired.push(total ? sum / total : centers.get(item.id) || 0);
	}

	return desired;
}

/**
 * 统计相邻两项按当前顺序排列时与上下层连线的交叉数
 */
function countPairCrossings(left: string, right: string, neighborMaps: Array<Map<string, string[]>>, indexes: Array<Map<string, number> | null>): number {
	let crossings = 0;

	for (const [mapIndex, neighbors] of neighborMaps.entries()) {
		const index = indexes[mapIndex];

		if (!index) {
			continue;
		}

		for (const leftNeighbor of neighbors.get(left) || []) {
			for (const rightNeighbor of neighbors.get(right) || []) {
				if ((index.get(leftNeighbor) || 0) > (index.get(rightNeighbor) || 0)) {
					crossings++;
				}
			}
		}
	}

	return crossings;
}

/**
 * 相邻交换：交换同层相邻两项能减少交叉时交换，重复到没有改进
 */
function transposeLayers(layers: LayerItem[][], upperNeighbors: Map<string, string[]>, lowerNeighbors: Map<string, string[]>): LayerItem[][] {
	const result: LayerItem[][] = [];
	const neighborMaps = [upperNeighbors, lowerNeighbors];

	for (const layer of layers) {
		result.push(layer.slice());
	}

	for (let pass = 0; pass < TRANSPOSE_PASSES; pass++) {
		let isImproved = false;

		for (let rank = 0; rank < result.length; rank++) {
			const layer = result[rank];
			const indexes = [rank > 0 ? buildIndex(result[rank - 1]) : null, rank + 1 < result.length ? buildIndex(result[rank + 1]) : null];

			for (let position = 0; position + 1 < layer.length; position++) {
				const left = layer[position];
				const right = layer[position + 1];
				const before = countPairCrossings(left.id, right.id, neighborMaps, indexes);
				const after = countPairCrossings(right.id, left.id, neighborMaps, indexes);

				if (after < before) {
					layer[position] = right;
					layer[position + 1] = left;
					isImproved = true;
				}
			}
		}

		if (!isImproved) {
			break;
		}
	}

	return result;
}

/**
 * 判断两个区间在留出间距后是否重叠
 */
function isOverlapping(startA: number, sizeA: number, startB: number, sizeB: number, gap: number): boolean {
	return startA < startB + sizeB + gap && startB < startA + sizeA + gap;
}

/**
 * 分层布局：去环、最长路径分层、重心法排序与坐标分配；带 position 的节点固定，其余节点避开它
 */
export function layoutLayered(nodes: DiagramLayeredNode[], edges: DiagramLayeredEdge[], options: DiagramLayeredOptions): DiagramLayeredResult {
	const isVertical = options.direction !== "LR";
	const nodeById = new Map<string, DiagramLayeredNode>();
	const ids: string[] = [];

	for (const node of nodes) {
		if (nodeById.has(node.id)) {
			continue;
		}

		nodeById.set(node.id, node);
		ids.push(node.id);
	}

	const validLinks: Array<{ from: string; to: string; index: number }> = [];

	for (const [index, edge] of edges.entries()) {
		if (edge.from === edge.to || !nodeById.has(edge.from) || !nodeById.has(edge.to)) {
			continue;
		}

		validLinks.push({
			from: edge.from,
			to: edge.to,
			index,
		});
	}

	const reversed = findBackEdges(ids, validLinks);
	const dagLinks: LayerLink[] = [];
	const linkKeys = new Set<string>();

	for (const link of validLinks) {
		const upper = reversed.has(link.index) ? link.to : link.from;
		const lower = reversed.has(link.index) ? link.from : link.to;
		const key = `${upper}\u0000${lower}`;

		if (linkKeys.has(key)) {
			continue;
		}

		linkKeys.add(key);
		dagLinks.push({
			upper,
			lower,
		});
	}

	const rankById = assignRanks(ids, dagLinks);
	const layers: LayerItem[][] = [];
	const itemById = new Map<string, LayerItem>();

	/**
	 * 把一项放入所在层
	 */
	const addItem = (item: LayerItem): void => {
		while (layers.length <= item.rank) {
			layers.push([]);
		}

		layers[item.rank].push(item);
		itemById.set(item.id, item);
	};

	for (const id of ids) {
		const node = nodeById.get(id) as DiagramLayeredNode;

		addItem({
			id,
			isDummy: false,
			crossSize: isVertical ? node.width : node.height,
			mainSize: isVertical ? node.height : node.width,
			rank: rankById.get(id) || 0,
		});
	}

	const linksByRank: LayerLink[][] = [];

	for (let rank = 0; rank < layers.length; rank++) {
		linksByRank.push([]);
	}

	let dummyCount = 0;
	const chains = new Map<string, string[]>();

	for (const link of dagLinks) {
		const upperRank = rankById.get(link.upper) || 0;
		const lowerRank = rankById.get(link.lower) || 0;
		let previous = link.upper;
		const chain: string[] = [];

		chains.set(`${link.upper}\u0000${link.lower}`, chain);

		for (let rank = upperRank + 1; rank < lowerRank; rank++) {
			const dummyId = `${DUMMY_PREFIX}${dummyCount}`;
			dummyCount++;
			chain.push(dummyId);
			addItem({
				id: dummyId,
				isDummy: true,
				crossSize: 0,
				mainSize: 0,
				rank,
			});
			linksByRank[rank - 1].push({
				upper: previous,
				lower: dummyId,
			});
			previous = dummyId;
		}

		linksByRank[Math.max(0, lowerRank - 1)].push({
			upper: previous,
			lower: link.lower,
		});
	}

	const upperNeighbors = new Map<string, string[]>();
	const lowerNeighbors = new Map<string, string[]>();

	for (const rankLinks of linksByRank) {
		for (const link of rankLinks) {
			if (!upperNeighbors.has(link.lower)) {
				upperNeighbors.set(link.lower, []);
			}

			if (!lowerNeighbors.has(link.upper)) {
				lowerNeighbors.set(link.upper, []);
			}

			upperNeighbors.get(link.lower)?.push(link.upper);
			lowerNeighbors.get(link.upper)?.push(link.lower);
		}
	}

	for (let rank = 1; rank < layers.length; rank++) {
		layers[rank] = sortLayerByBarycenter(layers[rank], upperNeighbors, buildIndex(layers[rank - 1]));
	}

	let bestLayers = layers.slice();
	let bestCrossings = countAllCrossings(layers, linksByRank);

	for (let sweep = 0; sweep < ORDER_SWEEPS && bestCrossings > 0; sweep++) {
		if (sweep % HALF === 0) {
			for (let rank = 1; rank < layers.length; rank++) {
				layers[rank] = sortLayerByBarycenter(layers[rank], upperNeighbors, buildIndex(layers[rank - 1]));
			}
		} else {
			for (let rank = layers.length - HALF; rank >= 0; rank--) {
				layers[rank] = sortLayerByBarycenter(layers[rank], lowerNeighbors, buildIndex(layers[rank + 1]));
			}
		}

		const crossings = countAllCrossings(layers, linksByRank);

		if (crossings < bestCrossings) {
			bestCrossings = crossings;
			bestLayers = layers.slice();
		}
	}

	const transposed = transposeLayers(bestLayers, upperNeighbors, lowerNeighbors);

	if (countAllCrossings(transposed, linksByRank) <= bestCrossings) {
		bestLayers = transposed;
	}

	const centers = new Map<string, number>();

	for (const layer of bestLayers) {
		let cursor = 0;
		const starts: number[] = [];

		for (const [index, item] of layer.entries()) {
			if (index > 0) {
				cursor += getSeparation(layer[index - 1], item, options.nodeGap);
			}

			starts.push(cursor);
		}

		for (const [index, item] of layer.entries()) {
			centers.set(item.id, starts[index] - cursor / HALF);
		}
	}

	for (let round = 0; round <= COORDINATE_ROUNDS; round++) {
		const isDown = round % HALF === 0;
		let neighborMaps = isDown ? [upperNeighbors] : [lowerNeighbors];

		if (round === COORDINATE_ROUNDS) {
			neighborMaps = [upperNeighbors, lowerNeighbors];
		}

		for (let step = 0; step < bestLayers.length; step++) {
			const rank = isDown ? step : bestLayers.length - 1 - step;
			const layer = bestLayers[rank];
			const desired = getDesiredCenters(layer, neighborMaps, centers, itemById);
			const placed = placeLayer(layer, desired, options.nodeGap);

			for (const [index, item] of layer.entries()) {
				centers.set(item.id, placed[index]);
			}
		}
	}

	const rankStarts: number[] = [];
	const rankSizes: number[] = [];
	let mainCursor = 0;

	for (const layer of bestLayers) {
		let size = 0;

		for (const item of layer) {
			size = Math.max(size, item.mainSize);
		}

		rankStarts.push(mainCursor);
		rankSizes.push(size);
		mainCursor += size + options.rankGap;
	}

	let minCross = Number.POSITIVE_INFINITY;

	for (const id of ids) {
		const item = itemById.get(id) as LayerItem;
		minCross = Math.min(minCross, (centers.get(id) || 0) - item.crossSize / HALF);
	}

	if (!Number.isFinite(minCross)) {
		minCross = 0;
	}

	const positions: Record<string, DiagramPoint> = {};
	const ranks: Record<string, number> = {};

	for (const id of ids) {
		const item = itemById.get(id) as LayerItem;
		const crossStart = (centers.get(id) || 0) - item.crossSize / HALF - minCross;
		const mainStart = rankStarts[item.rank] + (rankSizes[item.rank] - item.mainSize) / HALF;

		ranks[id] = item.rank;
		positions[id] = isVertical ? {
			x: crossStart,
			y: mainStart,
		} : {
			x: mainStart,
			y: crossStart,
		};
	}

	applyFixedPositions(ids, nodeById, bestLayers, positions, isVertical, options.nodeGap);

	const waypoints: Record<number, DiagramPoint[]> = {};

	/**
	 * 计算第 rank 层与下一层之间空隙中线在主轴上的坐标
	 */
	const getGapMiddle = (rank: number): number => rankStarts[rank] + rankSizes[rank] + options.rankGap / HALF;

	for (const link of validLinks) {
		const isReversed = reversed.has(link.index);
		const upper = isReversed ? link.to : link.from;
		const lower = isReversed ? link.from : link.to;
		const chain = chains.get(`${upper}\u0000${lower}`) || [];

		if (!chain.length) {
			continue;
		}

		const points: DiagramPoint[] = [];

		for (const dummyId of chain) {
			const item = itemById.get(dummyId) as LayerItem;
			const cross = (centers.get(dummyId) || 0) - minCross;

			for (const main of [getGapMiddle(item.rank - 1), getGapMiddle(item.rank)]) {
				points.push(isVertical ? {
					x: cross,
					y: main,
				} : {
					x: main,
					y: cross,
				});
			}
		}

		if (isReversed) {
			points.reverse();
		}

		waypoints[link.index] = points;
	}

	const reversedEdges: number[] = [];

	for (const index of reversed) {
		reversedEdges.push(index);
	}

	reversedEdges.sort((left, right) => left - right);

	return {
		positions,
		ranks,
		reversedEdges,
		waypoints,
	};
}

/**
 * 把带 position 的节点固定到指定位置，同层自动节点沿交叉轴右移避开固定节点
 */
function applyFixedPositions(ids: string[], nodeById: Map<string, DiagramLayeredNode>, layers: LayerItem[][], positions: Record<string, DiagramPoint>, isVertical: boolean, nodeGap: number): void {
	const fixedIds: string[] = [];

	for (const id of ids) {
		const position = nodeById.get(id)?.position;

		if (position && Number.isFinite(position.x) && Number.isFinite(position.y)) {
			positions[id] = {
				x: position.x,
				y: position.y,
			};
			fixedIds.push(id);
		}
	}

	if (!fixedIds.length) {
		return;
	}

	const crossKey = isVertical ? "x" : "y";
	const mainKey = isVertical ? "y" : "x";
	const crossSizeKey = isVertical ? "width" : "height";
	const mainSizeKey = isVertical ? "height" : "width";

	for (let round = 0; round < AVOID_ROUNDS; round++) {
		let hasShift = false;

		for (const layer of layers) {
			const autoIds: string[] = [];

			for (const item of layer) {
				if (!item.isDummy && !fixedIds.includes(item.id)) {
					autoIds.push(item.id);
				}
			}

			autoIds.sort((left, right) => positions[left][crossKey] - positions[right][crossKey]);

			for (const [index, id] of autoIds.entries()) {
				const node = nodeById.get(id) as DiagramLayeredNode;
				const position = positions[id];

				if (index > 0) {
					const previousId = autoIds[index - 1];
					const previousEnd = positions[previousId][crossKey] + (nodeById.get(previousId) as DiagramLayeredNode)[crossSizeKey] + nodeGap;

					if (position[crossKey] < previousEnd) {
						position[crossKey] = previousEnd;
						hasShift = true;
					}
				}

				for (const fixedId of fixedIds) {
					const fixedNode = nodeById.get(fixedId) as DiagramLayeredNode;
					const fixed = positions[fixedId];
					const isMainOverlap = isOverlapping(position[mainKey], node[mainSizeKey], fixed[mainKey], fixedNode[mainSizeKey], nodeGap / HALF);
					const isCrossOverlap = isOverlapping(position[crossKey], node[crossSizeKey], fixed[crossKey], fixedNode[crossSizeKey], nodeGap / HALF);

					if (isMainOverlap && isCrossOverlap) {
						position[crossKey] = fixed[crossKey] + fixedNode[crossSizeKey] + nodeGap;
						hasShift = true;
					}
				}
			}
		}

		if (!hasShift) {
			return;
		}
	}
}

/**
 * 树布局：同一深度对齐，父节点居中于子节点；isBalanced 时根节点的子树左右分布；带 position 的子树作为自由节点放到指定位置
 */
export function layoutTree(nodes: DiagramTreeNode[], options: DiagramTreeOptions): DiagramTreeResult {
	const nodeById = new Map<string, DiagramTreeNode>();
	const ids: string[] = [];

	for (const node of nodes) {
		if (nodeById.has(node.id)) {
			continue;
		}

		nodeById.set(node.id, node);
		ids.push(node.id);
	}

	const children = new Map<string, string[]>();
	const roots: string[] = [];

	for (const id of ids) {
		children.set(id, []);
	}

	for (const id of ids) {
		const parentId = (nodeById.get(id) as DiagramTreeNode).parentId;

		if (parentId && parentId !== id && nodeById.has(parentId)) {
			children.get(parentId)?.push(id);
		} else {
			roots.push(id);
		}
	}

	const positions: Record<string, DiagramPoint> = {};
	const depths: Record<string, number> = {};
	const sides: Record<string, DiagramTreeDirection> = {};
	const visited = new Set<string>();
	const freeRoots: string[] = [];

	/**
	 * 判断节点在指定方向上是否沿竖直方向展开
	 */
	const isVerticalDirection = (direction: DiagramTreeDirection): boolean => direction === "TB";

	/**
	 * 读取节点在交叉轴与主轴上的尺寸
	 */
	const getSizes = (id: string, direction: DiagramTreeDirection): { cross: number; main: number } => {
		const node = nodeById.get(id) as DiagramTreeNode;

		return isVerticalDirection(direction) ? {
			cross: node.width,
			main: node.height,
		} : {
			cross: node.height,
			main: node.width,
		};
	};

	/**
	 * 读取参与布局的子节点：跳过自由子树与已访问节点
	 */
	const getPlacedChildren = (id: string): string[] => {
		const placed: string[] = [];

		for (const childId of children.get(id) || []) {
			if (visited.has(childId)) {
				continue;
			}

			if (nodeById.get(childId)?.position) {
				freeRoots.push(childId);
				continue;
			}

			placed.push(childId);
		}

		return placed;
	};

	/**
	 * 按方向布局一组兄弟子树，返回各节点相对坐标：cross 为交叉轴中心，depth 为相对深度
	 */
	const layoutBranches = (branchIds: string[], direction: DiagramTreeDirection, baseDepth: number): Map<string, { cross: number; depth: number }> => {
		const placements = new Map<string, { cross: number; depth: number }>();
		const extents = new Map<string, number>();
		const childLists = new Map<string, string[]>();

		/**
		 * 计算子树在交叉轴上占用的长度
		 */
		const measure = (id: string): number => {
			visited.add(id);
			const placedChildren = getPlacedChildren(id);
			let total = 0;

			childLists.set(id, placedChildren);

			for (const [index, childId] of placedChildren.entries()) {
				total += measure(childId) + (index > 0 ? options.siblingGap : 0);
			}

			const extent = Math.max(getSizes(id, direction).cross, total);

			extents.set(id, extent);

			return extent;
		};

		/**
		 * 从交叉轴起点放置子树
		 */
		const place = (id: string, start: number, depth: number): void => {
			const extent = extents.get(id) || 0;
			const center = start + extent / HALF;
			const placedChildren = childLists.get(id) || [];
			let childrenTotal = 0;

			placements.set(id, {
				cross: center,
				depth,
			});

			for (const [index, childId] of placedChildren.entries()) {
				childrenTotal += (extents.get(childId) || 0) + (index > 0 ? options.siblingGap : 0);
			}

			let cursor = center - childrenTotal / HALF;

			for (const childId of placedChildren) {
				place(childId, cursor, depth + 1);
				cursor += (extents.get(childId) || 0) + options.siblingGap;
			}
		};

		let total = 0;

		for (const [index, id] of branchIds.entries()) {
			total += measure(id) + (index > 0 ? options.siblingGap : 0);
		}

		let cursor = -total / HALF;

		for (const id of branchIds) {
			place(id, cursor, baseDepth);
			cursor += (extents.get(id) || 0) + options.siblingGap;
		}

		return placements;
	};

	/**
	 * 把一侧子树的相对坐标转换为左上角坐标：同一深度在主轴上对齐
	 */
	const applyBranches = (placements: Map<string, { cross: number; depth: number }>, direction: DiagramTreeDirection, mainOrigin: number, crossOrigin: number): void => {
		const levelSizes: number[] = [];

		for (const [id, placement] of placements) {
			while (levelSizes.length <= placement.depth) {
				levelSizes.push(0);
			}

			levelSizes[placement.depth] = Math.max(levelSizes[placement.depth], getSizes(id, direction).main);
		}

		const levelStarts: number[] = [];
		let cursor = 0;

		for (const size of levelSizes) {
			levelStarts.push(cursor);
			cursor += size + options.levelGap;
		}

		for (const [id, placement] of placements) {
			const sizes = getSizes(id, direction);
			const crossStart = crossOrigin + placement.cross - sizes.cross / HALF;
			let mainStart = mainOrigin + levelStarts[placement.depth];

			if (direction === "RL") {
				mainStart = mainOrigin - levelStarts[placement.depth] - sizes.main;
			}

			positions[id] = isVerticalDirection(direction) ? {
				x: crossStart,
				y: mainStart,
			} : {
				x: mainStart,
				y: crossStart,
			};
			sides[id] = direction;
		}
	};

	/**
	 * 布局以 rootId 为根的整棵树，根节点左上角位于原点
	 */
	const layoutRoot = (rootId: string, forcedDirection: DiagramTreeDirection | null): void => {
		const rootNode = nodeById.get(rootId) as DiagramTreeNode;
		const direction = forcedDirection || options.direction;

		if (options.isBalanced && direction !== "TB" && !forcedDirection) {
			visited.add(rootId);
			const branchIds = getPlacedChildren(rootId);
			const weights: number[] = [];
			let totalWeight = 0;

			for (const childId of branchIds) {
				const weight = countSubtree(childId, children);
				weights.push(weight);
				totalWeight += weight;
			}

			const rightIds: string[] = [];
			const leftIds: string[] = [];
			let accumulated = 0;

			for (const [index, childId] of branchIds.entries()) {
				if (accumulated < totalWeight / HALF || !rightIds.length) {
					rightIds.push(childId);
					accumulated += weights[index];
				} else {
					leftIds.push(childId);
				}
			}

			positions[rootId] = {
				x: 0,
				y: 0,
			};
			sides[rootId] = options.direction;
			applyBranches(layoutBranches(rightIds, "LR", 0), "LR", rootNode.width + options.levelGap, rootNode.height / HALF);
			applyBranches(layoutBranches(leftIds, "RL", 0), "RL", -options.levelGap, rootNode.height / HALF);

			return;
		}

		const rootPlacements = layoutBranches([rootId], direction, 0);
		const rootCross = rootPlacements.get(rootId)?.cross || 0;
		const rootSizes = getSizes(rootId, direction);
		let mainOrigin = 0;

		if (direction === "RL") {
			mainOrigin = rootSizes.main;
		}

		applyBranches(rootPlacements, direction, mainOrigin, rootSizes.cross / HALF - rootCross);
	};

	/**
	 * 计算一棵树已放置节点的外接矩形
	 */
	const getBounds = (treeIds: string[]): { minX: number; minY: number; maxX: number; maxY: number } => {
		const bounds = {
			minX: Number.POSITIVE_INFINITY,
			minY: Number.POSITIVE_INFINITY,
			maxX: Number.NEGATIVE_INFINITY,
			maxY: Number.NEGATIVE_INFINITY,
		};

		for (const id of treeIds) {
			const node = nodeById.get(id) as DiagramTreeNode;
			const position = positions[id];

			bounds.minX = Math.min(bounds.minX, position.x);
			bounds.minY = Math.min(bounds.minY, position.y);
			bounds.maxX = Math.max(bounds.maxX, position.x + node.width);
			bounds.maxY = Math.max(bounds.maxY, position.y + node.height);
		}

		return bounds;
	};

	/**
	 * 平移一组节点
	 */
	const shiftIds = (treeIds: string[], deltaX: number, deltaY: number): void => {
		for (const id of treeIds) {
			positions[id] = {
				x: positions[id].x + deltaX,
				y: positions[id].y + deltaY,
			};
		}
	};

	/**
	 * 读取本轮新放置的节点 id
	 */
	const takeNewIds = (known: Set<string>): string[] => {
		const created: string[] = [];

		for (const id of Object.keys(positions)) {
			if (!known.has(id)) {
				known.add(id);
				created.push(id);
			}
		}

		return created;
	};

	const known = new Set<string>();
	let crossCursor = 0;
	const isVertical = isVerticalDirection(options.direction);

	for (const rootId of roots) {
		if (visited.has(rootId)) {
			continue;
		}

		layoutRoot(rootId, null);
		const treeIds = takeNewIds(known);
		const bounds = getBounds(treeIds);
		const rootPosition = nodeById.get(rootId)?.position;

		if (rootPosition) {
			shiftIds(treeIds, rootPosition.x - positions[rootId].x, rootPosition.y - positions[rootId].y);
			continue;
		}

		if (isVertical) {
			shiftIds(treeIds, crossCursor - bounds.minX, -bounds.minY);
			crossCursor += bounds.maxX - bounds.minX + options.siblingGap * HALF;
		} else {
			shiftIds(treeIds, -bounds.minX, crossCursor - bounds.minY);
			crossCursor += bounds.maxY - bounds.minY + options.siblingGap * HALF;
		}
	}

	for (let cursor = 0; cursor < freeRoots.length; cursor++) {
		const freeId = freeRoots[cursor];

		if (visited.has(freeId)) {
			continue;
		}

		const parentId = nodeById.get(freeId)?.parentId || "";

		layoutRoot(freeId, sides[parentId] || options.direction);
		const treeIds = takeNewIds(known);
		const freePosition = nodeById.get(freeId)?.position as DiagramPoint;

		shiftIds(treeIds, freePosition.x - positions[freeId].x, freePosition.y - positions[freeId].y);
	}

	for (const id of ids) {
		if (!positions[id]) {
			positions[id] = {
				x: 0,
				y: 0,
			};
			sides[id] = options.direction;
		}
	}

	assignDepths(ids, nodeById, depths);

	return {
		positions,
		depths,
		sides,
	};
}

/**
 * 统计子树节点数，作为左右分布的权重
 */
function countSubtree(rootId: string, children: Map<string, string[]>): number {
	const stack = [rootId];
	const seen = new Set<string>();

	while (stack.length) {
		const id = stack.pop() as string;

		if (seen.has(id)) {
			continue;
		}

		seen.add(id);

		for (const childId of children.get(id) || []) {
			stack.push(childId);
		}
	}

	return seen.size;
}

/**
 * 按父子关系计算每个节点的深度，存在环时停止向上追溯
 */
function assignDepths(ids: string[], nodeById: Map<string, DiagramTreeNode>, depths: Record<string, number>): void {
	for (const id of ids) {
		let depth = 0;
		let current = nodeById.get(id)?.parentId || null;
		const seen = new Set<string>([id]);

		while (current && nodeById.has(current) && !seen.has(current)) {
			seen.add(current);
			depth++;
			current = nodeById.get(current)?.parentId || null;
		}

		depths[id] = depth;
	}
}
