/**
 * 分配重叠线段的通道并绘制可见连线交叉处的跳线
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { buildRoundedPolyline } from "./sketch";

import type { DiagramEdgeDrawing, DiagramPoint } from "@/types";

const CHANNEL_GAP = 8;
const JUMP_RADIUS = 5;
const HALF = 2;
const EPSILON = 0.01;

/**
 * 将自动正交路线的内部通道按序号错开，保留两端锚点
 */
export function buildChannelPoints(
	points: DiagramPoint[],
	offset: number,
	segments?: Array<{ index: number; offset: number }>,
): DiagramPoint[] {
	if (segments?.length && points.length > HALF) {
		const shifted: DiagramPoint[] = [];

		for (const point of points) {
			shifted.push({ ...point });
		}

		for (const segment of segments) {
			const start = shifted[segment.index];
			const end = shifted[segment.index + 1];

			if (!start || !end || segment.index === 0 || segment.index + 1 === points.length - 1) {
				continue;
			}

			const axis = points[segment.index].y === points[segment.index + 1].y ? "y" : "x";

			start[axis] += segment.offset;
			end[axis] += segment.offset;
		}

		return shifted;
	}
	if (!offset || points.length < HALF) {
		return points;
	}

	if (points.length === HALF) {
		const start = points[0];
		const end = points[1];
		const isHorizontal = start.y === end.y;
		const reach = Math.min(
			CHANNEL_GAP * HALF,
			Math.hypot(end.x - start.x, end.y - start.y) / (HALF * HALF),
		);
		const direction = Math.sign(isHorizontal ? end.x - start.x : end.y - start.y);

		if (isHorizontal) {
			return [
				start,

				{ x: start.x + reach * direction, y: start.y },

				{ x: start.x + reach * direction, y: start.y + offset },

				{ x: end.x - reach * direction, y: end.y + offset },

				{ x: end.x - reach * direction, y: end.y },

				end,
			];
		}

		return [
			start,

			{ x: start.x, y: start.y + reach * direction },

			{ x: start.x + offset, y: start.y + reach * direction },

			{ x: end.x + offset, y: end.y - reach * direction },

			{ x: end.x, y: end.y - reach * direction },

			end,
		];
	}

	if (points.length === HALF + 1) {
		const start = points[0];
		const corner = points[1];
		const end = points[HALF];
		const firstLength = Math.hypot(corner.x - start.x, corner.y - start.y);
		const lastLength = Math.hypot(end.x - corner.x, end.y - corner.y);
		const reach = Math.min(CHANNEL_GAP * HALF, firstLength / (HALF * HALF), lastLength / (HALF * HALF));
		const startStub = {
			x: start.x + Math.sign(corner.x - start.x) * reach,
			y: start.y + Math.sign(corner.y - start.y) * reach,
		};
		const endStub = {
			x: end.x - Math.sign(end.x - corner.x) * reach,
			y: end.y - Math.sign(end.y - corner.y) * reach,
		};
		const shiftedCorner = { x: corner.x + offset, y: corner.y + offset };
		const isHorizontal = start.y === corner.y;

		return [
			start,

			startStub,

			isHorizontal ? { x: startStub.x, y: shiftedCorner.y } : { x: shiftedCorner.x, y: startStub.y },

			shiftedCorner,

			isHorizontal ? { x: shiftedCorner.x, y: endStub.y } : { x: endStub.x, y: shiftedCorner.y },

			endStub,

			end,
		];
	}

	const result: DiagramPoint[] = [];

	for (const point of points) {
		result.push({ ...point });
	}

	let longestIndex = 0;
	let longestLength = 0;

	for (let index = 1; index < points.length - HALF; index++) {
		const start = points[index];
		const end = points[index + 1];
		const length = Math.hypot(end.x - start.x, end.y - start.y);

		if (length > longestLength) {
			longestLength = length;
			longestIndex = index;
		}
	}

	const start = result[longestIndex];
	const end = result[longestIndex + 1];
	const axis = start.y === end.y ? "y" : "x";

	start[axis] += offset;
	end[axis] += offset;

	if (longestIndex === 0) {
		result.unshift({ ...points[0] });
		result.push({ ...points[points.length - 1] });
	}

	return result;
}

