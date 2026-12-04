/**
 * 图示的笔画生成：手绘外观的双笔画、弯曲与排线，商务外观的干净路径，两者共用同一几何
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import { createRandom } from "@/utils/diagram/random";
import { DEFAULT_SHAPE_RADIUS, getClampedRadius, getCylinderCapRadius, getFrameInset, getShapeOutline, getWaveAmplitude } from "@/utils/diagram/shape";

import type { DiagramArrowKind, DiagramLook, DiagramPoint, DiagramShapeDrawing, DiagramShapeKind, DiagramShapeOptions } from "@/types";

type RandomSource = () => number;

const HALF = 2;

const FULL_TURN = Math.PI * 2;

const DEGREE = Math.PI / 180;

const ROUGHNESS = 1;

const BOWING = 1;

const MAX_OFFSET = 2;

const SHORT_LINE = 200;

const LONG_LINE = 500;

const LONG_LINE_GAIN = 0.4;

const GAIN_SLOPE = -0.0016668;

const GAIN_BASE = 1.233334;

// 线段过短时端点偏移按长度的十分之一收窄
const SHORT_OFFSET_DIVISOR = 10;

const SHORT_OFFSET_FACTOR = 100;

const DIVERGE_BASE = 0.2;

const DIVERGE_RANGE = 0.2;

const BOW_DIVISOR = 200;

const ELLIPSE_MIN_STEPS = 9;

const ELLIPSE_STEP_FACTOR = ELLIPSE_MIN_STEPS / Math.sqrt(200);

const ELLIPSE_RADIUS_JITTER = 0.05;

const ELLIPSE_START_JITTER = 0.15;

const ELLIPSE_FIRST_OFFSET = 1;

const ELLIPSE_SECOND_OFFSET = 1.5;

const ELLIPSE_INNER_RATIO = 0.96;

const ELLIPSE_OVERLAP_RATIO = 0.99;

const ELLIPSE_OVERLAP_JITTER = 0.06;

const ELLIPSE_END_GAP = 0.01;

const CURVE_JITTER = 1;

const ARC_SAMPLES = 4;

const WAVE_SAMPLES = 10;

const HACHURE_ANGLE = -41;

const RIGHT_ANGLE = 90;

const HACHURE_MIN_GAP = 5;

const HACHURE_MAX_GAP = 10;

const HACHURE_GAP_DIVISOR = 10;

const ARROW_FORMAL_SPREAD = 26 * DEGREE;

const ARROW_SKETCH_SPREAD = 28 * DEGREE;

const ARROW_SKETCH_SCALE = 1.25;

const CATMULL_DIVISOR = 6;

// 二次曲线中点为两端点各占四分之一、拐点占一半
const QUARTER_DIVISOR = 4;

const BAR_RATIO = 0.6;

const TRIANGLE_RATIO = 0.5;

const DIAMOND_RATIO = 1.6;

const DOT_RATIO = 0.42;

const DECIMAL_SCALE = 100;

const MIN_SEGMENT = 0.5;

/**
 * 保留两位小数并转为路径文本
 */
function formatNumber(value: number): string {
	return String(Math.round(value * DECIMAL_SCALE) / DECIMAL_SCALE);
}

/**
 * 组装点位的路径坐标文本
 */
function formatPoint(point: DiagramPoint): string {
	return `${formatNumber(point.x)} ${formatNumber(point.y)}`;
}

/**
 * 生成 [-range, range] 内按粗糙度与长度增益缩放的随机偏移
 */
function getOffset(random: RandomSource, range: number, gain: number): number {
	return ROUGHNESS * gain * (random() * range * HALF - range);
}

/**
 * 计算长度增益：短线保持原始抖动，长线减弱抖动避免过度歪斜
 */
function getRoughnessGain(length: number): number {
	if (length < SHORT_LINE) {
		return 1;
	}

	if (length > LONG_LINE) {
		return LONG_LINE_GAIN;
	}

	return GAIN_SLOPE * length + GAIN_BASE;
}

