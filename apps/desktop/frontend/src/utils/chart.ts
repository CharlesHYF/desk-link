/**
 * 图表的刻度、曲线、柱状布局、环形扇区与补间计算
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */

export interface TickResult {
	ticks: number[];
	max: number;
}

export interface CartesianSeries {
	key: string;
	isHidden?: boolean;
}

export interface CartesianOptions {
	labels: string[];
	series: CartesianSeries[];
	values: number[][];
	width: number;
	height: number;
	type: "line" | "bar";
	stackProgress: number;
	curve: "smooth" | "linear";
	yMax: number;
	yTickCount?: number;
	radius?: number;
}

export interface ChartPadding {
	left: number;
	top: number;
	right: number;
	bottom: number;
}

export interface ChartPoint {
	x: number;
	y: number;
	value: number;
	index: number;
}

export interface ChartLine {
	key: string;
	seriesIndex: number;
	path: string;
	area: string;
	points: ChartPoint[];
}

export interface ChartBarRect {
	x: number;
	y: number;
	width: number;
	height: number;
	value: number;
	index: number;
	path: string;
}

export interface ChartBarGroup {
	key: string;
	seriesIndex: number;
	rects: ChartBarRect[];
}

export interface ChartAxisTick {
	position: number;
	label: string;
	isVisible: boolean;
}

export interface CartesianGeometry {
	padding: ChartPadding;
	plotWidth: number;
	plotHeight: number;
	band: number;
	base: number;
	xs: number[];
	lines: ChartLine[];
	bars: ChartBarGroup[];
	xTicks: ChartAxisTick[];
	yTicks: ChartAxisTick[];
}

export interface DonutArc {
	path: string;
	percent: number;
}

export interface DonutOptions {
	size?: number;
	thickness?: number;
	padAngle?: number;
}

type Point = [number, number];

const NICE_STEPS = [1, 2, 2.5, 5, 10];

const DECIMAL_BASE = 10;

const TICK_PRECISION = 6;

const HUNDRED_MILLION = 1e8;

const TEN_THOUSAND = 1e4;

const ONE_THOUSAND = 1e3;

const LABEL_PRECISION = 1;

const VALUE_PRECISION = 2;

const DEFAULT_TICK_COUNT = 4;

const DEFAULT_BAR_RADIUS = 5;

const LABEL_CHAR_WIDTH = 6.6;

const LABEL_GAP = 10;

const MIN_LEFT_PADDING = 28;

const PADDING_TOP = 10;

const PADDING_RIGHT = 10;

const PADDING_BOTTOM = 26;

const MIN_PLOT_SIZE = 10;

const MIN_LABEL_SPACING = 44;

const BAR_INNER_RATIO = 0.62;

const BAR_GAP = 3;

const MIN_BAR_WIDTH = 2;

const VISIBLE_BAR_HEIGHT = 0.5;

const HALF = 0.5;

const HERMITE_FACTOR = 3;

const DEFAULT_DONUT_SIZE = 200;

const DEFAULT_DONUT_THICKNESS = 0.26;

const DEFAULT_DONUT_PAD = 0.025;

const DONUT_EDGE = 4;

const MIN_SWEEP = 0.0005;

const FULL_CIRCLE_EPSILON = 1e-6;

const FULL_CIRCLE_TRIM = 1e-4;

const EASE_POWER = 3;

/**
 * 计算刻度间隔，使刻度落在 1 / 2 / 2.5 / 5 / 10 的整倍数上
 * @param span 数值跨度
 * @param count 期望刻度数
 */
function getNiceStep(span: number, count: number): number {
	const raw = span / Math.max(1, count);
	const magnitude = Math.pow(DECIMAL_BASE, Math.floor(Math.log10(raw || 1)));
	const normalized = raw / magnitude;

	for (const step of NICE_STEPS) {
		if (normalized <= step) {
			return step * magnitude;
		}
	}

	return DECIMAL_BASE * magnitude;
}

/**
 * 计算 0 到最大值之间的刻度
 * @param max 最大值
 * @param count 期望刻度数
 */
export function buildTicks(max: number, count: number = DEFAULT_TICK_COUNT): TickResult {
	const safeMax = max > 0 ? max : 1;
	const step = getNiceStep(safeMax, count);
	const top = Math.ceil(safeMax / step) * step;
	const ticks: number[] = [];

	for (let value = 0; value <= top + step * HALF; value += step) {
		ticks.push(Number(value.toFixed(TICK_PRECISION)));
	}

	return {
		ticks,
		max: top,
	};
}

/**
 * 将数值格式化为带 k / 万 / 亿 单位的短标签
 * @param value 数值
 */