/**
 * 为后绘制的连线生成半径固定的交叉跳线，忽略端点相交与平行段
 */
export function buildJumpPath(points: DiagramPoint[], earlier: DiagramPoint[][]): string {
	if (points.length < HALF) {
		return "";
	}

	let path = `M${points[0].x} ${points[0].y}`;

	for (let index = 1; index < points.length; index++) {
		const start = points[index - 1];
		const end = points[index];
		const crossings: number[] = [];
		const deltaX = end.x - start.x;
		const deltaY = end.y - start.y;
		const length = Math.hypot(deltaX, deltaY);

		if (!length) {
			continue;
		}

		for (const route of earlier) {
			for (let segment = 1; segment < route.length; segment++) {
				const before = route[segment - 1];
				const after = route[segment];
				const otherX = after.x - before.x;
				const otherY = after.y - before.y;
				const determinant = deltaX * otherY - deltaY * otherX;

				if (Math.abs(determinant) < EPSILON) {
					continue;
				}

				const relativeX = before.x - start.x;
				const relativeY = before.y - start.y;
				const ratio = (relativeX * otherY - relativeY * otherX) / determinant;
				const otherRatio = (relativeX * deltaY - relativeY * deltaX) / determinant;
				const distance = ratio * length;

				if (otherRatio > 0 && otherRatio < 1 && distance > JUMP_RADIUS && distance < length - JUMP_RADIUS) {
					crossings.push(distance);
				}
			}
		}

		crossings.sort((left, right) => left - right);
		let previous = -Infinity;
		const vector = {
			x: deltaX / length,
			y: deltaY / length,
		};

		for (const distance of crossings) {
			if (distance - previous < JUMP_RADIUS * HALF + EPSILON) {
				continue;
			}

			const before = distance - JUMP_RADIUS;
			const after = distance + JUMP_RADIUS;

			path += `L${start.x + vector.x * before} ${start.y + vector.y * before}`;
			path += `A${JUMP_RADIUS} ${JUMP_RADIUS} 0 0 1 ${start.x + vector.x * after} ${start.y + vector.y * after}`;
			previous = distance;
		}

		path += `L${end.x} ${end.y}`;
	}

	return hasCrossings(path) ? path : buildRoundedPolyline(points, JUMP_RADIUS);
}

function hasCrossings(path: string): boolean {
	return path.includes("A");
}

/**
 * 获取同一端口组合的稳定通道偏移
 */
export function getChannelOffset(index: number, count: number): number {
	return (index - (count - 1) / HALF) * CHANNEL_GAP;
}

/**
 * 在可见区域内按绘制顺序更新跳线，移动预览仅传入相关绘制结果
 */
export function applyNetworkJumps(
	root: HTMLElement,
	getDrawing: (id: string) => DiagramEdgeDrawing | null,
): void {
	if (!root.classList.contains("is-formal")) {
		return;
	}

	const earlier: DiagramPoint[][] = [];
	const viewport = root.getBoundingClientRect();

	for (const element of root.querySelectorAll("[data-edge-id]")) {
		const rect = element.getBoundingClientRect();

		if (
			viewport.width &&
			(rect.right < viewport.left ||
				rect.left > viewport.right ||
				rect.bottom < viewport.top ||
				rect.top > viewport.bottom)
		) {
			continue;
		}

		const drawing = getDrawing(element.getAttribute("data-edge-id") || "");
		const input = drawing?.routeInput;

		if (!drawing || !input) {
			continue;
		}

		const path = buildJumpPath(drawing.points, earlier);
		const line = element.querySelector('[data-part="line"]');

		if (path.includes("A")) {
			line?.setAttribute("d", path);
		} else {
			line?.setAttribute("d", drawing.line);
		}

		earlier.push(drawing.points);
	}
}