/**
 * 生成一笔手绘直线：贝塞尔曲线带轻微弯曲，端点随机偏移
 */
function buildSketchStroke(from: DiagramPoint, to: DiagramPoint, random: RandomSource, isOverlay: boolean): string {
	const length = Math.hypot(to.x - from.x, to.y - from.y);
	const gain = getRoughnessGain(length);
	let offset = MAX_OFFSET;

	if (offset * offset * SHORT_OFFSET_FACTOR > length * length) {
		offset = length / SHORT_OFFSET_DIVISOR;
	}

	const jitter = isOverlay ? offset / HALF : offset;
	const diverge = DIVERGE_BASE + random() * DIVERGE_RANGE;
	const bowX = getOffset(random, BOWING * MAX_OFFSET * (to.y - from.y) / BOW_DIVISOR, gain);
	const bowY = getOffset(random, BOWING * MAX_OFFSET * (from.x - to.x) / BOW_DIVISOR, gain);
	const start = {
		x: from.x + getOffset(random, jitter, gain),
		y: from.y + getOffset(random, jitter, gain),
	};
	const controlA = {
		x: bowX + from.x + (to.x - from.x) * diverge + getOffset(random, jitter, gain),
		y: bowY + from.y + (to.y - from.y) * diverge + getOffset(random, jitter, gain),
	};
	const controlB = {
		x: bowX + from.x + HALF * (to.x - from.x) * diverge + getOffset(random, jitter, gain),
		y: bowY + from.y + HALF * (to.y - from.y) * diverge + getOffset(random, jitter, gain),
	};
	const end = {
		x: to.x + getOffset(random, jitter, gain),
		y: to.y + getOffset(random, jitter, gain),
	};

	return `M${formatPoint(start)}C${formatPoint(controlA)} ${formatPoint(controlB)} ${formatPoint(end)}`;
}

/**
 * 生成手绘直线：两笔略有偏差的笔画
 */
export function buildSketchLine(from: DiagramPoint, to: DiagramPoint, random: RandomSource): string {
	if (Math.hypot(to.x - from.x, to.y - from.y) < MIN_SEGMENT) {
		return "";
	}

	return buildSketchStroke(from, to, random, false) + buildSketchStroke(from, to, random, true);
}

/**
 * 生成经过全部点位的 Catmull-Rom 平滑曲线路径
 */
export function buildCurvePath(points: DiagramPoint[]): string {
	if (points.length < HALF) {
		return "";
	}

	let path = `M${formatPoint(points[0])}`;

	if (points.length === HALF) {
		return `${path}L${formatPoint(points[1])}`;
	}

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

		path += `C${formatPoint(controlA)} ${formatPoint(controlB)} ${formatPoint(next)}`;
	}

	return path;
}

/**
 * 生成经过点位的手绘曲线：每个点随机偏移后连成平滑曲线，画两遍
 */
export function buildSketchCurve(points: DiagramPoint[], random: RandomSource): string {
	if (points.length < HALF) {
		return "";
	}

	let path = "";

	for (let pass = 0; pass < HALF; pass++) {
		const jitter = pass === 0 ? CURVE_JITTER : CURVE_JITTER / HALF;
		const moved: DiagramPoint[] = [];

		for (const point of points) {
			moved.push({
				x: point.x + getOffset(random, jitter, 1),
				y: point.y + getOffset(random, jitter, 1),
			});
		}

		path += buildCurvePath(moved);
	}

	return path;
}

/**
 * 生成手绘折线：每段两笔
 */
export function buildSketchPolyline(points: DiagramPoint[], random: RandomSource, isClosed: boolean): string {
	let path = "";
	const count = isClosed ? points.length : points.length - 1;

	for (let index = 0; index < count; index++) {
		path += buildSketchLine(points[index], points[(index + 1) % points.length], random);
	}

	return path;
}

/**
 * 采样椭圆上的点位：起点落在略小的半径上，终点越过起点，形成手绘的首尾交叠
 */
