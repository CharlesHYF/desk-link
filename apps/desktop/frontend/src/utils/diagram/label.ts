/**
 * 图示连线标签的位置计算：沿走线挑选候选点，避开节点、其他标签与其他连线
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import { isBoxIntersecting } from "@/utils/diagram/edit";
import { getPolylineLength, getPolylinePointAt } from "@/utils/diagram/route";

import type { DiagramBox, DiagramLabelInput, DiagramPoint } from "@/types";

const HALF = 2;

const LABEL_GAP = 4;

const START_DISTANCES = [30, 44, 58, 72];

const MIDDLE_RATIOS = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.12, 0.88];

const NODE_PENALTY = 100;

const LABEL_PENALTY = 100;

const LINE_PENALTY = 1;

const EPSILON = 0.01;

/**
 * 以中心点组装标签矩形
 */
function buildLabelBox(center: DiagramPoint, width: number, height: number): DiagramBox {
	return {
		x: center.x - width / HALF,
		y: center.y - height / HALF,
		width,
		height,
	};
}

/**
 * 判断线段是否与矩形相交
 */
function isSegmentCrossingBox(start: DiagramPoint, end: DiagramPoint, box: DiagramBox): boolean {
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
		if (Math.abs(direction) < EPSILON) {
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
 * 列出标签的候选中心：判断分支标签优先靠近起点，其余优先线段中点
 */
function getCandidates(label: DiagramLabelInput): DiagramPoint[] {
	const length = getPolylineLength(label.points);
	const candidates: DiagramPoint[] = [];

	if (label.isNearStart) {
		for (const distance of START_DISTANCES) {
			if (distance < length - label.height) {
				candidates.push(getPolylinePointAt(label.points, distance));
			}
		}
	}

	let longest = -1;
	let longestLength = 0;

	for (let index = 1; index < label.points.length; index++) {
		const segment = Math.hypot(label.points[index].x - label.points[index - 1].x, label.points[index].y - label.points[index - 1].y);

		if (segment > longestLength) {
			longestLength = segment;
			longest = index;
		}
	}

	if (longest > 0 && !label.isNearStart) {
		candidates.push({
			x: (label.points[longest].x + label.points[longest - 1].x) / HALF,
			y: (label.points[longest].y + label.points[longest - 1].y) / HALF,
		});
	}

	for (const ratio of MIDDLE_RATIOS) {
		candidates.push(getPolylinePointAt(label.points, length * ratio));
	}

	return candidates;
}

/**
 * 计算全部连线标签的位置：按顺序逐个放置，候选点按碰撞代价取最小，与节点、已放置标签、其他连线都不重叠时直接采用
 */
export function placeEdgeLabels(labels: DiagramLabelInput[], obstacles: DiagramBox[], lines: Array<{ id: string; points: DiagramPoint[] }>): Record<string, DiagramPoint> {
	const result: Record<string, DiagramPoint> = {};
	const placed: DiagramBox[] = [];

	for (const label of labels) {
		if (label.points.length < HALF) {
			continue;
		}

		let best: DiagramPoint | null = null;
		let bestScore = Number.POSITIVE_INFINITY;

		for (const candidate of getCandidates(label)) {
			const box = buildLabelBox(candidate, label.width + LABEL_GAP * HALF, label.height + LABEL_GAP * HALF);
			let score = 0;

			for (const obstacle of obstacles) {
				if (isBoxIntersecting(box, obstacle)) {
					score += NODE_PENALTY;
				}
			}

			for (const other of placed) {
				if (isBoxIntersecting(box, other)) {
					score += LABEL_PENALTY;
				}
			}

			for (const line of lines) {
				if (line.id === label.id) {
					continue;
				}

				for (let index = 1; index < line.points.length; index++) {
					if (isSegmentCrossingBox(line.points[index - 1], line.points[index], box)) {
						score += LINE_PENALTY;
					}
				}
			}

			if (score < bestScore) {
				bestScore = score;
				best = candidate;
			}

			if (score === 0) {
				break;
			}
		}

		if (best) {
			result[label.id] = best;
			placed.push(buildLabelBox(best, label.width, label.height));
		}
	}

	return result;
}
