/**
 * 图示连线的走线与绘制：选择出入边、正交绕行、自连线、多条连线错开与标签位置
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import { buildChannelPoints } from "./edgeNetwork";

import { buildRectFromPoints } from "@/utils/diagram/edit";
import { castShapeRay, getBoxCenter, getShapeBorderPoint } from "@/utils/diagram/shape";
import { createRandom } from "@/utils/diagram/random";
import {
	buildRoundedPolyline,
	buildSketchCurve,
	drawArrowMarker,
	drawPolyline,
	getArrowMarkerLength,
} from "@/utils/diagram/sketch";

import type {
	DiagramArrowKind,
	DiagramBox,
	DiagramDirection,
	DiagramEdgeDrawing,
	DiagramEdgeRouteInput,
	DiagramPoint,
	DiagramPortPlan,
	DiagramShapeKind,
	DiagramSide,
} from "@/types";

interface SidePair {
	fromSide: DiagramSide;
	toSide: DiagramSide;
}

export interface DiagramParallelInfo {
	index: number;
	count: number;
}

interface CachedChannelRoute {
	fromBox: DiagramBox;
	toBox: DiagramBox;
	fromSide: DiagramSide;
	toSide: DiagramSide;
	direction: DiagramDirection;
	points: DiagramPoint[];
}

const CHANNEL_ROUTE_CACHE = new WeakMap<object, Map<string, CachedChannelRoute>>();
const CHANNEL_PLAN_CACHE = new WeakMap<object, Record<string, DiagramPortPlan>>();
let isRoutePreview = false;

/**
 * 在拖动帧内复用通道分配并跳过完整绕行搜索，松手后恢复完整走线
 */
export function runRoutePreview(callback: () => void): void {
	const previous = isRoutePreview;

	isRoutePreview = true;

	try {
		callback();
	} finally {
		isRoutePreview = previous;
	}
}

const HALF = 2;

const STUB = 14;

const MIN_MANUAL_SEGMENT_LENGTH = 1;

// 连线与非端点节点保持的最小间距
const OBSTACLE_MARGIN = 12;

const BEND_PENALTY = 10000;

const BLOCKED_PENALTY = 100000000;

const REGION_PADDING = 240;

const PARALLEL_GAP = 8;

const PORT_EDGE_ROOM = 10;

const FAR_DISTANCE = 10000;

const SIDE_TOLERANCE = 4;

const SELF_LOOP_SIZE = 26;

const SELF_LOOP_START = 0.72;

const SELF_LOOP_END = 0.28;

const ARROW_SIZE_BASE = 9;

const ARROW_SIZE_GAIN = 1.4;

const DEFAULT_STROKE_WIDTH = 1.75;

const SELF_LOOP_RADIUS = 12;

const SMOOTH_CORNER_RADIUS = 22;

const CURVE_REACH_MIN = 28;

const CURVE_REACH_MAX = 140;

const CURVE_REACH_RATIO = 0.4;

const CURVE_SAMPLES = 16;

const CATMULL_DIVISOR = 6;

const SKETCH_CURVE_SAMPLES = 5;

// 三次贝塞尔展开式中间两项的系数
const BEZIER_WEIGHT = 3;

const COORDINATE_SCALE = 100;

const CORNER_RADIUS = 6;

const EPSILON = 0.01;

const MAX_SEARCH_STEPS = 20000;

const HEADING_RIGHT = 0;

const HEADING_LEFT = 1;

const HEADING_DOWN = 2;

const HEADING_UP = 3;

const HEADING_NONE = 4;

const HEADING_COUNT = 5;


const START_LABEL_DISTANCE = 30;

const SIDE_VECTORS: Record<DiagramSide, DiagramPoint> = {
	top: {
		x: 0,
		y: -1,
	},
	right: {
		x: 1,
		y: 0,
	},
	bottom: {
		x: 0,
		y: 1,
	},
	left: {
		x: -1,
		y: 0,
	},
};

/**
 * 计算折线总长度
 */
export function getPolylineLength(points: DiagramPoint[]): number {
	let length = 0;

	for (let index = 1; index < points.length; index++) {
		length += Math.hypot(
			points[index].x - points[index - 1].x,
			points[index].y - points[index - 1].y,
		);
	}

	return length;
}

/**
 * 计算折线按长度一半处的点，用于放置连线标签
 */
export function getPolylineMidpoint(points: DiagramPoint[]): DiagramPoint {
	if (!points.length) {
		return {
			x: 0,
			y: 0,
		};
	}

	let remaining = getPolylineLength(points) / HALF;

	for (let index = 1; index < points.length; index++) {
		const start = points[index - 1];
		const end = points[index];
		const length = Math.hypot(end.x - start.x, end.y - start.y);

		if (length >= remaining && length > 0) {
			return {
				x: start.x + ((end.x - start.x) * remaining) / length,
				y: start.y + ((end.y - start.y) * remaining) / length,
			};
		}

		remaining -= length;
	}

	return points[points.length - 1];
}

/**
 * 计算沿折线前进指定距离处的点，超出总长时返回终点
 */
export function getPolylinePointAt(points: DiagramPoint[], distance: number): DiagramPoint {
	if (!points.length) {
		return {
			x: 0,
			y: 0,
		};
	}

	let remaining = distance;

	for (let index = 1; index < points.length; index++) {
		const start = points[index - 1];
		const end = points[index];
		const length = Math.hypot(end.x - start.x, end.y - start.y);

		if (length >= remaining && length > 0) {
			return {
				x: start.x + ((end.x - start.x) * remaining) / length,
				y: start.y + ((end.y - start.y) * remaining) / length,
			};
		}

		remaining -= length;
	}

	return points[points.length - 1];
}

/**
 * 去掉重复点与共线的中间点
 */
export function simplifyPolyline(points: DiagramPoint[]): DiagramPoint[] {
	const result: DiagramPoint[] = [];

	for (const point of points) {
		const last = result[result.length - 1];

		if (last && Math.abs(last.x - point.x) < EPSILON && Math.abs(last.y - point.y) < EPSILON) {
			continue;
		}

		if (result.length >= HALF) {
			const before = result[result.length - HALF];
			const isSameX = Math.abs(before.x - last.x) < EPSILON && Math.abs(last.x - point.x) < EPSILON;
			const isSameY = Math.abs(before.y - last.y) < EPSILON && Math.abs(last.y - point.y) < EPSILON;

			if (isSameX || isSameY) {
				result[result.length - 1] = point;
				continue;
			}
		}

		result.push(point);
	}

	return result;
}

/**
 * 判断两个矩形位置与尺寸是否相同
 */
function isSameBox(left: DiagramBox, right: DiagramBox): boolean {
	return (
		left === right ||
		(left.x === right.x &&
			left.y === right.y &&
			left.width === right.width &&
			left.height === right.height)
	);
}

/**
 * 把矩形四边各向外扩展指定距离
 */