function buildEllipsePoints(centerX: number, centerY: number, radiusX: number, radiusY: number, random: RandomSource, offset: number, overlap: number): DiagramPoint[] {
	const perimeter = Math.sqrt(FULL_TURN * Math.sqrt((radiusX * radiusX + radiusY * radiusY) / HALF));
	const steps = Math.ceil(Math.max(ELLIPSE_MIN_STEPS, ELLIPSE_STEP_FACTOR * perimeter));
	const increment = FULL_TURN / steps;
	const startAngle = getOffset(random, ELLIPSE_START_JITTER, 1) - Math.PI / HALF;
	const points: DiagramPoint[] = [
		{
			x: getOffset(random, offset, 1) + centerX + ELLIPSE_INNER_RATIO * radiusX * Math.cos(startAngle - increment),
			y: getOffset(random, offset, 1) + centerY + ELLIPSE_INNER_RATIO * radiusY * Math.sin(startAngle - increment),
		},
	];
	const endAngle = FULL_TURN + startAngle - ELLIPSE_END_GAP;

	for (let angle = startAngle; angle < endAngle; angle += increment) {
		points.push({
			x: getOffset(random, offset, 1) + centerX + radiusX * Math.cos(angle),
			y: getOffset(random, offset, 1) + centerY + radiusY * Math.sin(angle),
		});
	}

	points.push({
		x: getOffset(random, offset, 1) + centerX + radiusX * Math.cos(startAngle + FULL_TURN + overlap / HALF),
		y: getOffset(random, offset, 1) + centerY + radiusY * Math.sin(startAngle + FULL_TURN + overlap / HALF),
	});
	points.push({
		x: getOffset(random, offset, 1) + centerX + ELLIPSE_OVERLAP_RATIO * radiusX * Math.cos(startAngle + overlap),
		y: getOffset(random, offset, 1) + centerY + ELLIPSE_OVERLAP_RATIO * radiusY * Math.sin(startAngle + overlap),
	});
	points.push({
		x: getOffset(random, offset, 1) + centerX + ELLIPSE_INNER_RATIO * radiusX * Math.cos(startAngle + overlap / HALF),
		y: getOffset(random, offset, 1) + centerY + ELLIPSE_INNER_RATIO * radiusY * Math.sin(startAngle + overlap / HALF),
	});

	return points;
}

/**
 * 生成手绘椭圆：两遍略有偏差的闭合曲线
 */
export function buildSketchEllipse(centerX: number, centerY: number, width: number, height: number, random: RandomSource): string {
	const radiusX = width / HALF + getOffset(random, width / HALF * ELLIPSE_RADIUS_JITTER, 1);
	const radiusY = height / HALF + getOffset(random, height / HALF * ELLIPSE_RADIUS_JITTER, 1);
	const perimeter = Math.sqrt(FULL_TURN * Math.sqrt((radiusX * radiusX + radiusY * radiusY) / HALF));
	const increment = FULL_TURN / Math.ceil(Math.max(ELLIPSE_MIN_STEPS, ELLIPSE_STEP_FACTOR * perimeter));
	const overlap = increment * getOffset(random, ELLIPSE_OVERLAP_JITTER, 1);
	const first = buildEllipsePoints(centerX, centerY, radiusX, radiusY, random, ELLIPSE_FIRST_OFFSET, overlap);
	const second = buildEllipsePoints(centerX, centerY, radiusX, radiusY, random, ELLIPSE_SECOND_OFFSET, 0);

	return buildCurvePath(first) + buildCurvePath(second);
}

/**
 * 生成手绘圆弧：沿弧采样后连成手绘曲线
 */
function buildSketchArc(centerX: number, centerY: number, radiusX: number, radiusY: number, startAngle: number, endAngle: number, random: RandomSource): string {
	const points: DiagramPoint[] = [];

	for (let step = 0; step <= ARC_SAMPLES; step++) {
		const angle = startAngle + (endAngle - startAngle) * step / ARC_SAMPLES;

		points.push({
			x: centerX + radiusX * Math.cos(angle),
			y: centerY + radiusY * Math.sin(angle),
		});
	}

	return buildSketchCurve(points, random);
}

