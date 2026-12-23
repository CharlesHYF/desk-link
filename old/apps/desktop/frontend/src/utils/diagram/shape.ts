/**
 * 图示形状的几何计算：轮廓采样、按文字计算尺寸、文字区域与边框交点
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramBox, DiagramPoint, DiagramShapeKind } from "@/types";

export const SHAPE_KINDS: DiagramShapeKind[] = ["rect", "round-rect", "pill", "ellipse", "diamond", "parallelogram", "cylinder", "wave-rect", "framed-rect"];

export const DEFAULT_SHAPE_RADIUS = 6;

const HALF = 2;

const FULL_TURN = Math.PI * 2;

const ARC_SEGMENTS = 6;

const ELLIPSE_SEGMENTS = 28;

const WAVE_SEGMENTS = 12;

const SKEW_HEIGHT_RATIO = 0.45;

const SKEW_WIDTH_RATIO = 0.2;

const CAP_HEIGHT_RATIO = 0.3;

const CAP_WIDTH_RATIO = 0.12;

const CAP_MIN = 8;

// 圆柱文字区域上方让出两个顶部半径，下方让出一个
const CYLINDER_CAP_UNITS = 3;

const WAVE_HEIGHT_RATIO = 0.2;

const WAVE_MAX = 12;

const FRAME_INSET = 10;

const DIAMOND_SCALE = 1.5;

const ELLIPSE_SCALE = 1.36;

const RAY_EPSILON = 1e-9;

/**
 * 计算平行四边形的水平错位
 */
export function getParallelogramSkew(width: number, height: number): number {
	return Math.min(height * SKEW_HEIGHT_RATIO, width * SKEW_WIDTH_RATIO);
}

/**
 * 计算圆柱顶部椭圆的纵向半径
 */
export function getCylinderCapRadius(width: number, height: number): number {
	return Math.min(height * CAP_HEIGHT_RATIO, Math.max(CAP_MIN, width * CAP_WIDTH_RATIO)) / HALF;
}

/**
 * 计算文档形状底部波浪的振幅
 */
export function getWaveAmplitude(height: number): number {
	return Math.min(height * WAVE_HEIGHT_RATIO, WAVE_MAX);
}

/**
 * 读取子流程形状两侧竖线距边框的距离
 */
export function getFrameInset(): number {
	return FRAME_INSET;
}

/**
 * 按圆角半径限制在形状尺寸允许的范围内
 */
export function getClampedRadius(width: number, height: number, radius: number): number {
	return Math.max(0, Math.min(radius, width / HALF, height / HALF));
}

/**
 * 沿圆弧采样点位，不含起点
 */
function pushArcPoints(points: DiagramPoint[], centerX: number, centerY: number, radiusX: number, radiusY: number, startAngle: number, endAngle: number, segments: number): void {
	for (let step = 1; step <= segments; step++) {
		const angle = startAngle + (endAngle - startAngle) * step / segments;

		points.push({
			x: centerX + radiusX * Math.cos(angle),
			y: centerY + radiusY * Math.sin(angle),
		});
	}
}

/**
 * 组装圆角矩形轮廓采样点，按顺时针从左上角圆弧终点开始
 */
function buildRoundRectOutline(width: number, height: number, radius: number): DiagramPoint[] {
	const corner = getClampedRadius(width, height, radius);

	if (corner === 0) {
		return [
			{
				x: 0,
				y: 0,
			},

			{
				x: width,
				y: 0,
			},

			{
				x: width,
				y: height,
			},

			{
				x: 0,
				y: height,
			},
		];
	}

	const points: DiagramPoint[] = [
		{
			x: corner,
			y: 0,
		},
	];

	points.push({
		x: width - corner,
		y: 0,
	});
	pushArcPoints(points, width - corner, corner, corner, corner, -Math.PI / HALF, 0, ARC_SEGMENTS);
	points.push({
		x: width,
		y: height - corner,
	});
	pushArcPoints(points, width - corner, height - corner, corner, corner, 0, Math.PI / HALF, ARC_SEGMENTS);
	points.push({
		x: corner,
		y: height,
	});
	pushArcPoints(points, corner, height - corner, corner, corner, Math.PI / HALF, Math.PI, ARC_SEGMENTS);
	points.push({
		x: 0,
		y: corner,
	});
	pushArcPoints(points, corner, corner, corner, corner, Math.PI, Math.PI * 3 / HALF, ARC_SEGMENTS - 1);

	return points;
}

/**
 * 组装形状轮廓的多边形采样点，用于排线填充与边框交点
 */