function inflateBox(box: DiagramBox, margin: number): DiagramBox {
	return {
		x: box.x - margin,
		y: box.y - margin,
		width: box.width + margin * HALF,
		height: box.height + margin * HALF,
	};
}

/**
 * 判断轴对齐线段是否穿过矩形内部
 */
function isAxisSegmentBlocked(start: DiagramPoint, end: DiagramPoint, box: DiagramBox): boolean {
	const minX = Math.min(start.x, end.x);
	const maxX = Math.max(start.x, end.x);
	const minY = Math.min(start.y, end.y);
	const maxY = Math.max(start.y, end.y);

	return (
		maxX > box.x + EPSILON &&
		minX < box.x + box.width - EPSILON &&
		maxY > box.y + EPSILON &&
		minY < box.y + box.height - EPSILON
	);
}

/**
 * 判断任意线段是否与矩形相交：端点在内部或与任一边相交
 */
function isSegmentBlocked(start: DiagramPoint, end: DiagramPoint, box: DiagramBox): boolean {
	if (Math.abs(start.x - end.x) < EPSILON || Math.abs(start.y - end.y) < EPSILON) {
		return isAxisSegmentBlocked(start, end, box);
	}

	let lower = 0;
	let upper = 1;
	const deltaX = end.x - start.x;
	const deltaY = end.y - start.y;
	const checks: Array<[number, number]> = [
		[-deltaX, start.x - box.x],
		[deltaX, box.x + box.width - start.x],
		[-deltaY, start.y - box.y],
		[deltaY, box.y + box.height - start.y],
	];

	for (const [direction, distance] of checks) {
		if (direction === 0) {
			if (distance < 0) {
				return false;
			}

			continue;
		}

		const ratio = distance / direction;

		if (direction < 0) {
			lower = Math.max(lower, ratio);
		} else {
			upper = Math.min(upper, ratio);
		}

		if (lower > upper) {
			return false;
		}
	}

	return true;
}

/**
 * 统计折线穿过障碍物的次数
 */
function countCollisions(points: DiagramPoint[], obstacles: DiagramBox[]): number {
	let count = 0;

	for (let index = 1; index < points.length; index++) {
		for (const obstacle of obstacles) {
			if (isSegmentBlocked(points[index - 1], points[index], obstacle)) {
				count++;
			}
		}
	}

	return count;
}

/**
 * 按两个节点的相对位置与布局方向选择连线的出边与入边
 */
export function chooseSides(
	fromBox: DiagramBox,
	toBox: DiagramBox,
	direction: DiagramDirection,
): SidePair {
	const fromCenter = getBoxCenter(fromBox);
	const toCenter = getBoxCenter(toBox);

	if (direction === "LR") {
		if (toBox.x >= fromBox.x + fromBox.width - SIDE_TOLERANCE) {
			return {
				fromSide: "right",
				toSide: "left",
			};
		}

		if (toBox.x + toBox.width <= fromBox.x + SIDE_TOLERANCE) {
			const side: DiagramSide = fromCenter.y >= toCenter.y ? "bottom" : "top";

			return {
				fromSide: side,
				toSide: side,
			};
		}

		return toCenter.y >= fromCenter.y
			? {
					fromSide: "bottom",
					toSide: "top",
				}
			: {
					fromSide: "top",
					toSide: "bottom",
				};
	}

	if (toBox.y >= fromBox.y + fromBox.height - SIDE_TOLERANCE) {
		return {
			fromSide: "bottom",
			toSide: "top",
		};
	}

	if (toBox.y + toBox.height <= fromBox.y + SIDE_TOLERANCE) {
		const side: DiagramSide = fromCenter.x >= toCenter.x ? "right" : "left";

		return {
			fromSide: side,
			toSide: side,
		};
	}

	return toCenter.x >= fromCenter.x
		? {
				fromSide: "right",
				toSide: "left",
			}
		: {
				fromSide: "left",
				toSide: "right",
			};
}

/**
 * 计算形状某一边上的连接点，offset 沿该边偏移，用于多条连线错开
 */
export function getSidePoint(
	box: DiagramBox,
	shape: DiagramShapeKind,
	side: DiagramSide,
	offset: number,
): DiagramPoint {
	const center = getBoxCenter(box);
	const vector = SIDE_VECTORS[side];
	const isHorizontalSide = side === "top" || side === "bottom";
	const limit = Math.max(0, (isHorizontalSide ? box.width : box.height) / HALF - PORT_EDGE_ROOM);
	const shift = Math.max(-limit, Math.min(limit, offset));
	const origin = {
		x: center.x + (isHorizontalSide ? shift : 0),
		y: center.y + (isHorizontalSide ? 0 : shift),
	};

	return castShapeRay(shape, box, origin, {
		x: origin.x + vector.x * FAR_DISTANCE,
		y: origin.y + vector.y * FAR_DISTANCE,
	});
}

/**
 * 按布局方向选择端口，仅在接入段被其他节点遮挡时切换侧面
 */
export function resolveSides(
	fromBox: DiagramBox,
	toBox: DiagramBox,
	fromShape: DiagramShapeKind,
	direction: DiagramDirection,
	obstacles: DiagramBox[] = [],
): SidePair {
	const sides = chooseSides(fromBox, toBox, direction);
	const fromCenter = getBoxCenter(fromBox);
	const toCenter = getBoxCenter(toBox);
	const isBlocked = (box: DiagramBox, shape: DiagramShapeKind, side: DiagramSide): boolean => {
		const anchor = getSidePoint(box, shape, side, 0);
		const vector = SIDE_VECTORS[side];
		const outside = {
			x: anchor.x + vector.x * STUB,
			y: anchor.y + vector.y * STUB,
		};

		for (const obstacle of obstacles) {
			if (isSameBox(obstacle, fromBox) || isSameBox(obstacle, toBox)) {
				continue;
			}

			if (isSegmentBlocked(anchor, outside, obstacle)) {
				return true;
			}
		}

		return false;
	};

	if (isBlocked(fromBox, fromShape, sides.fromSide)) {
		const candidates: DiagramSide[] = ["right", "left"];

		if (direction === "LR") {
			candidates.splice(0, HALF, "bottom", "top");
		} else if (toCenter.x < fromCenter.x) {
			candidates.reverse();
		}

		for (const side of candidates) {
			if (!isBlocked(fromBox, fromShape, side)) {
				sides.fromSide = side;
				break;
			}
		}
	}

	if (isBlocked(toBox, "rect", sides.toSide)) {
		const candidates: DiagramSide[] = direction === "LR" ? ["top", "bottom"] : ["left", "right"];

		for (const side of candidates) {
			if (!isBlocked(toBox, "rect", side)) {
				sides.toSide = side;
				break;
			}
		}
	}

	return sides;
}

/**
 * 端口分配：先为每条连线选择出入边，再把同一节点同一侧的连线按对端位置排序并均匀分布连接点，避免箭头重叠
 */