export function formatShortNumber(value: number): string {
	const absolute = Math.abs(value);

	if (absolute >= HUNDRED_MILLION) {
		return `${Number((value / HUNDRED_MILLION).toFixed(LABEL_PRECISION))}亿`;
	}

	if (absolute >= TEN_THOUSAND) {
		return `${Number((value / TEN_THOUSAND).toFixed(LABEL_PRECISION))}万`;
	}

	if (absolute >= ONE_THOUSAND) {
		return `${Number((value / ONE_THOUSAND).toFixed(LABEL_PRECISION))}k`;
	}

	return String(Number(value.toFixed(VALUE_PRECISION)));
}

/**
 * 将数值格式化为千分位完整数字
 * @param value 数值
 */
export function formatFullNumber(value: number | null | undefined): string {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return "--";
	}

	return Number(value).toLocaleString("zh-CN", {
		maximumFractionDigits: VALUE_PRECISION,
	});
}

/**
 * 生成单调三次插值的平滑曲线路径
 * @param points 坐标点
 */
export function buildMonotonePath(points: Point[]): string {
	const count = points.length;

	if (!count) {
		return "";
	}

	if (count === 1) {
		return `M${points[0][0]},${points[0][1]}`;
	}

	const deltaX: number[] = [];
	const slopes: number[] = [];
	const tangents: number[] = new Array<number>(count).fill(0);

	for (let index = 0; index < count - 1; index++) {
		deltaX.push(points[index + 1][0] - points[index][0]);
		slopes.push((points[index + 1][1] - points[index][1]) / (deltaX[index] || 1));
	}

	tangents[0] = slopes[0];
	tangents[count - 1] = slopes[count - 2];

	for (let index = 1; index < count - 1; index++) {
		const previous = slopes[index - 1];
		const current = slopes[index];

		if (previous * current <= 0) {
			tangents[index] = 0;
			continue;
		}

		const weightLeft = 2 * deltaX[index] + deltaX[index - 1];
		const weightRight = deltaX[index] + 2 * deltaX[index - 1];
		tangents[index] = (HERMITE_FACTOR * (deltaX[index - 1] + deltaX[index])) / (weightLeft / previous + weightRight / current);
	}

	let path = `M${points[0][0]},${points[0][1]}`;

	for (let index = 0; index < count - 1; index++) {
		const handle = deltaX[index] / HERMITE_FACTOR;
		const start = points[index];
		const end = points[index + 1];
		path += `C${start[0] + handle},${start[1] + tangents[index] * handle} ${end[0] - handle},${end[1] - tangents[index + 1] * handle} ${end[0]},${end[1]}`;
	}

	return path;
}

/**
 * 生成折线路径
 * @param points 坐标点
 */
export function buildLinearPath(points: Point[]): string {
	let path = "";

	for (const [index, point] of points.entries()) {
		path += `${index ? "L" : "M"}${point[0]},${point[1]}`;
	}

	return path;
}

/**
 * 生成顶部圆角的柱形路径
 * @param x 左上角横坐标
 * @param y 左上角纵坐标
 * @param width 宽度
 * @param height 高度
 * @param radius 圆角半径
 */
export function buildRoundTopRect(x: number, y: number, width: number, height: number, radius: number): string {
	if (height <= 0 || width <= 0) {
		return "";
	}

	const safeRadius = Math.min(radius, width * HALF, height);

	return `M${x},${y + height}V${y + safeRadius}Q${x},${y} ${x + safeRadius},${y}H${x + width - safeRadius}Q${x + width},${y} ${x + width},${y + safeRadius}V${y + height}Z`;
}

/**
 * 计算直角坐标图（折线 / 面积 / 柱状）的全部几何信息，stackProgress 在分组与堆叠之间插值
 * @param options 数据与尺寸
 */