/**
 * 生成手绘圆角矩形：四边直线加四个圆角弧
 */
function buildSketchRoundRect(width: number, height: number, radius: number, random: RandomSource): string {
	const corner = getClampedRadius(width, height, radius);

	if (corner === 0) {
		return buildSketchPolyline(getShapeOutline("rect", width, height, 0), random, true);
	}

	let path = buildSketchLine({
		x: corner,
		y: 0,
	}, {
		x: width - corner,
		y: 0,
	}, random);

	path += buildSketchArc(width - corner, corner, corner, corner, -Math.PI / HALF, 0, random);
	path += buildSketchLine({
		x: width,
		y: corner,
	}, {
		x: width,
		y: height - corner,
	}, random);
	path += buildSketchArc(width - corner, height - corner, corner, corner, 0, Math.PI / HALF, random);
	path += buildSketchLine({
		x: width - corner,
		y: height,
	}, {
		x: corner,
		y: height,
	}, random);
	path += buildSketchArc(corner, height - corner, corner, corner, Math.PI / HALF, Math.PI, random);
	path += buildSketchLine({
		x: 0,
		y: height - corner,
	}, {
		x: 0,
		y: corner,
	}, random);
	path += buildSketchArc(corner, corner, corner, corner, Math.PI, Math.PI * 3 / HALF, random);

	return path;
}

/**
 * 组装商务外观的圆角矩形路径
 */
function buildFormalRoundRect(width: number, height: number, radius: number): string {
	const corner = getClampedRadius(width, height, radius);

	if (corner === 0) {
		return `M0 0H${formatNumber(width)}V${formatNumber(height)}H0Z`;
	}

	const arc = `A${formatNumber(corner)} ${formatNumber(corner)} 0 0 1 `;

	return `M${formatNumber(corner)} 0H${formatNumber(width - corner)}${arc}${formatNumber(width)} ${formatNumber(corner)}V${formatNumber(height - corner)}${arc}${formatNumber(width - corner)} ${formatNumber(height)}H${formatNumber(corner)}${arc}0 ${formatNumber(height - corner)}V${formatNumber(corner)}${arc}${formatNumber(corner)} 0Z`;
}

/**
 * 组装闭合多边形路径
 */
function buildPolygonPath(points: DiagramPoint[]): string {
	let path = "";

	for (const [index, point] of points.entries()) {
		path += `${index === 0 ? "M" : "L"}${formatPoint(point)}`;
	}

	return `${path}Z`;
}

/**
 * 组装商务外观的形状轮廓路径，同时用作手绘外观的实心底
 */
function buildFormalOutline(kind: DiagramShapeKind, width: number, height: number, radius: number): string {
	if (kind === "round-rect") {
		return buildFormalRoundRect(width, height, radius);
	}

	if (kind === "pill") {
		return buildFormalRoundRect(width, height, height / HALF);
	}

	if (kind === "ellipse") {
		const radiusText = `${formatNumber(width / HALF)} ${formatNumber(height / HALF)}`;

		return `M0 ${formatNumber(height / HALF)}A${radiusText} 0 1 0 ${formatNumber(width)} ${formatNumber(height / HALF)}A${radiusText} 0 1 0 0 ${formatNumber(height / HALF)}Z`;
	}

	if (kind === "diamond" || kind === "parallelogram" || kind === "wave-rect") {
		return buildPolygonPath(getShapeOutline(kind, width, height, radius));
	}

	if (kind === "cylinder") {
		const capRadius = getCylinderCapRadius(width, height);
		const radiusText = `${formatNumber(width / HALF)} ${formatNumber(capRadius)}`;

		return `M0 ${formatNumber(capRadius)}A${radiusText} 0 0 1 ${formatNumber(width)} ${formatNumber(capRadius)}V${formatNumber(height - capRadius)}A${radiusText} 0 0 1 0 ${formatNumber(height - capRadius)}Z`;
	}

	if (kind === "framed-rect") {
		return buildFormalRoundRect(width, height, 0);
	}

	return buildFormalRoundRect(width, height, radius);
}