export function planEdgePorts(
	edges: Array<{ id: string; from: string; to: string; fromPort?: DiagramSide; toPort?: DiagramSide }>,
	boxes: Record<string, DiagramBox>,
	kinds: Record<string, DiagramShapeKind>,
	direction: DiagramDirection,
): Record<string, DiagramPortPlan> {
	const plans: Record<string, DiagramPortPlan> = {};
	const portObstacles = Object.values(boxes);
	const previousPlans = CHANNEL_PLAN_CACHE.get(edges);
	const previousRoutes = CHANNEL_ROUTE_CACHE.get(edges);

	if (isRoutePreview && previousPlans && previousRoutes) {
		for (const edge of edges) {
			const previous = previousPlans[edge.id];
			const cached = previousRoutes.get(edge.id);
			const fromBox = boxes[edge.from];
			const toBox = boxes[edge.to];

			if (!previous || !fromBox || !toBox) {
				continue;
			}

			if (cached?.fromBox === fromBox && cached.toBox === toBox && cached.direction === direction) {
				plans[edge.id] = previous;
				continue;
			}

			const sides = resolveSides(fromBox, toBox, kinds[edge.from] || "rect", direction, portObstacles);

			plans[edge.id] = {
				...previous,
				fromSide: edge.fromPort || sides.fromSide,
				toSide: edge.toPort || sides.toSide,
			};
		}

		return plans;
	}
	const groups = new Map<
		string,
		Array<{ edgeId: string; isFrom: boolean; key: number; order: number; isLoop: boolean }>
	>();

	/**
	 * 把连线的一端加入所在节点某一侧的分组
	 */
	const addEnd = (
		nodeId: string,
		side: DiagramSide,
		edgeId: string,
		isFrom: boolean,
		other: DiagramBox,
		order: number,
		isLoop: boolean,
	): void => {
		const groupKey = `${nodeId}\u0000${side}`;
		const otherCenter = getBoxCenter(other);
		const key = side === "top" || side === "bottom" ? otherCenter.x : otherCenter.y;

		if (!groups.has(groupKey)) {
			groups.set(groupKey, []);
		}

		groups.get(groupKey)?.push({
			edgeId,
			isFrom,
			key,
			order,
			isLoop,
		});
	};

	for (const [order, edge] of edges.entries()) {
		const fromBox = boxes[edge.from];
		const toBox = boxes[edge.to];

		if (!fromBox || !toBox || edge.from === edge.to) {
			continue;
		}

		const preferred = resolveSides(fromBox, toBox, kinds[edge.from] || "rect", direction, portObstacles);
		const sides = {
			fromSide: edge.fromPort || preferred.fromSide,
			toSide: edge.toPort || preferred.toSide,
		};

		plans[edge.id] = {
			fromSide: sides.fromSide,
			toSide: sides.toSide,
			fromOffset: 0,
			toOffset: 0,
			channelOffset: 0,
		};
		const isLoop = sides.fromSide === sides.toSide;

		addEnd(edge.from, sides.fromSide, edge.id, true, toBox, order, isLoop);
		addEnd(edge.to, sides.toSide, edge.id, false, fromBox, order, isLoop);
	}

	for (const ends of groups.values()) {

		ends.sort(
			(left, right) =>
				left.key - right.key ||
				Number(right.isLoop) - Number(left.isLoop) ||
				left.order - right.order,
		);

		for (const [index, end] of ends.entries()) {
			const offset = 0;

			if (ends.length > 1) {
				plans[end.edgeId].channelOffset = (index - (ends.length - 1) / HALF) * PARALLEL_GAP;
			}

			if (end.isFrom) {
				plans[end.edgeId].fromOffset = offset;
			} else {
				plans[end.edgeId].toOffset = offset;
			}
		}
	}

	if (isRoutePreview) {
		const previous = CHANNEL_PLAN_CACHE.get(edges);

		for (const [id, plan] of Object.entries(plans)) {
			if (previous?.[id]) {
				plan.channelOffset = previous[id].channelOffset;
				plan.channelSegments = previous[id].channelSegments;
			}
		}

		return plans;
	}

	let cachedRoutes = CHANNEL_ROUTE_CACHE.get(edges);

	if (!cachedRoutes) {
		cachedRoutes = new Map<string, CachedChannelRoute>();
		CHANNEL_ROUTE_CACHE.set(edges, cachedRoutes);
	}

	const channels = new Map<string, Array<{ id: string; index: number; start: number; end: number }>>();
	const obstacles: DiagramBox[] = [];

	for (const box of Object.values(boxes)) {
		obstacles.push(box);
	}

	for (const edge of edges) {
		const plan = plans[edge.id];

		if (!plan) {
			continue;
		}

		const cached = cachedRoutes.get(edge.id);
		const fromBox = boxes[edge.from];
		const toBox = boxes[edge.to];
		let points = cached?.points || [];

		if (!cached || cached.fromBox !== fromBox || cached.toBox !== toBox || cached.fromSide !== plan.fromSide || cached.toSide !== plan.toSide || cached.direction !== direction) {
			points = routeOrthogonal(fromBox, toBox, kinds[edge.from] || "rect", kinds[edge.to] || "rect", obstacles, direction, 0, plan);
			cachedRoutes.set(edge.id, {
				fromBox,
				toBox,
				fromSide: plan.fromSide,
				toSide: plan.toSide,
				direction,
				points,
			});
		}

		for (let index = 0; index < points.length - 1; index++) {
			if (points.length > HALF && (index === 0 || index + 1 === points.length - 1)) {
				continue;
			}

			const start = points[index];
			const end = points[index + 1];
			const isHorizontal = start.y === end.y;
			const coordinate = isHorizontal ? start.y : start.x;
			const axis = isHorizontal ? "x" : "y";
			const key = `${axis}:${coordinate}`;

			if (!channels.has(key)) {
				channels.set(key, []);
			}

			channels.get(key)!.push({
				id: edge.id,
				index,
				start: Math.min(start[axis], end[axis]),
				end: Math.max(start[axis], end[axis]),
			});
		}
	}

	for (const segments of channels.values()) {
		segments.sort((left, right) => left.start - right.start || left.end - right.end);
		let groupStart = 0;

		while (groupStart < segments.length) {
			let groupEnd = groupStart + 1;
			let reach = segments[groupStart].end;

			while (groupEnd < segments.length && segments[groupEnd].start < reach) {
				reach = Math.max(reach, segments[groupEnd].end);
				groupEnd++;
			}

			if (groupEnd - groupStart > 1) {
				for (let index = groupStart; index < groupEnd; index++) {
					const segment = segments[index];
					const plan = plans[segment.id];
					const offset = (index - groupStart - (groupEnd - groupStart - 1) / HALF) * PARALLEL_GAP;

					if (!plan.channelSegments) {
						plan.channelSegments = [];
					}

					if (segment.index === 0) {
						plan.channelOffset = offset;
					} else {
						plan.channelSegments.push({ index: segment.index, offset });
					}
				}
			}

			groupStart = groupEnd;
		}
	}

	CHANNEL_PLAN_CACHE.set(edges, plans);

	return plans;
}