export function buildCartesian(options: CartesianOptions): CartesianGeometry {
	const tickCount = options.yTickCount ?? DEFAULT_TICK_COUNT;
	const radius = options.radius ?? DEFAULT_BAR_RADIUS;
	const progress = options.stackProgress;
	const labelCount = options.labels.length;
	const tickResult = buildTicks(options.yMax, tickCount);
	const tickLabels: string[] = [];
	let longestLabel = 0;

	for (const tick of tickResult.ticks) {
		const label = formatShortNumber(tick);
		tickLabels.push(label);
		longestLabel = Math.max(longestLabel, label.length);
	}

	const padding: ChartPadding = {
		left: Math.max(MIN_LEFT_PADDING, longestLabel * LABEL_CHAR_WIDTH + LABEL_GAP),
		top: PADDING_TOP,
		right: PADDING_RIGHT,
		bottom: PADDING_BOTTOM,
	};
	const plotWidth = Math.max(MIN_PLOT_SIZE, options.width - padding.left - padding.right);
	const plotHeight = Math.max(MIN_PLOT_SIZE, options.height - padding.top - padding.bottom);
	const band = plotWidth / Math.max(1, labelCount);
	const toY = (value: number): number => padding.top + plotHeight - (value / tickResult.max) * plotHeight;
	const toX = (index: number): number => {
		if (options.type === "bar") {
			return padding.left + band * index + band * HALF;
		}

		if (labelCount > 1) {
			return padding.left + (plotWidth * index) / (labelCount - 1);
		}

		return padding.left + plotWidth * HALF;
	};
	const labelEvery = Math.max(1, Math.ceil((labelCount * MIN_LABEL_SPACING) / plotWidth));
	const xs: number[] = [];
	const xTicks: ChartAxisTick[] = [];

	for (const [index, label] of options.labels.entries()) {
		xs.push(toX(index));
		xTicks.push({
			position: toX(index),
			label,
			isVisible: index % labelEvery === 0,
		});
	}

	const yTicks: ChartAxisTick[] = [];

	for (const [index, tick] of tickResult.ticks.entries()) {
		yTicks.push({
			position: toY(tick),
			label: tickLabels[index],
			isVisible: true,
		});
	}

	const lerp = (from: number, to: number): number => from + (to - from) * progress;
	const accumulated: number[] = new Array<number>(labelCount).fill(0);
	const lines: ChartLine[] = [];
	const bars: ChartBarGroup[] = [];
	const visibleIndexes: number[] = [];

	for (const [seriesIndex, series] of options.series.entries()) {
		if (!series.isHidden) {
			visibleIndexes.push(seriesIndex);
		}
	}

	if (options.type === "bar") {
		const inner = band * BAR_INNER_RATIO;
		const columnCount = Math.max(1, visibleIndexes.length);
		const groupWidth = Math.max(MIN_BAR_WIDTH, (inner - BAR_GAP * (columnCount - 1)) / columnCount);
		const stackWidth = Math.max(MIN_BAR_WIDTH, inner * BAR_INNER_RATIO);

		for (const [seriesIndex, series] of options.series.entries()) {
			const visibleOrder = Math.max(0, visibleIndexes.indexOf(seriesIndex));
			const rects: ChartBarRect[] = [];

			for (let index = 0; index < labelCount; index++) {
				const value = options.values[seriesIndex][index] || 0;
				const groupX = toX(index) - inner * HALF + visibleOrder * (groupWidth + BAR_GAP);
				const stackX = toX(index) - stackWidth * HALF;
				const top = lerp(toY(value), toY(accumulated[index] + value));
				const bottom = lerp(toY(0), toY(accumulated[index]));
				accumulated[index] += value;
				rects.push({
					x: lerp(groupX, stackX),
					y: top,
					width: lerp(groupWidth, stackWidth),
					height: Math.max(0, bottom - top),
					value,
					index,
					path: "",
				});
			}

			bars.push({
				key: series.key,
				seriesIndex,
				rects,
			});
		}

		for (let index = 0; index < labelCount; index++) {
			let topRect: ChartBarRect | null = null;

			for (const group of bars) {
				const rect = group.rects[index];

				if (!options.series[group.seriesIndex].isHidden && rect.height > VISIBLE_BAR_HEIGHT) {
					topRect = rect;
				}
			}

			for (const group of bars) {
				const rect = group.rects[index];
				const isRounded = progress < HALF || rect === topRect;
				const rectRadius = isRounded ? radius : radius * Math.max(0, 1 - progress * 2);
				rect.path = buildRoundTopRect(rect.x, rect.y, rect.width, rect.height, rectRadius);
			}
		}
	} else {
		const buildPath = options.curve === "smooth" ? buildMonotonePath : buildLinearPath;

		for (const [seriesIndex, series] of options.series.entries()) {
			const upper: Point[] = [];
			const lower: Point[] = [];
			const points: ChartPoint[] = [];

			for (let index = 0; index < labelCount; index++) {
				const value = options.values[seriesIndex][index] || 0;
				const baseValue = accumulated[index] * progress;
				lower.push([toX(index), toY(baseValue)]);
				upper.push([toX(index), toY(baseValue + value)]);
				accumulated[index] += value;
				points.push({
					x: toX(index),
					y: toY(baseValue + value),
					value,
					index,
				});
			}

			const path = buildPath(upper);
			let area = `${path}L`;
			const reversedLower: string[] = [];

			for (let index = lower.length - 1; index >= 0; index--) {
				reversedLower.push(`${lower[index][0]},${lower[index][1]}`);
			}

			area += `${reversedLower.join("L")}Z`;
			lines.push({
				key: series.key,
				seriesIndex,
				path,
				area,
				points,
			});
		}
	}

	return {
		padding,
		plotWidth,
		plotHeight,
		band,
		base: toY(0),
		xs,
		lines,
		bars,
		xTicks,
		yTicks,
	};
}