/**
 * 组装商务外观的形状细节线：圆柱顶面前沿与子流程两侧竖线
 */
function buildFormalDetail(kind: DiagramShapeKind, width: number, height: number): string {
	if (kind === "cylinder") {
		const capRadius = getCylinderCapRadius(width, height);

		return `M0 ${formatNumber(capRadius)}A${formatNumber(width / HALF)} ${formatNumber(capRadius)} 0 0 0 ${formatNumber(width)} ${formatNumber(capRadius)}`;
	}

	if (kind === "framed-rect") {
		const inset = getFrameInset();

		return `M${formatNumber(inset)} 0V${formatNumber(height)}M${formatNumber(width - inset)} 0V${formatNumber(height)}`;
	}

	return "";
}

/**
 * 生成手绘外观的形状描边
 */
function buildSketchOutline(kind: DiagramShapeKind, width: number, height: number, radius: number, random: RandomSource): string {
	if (kind === "round-rect") {
		return buildSketchRoundRect(width, height, radius, random);
	}

	if (kind === "pill") {
		return buildSketchRoundRect(width, height, height / HALF, random);
	}

	if (kind === "ellipse") {
		return buildSketchEllipse(width / HALF, height / HALF, width, height, random);
	}

	if (kind === "diamond" || kind === "parallelogram") {
		return buildSketchPolyline(getShapeOutline(kind, width, height, radius), random, true);
	}

	if (kind === "cylinder") {
		const capRadius = getCylinderCapRadius(width, height);
		let path = buildSketchEllipse(width / HALF, capRadius, width, capRadius * HALF, random);

		path += buildSketchLine({
			x: 0,
			y: capRadius,
		}, {
			x: 0,
			y: height - capRadius,
		}, random);
		path += buildSketchLine({
			x: width,
			y: capRadius,
		}, {
			x: width,
			y: height - capRadius,
		}, random);
		path += buildSketchArc(width / HALF, height - capRadius, width / HALF, capRadius, 0, Math.PI, random);

		return path;
	}

	if (kind === "wave-rect") {
		const amplitude = getWaveAmplitude(height);
		const waveTop = height - amplitude;
		const wave: DiagramPoint[] = [];

		for (let step = 0; step <= WAVE_SAMPLES; step++) {
			const ratio = step / WAVE_SAMPLES;

			wave.push({
				x: width * (1 - ratio),
				y: height - amplitude / HALF - Math.sin(ratio * FULL_TURN) * amplitude / HALF,
			});
		}

		let path = buildSketchPolyline([
			{
				x: 0,
				y: waveTop + amplitude / HALF,
			},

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
				y: waveTop + amplitude / HALF,
			},
		], random, false);

		path += buildSketchCurve(wave, random);

		return path;
	}

	if (kind === "framed-rect") {
		const inset = getFrameInset();
		let path = buildSketchPolyline(getShapeOutline("rect", width, height, 0), random, true);

		path += buildSketchLine({
			x: inset,
			y: 0,
		}, {
			x: inset,
			y: height,
		}, random);
		path += buildSketchLine({
			x: width - inset,
			y: 0,
		}, {
			x: width - inset,
			y: height,
		}, random);

		return path;
	}

	return buildSketchPolyline(getShapeOutline("rect", width, height, 0), random, true);
}

/**
 * 按大小计算排线间距：大形状线距更宽
 */
export function getHachureGap(width: number, height: number): number {
	return Math.min(HACHURE_MAX_GAP, Math.max(HACHURE_MIN_GAP, Math.sqrt(width * height) / HACHURE_GAP_DIVISOR));
}

/**
 * 计算多边形内的排线线段：先旋转到水平扫描，再旋转回原角度
 */