/**
 * 按布局给出的跨层拐点组装候选折线：沿虚拟节点所在的通道走线
 */
function buildWaypointCandidate(
	start: DiagramPoint,
	end: DiagramPoint,
	waypoints: DiagramPoint[],
	direction: DiagramDirection,
): DiagramPoint[] | null {
	if (!waypoints.length) {
		return null;
	}

	const isVertical = direction !== "LR";
	const crossKey = isVertical ? "x" : "y";
	const crosses: number[] = [];

	for (const point of waypoints) {
		crosses.push(point[crossKey]);
	}

	crosses.sort((left, right) => left - right);
	const channel = crosses[Math.floor(crosses.length / HALF)];
	const first = waypoints[0];
	const last = waypoints[waypoints.length - 1];
	const points: DiagramPoint[] = isVertical
		? [
				start,
				{
					x: start.x,
					y: first.y,
				},
				{
					x: channel,
					y: first.y,
				},
				{
					x: channel,
					y: last.y,
				},
				{
					x: end.x,
					y: last.y,
				},
				end,
			]
		: [
				start,
				{
					x: first.x,
					y: start.y,
				},
				{
					x: first.x,
					y: channel,
				},
				{
					x: last.x,
					y: channel,
				},
				{
					x: last.x,
					y: end.y,
				},
				end,
			];

	const mainKey = isVertical ? "y" : "x";
	const sign = Math.sign(end[mainKey] - start[mainKey]);

	for (let index = 1; index < points.length; index++) {
		if (Math.sign(points[index][mainKey] - points[index - 1][mainKey]) === -sign && sign !== 0) {
			return null;
		}
	}

	return simplifyPolyline(points);
}

/**
 * 组装起点到终点只拐一到两次的候选折线
 */
function buildCandidates(
	start: DiagramPoint,
	end: DiagramPoint,
	fromSide: DiagramSide,
	toSide: DiagramSide,
): DiagramPoint[][] {
	const candidates: DiagramPoint[][] = [];
	const middleY = (start.y + end.y) / HALF;
	const middleX = (start.x + end.x) / HALF;
	const outerRight = Math.max(start.x, end.x);
	const outerLeft = Math.min(start.x, end.x);
	const outerBottom = Math.max(start.y, end.y);
	const outerTop = Math.min(start.y, end.y);

	candidates.push([
		start,
		{
			x: start.x,
			y: end.y,
		},
		end,
	]);
	candidates.push([
		start,
		{
			x: end.x,
			y: start.y,
		},
		end,
	]);

	for (const lineY of [middleY, outerBottom, outerTop]) {
		candidates.push([
			start,
			{
				x: start.x,
				y: lineY,
			},
			{
				x: end.x,
				y: lineY,
			},
			end,
		]);
	}

	for (const lineX of [middleX, outerRight, outerLeft]) {
		candidates.push([
			start,
			{
				x: lineX,
				y: start.y,
			},
			{
				x: lineX,
				y: end.y,
			},
			end,
		]);
	}

	const valid: DiagramPoint[][] = [];

	for (const candidate of candidates) {
		const simplified = simplifyPolyline(candidate);

		if (isHeadingAllowed(simplified, fromSide, toSide)) {
			valid.push(simplified);
		}
	}

	return valid;
}

/**
 * 校验折线首段不折回起点、末段不从终点背面进入
 */
function isHeadingAllowed(
	points: DiagramPoint[],
	fromSide: DiagramSide,
	toSide: DiagramSide,
): boolean {
	if (points.length < HALF) {
		return true;
	}

	const out = SIDE_VECTORS[fromSide];
	const first = points[1];
	const firstX = Math.sign(first.x - points[0].x);
	const firstY = Math.sign(first.y - points[0].y);

	if (firstX === -out.x && firstX !== 0) {
		return false;
	}

	if (firstY === -out.y && firstY !== 0) {
		return false;
	}

	const into = SIDE_VECTORS[toSide];
	const last = points[points.length - 1];
	const before = points[points.length - HALF];
	const lastX = Math.sign(last.x - before.x);
	const lastY = Math.sign(last.y - before.y);

	if (lastX === into.x && lastX !== 0) {
		return false;
	}

	return !(lastY === into.y && lastY !== 0);
}

/**
 * 计算折线拐弯次数
 */
function countBends(points: DiagramPoint[]): number {
	return Math.max(0, points.length - HALF);
}

/**
 * 在障碍物边线构成的稀疏网格上用 A* 搜索正交路径，拐弯有额外代价
 */