/**
 * 生成环形扇区路径
 * @param center 圆心坐标
 * @param innerRadius 内半径
 * @param outerRadius 外半径
 * @param startAngle 起始角（弧度，0 为正上方）
 * @param endAngle 结束角
 */
export function buildArcPath(center: number, innerRadius: number, outerRadius: number, startAngle: number, endAngle: number): string {
	let safeEnd = endAngle;

	if (safeEnd - startAngle >= Math.PI * 2 - FULL_CIRCLE_EPSILON) {
		safeEnd = startAngle + Math.PI * 2 - FULL_CIRCLE_TRIM;
	}

	const isLarge = safeEnd - startAngle > Math.PI ? 1 : 0;
	const toPoint = (radius: number, angle: number): Point => [center + radius * Math.sin(angle), center - radius * Math.cos(angle)];
	const outerStart = toPoint(outerRadius, startAngle);
	const outerEnd = toPoint(outerRadius, safeEnd);
	const innerEnd = toPoint(innerRadius, safeEnd);
	const innerStart = toPoint(innerRadius, startAngle);

	return `M${outerStart[0]},${outerStart[1]}A${outerRadius},${outerRadius} 0 ${isLarge} 1 ${outerEnd[0]},${outerEnd[1]}L${innerEnd[0]},${innerEnd[1]}A${innerRadius},${innerRadius} 0 ${isLarge} 0 ${innerStart[0]},${innerStart[1]}Z`;
}

/**
 * 计算环形图各扇区
 * @param values 各项数值
 * @param options 尺寸、厚度与间隔
 */
export function buildDonut(values: number[], options: DonutOptions = {}): DonutArc[] {
	const size = options.size ?? DEFAULT_DONUT_SIZE;
	const thickness = options.thickness ?? DEFAULT_DONUT_THICKNESS;
	const padAngle = options.padAngle ?? DEFAULT_DONUT_PAD;
	let total = 0;
	let positiveCount = 0;

	for (const value of values) {
		total += Math.max(0, value);

		if (value > 0) {
			positiveCount++;
		}
	}

	const safeTotal = total || 1;
	const center = size * HALF;
	const outerRadius = center - DONUT_EDGE;
	const innerRadius = outerRadius * (1 - thickness * 2);
	const gap = positiveCount > 1 ? padAngle : 0;
	const arcs: DonutArc[] = [];
	let angle = 0;

	for (const value of values) {
		const sweep = (Math.max(0, value) / safeTotal) * Math.PI * 2;
		const startAngle = angle + gap * HALF;
		const endAngle = Math.max(startAngle, angle + sweep - gap * HALF);
		angle += sweep;
		arcs.push({
			path: sweep > MIN_SWEEP ? buildArcPath(center, innerRadius, outerRadius, startAngle, endAngle) : "",
			percent: Math.max(0, value) / safeTotal,
		});
	}

	return arcs;
}

/**
 * 三次缓出曲线
 * @param progress 0-1 进度
 */
export function easeOutCubic(progress: number): number {
	return 1 - Math.pow(1 - progress, EASE_POWER);
}

/**
 * 在两组数值之间逐帧补间，返回取消函数
 * @param from 起始数值
 * @param to 目标数值
 * @param duration 时长（毫秒），为 0 时立即完成
 * @param onFrame 每帧回调
 */
export function tweenValues(from: number[], to: number[], duration: number, onFrame: (values: number[]) => void): () => void {
	if (!duration || typeof requestAnimationFrame === "undefined") {
		onFrame(to.slice());

		return () => undefined;
	}

	const startTime = performance.now();
	let frameId = 0;

	const step = (time: number): void => {
		const progress = Math.min(1, (time - startTime) / duration);
		const eased = easeOutCubic(progress);
		const frame: number[] = [];

		for (const [index, target] of to.entries()) {
			const origin = from[index] ?? 0;
			frame.push(origin + (target - origin) * eased);
		}

		onFrame(frame);

		if (progress < 1) {
			frameId = requestAnimationFrame(step);
		}
	};

	frameId = requestAnimationFrame(step);

	return () => cancelAnimationFrame(frameId);
}