export function buildHachureSegments(polygon: DiagramPoint[], gap: number, angle = HACHURE_ANGLE): Array<[DiagramPoint, DiagramPoint]> {
	const radians = angle * DEGREE;
	const cos = Math.cos(radians);
	const sin = Math.sin(radians);
	const rotated: DiagramPoint[] = [];
	let minY = Number.POSITIVE_INFINITY;
	let maxY = Number.NEGATIVE_INFINITY;

	for (const point of polygon) {
		const next = {
			x: point.x * cos + point.y * sin,
			y: -point.x * sin + point.y * cos,
		};

		rotated.push(next);
		minY = Math.min(minY, next.y);
		maxY = Math.max(maxY, next.y);
	}

	const segments: Array<[DiagramPoint, DiagramPoint]> = [];

	if (rotated.length < HALF + 1 || gap <= 0) {
		return segments;
	}

	for (let scanY = minY + gap / HALF; scanY < maxY; scanY += gap) {
		const crossings: number[] = [];

		for (let index = 0; index < rotated.length; index++) {
			const start = rotated[index];
			const end = rotated[(index + 1) % rotated.length];
			const isCrossing = (start.y <= scanY && end.y > scanY) || (end.y <= scanY && start.y > scanY);

			if (!isCrossing) {
				continue;
			}

			crossings.push(start.x + (scanY - start.y) * (end.x - start.x) / (end.y - start.y));
		}

		crossings.sort((left, right) => left - right);

		for (let index = 0; index + 1 < crossings.length; index += HALF) {
			segments.push([
				{
					x: crossings[index] * cos - scanY * sin,
					y: crossings[index] * sin + scanY * cos,
				},
				{
					x: crossings[index + 1] * cos - scanY * sin,
					y: crossings[index + 1] * sin + scanY * cos,
				},
			]);
		}
	}

	return segments;
}

/**
 * 生成手绘排线：每条线一笔
 */
function buildSketchHachure(polygon: DiagramPoint[], gap: number, random: RandomSource, angle: number): string {
	let path = "";

	for (const [from, to] of buildHachureSegments(polygon, gap, angle)) {
		if (Math.hypot(to.x - from.x, to.y - from.y) < MIN_SEGMENT) {
			continue;
		}

		path += buildSketchStroke(from, to, random, true);
	}

	return path;
}

/**
 * 绘制形状：返回实心底、描边与排线路径，局部坐标原点为形状左上角
 */
export function drawShape(kind: DiagramShapeKind, width: number, height: number, look: DiagramLook, seed: number, options: DiagramShapeOptions = {}): DiagramShapeDrawing {
	const radius = options.radius === undefined ? DEFAULT_SHAPE_RADIUS : options.radius;
	const fill = buildFormalOutline(kind, width, height, radius);

	if (look !== "sketch") {
		return {
			fill,
			stroke: fill + buildFormalDetail(kind, width, height),
			hachure: "",
		};
	}

	const random = createRandom(seed);
	const stroke = buildSketchOutline(kind, width, height, radius, random);
	let hachure = "";

	if (options.fillStyle === "hachure" || options.fillStyle === "cross-hatch") {
		const gap = options.hachureGap === undefined ? getHachureGap(width, height) : options.hachureGap;
		const outline = getShapeOutline(kind, width, height, radius);

		hachure = buildSketchHachure(outline, gap, random, HACHURE_ANGLE);

		if (options.fillStyle === "cross-hatch") {
			hachure += buildSketchHachure(outline, gap, random, HACHURE_ANGLE + RIGHT_ANGLE);
		}
	}

	return {
		fill,
		stroke,
		hachure,
	};
}

/**
 * 组装带圆角拐点的折线路径，商务外观连线使用
 */