function searchOrthogonalPath(
	start: DiagramPoint,
	end: DiagramPoint,
	obstacles: DiagramBox[],
): DiagramPoint[] | null {
	const region = {
		x: Math.min(start.x, end.x) - REGION_PADDING,
		y: Math.min(start.y, end.y) - REGION_PADDING,
		width: Math.abs(start.x - end.x) + REGION_PADDING * HALF,
		height: Math.abs(start.y - end.y) + REGION_PADDING * HALF,
	};
	const nearby: DiagramBox[] = [];
	const xSet = new Set<number>([start.x, end.x]);
	const ySet = new Set<number>([start.y, end.y]);

	for (const obstacle of obstacles) {
		if (
			!isAxisSegmentBlocked(
				{
					x: obstacle.x,
					y: obstacle.y,
				},
				{
					x: obstacle.x + obstacle.width,
					y: obstacle.y + obstacle.height,
				},
				region,
			)
		) {
			continue;
		}

		nearby.push(obstacle);
		xSet.add(obstacle.x - OBSTACLE_MARGIN / HALF);
		xSet.add(obstacle.x + obstacle.width + OBSTACLE_MARGIN / HALF);
		ySet.add(obstacle.y - OBSTACLE_MARGIN / HALF);
		ySet.add(obstacle.y + obstacle.height + OBSTACLE_MARGIN / HALF);
	}

	const xs: number[] = [];
	const ys: number[] = [];

	for (const value of xSet) {
		xs.push(value);
	}

	for (const value of ySet) {
		ys.push(value);
	}

	xs.sort((left, right) => left - right);
	ys.sort((left, right) => left - right);
	const columnCount = xs.length;
	const rowCount = ys.length;
	const horizontalOpen = new Uint8Array(columnCount * rowCount);
	const verticalOpen = new Uint8Array(columnCount * rowCount);

	for (let row = 0; row < rowCount; row++) {
		for (let column = 0; column < columnCount; column++) {
			const point = {
				x: xs[column],
				y: ys[row],
			};
			let isRightOpen = column + 1 < columnCount;
			let isDownOpen = row + 1 < rowCount;

			for (const obstacle of nearby) {
				if (
					isRightOpen &&
					isAxisSegmentBlocked(
						point,
						{
							x: xs[column + 1],
							y: point.y,
						},
						obstacle,
					)
				) {
					isRightOpen = false;
				}

				if (
					isDownOpen &&
					isAxisSegmentBlocked(
						point,
						{
							x: point.x,
							y: ys[row + 1],
						},
						obstacle,
					)
				) {
					isDownOpen = false;
				}
			}

			horizontalOpen[row * columnCount + column] = isRightOpen ? 1 : 0;
			verticalOpen[row * columnCount + column] = isDownOpen ? 1 : 0;
		}
	}

	const startCell = ys.indexOf(start.y) * columnCount + xs.indexOf(start.x);
	const endCell = ys.indexOf(end.y) * columnCount + xs.indexOf(end.x);
	const stateCount = columnCount * rowCount * HEADING_COUNT;
	const costs = new Float64Array(stateCount).fill(Number.POSITIVE_INFINITY);
	const parents = new Int32Array(stateCount).fill(-1);
	const heapStates: number[] = [];
	const heapScores: number[] = [];

	/**
	 * 估算到终点的剩余代价
	 */
	const estimate = (cell: number): number =>
		Math.abs(xs[cell % columnCount] - end.x) + Math.abs(ys[Math.floor(cell / columnCount)] - end.y);

	/**
	 * 把搜索状态压入按分值排序的最小堆
	 */
	const pushState = (state: number, score: number): void => {
		heapStates.push(state);
		heapScores.push(score);
		let child = heapStates.length - 1;

		while (child > 0) {
			const parent = (child - 1) >> 1;

			if (heapScores[parent] <= heapScores[child]) {
				break;
			}

			const swapState = heapStates[parent];
			const swapScore = heapScores[parent];
			heapStates[parent] = heapStates[child];
			heapScores[parent] = heapScores[child];
			heapStates[child] = swapState;
			heapScores[child] = swapScore;
			child = parent;
		}
	};

	/**
	 * 取出分值最小的搜索状态
	 */
	const popState = (): number => {
		const top = heapStates[0];
		const lastState = heapStates.pop() as number;
		const lastScore = heapScores.pop() as number;

		if (heapStates.length) {
			heapStates[0] = lastState;
			heapScores[0] = lastScore;
			let parent = 0;

			while (true) {
				const left = parent * HALF + 1;
				const right = left + 1;
				let smallest = parent;

				if (left < heapStates.length && heapScores[left] < heapScores[smallest]) {
					smallest = left;
				}

				if (right < heapStates.length && heapScores[right] < heapScores[smallest]) {
					smallest = right;
				}

				if (smallest === parent) {
					break;
				}

				const swapState = heapStates[parent];
				const swapScore = heapScores[parent];
				heapStates[parent] = heapStates[smallest];
				heapScores[parent] = heapScores[smallest];
				heapStates[smallest] = swapState;
				heapScores[smallest] = swapScore;
				parent = smallest;
			}
		}

		return top;
	};

	const startState = startCell * HEADING_COUNT + HEADING_NONE;

	costs[startState] = 0;
	pushState(startState, estimate(startCell));

	for (let step = 0; step < MAX_SEARCH_STEPS && heapStates.length; step++) {
		const state = popState();
		const cell = Math.floor(state / HEADING_COUNT);
		const heading = state % HEADING_COUNT;
		const cost = costs[state];

		if (cell === endCell) {
			const path: DiagramPoint[] = [];
			let cursor = state;

			while (cursor >= 0) {
				const pathCell = Math.floor(cursor / HEADING_COUNT);
				path.unshift({
					x: xs[pathCell % columnCount],
					y: ys[Math.floor(pathCell / columnCount)],
				});
				cursor = parents[cursor];
			}

			return simplifyPolyline(path);
		}

		const column = cell % columnCount;
		const row = Math.floor(cell / columnCount);

		for (let direction = 0; direction < HEADING_NONE; direction++) {
			let nextCell = -1;

			if (direction === HEADING_RIGHT && horizontalOpen[cell]) {
				nextCell = cell + 1;
			} else if (direction === HEADING_LEFT && column > 0 && horizontalOpen[cell - 1]) {
				nextCell = cell - 1;
			} else if (direction === HEADING_DOWN && verticalOpen[cell]) {
				nextCell = cell + columnCount;
			} else if (direction === HEADING_UP && row > 0 && verticalOpen[cell - columnCount]) {
				nextCell = cell - columnCount;
			}

			if (nextCell < 0) {
				continue;
			}

			const turnCost = heading !== HEADING_NONE && heading !== direction ? BEND_PENALTY : 0;
			const distance =
				Math.abs(xs[nextCell % columnCount] - xs[column]) +
				Math.abs(ys[Math.floor(nextCell / columnCount)] - ys[row]);
			const nextCost = cost + distance + turnCost;
			const nextState = nextCell * HEADING_COUNT + direction;

			if (nextCost >= costs[nextState]) {
				continue;
			}

			costs[nextState] = nextCost;
			parents[nextState] = state;
			pushState(nextState, nextCost + estimate(nextCell));
		}
	}

	return null;
}

/**
 * 计算正交走线：两端从边框出发并伸出短段，先试一到两次拐弯的候选，被挡住时在网格上绕行
 */