export function getShapeOutline(kind: DiagramShapeKind, width: number, height: number, radius = DEFAULT_SHAPE_RADIUS): DiagramPoint[] {
	if (kind === "round-rect") {
		return buildRoundRectOutline(width, height, radius);
	}

	if (kind === "pill") {
		return buildRoundRectOutline(width, height, height / HALF);
	}

	if (kind === "ellipse") {
		const points: DiagramPoint[] = [];

		pushArcPoints(points, width / HALF, height / HALF, width / HALF, height / HALF, 0, FULL_TURN, ELLIPSE_SEGMENTS);

		return points;
	}

	if (kind === "diamond") {
		return [
			{
				x: width / HALF,
				y: 0,
			},

			{
				x: width,
				y: height / HALF,
			},

			{
				x: width / HALF,
				y: height,
			},

			{
				x: 0,
				y: height / HALF,
			},
		];
	}

	if (kind === "parallelogram") {
		const skew = getParallelogramSkew(width, height);

		return [
			{
				x: skew,
				y: 0,
			},

			{
				x: width,
				y: 0,
			},

			{
				x: width - skew,
				y: height,
			},

			{
				x: 0,
				y: height,
			},
		];
	}

	if (kind === "cylinder") {
		const capRadius = getCylinderCapRadius(width, height);
		const points: DiagramPoint[] = [
			{
				x: 0,
				y: capRadius,
			},
		];

		pushArcPoints(points, width / HALF, capRadius, width / HALF, capRadius, Math.PI, FULL_TURN, ARC_SEGMENTS * HALF);
		points.push({
			x: width,
			y: height - capRadius,
		});
		pushArcPoints(points, width / HALF, height - capRadius, width / HALF, capRadius, 0, Math.PI, ARC_SEGMENTS * HALF);

		return points;
	}

	if (kind === "wave-rect") {
		const amplitude = getWaveAmplitude(height);
		const points: DiagramPoint[] = [
			{
				x: 0,
				y: 0,
			},

			{
				x: width,
				y: 0,
			},
		];

		for (let step = 0; step <= WAVE_SEGMENTS; step++) {
			const ratio = step / WAVE_SEGMENTS;

			points.push({
				x: width * (1 - ratio),
				y: height - amplitude / HALF - Math.sin(ratio * FULL_TURN) * amplitude / HALF,
			});
		}

		return points;
	}

	return buildRoundRectOutline(width, height, kind === "framed-rect" ? 0 : radius);
}

/**
 * 按文字区域尺寸计算形状外框尺寸，菱形与椭圆按外接关系放大
 */
export function getShapeSize(kind: DiagramShapeKind, contentWidth: number, contentHeight: number): { width: number; height: number } {
	if (kind === "diamond") {
		return {
			width: contentWidth * DIAMOND_SCALE + contentHeight,
			height: contentHeight * DIAMOND_SCALE + contentHeight / HALF,
		};
	}

	if (kind === "ellipse") {
		return {
			width: contentWidth * ELLIPSE_SCALE,
			height: contentHeight * ELLIPSE_SCALE,
		};
	}

	if (kind === "parallelogram") {
		const skew = contentHeight * SKEW_HEIGHT_RATIO;

		return {
			width: contentWidth + skew * HALF,
			height: contentHeight,
		};
	}

	if (kind === "cylinder") {
		const capRadius = Math.max(CAP_MIN, contentWidth * CAP_WIDTH_RATIO) / HALF;

		return {
			width: contentWidth,
			height: contentHeight + capRadius * CYLINDER_CAP_UNITS,
		};
	}

	if (kind === "wave-rect") {
		return {
			width: contentWidth,
			height: contentHeight + getWaveAmplitude(contentHeight),
		};
	}

	if (kind === "framed-rect") {
		return {
			width: contentWidth + FRAME_INSET * HALF,
			height: contentHeight,
		};
	}

	return {
		width: contentWidth,
		height: contentHeight,
	};
}

/**
 * 计算形状内放置文字的区域，局部坐标
 */
export function getShapeContentBox(kind: DiagramShapeKind, width: number, height: number): DiagramBox {
	if (kind === "cylinder") {
		const capRadius = getCylinderCapRadius(width, height);

		return {
			x: 0,
			y: capRadius * HALF,
			width,
			height: height - capRadius * CYLINDER_CAP_UNITS,
		};
	}

	if (kind === "wave-rect") {
		const amplitude = getWaveAmplitude(height);

		return {
			x: 0,
			y: 0,
			width,
			height: height - amplitude,
		};
	}

	return {
		x: 0,
		y: 0,
		width,
		height,
	};
}

/**
 * 获取矩形中心点
 */
export function getBoxCenter(box: DiagramBox): DiagramPoint {
	return {
		x: box.x + box.width / HALF,
		y: box.y + box.height / HALF,
	};
}

/**
 * 计算从 origin 射向 toward 的射线与形状边框最近的交点，世界坐标；没有交点时返回 origin
 */
export function castShapeRay(kind: DiagramShapeKind, box: DiagramBox, origin: DiagramPoint, toward: DiagramPoint): DiagramPoint {
	const directionX = toward.x - origin.x;
	const directionY = toward.y - origin.y;

	if (Math.abs(directionX) < RAY_EPSILON && Math.abs(directionY) < RAY_EPSILON) {
		return origin;
	}

	const outline = getShapeOutline(kind, box.width, box.height);
	let nearest = Number.POSITIVE_INFINITY;

	for (let index = 0; index < outline.length; index++) {
		const start = outline[index];
		const end = outline[(index + 1) % outline.length];
		const startX = box.x + start.x;
		const startY = box.y + start.y;
		const edgeX = end.x - start.x;
		const edgeY = end.y - start.y;
		const denominator = directionX * edgeY - directionY * edgeX;

		if (Math.abs(denominator) < RAY_EPSILON) {
			continue;
		}

		const rayScale = ((startX - origin.x) * edgeY - (startY - origin.y) * edgeX) / denominator;
		const edgeScale = ((startX - origin.x) * directionY - (startY - origin.y) * directionX) / denominator;

		if (rayScale > 0 && edgeScale >= 0 && edgeScale <= 1 && rayScale < nearest) {
			nearest = rayScale;
		}
	}

	if (!Number.isFinite(nearest)) {
		return origin;
	}

	return {
		x: origin.x + directionX * nearest,
		y: origin.y + directionY * nearest,
	};
}

/**
 * 计算从形状中心射向目标点的射线与形状边框的交点，世界坐标
 */
export function getShapeBorderPoint(kind: DiagramShapeKind, box: DiagramBox, toward: DiagramPoint): DiagramPoint {
	return castShapeRay(kind, box, getBoxCenter(box), toward);
}