export function buildRoundedPolyline(points: DiagramPoint[], radius: number): string {
	if (points.length < HALF) {
		return "";
	}

	let path = `M${formatPoint(points[0])}`;

	for (let index = 1; index < points.length - 1; index++) {
		const before = points[index - 1];
		const current = points[index];
		const after = points[index + 1];
		const lengthIn = Math.hypot(current.x - before.x, current.y - before.y);
		const lengthOut = Math.hypot(after.x - current.x, after.y - current.y);
		const corner = Math.min(radius, lengthIn / HALF, lengthOut / HALF);

		if (corner < MIN_SEGMENT || lengthIn === 0 || lengthOut === 0) {
			path += `L${formatPoint(current)}`;
			continue;
		}

		const entry = {
			x: current.x - (current.x - before.x) / lengthIn * corner,
			y: current.y - (current.y - before.y) / lengthIn * corner,
		};
		const exit = {
			x: current.x + (after.x - current.x) / lengthOut * corner,
			y: current.y + (after.y - current.y) / lengthOut * corner,
		};

		path += `L${formatPoint(entry)}Q${formatPoint(current)} ${formatPoint(exit)}`;
	}

	return `${path}L${formatPoint(points[points.length - 1])}`;
}

/**
 * 绘制连线：商务为圆角折线，手绘为曲线或两笔直线
 */
export function drawPolyline(points: DiagramPoint[], look: DiagramLook, seed: number, isCurved: boolean, radius = DEFAULT_SHAPE_RADIUS): string {
	if (look !== "sketch") {
		return buildRoundedPolyline(points, radius);
	}

	const random = createRandom(seed);

	if (isCurved && points.length > HALF) {
		return buildSketchCurve(points, random);
	}

	return buildSketchRoundedPolyline(points, radius, random);
}

/**
 * 生成带圆角拐点的手绘折线：直段两笔，拐角为手绘短弧
 */
export function buildSketchRoundedPolyline(points: DiagramPoint[], radius: number, random: RandomSource): string {
	if (points.length < HALF) {
		return "";
	}

	let path = "";
	let cursor = points[0];

	for (let index = 1; index < points.length - 1; index++) {
		const before = points[index - 1];
		const current = points[index];
		const after = points[index + 1];
		const lengthIn = Math.hypot(current.x - before.x, current.y - before.y);
		const lengthOut = Math.hypot(after.x - current.x, after.y - current.y);
		const corner = Math.min(radius, lengthIn / HALF, lengthOut / HALF);

		if (corner < MIN_SEGMENT) {
			path += buildSketchLine(cursor, current, random);
			cursor = current;
			continue;
		}

		const entry = {
			x: current.x - (current.x - before.x) / lengthIn * corner,
			y: current.y - (current.y - before.y) / lengthIn * corner,
		};
		const exit = {
			x: current.x + (after.x - current.x) / lengthOut * corner,
			y: current.y + (after.y - current.y) / lengthOut * corner,
		};

		path += buildSketchLine(cursor, entry, random);
		path += buildSketchCurve([entry, {
			x: (entry.x + exit.x) / QUARTER_DIVISOR + current.x / HALF,
			y: (entry.y + exit.y) / QUARTER_DIVISOR + current.y / HALF,
		}, exit], random);
		cursor = exit;
	}

	return path + buildSketchLine(cursor, points[points.length - 1], random);
}

/**
 * 绘制连线端点标记，返回描边部分与填充部分：箭头与竖线只描边，实心三角、圆点、菱形填充
 */