export function routeOrthogonal(
	fromBox: DiagramBox,
	toBox: DiagramBox,
	fromShape: DiagramShapeKind,
	toShape: DiagramShapeKind,
	obstacles: DiagramBox[],
	direction: DiagramDirection,
	offset: number,
	ports: DiagramPortPlan | null = null,
	waypoints: DiagramPoint[] | null = null,
	stubLength = STUB,
): DiagramPoint[] {
	const sides = ports
		? {
				fromSide: ports.fromSide,
				toSide: ports.toSide,
			}
		: resolveSides(fromBox, toBox, fromShape, direction, obstacles);
	const fromOffset = ports ? ports.fromOffset : offset;
	const toOffset = ports ? ports.toOffset : offset;
	const fromPort = getSidePoint(fromBox, fromShape, sides.fromSide, fromOffset);
	const toPort = getSidePoint(toBox, toShape, sides.toSide, toOffset);
	const fromVector = SIDE_VECTORS[sides.fromSide];
	const toVector = SIDE_VECTORS[sides.toSide];
	const isVerticalFrom = sides.fromSide === "top" || sides.fromSide === "bottom";
	const isVerticalTo = sides.toSide === "top" || sides.toSide === "bottom";
	const fromEdge = isVerticalFrom
		? fromBox.y + (fromVector.y > 0 ? fromBox.height : 0)
		: fromBox.x + (fromVector.x > 0 ? fromBox.width : 0);
	const toEdge = isVerticalTo
		? toBox.y + (toVector.y > 0 ? toBox.height : 0)
		: toBox.x + (toVector.x > 0 ? toBox.width : 0);
	const start = isVerticalFrom
		? {
				x: fromPort.x,
				y: fromEdge + fromVector.y * stubLength,
			}
		: {
				x: fromEdge + fromVector.x * stubLength,
				y: fromPort.y,
			};
	const end = isVerticalTo
		? {
				x: toPort.x,
				y: toEdge + toVector.y * stubLength,
			}
		: {
				x: toEdge + toVector.x * stubLength,
				y: toPort.y,
			};
	const nearby: DiagramBox[] = [];
	const region = inflateBox(buildRectFromPoints(start, end), REGION_PADDING);

	for (const obstacle of obstacles) {
		const box = inflateBox(obstacle, OBSTACLE_MARGIN);

		if (
			isAxisSegmentBlocked(
				{
					x: box.x,
					y: box.y,
				},
				{
					x: box.x + box.width,
					y: box.y + box.height,
				},
				region,
			)
		) {
			nearby.push(box);
		}
	}

	let best: DiagramPoint[] | null = null;
	let bestScore = Number.POSITIVE_INFINITY;
	const candidates = buildCandidates(start, end, sides.fromSide, sides.toSide);
	const channel = waypoints ? buildWaypointCandidate(start, end, waypoints, direction) : null;

	/**
	 * 按长度、拐弯次数与碰撞计分，取最低者
	 */
	const considerRoute = (points: DiagramPoint[]): void => {
		if (!isHeadingAllowed(points, sides.fromSide, sides.toSide)) {
			return;
		}

		const score =
			getPolylineLength(points) +
			countBends(points) * BEND_PENALTY +
			countCollisions(points, nearby) * BLOCKED_PENALTY;

		if (score < bestScore) {
			bestScore = score;
			best = points;
		}
	};

	if (channel) {
		considerRoute(channel);
	}

	for (const candidate of candidates) {
		considerRoute(candidate);
	}

	if ((!best || bestScore >= BLOCKED_PENALTY) && !isRoutePreview) {
		const searched = searchOrthogonalPath(start, end, nearby);

		if (searched) {
			best = searched;
		}
	}

	return simplifyPolyline([fromPort, ...(best || [start, end]), toPort]);
}

/**
 * 计算自连线：从节点上边靠右处出发，绕过右上角回到右边靠上处
 */
export function buildSelfLoop(box: DiagramBox): DiagramPoint[] {
	const startX = box.x + box.width * SELF_LOOP_START;
	const endY = box.y + box.height * SELF_LOOP_END;

	return [
		{
			x: startX,
			y: box.y,
		},

		{
			x: startX,
			y: box.y - SELF_LOOP_SIZE,
		},

		{
			x: box.x + box.width + SELF_LOOP_SIZE,
			y: box.y - SELF_LOOP_SIZE,
		},

		{
			x: box.x + box.width + SELF_LOOP_SIZE,
			y: endY,
		},

		{
			x: box.x + box.width,
			y: endY,
		},
	];
}

/**
 * 按连线两端节点组合统计序号，同一对节点间的多条连线依次错开
 */
export function buildParallelIndex(
	edges: Array<{ id: string; from: string; to: string; fromPort?: DiagramSide; toPort?: DiagramSide }>,
): Record<string, DiagramParallelInfo> {
	const groups = new Map<string, string[]>();

	for (const edge of edges) {
		const key =
			edge.from < edge.to ? `${edge.from}\u0000${edge.to}` : `${edge.to}\u0000${edge.from}`;

		if (!groups.has(key)) {
			groups.set(key, []);
		}

		groups.get(key)?.push(edge.id);
	}

	const result: Record<string, DiagramParallelInfo> = {};

	for (const ids of groups.values()) {
		for (const [index, id] of ids.entries()) {
			result[id] = {
				index,
				count: ids.length,
			};
		}
	}

	return result;
}

/**
 * 计算三次贝塞尔曲线上的点
 */
function getBezierPoint(
	start: DiagramPoint,
	controlA: DiagramPoint,
	controlB: DiagramPoint,
	end: DiagramPoint,
	ratio: number,
): DiagramPoint {
	const rest = 1 - ratio;

	return {
		x:
			rest * rest * rest * start.x +
			BEZIER_WEIGHT * rest * rest * ratio * controlA.x +
			BEZIER_WEIGHT * rest * ratio * ratio * controlB.x +
			ratio * ratio * ratio * end.x,
		y:
			rest * rest * rest * start.y +
			BEZIER_WEIGHT * rest * rest * ratio * controlA.y +
			BEZIER_WEIGHT * rest * ratio * ratio * controlB.y +
			ratio * ratio * ratio * end.y,
	};
}

/**
 * 沿三次贝塞尔曲线等分采样
 */
export function sampleBezier(
	start: DiagramPoint,
	controlA: DiagramPoint,
	controlB: DiagramPoint,
	end: DiagramPoint,
	count: number,
): DiagramPoint[] {
	const points: DiagramPoint[] = [];

	for (let step = 0; step <= count; step++) {
		points.push(getBezierPoint(start, controlA, controlB, end, step / count));
	}

	return points;
}

/**
 * 采样手动曲线以计算标签沿线比例和命中区域，正交路线仅清理重复点
 */
function buildManualRoutePoints(points: DiagramPoint[], routing: string): DiagramPoint[] {
	if (routing === "orthogonal") {
		return simplifyPolyline(points);
	}

	if (routing !== "curved") {
		return points;
	}

	const samples: DiagramPoint[] = [points[0]];

	for (let index = 0; index < points.length - 1; index++) {
		const before = points[Math.max(0, index - 1)];
		const current = points[index];
		const next = points[index + 1];
		const after = points[Math.min(points.length - 1, index + HALF)];
		const controlA = {
			x: current.x + (next.x - before.x) / CATMULL_DIVISOR,
			y: current.y + (next.y - before.y) / CATMULL_DIVISOR,
		};
		const controlB = {
			x: next.x - (after.x - current.x) / CATMULL_DIVISOR,
			y: next.y - (after.y - current.y) / CATMULL_DIVISOR,
		};

		samples.push(...sampleBezier(current, controlA, controlB, next, CURVE_SAMPLES).slice(1));
	}

	return samples;
}

/**
 * 连接固定出线点与手动中间段，避免旧端点坐标生成反向接入段
 */