export function drawArrowMarker(kind: DiagramArrowKind, tip: DiagramPoint, from: DiagramPoint, look: DiagramLook, seed: number, size: number): { stroke: string; fill: string } {
	if (kind === "none") {
		return {
			stroke: "",
			fill: "",
		};
	}

	const angle = Math.atan2(tip.y - from.y, tip.x - from.x);
	const unitX = Math.cos(angle);
	const unitY = Math.sin(angle);
	const isSketch = look === "sketch";
	const random = createRandom(seed);

	/**
	 * 计算沿连线方向后退 back、垂直方向偏移 side 处的点
	 */
	const pointAt = (back: number, side: number): DiagramPoint => ({
		x: tip.x - unitX * back - unitY * side,
		y: tip.y - unitY * back + unitX * side,
	});

	if (kind === "arrow") {
		const length = isSketch ? size * ARROW_SKETCH_SCALE : size;
		const spread = Math.tan(isSketch ? ARROW_SKETCH_SPREAD : ARROW_FORMAL_SPREAD) * length;
		const left = pointAt(length, spread);
		const right = pointAt(length, -spread);

		return {
			stroke: isSketch ? buildSketchLine(left, tip, random) + buildSketchLine(right, tip, random) : `M${formatPoint(left)}L${formatPoint(tip)}L${formatPoint(right)}`,
			fill: "",
		};
	}

	if (kind === "bar") {
		const top = pointAt(0, size * BAR_RATIO);
		const bottom = pointAt(0, -size * BAR_RATIO);

		return {
			stroke: isSketch ? buildSketchLine(top, bottom, random) : `M${formatPoint(top)}L${formatPoint(bottom)}`,
			fill: "",
		};
	}

	let outline: DiagramPoint[] = [];

	if (kind === "triangle") {
		outline = [tip, pointAt(size, size * TRIANGLE_RATIO), pointAt(size, -size * TRIANGLE_RATIO)];
	} else if (kind === "diamond") {
		outline = [tip, pointAt(size * DIAMOND_RATIO / HALF, size * DOT_RATIO), pointAt(size * DIAMOND_RATIO, 0), pointAt(size * DIAMOND_RATIO / HALF, -size * DOT_RATIO)];
	} else {
		const center = pointAt(size * DOT_RATIO, 0);
		const radius = size * DOT_RATIO;
		const radiusText = formatNumber(radius);

		return {
			stroke: isSketch ? buildSketchEllipse(center.x, center.y, radius * HALF, radius * HALF, random) : "",
			fill: `M${formatNumber(center.x - radius)} ${formatNumber(center.y)}A${radiusText} ${radiusText} 0 1 0 ${formatNumber(center.x + radius)} ${formatNumber(center.y)}A${radiusText} ${radiusText} 0 1 0 ${formatNumber(center.x - radius)} ${formatNumber(center.y)}Z`,
		};
	}

	return {
		stroke: isSketch ? buildSketchPolyline(outline, random, true) : "",
		fill: buildPolygonPath(outline),
	};
}

/**
 * 读取端点标记沿连线方向占用的长度，连线在该处收尾
 */
export function getArrowMarkerLength(kind: DiagramArrowKind, size: number): number {
	if (kind === "triangle") {
		return size;
	}

	if (kind === "diamond") {
		return size * DIAMOND_RATIO;
	}

	if (kind === "dot") {
		return size * DOT_RATIO * HALF;
	}

	return 0;
}

/**
 * 绘制箭头：商务为实心三角，手绘为两笔开口箭头
 */
export function drawArrowHead(tip: DiagramPoint, from: DiagramPoint, look: DiagramLook, seed: number, size: number): string {
	const angle = Math.atan2(tip.y - from.y, tip.x - from.x);

	if (look !== "sketch") {
		const left = {
			x: tip.x - size * Math.cos(angle - ARROW_FORMAL_SPREAD),
			y: tip.y - size * Math.sin(angle - ARROW_FORMAL_SPREAD),
		};
		const right = {
			x: tip.x - size * Math.cos(angle + ARROW_FORMAL_SPREAD),
			y: tip.y - size * Math.sin(angle + ARROW_FORMAL_SPREAD),
		};

		return `M${formatPoint(tip)}L${formatPoint(left)}L${formatPoint(right)}Z`;
	}

	const random = createRandom(seed);
	const length = size * ARROW_SKETCH_SCALE;
	const left = {
		x: tip.x - length * Math.cos(angle - ARROW_SKETCH_SPREAD),
		y: tip.y - length * Math.sin(angle - ARROW_SKETCH_SPREAD),
	};
	const right = {
		x: tip.x - length * Math.cos(angle + ARROW_SKETCH_SPREAD),
		y: tip.y - length * Math.sin(angle + ARROW_SKETCH_SPREAD),
	};

	return buildSketchLine(left, tip, random) + buildSketchLine(right, tip, random);
}