function buildManualOrthogonalPoints(
	input: DiagramEdgeRouteInput,
	manual: DiagramPoint[],
	start: DiagramPoint,
	end: DiagramPoint,
	ports: DiagramPortPlan,
): DiagramPoint[] {
	const fromVector = SIDE_VECTORS[ports.fromSide];
	const toVector = SIDE_VECTORS[ports.toSide];
	const fromStub = {
		x: start.x + fromVector.x * STUB,
		y: start.y + fromVector.y * STUB,
	};
	const toStub = {
		x: end.x + toVector.x * STUB,
		y: end.y + toVector.y * STUB,
	};
	const middle: DiagramPoint[] = [];

	for (const point of manual) {
		const normalized = {
			...point,
		};
		const previous = middle[middle.length - 1] || fromStub;

		for (const reference of [previous, fromStub, toStub]) {
			if (Math.abs(normalized.x - reference.x) < MIN_MANUAL_SEGMENT_LENGTH) {
				normalized.x = reference.x;
			}

			if (Math.abs(normalized.y - reference.y) < MIN_MANUAL_SEGMENT_LENGTH) {
				normalized.y = reference.y;
			}
		}

		middle.push(normalized);
	}

	if (middle.length >= HALF) {
		const first = middle[0];
		const next = middle[1];
		const last = middle[middle.length - 1];
		const before = middle[middle.length - HALF];

		if (first.x === next.x && fromVector.y !== 0) {
			if (next.y === fromStub.y && first.x !== fromStub.x) {
				const after = middle[HALF];

				if (after?.y === next.y) {
					after.y += fromVector.y * STUB;
				}

				next.y += fromVector.y * STUB;
			}

			first.y = fromStub.y;
		} else if (first.y === next.y && fromVector.x !== 0) {
			if (next.x === fromStub.x && first.y !== fromStub.y) {
				const after = middle[HALF];

				if (after?.x === next.x) {
					after.x += fromVector.x * STUB;
				}

				next.x += fromVector.x * STUB;
			}

			first.x = fromStub.x;
		}

		if (last.x === before.x && toVector.y !== 0) {
			if (before.y === toStub.y && last.x !== toStub.x) {
				const earlier = middle[middle.length - HALF - 1];

				if (earlier?.y === before.y) {
					earlier.y += toVector.y * STUB;
				}

				before.y += toVector.y * STUB;
			}

			last.y = toStub.y;
		} else if (last.y === before.y && toVector.x !== 0) {
			if (before.x === toStub.x && last.y !== toStub.y) {
				const earlier = middle[middle.length - HALF - 1];

				if (earlier?.x === before.x) {
					earlier.x += toVector.x * STUB;
				}

				before.x += toVector.x * STUB;
			}

			last.x = toStub.x;
		}
	}

	const obstacles = [input.fromBox, input.toBox, ...input.obstacles];
	const points: DiagramPoint[] = [fromStub];
	let previousSide = ports.fromSide;

	for (let index = 0; index <= middle.length; index++) {
		const previous = points[points.length - 1];
		const point = middle[index] || toStub;
		const next = middle[index + 1] || toStub;
		let toSide = ports.toSide;

		if (index < middle.length && (point.x !== next.x || point.y !== next.y)) {
			if (point.x === next.x) {
				toSide = point.y < next.y ? "top" : "bottom";
			} else {
				toSide = point.x < next.x ? "left" : "right";
			}
		}

		if (index > 0 && index < middle.length) {
			if (previous.x !== point.x && previous.y !== point.y) {
				points.push({
					x: point.x,
					y: previous.y,
				});
			}

			points.push(point);
		} else {
			const connector = routeOrthogonal(
				{
					...previous,
					width: 0,
					height: 0,
				},
				{
					...point,
					width: 0,
					height: 0,
				},
				"rect",
				"rect",
				obstacles,
				input.direction,
				0,
				{
					fromSide: previousSide,
					toSide,
					fromOffset: 0,
					toOffset: 0,
				},
				null,
				0,
			);

			points.push(...connector.slice(1));
		}

		const vector = SIDE_VECTORS[toSide];

		for (const side of Object.keys(SIDE_VECTORS) as DiagramSide[]) {
			const candidate = SIDE_VECTORS[side];

			if (candidate.x === -vector.x && candidate.y === -vector.y) {
				previousSide = side;
				break;
			}
		}
	}

	return [start, ...simplifyPolyline(points), end];
}

/**
 * 计算连线走线：正交折线绕开节点；直线两端直连；曲线从连接点沿出入边方向弯出，被遮挡时改为大圆角的正交避让路径
 */
export function routeEdge(input: DiagramEdgeRouteInput): {
	points: DiagramPoint[];
	isCurved: boolean;
	bezier: [DiagramPoint, DiagramPoint] | null;
	cornerRadius: number;
} {
	const offset = input.ports?.channelOffset ?? (input.parallelIndex - (input.parallelCount - 1) / HALF) * PARALLEL_GAP;
	const others: DiagramBox[] = [];

	for (const obstacle of input.obstacles) {
		if (isSameBox(obstacle, input.fromBox) || isSameBox(obstacle, input.toBox)) {
			continue;
		}

		others.push(obstacle);
	}

	const preferred = input.ports || resolveSides(input.fromBox, input.toBox, input.fromShape, input.direction, input.obstacles);
	const ports: DiagramPortPlan = {
		fromSide: input.fromPort || preferred.fromSide,
		toSide: input.toPort || preferred.toSide,
		fromOffset: 0,
		toOffset: 0,
	};
	const hasBezierControls = input.controlPoints?.length === HALF && input.routing === "curved";
	const manual = hasBezierControls ? undefined : input.manualWaypoints;
	const manualRouting = input.routing || (input.look === "sketch" ? "curved" : "orthogonal");

	if (manual && manual.length) {
		const start = getSidePoint(input.fromBox, input.fromShape, ports.fromSide, 0);
		const end = getSidePoint(input.toBox, input.toShape, ports.toSide, 0);

		if (manualRouting === "orthogonal") {
			return {
				points: buildManualOrthogonalPoints(input, manual, start, end, ports),
				isCurved: false,
				bezier: null,
				cornerRadius: CORNER_RADIUS,
			};
		}

		return {
			points: buildManualRoutePoints([start, ...manual, end], manualRouting),
			isCurved: manualRouting === "curved",
			bezier: null,
			cornerRadius: 0,
		};
	}

	if (input.isSelfLoop) {
		return {
			points: buildSelfLoop(input.fromBox),
			isCurved: input.look === "sketch",
			bezier: null,
			cornerRadius: SELF_LOOP_RADIUS,
		};
	}

	const routing = input.routing || (input.look === "sketch" ? "curved" : "orthogonal");

	const sides = ports
		? {
				fromSide: ports.fromSide,
				toSide: ports.toSide,
			}
		: resolveSides(input.fromBox, input.toBox, input.fromShape, input.direction, input.obstacles);
	const fromOffset = ports ? ports.fromOffset : offset;
	const toOffset = ports ? ports.toOffset : offset;
	const orthogonal = (): DiagramPoint[] =>
		routeOrthogonal(
			input.fromBox,
			input.toBox,
			input.fromShape,
			input.toShape,
			[input.fromBox, input.toBox, ...others],
			input.direction,
			offset,
			ports,
			input.waypoints || null,
		);

	if (routing === "orthogonal") {
		return {
			points: buildChannelPoints(orthogonal(), offset, input.ports?.channelSegments),
			isCurved: false,
			bezier: null,
			cornerRadius: CORNER_RADIUS,
		};
	}

	const start = getSidePoint(input.fromBox, input.fromShape, sides.fromSide, fromOffset);
	const end = getSidePoint(input.toBox, input.toShape, sides.toSide, toOffset);

	if (routing === "straight") {
		return {
			points: input.isRadial && !input.fromPort && !input.toPort ? [
				getShapeBorderPoint(input.fromShape, input.fromBox, getBoxCenter(input.toBox)),
				getShapeBorderPoint(input.toShape, input.toBox, getBoxCenter(input.fromBox)),
			] : [start, end],
			isCurved: false,
			bezier: null,
			cornerRadius: 0,
		};
	}

	const inflated: DiagramBox[] = [];

	for (const obstacle of others) {
		inflated.push(inflateBox(obstacle, OBSTACLE_MARGIN));
	}

	const distance = Math.hypot(end.x - start.x, end.y - start.y);
	const reach = Math.min(CURVE_REACH_MAX, Math.max(CURVE_REACH_MIN, distance * CURVE_REACH_RATIO));
	const fromVector = SIDE_VECTORS[sides.fromSide];
	const toVector = SIDE_VECTORS[sides.toSide];
	const controlA = input.controlPoints?.[0] || {
		x: start.x + fromVector.x * reach - ((end.y - start.y) / (distance || 1)) * offset,
		y: start.y + fromVector.y * reach + ((end.x - start.x) / (distance || 1)) * offset,
	};
	const controlB = input.controlPoints?.[1] || {
		x: end.x + toVector.x * reach - ((end.y - start.y) / (distance || 1)) * offset,
		y: end.y + toVector.y * reach + ((end.x - start.x) / (distance || 1)) * offset,
	};
	const samples = sampleBezier(start, controlA, controlB, end, CURVE_SAMPLES);

	if (!input.controlPoints?.length && countCollisions(samples, inflated) > 0) {
		return {
			points: buildChannelPoints(orthogonal(), offset, input.ports?.channelSegments),
			isCurved: false,
			bezier: null,
			cornerRadius: SMOOTH_CORNER_RADIUS,
		};
	}

	return {
		points: samples,
		isCurved: true,
		bezier: [controlA, controlB],
		cornerRadius: 0,
	};
}

/**
 * 把折线终点沿末段方向回缩，避免线头露出实心箭头尖
 */
function trimEnd(points: DiagramPoint[], distance: number): DiagramPoint[] {
	if (points.length < HALF) {
		return points;
	}

	const trimmed = points.slice();
	const last = trimmed[trimmed.length - 1];
	const before = trimmed[trimmed.length - HALF];
	const length = Math.hypot(last.x - before.x, last.y - before.y);

	if (length <= distance) {
		return trimmed;
	}

	trimmed[trimmed.length - 1] = {
		x: last.x - ((last.x - before.x) / length) * distance,
		y: last.y - ((last.y - before.y) / length) * distance,
	};

	return trimmed;
}

/**
 * 绘制一条连线：走线、两端标记、点击区域与默认标签位置（线段中点；判断分支为出发后 30px）
 */
export function drawEdge(input: DiagramEdgeRouteInput): DiagramEdgeDrawing {
	const route = routeEdge(input);
	const points = route.points;
	const strokeWidth = input.strokeWidth || DEFAULT_STROKE_WIDTH;
	const size = ARROW_SIZE_BASE + strokeWidth * ARROW_SIZE_GAIN;
	let endKind: DiagramArrowKind = input.arrow === "none" ? "none" : "arrow";
	let startKind: DiagramArrowKind = input.arrow === "both" ? "arrow" : "none";

	if (input.endArrow) {
		endKind = input.endArrow;
	}

	if (input.startArrow) {
		startKind = input.startArrow;
	}

	let head = "";
	let headFill = "";
	let line = "";

	if (points.length < HALF) {
		return {
			line,
			head,
			headFill,
			hit: "",
			points,
			labelPoint: getPolylineMidpoint(points),
		};
	}

	const first = points[0];
	const last = points[points.length - 1];
	let startToward = points[1];
	let endToward = points[points.length - HALF];

	if (route.bezier) {
		startToward = route.bezier[0];
		endToward = route.bezier[1];
	}

	const endMarker = drawArrowMarker(endKind, last, endToward, input.look, input.seed + 1, size);
	const startMarker = drawArrowMarker(
		startKind,
		first,
		startToward,
		input.look,
		input.seed + HALF,
		size,
	);

	head = endMarker.stroke + startMarker.stroke;
	headFill = endMarker.fill + startMarker.fill;
	const endTrim = getArrowMarkerLength(endKind, size);
	const startTrim = getArrowMarkerLength(startKind, size);

	if (route.bezier) {
		const start = movePointToward(first, startToward, startTrim);
		const end = movePointToward(last, endToward, endTrim);

		if (input.look === "sketch") {
			line = buildSketchCurve(
				sampleBezier(start, route.bezier[0], route.bezier[1], end, SKETCH_CURVE_SAMPLES),
				createRandom(input.seed),
			);
		} else {
			line = `M${formatCoordinate(start)}C${formatCoordinate(route.bezier[0])} ${formatCoordinate(route.bezier[1])} ${formatCoordinate(end)}`;
		}
	} else {
		let linePoints = trimEnd(points, endTrim);

		linePoints = trimEnd(linePoints.slice().reverse(), startTrim).reverse();
		line = drawPolyline(linePoints, input.look, input.seed, route.isCurved, route.cornerRadius);
	}

	const routing = input.routing || (input.look === "sketch" ? "curved" : "orthogonal");
	let controlPoints = points;

	if (routing === "curved") {
		controlPoints = [points[0], ...(input.manualWaypoints || []), points[points.length - 1]];
	}

	let labelPoint = getPolylineMidpoint(points);

	if (input.labelPosition === "start") {
		labelPoint = getPolylinePointAt(
			points,
			Math.min(START_LABEL_DISTANCE, getPolylineLength(points) / HALF),
		);
	}

	if (Number.isFinite(input.labelOffset)) {
		labelPoint = getPolylinePointAt(
			points,
			getPolylineLength(points) * Math.max(0, Math.min(1, input.labelOffset!)),
		);
	}

	return {
		routeInput: input,
		line,
		head,
		headFill,
		hit: buildRoundedPolyline(points, 0),
		points,
		controlPoints,
		bezierControls: route.bezier || undefined,
		labelPoint,
	};
}

/**
 * 把点沿指向 toward 的方向移动指定距离
 */
function movePointToward(
	point: DiagramPoint,
	toward: DiagramPoint,
	distance: number,
): DiagramPoint {
	const length = Math.hypot(toward.x - point.x, toward.y - point.y);

	if (!distance || length < EPSILON) {
		return point;
	}

	const ratio = Math.min(distance, length) / length;

	return {
		x: point.x + (toward.x - point.x) * ratio,
		y: point.y + (toward.y - point.y) * ratio,
	};
}

/**
 * 保留两位小数输出坐标
 */
function formatCoordinate(point: DiagramPoint): string {
	return `${Math.round(point.x * COORDINATE_SCALE) / COORDINATE_SCALE} ${Math.round(point.y * COORDINATE_SCALE) / COORDINATE_SCALE}`;
}
