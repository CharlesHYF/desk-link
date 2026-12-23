/**
 * 绘制按阶段排列的旅程评分曲线与触点表格，并管理评分和步骤排序编辑
 * 创建日期：2026-10-14
 * 修改日期：2026-12-04
 */
import {
	applyStyleChangeToItems,
	buildNodeStyleVars,
	buildStrokeClassNames,
	buildTextBlock,
	createDiagramController,
	createHistory,
	createStylePanel,
	drawPolyline,
	drawShape,
	filterUniqueById,
	getFontSizePx,
	getSketchFillStyle,
	hashSeed,
	loadSketchFont,
	normalizeNodeStyle,
	openTextEditor,
	toggleId,
} from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type {
	JourneyData,
	JourneyStage,
	JourneyStep,
	DiagramLook,
	DiagramNodeStyle,
	DiagramPoint,
	DiagramStyleSchema,
	DiagramStyleSelection,
} from "@/types";

export interface JourneyOptions {
	data?: JourneyData;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
	onChange?: (next: JourneyData) => void;
	onSelect?: (ids: string[]) => void;
}

interface JourneyColumn {
	step: JourneyStep;
	x: number;
}

interface JourneyStageView {
	stage: JourneyStage;
	x: number;
	width: number;
}

interface JourneyGesture {
	id: string;
	mode: "score" | "order" | "text";
	start: DiagramPoint;
	point: DiagramPoint;
	score: number;
	pointerId: number;
	isMoved: boolean;
}

const SVG_NS = "http://www.w3.org/2000/svg";
const COLUMN_WIDTH = 148;
const ROW_LABEL_WIDTH = 96;
const SIDE_PADDING = 16;
const TEXT_PADDING = 12;
const TOP_PADDING = 18;
const HEADER_MIN_HEIGHT = 42;
const PLOT_GAP = 36;
const SCORE_GAP = 42;
const MIN_SCORE = 1;
const MAX_SCORE = 5;
const DEFAULT_SCORE = 3;
const POINT_RADIUS = 8;
const HIT_RADIUS = 18;
const HALF = 2;
const LINE_HEIGHT = 22;
const MIN_ROW_HEIGHT = 56;
const LABEL_GAP = 20;
const BOTTOM_PADDING = 20;
const TOOLBAR_HEIGHT = 52;
const DRAG_THRESHOLD = 3;
const PANEL_OPEN_DELAY = 250;
const DEFAULT_SEED = 1;
const CURVE_CONTROL_RATIO = 0.45;
const CURVE_SAMPLE_COUNT = 12;
const FACE_RADIUS = 9;
const FACE_EYE_OFFSET = 3;
const FACE_MOUTH_OFFSET = 4;
const SCORE_COLORS = ["red", "orange", "yellow", "blue", "green"];
const STAGE_COLORS = ["blue", "violet", "green", "orange"];
const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize", "textAlign"],
	edge: [],
};
const EMPTY_DATA: JourneyData = {
	stages: [],
	steps: [],
	rows: [],
};

/**
 * 将评分限制为五档整数，非有限数使用中档
 */
function normalizeScore(score: number): number {
	return Number.isFinite(score)
		? Math.max(MIN_SCORE, Math.min(MAX_SCORE, Math.round(score)))
		: DEFAULT_SCORE;
}

/**
 * 统一过滤重复 id，并把无效阶段引用放入最后阶段
 */
function normalizeData(source: JourneyData): JourneyData {
	const stages: JourneyStage[] = [];
	const steps: JourneyStep[] = [];
	const rows: NonNullable<JourneyData["rows"]> = [];
	const ids = new Set<string>();

	for (const stage of filterUniqueById(source.stages || [], "旅程图阶段")) {
		ids.add(stage.id);
		stages.push({
			...stage,
			label: String(stage.label ?? ""),
			style: normalizeNodeStyle(stage.style),
		});
	}

	for (const step of filterUniqueById(source.steps || [], "旅程图步骤")) {
		if (ids.has(step.id) || !stages.length) {
			continue;
		}

		ids.add(step.id);
		steps.push({
			...step,
			label: String(step.label ?? ""),
			stage: stages.some((stage) => stage.id === step.stage)
				? step.stage
				: stages[stages.length - 1].id,
			score: normalizeScore(step.score),
			style: normalizeNodeStyle(step.style),
		});
	}

	for (const row of filterUniqueById(source.rows || [], "旅程图行")) {
		if (!ids.has(row.id)) {
			ids.add(row.id);
			rows.push({
				...row,
				label: String(row.label ?? ""),
			});
		}
	}

	return {
		stages,
		steps,
		rows,
	};
}

/**
 * 创建 SVG 元素，文字仅通过 textContent 写入
 */
function createSvg(
	tag: string,
	attributes: Record<string, string | number>,
	parent: Element,
): SVGElement {
	const element = document.createElementNS(SVG_NS, tag);

	for (const [name, value] of Object.entries(attributes)) {
		element.setAttribute(name, String(value));
	}

	parent.appendChild(element);

	return element;
}

/**
 * 用两种字体测量文字，保持切换外观时的行高一致
 */
function buildLabel(text: string, width: number, style: DiagramNodeStyle = {}) {
	const options = {
		maxWidth: width - TEXT_PADDING * HALF,
		formalSize: getFontSizePx(style.fontSize, "formal"),
		sketchSize: getFontSizePx(style.fontSize, "sketch"),
		lineHeight: LINE_HEIGHT,
	};
	const initial = buildTextBlock(text, options);

	if (initial.lines.length <= 1) {
		return initial;
	}

	const measurementOptions = {
		...options,
		maxWidth: Infinity,
	};
	const lines: string[] = [];
	const segmenter = new Intl.Segmenter("zh", {
		granularity: "word",
	});
	let measuredWidth = 0;

	for (const paragraph of text.split("\n")) {
		const paragraphStart = lines.length;
		let line = "";

		for (const token of segmenter.segment(paragraph)) {
			const candidate = line + token.segment;
			const measured = buildTextBlock(candidate, measurementOptions);

			if (line && measured.width > options.maxWidth && !/^[，。、；：！？）】》]+$/.test(token.segment)) {
				lines.push(line.trimEnd());
				line = token.segment.trimStart();
			} else {
				line = candidate;
			}
		}

		if (line.length === 1 && lines.length > paragraphStart) {
			const previous = lines[lines.length - 1];

			if (previous.length > HALF) {
				line = previous.slice(-1) + line;
				lines[lines.length - 1] = previous.slice(0, -1);
			}
		}

		lines.push(line);
	}

	const wrapped: string[] = [];

	for (const line of lines) {
		const block = buildTextBlock(line, options);

		if (block.lines.length > 1) {
			const lastIndex = block.lines.length - 1;

			if (block.lines[lastIndex].length === 1 && block.lines[lastIndex - 1].length > HALF) {
				const previous = block.lines[lastIndex - 1];

				block.lines[lastIndex] = previous.slice(-1) + block.lines[lastIndex];
				block.lines[lastIndex - 1] = previous.slice(0, -1);
			}
		}

		for (const value of block.lines) {
			wrapped.push(value);
			measuredWidth = Math.max(measuredWidth, buildTextBlock(value, measurementOptions).width);
		}
	}

	return {
		lines: wrapped,
		width: measuredWidth,
		height: wrapped.length * LINE_HEIGHT,
	};
}

/**
 * 写入换行文字并按对齐方式定位
 */
function renderText(
	parent: Element,
	text: string,
	x: number,
	y: number,
	width: number,
	style: DiagramNodeStyle = {},
): void {
	const block = buildLabel(text, width, style);
	const alignment = style.textAlign || "center";
	let textX = x + width / HALF;
	let anchor = "middle";

	if (alignment === "left") {
		textX = x + TEXT_PADDING;
		anchor = "start";
	} else if (alignment === "right") {
		textX = x + width - TEXT_PADDING;
		anchor = "end";
	}

	const label = createSvg(
		"text",
		{
			class: "ch-diagram__label-text ch-journey__text",
			"text-anchor": anchor,
		},
		parent,
	);

	label.style.setProperty("text-anchor", anchor);

	for (const [index, line] of block.lines.entries()) {
		createSvg(
			"tspan",
			{
				x: textX,
				y: y + LINE_HEIGHT * (index + 1) - TEXT_PADDING / HALF,
			},
			label,
		).textContent = line;
	}
}

/**
 * 生成单调横向的平滑评分曲线与采样点，避免曲线超出相邻评分范围
 */
function buildCurve(points: DiagramPoint[]): { path: string; samples: DiagramPoint[] } {
	if (!points.length) {
		return {
			path: "",
			samples: [],
		};
	}

	let path = `M${points[0].x} ${points[0].y}`;
	const samples = [points[0]];

	for (let index = 1; index < points.length; index++) {
		const from = points[index - 1];
		const to = points[index];
		const controlGap = (to.x - from.x) * CURVE_CONTROL_RATIO;

		path += `C${from.x + controlGap} ${from.y} ${to.x - controlGap} ${to.y} ${to.x} ${to.y}`;

		for (let sample = 1; sample <= CURVE_SAMPLE_COUNT; sample++) {
			const progress = sample / CURVE_SAMPLE_COUNT;
			const inverse = 1 - progress;

			samples.push({
				x:
					inverse ** 3 * from.x +
					3 * inverse ** 2 * progress * (from.x + controlGap) +
					3 * inverse * progress ** 2 * (to.x - controlGap) +
					progress ** 3 * to.x,
				y:
					inverse ** 3 * from.y +
					3 * inverse ** 2 * progress * from.y +
					3 * inverse * progress ** 2 * to.y +
					progress ** 3 * to.y,
			});
		}
	}

	return {
		path,
		samples,
	};
}

/**
 * 创建固定版式旅程图，复用公共历史、文字编辑与样式面板
 */
export function createJourney(root: HTMLElement, initial: JourneyOptions) {
	let options = { ...initial };
	let current = normalizeData(options.data || EMPTY_DATA);
	let lastEmitted: JourneyData | null = null;
	let selection: string[] = [];
	let columns: JourneyColumn[] = [];
	let pointElements: Record<string, SVGElement> = {};
	let stageViews: JourneyStageView[] = [];
	let gesture: JourneyGesture | null = null;
	let isDestroyed = false;
	let headerHeight = HEADER_MIN_HEIGHT;
	let plotTop = TOP_PADDING + headerHeight + PLOT_GAP;
	let plotBottom = plotTop + (MAX_SCORE - MIN_SCORE) * SCORE_GAP;
	let chartHeight = 0;
	let hoveredId = "";
	let cancelEditor: (() => void) | null = null;
	let panelTimer: ReturnType<typeof setTimeout> | null = null;
	const history = createHistory<JourneyData>();
	const prefix = createUid("journey");
	const scroll = document.createElement("div");
	const toolbar = document.createElement("div");

	root.classList.add("ch-diagram", "ch-journey");
	root.tabIndex = 0;
	scroll.className = "ch-journey__scroll";
	toolbar.className = "ch-diagram__toolbar";
	toolbar.setAttribute("role", "toolbar");
	toolbar.setAttribute("aria-label", "旅程编辑");
	toolbar.setAttribute("data-diagram-ui", "");
	toolbar.setAttribute("data-diagram-toolbar", "");
	root.append(toolbar, scroll);

	const controller = createDiagramController(root, {
		isEditable: () => Boolean(options.editable),
		getNodeBoxes: () => ({}),
		getSelection: () => selection,
		onSelect: (ids) => setSelection(ids),
		onDelete: (ids) => deleteElements(ids),
		onUndo: () => undoChange(),
		onRedo: () => redoChange(),
	});
	const panel = createStylePanel(root, STYLE_SCHEMA, (change) => {
		commitChange({
			...current,
			stages: applyStyleChangeToItems(current.stages, selection, change),
			steps: applyStyleChangeToItems(current.steps, selection, change),
		});
	});

	/**
	 * 更新面板选中值，仅提供阶段和步骤的节点样式
	 */
	function updatePanel(): void {
		const selected: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		if (options.editable) {
			for (const element of [...current.stages, ...current.steps]) {
				if (selection.includes(element.id)) {
					selected.nodes.push({
						style: normalizeNodeStyle(element.style),
					});
				}
			}
		}

		panel.update(selected);
		const panelElement = root.querySelector<HTMLElement>(".ch-diagram__panel");

		if (panelElement) {
			panelElement.hidden = Boolean(gesture) || !selected.nodes.length;
		}

		if (!gesture) {
			root.classList.toggle("has-journey-selection", Boolean(selected.nodes.length));
		}
	}

	/**
	 * 选择元素并同步对应列与阶段高亮
	 */
	function setSelection(ids: string[]): void {
		selection = ids;

		for (const element of scroll.querySelectorAll<SVGElement>("[data-journey-id]")) {
			element.classList.toggle(
				"is-selected",
				ids.includes(element.getAttribute("data-journey-id") || ""),
			);
		}

		updatePanel();
		options.onSelect?.([...selection]);
	}

	/**
	 * 写入节点样式，未设置颜色时使用阶段色或评分色
	 */
	function applyElementStyle(
		element: SVGElement,
		style: DiagramNodeStyle | undefined,
		color: string,
	): void {
		const normalized = normalizeNodeStyle(style);
		const look = getLook();

		element.classList.add(
			...buildStrokeClassNames(normalized.strokeWidth, normalized.strokeStyle).split(" "),
		);
		element.style.setProperty("--journey-color", color);

		for (const [name, value] of Object.entries(buildNodeStyleVars(normalized, look))) {
			element.style.setProperty(name, value);
		}
	}

	function getLook(): DiagramLook {
		return options.look === "sketch" ? "sketch" : "formal";
	}

	function getScoreY(score: number): number {
		return plotTop + (MAX_SCORE - score) * SCORE_GAP;
	}

	/**
	 * 绘制评分表情刻度，使用 SVG 路径代替字符图标
	 */
	function renderFace(parent: Element, score: number, y: number): void {
		const centerX = ROW_LABEL_WIDTH / HALF;
		const face = createSvg(
			"g",
			{
				class: "ch-journey__face",
				"data-score-tick": score,
				transform: `translate(${centerX} ${y})`,
			},
			parent,
		);

		createSvg(
			"circle",
			{
				cx: 0,
				cy: 0,
				r: FACE_RADIUS,
			},
			face,
		);
		createSvg(
			"path",
			{
				d: `M${-FACE_EYE_OFFSET} -2v1M${FACE_EYE_OFFSET} -2v1`,
			},
			face,
		);
		const bend = ((score - DEFAULT_SCORE) * FACE_MOUTH_OFFSET) / HALF;

		createSvg(
			"path",
			{
				d: `M-4 3Q0 ${3 + bend} 4 3`,
			},
			face,
		);
		createSvg(
			"text",
			{
				x: FACE_RADIUS + TEXT_PADDING,
				y: TEXT_PADDING / HALF,
				class: "ch-journey__tick-label",
			},
			face,
		).textContent = String(score);
	}

	/**
	 * 绘制阶段色块或评分圆点，手绘填充复用公共排线
	 */
	function renderShape(
		parent: Element,
		id: string,
		width: number,
		height: number,
		style: DiagramNodeStyle | undefined,
		isPoint = false,
	): void {
		const normalized = normalizeNodeStyle(style);
		const drawing = drawShape(
			isPoint ? "ellipse" : "round-rect",
			width,
			height,
			getLook(),
			hashSeed(options.seed || DEFAULT_SEED, id),
			{
				fillStyle: getSketchFillStyle(normalized, true),
			},
		);

		for (const [part, path] of Object.entries(drawing)) {
			if ((part === "fill" || part === "stroke" || part === "hachure") && path) {
				createSvg(
					"path",
					{
						class: `ch-diagram__shape-${part}`,
						d: path,
					},
					parent,
				);
			}
		}
	}

	/**
	 * 按属性值查找元素，避免特殊 id 被解释为选择器
	 */
	function getSvgElement(attribute: string, value: string): Element | null {
		for (const element of scroll.querySelectorAll(`[${attribute}]`)) {
			if (element.getAttribute(attribute) === value) {
				return element;
			}
		}

		return null;
	}

	/**
	 * 只更新评分圆点与曲线，拖动期间保持表格和阶段布局
	 */
	function renderCurve(previewId = "", previewScore = DEFAULT_SCORE): void {
		const svg = scroll.querySelector("svg");
		const curveGroup = scroll.querySelector(".ch-journey__curve-group");

		if (!svg || !curveGroup) {
			return;
		}

		const points: DiagramPoint[] = [];

		for (const column of columns) {
			const score = column.step.id === previewId ? previewScore : column.step.score;
			const y = getScoreY(score);

			points.push({
				x: column.x + COLUMN_WIDTH / HALF,
				y,
			});
			const marker = pointElements[column.step.id];

			if (!previewId || column.step.id === previewId) {
				marker?.setAttribute("transform", `translate(${column.x + COLUMN_WIDTH / HALF} ${y})`);
				marker?.setAttribute("data-score", String(score));
			}
		}

		const curve = buildCurve(points);
		const line = curveGroup.querySelector(".ch-journey__curve");
		const area = curveGroup.querySelector(".ch-journey__area");
		const fillPath = points.length
			? `${curve.path}L${points[points.length - 1].x} ${plotBottom + LABEL_GAP}H${points[0].x}Z`
			: "";

		line?.setAttribute(
			"d",
			getLook() === "sketch"
				? drawPolyline(
						curve.samples,
						"sketch",
						hashSeed(options.seed || DEFAULT_SEED, "curve"),
						true,
					)
				: curve.path,
		);
		area?.setAttribute("d", fillPath);
	}

	/**
	 * 按阶段分组计算宽度，文字测量结果决定标题与表格行高
	 */
	function renderChart(): void {
		root.classList.toggle("is-formal", getLook() === "formal");
		root.classList.toggle("is-sketch", getLook() === "sketch");
		root.classList.toggle("is-editable", Boolean(options.editable));
		toolbar.hidden = !options.editable;
		scroll.replaceChildren();
		columns = [];
		pointElements = {};
		stageViews = [];
		headerHeight = HEADER_MIN_HEIGHT;
		let x = ROW_LABEL_WIDTH;

		for (const stage of current.stages) {
			const startX = x;

			for (const step of current.steps) {
				if (step.stage === stage.id) {
					columns.push({
						step,
						x,
					});
					x += COLUMN_WIDTH;
				}
			}

			if (startX === x) {
				x += COLUMN_WIDTH;
			}

			const width = x - startX;

			headerHeight = Math.max(
				headerHeight,
				buildLabel(stage.label, width, stage.style).height + TEXT_PADDING * HALF,
			);
			stageViews.push({
				stage,
				x: startX,
				width,
			});
		}

		plotTop = TOP_PADDING + headerHeight + PLOT_GAP;
		plotBottom = plotTop + (MAX_SCORE - MIN_SCORE) * SCORE_GAP;
		let labelHeight = LINE_HEIGHT;

		for (const column of columns) {
			labelHeight = Math.max(
				labelHeight,
				buildLabel(column.step.label, COLUMN_WIDTH, column.step.style).height,
			);
		}

		const labelTop = plotBottom + LABEL_GAP * HALF;
		let rowY = labelTop + labelHeight + TEXT_PADDING * HALF;
		const rowHeights: number[] = [];

		for (const row of current.rows || []) {
			let rowHeight = Math.max(
				MIN_ROW_HEIGHT,
				buildLabel(row.label, ROW_LABEL_WIDTH).height + TEXT_PADDING * HALF,
			);

			for (const column of columns) {
				rowHeight = Math.max(
					rowHeight,
					buildLabel(String(column.step.cells?.[row.id] ?? ""), COLUMN_WIDTH, column.step.style)
						.height +
						TEXT_PADDING * HALF,
				);
			}

			rowHeights.push(rowHeight);
		}

		chartHeight = rowY + BOTTOM_PADDING;

		for (const height of rowHeights) {
			chartHeight += height;
		}

		const svg = createSvg(
			"svg",
			{
				class: "ch-diagram__svg ch-journey__svg",
				width: x + SIDE_PADDING,
				height: chartHeight,
				role: "img",
				"aria-label": "用户旅程图",
			},
			scroll,
		);
		const defs = createSvg("defs", {}, svg);
		const gradient = createSvg(
			"linearGradient",
			{
				id: `${prefix}-gradient`,
				x1: 0,
				x2: 0,
				y1: 0,
				y2: 1,
			},
			defs,
		);

		createSvg(
			"stop",
			{
				offset: "0%",
				"stop-color": "var(--ch-primary)",
				"stop-opacity": 0.16,
			},
			gradient,
		);
		createSvg(
			"stop",
			{
				offset: "100%",
				"stop-color": "var(--ch-primary)",
				"stop-opacity": 0,
			},
			gradient,
		);
		const pattern = createSvg(
			"pattern",
			{
				id: `${prefix}-hachure`,
				width: 8,
				height: 8,
				patternUnits: "userSpaceOnUse",
				patternTransform: "rotate(-41)",
			},
			defs,
		);

		createSvg(
			"path",
			{
				d: "M0 0V8",
				stroke: "var(--ch-primary)",
				"stroke-opacity": 0.16,
			},
			pattern,
		);

		if (!current.stages.length) {
			const empty = document.createElement("div");

			empty.className = "ch-diagram__empty";
			empty.textContent = "暂无内容";
			scroll.appendChild(empty);
		}

		for (const score of [5, 4, 3, 2, 1]) {
			const y = getScoreY(score);

			createSvg(
				"path",
				{
					class: "ch-journey__grid-line",
					d: `M${ROW_LABEL_WIDTH} ${y}H${x}`,
				},
				svg,
			);
			renderFace(svg, score, y);
		}

		for (const [index, view] of stageViews.entries()) {
			const group = createSvg(
				"g",
				{
					class: "ch-journey__stage",
					"data-journey-id": view.stage.id,
					"data-journey-stage": view.stage.id,
					"data-edit-kind": "stage",
					transform: `translate(${view.x} ${TOP_PADDING})`,
				},
				svg,
			);
			const color =
				view.stage.color || `var(--dg-stroke-${STAGE_COLORS[index % STAGE_COLORS.length]})`;

			applyElementStyle(group, view.stage.style, color);
			group.style.setProperty("--dg-order", String(index));
			renderShape(group, view.stage.id, view.width - HALF, headerHeight, view.stage.style);
			renderText(
				group,
				view.stage.label,
				0,
				(headerHeight - buildLabel(view.stage.label, view.width, view.stage.style).height) / HALF,
				view.width,
				view.stage.style,
			);
		}

		const curveGroup = createSvg(
			"g",
			{
				class: "ch-journey__curve-group",
			},
			svg,
		);

		createSvg(
			"path",
			{
				class: "ch-journey__area",
				fill: `url(#${prefix}-${getLook() === "sketch" ? "hachure" : "gradient"})`,
			},
			curveGroup,
		);
		createSvg(
			"path",
			{
				class: "ch-journey__curve",
				pathLength: 1,
			},
			curveGroup,
		);

		for (const column of columns) {
			const step = column.step;
			const group = createSvg(
				"g",
				{
					class: "ch-journey__column",
					"data-journey-id": step.id,
					"data-journey-step": step.id,
					"data-journey-stage-ref": step.stage,
				},
				svg,
			);

			applyElementStyle(group, step.style, `var(--dg-stroke-${SCORE_COLORS[step.score - 1]})`);
			createSvg(
				"rect",
				{
					class: "ch-journey__column-highlight",
					x: column.x,
					y: plotTop - LABEL_GAP,
					width: COLUMN_WIDTH,
					height: chartHeight - plotTop,
					rx: TEXT_PADDING / HALF,
				},
				group,
			);
			const point = createSvg(
				"g",
				{
					class: "ch-journey__point",
					"data-journey-point": step.id,
					"data-edit-kind": "score",
					"data-score": step.score,
					transform: `translate(${column.x + COLUMN_WIDTH / HALF} ${getScoreY(step.score)})`,
				},
				group,
			);

			pointElements[step.id] = point;

			createSvg(
				"circle",
				{
					class: "ch-journey__point-hit",
					r: HIT_RADIUS,
				},
				point,
			);
			const shape = createSvg(
				"g",
				{
					transform: `translate(${-POINT_RADIUS} ${-POINT_RADIUS})`,
				},
				point,
			);

			renderShape(shape, step.id, POINT_RADIUS * HALF, POINT_RADIUS * HALF, step.style, true);
			createSvg("title", {}, point).textContent = `${step.label}：${step.score} / 5`;
			const label = createSvg(
				"g",
				{
					class: "ch-journey__step-label",
					"data-edit-kind": "step",
				},
				group,
			);

			createSvg(
				"rect",
				{
					class: "ch-journey__text-hit",
					x: column.x,
					y: labelTop,
					width: COLUMN_WIDTH,
					height: labelHeight + TEXT_PADDING,
				},
				label,
			);
			renderText(label, step.label, column.x, labelTop, COLUMN_WIDTH, step.style);
		}

		for (const [index, row] of (current.rows || []).entries()) {
			const rowHeight = rowHeights[index];
			const label = createSvg(
				"g",
				{
					class: "ch-journey__row-label",
				},
				svg,
			);

			renderText(
				label,
				row.label,
				0,
				rowY + (rowHeight - buildLabel(row.label, ROW_LABEL_WIDTH).height) / HALF,
				ROW_LABEL_WIDTH,
			);

			for (const column of columns) {
				const parent = getSvgElement("data-journey-step", column.step.id) as Element;
				const cell = createSvg(
					"g",
					{
						class: "ch-journey__cell",
						"data-edit-kind": "cell",
						"data-row-id": row.id,
					},
					parent,
				);
				const value = String(column.step.cells?.[row.id] ?? "");

				createSvg(
					"rect",
					{
						class: "ch-journey__cell-hit",
						x: column.x,
						y: rowY,
						width: COLUMN_WIDTH,
						height: rowHeight,
					},
					cell,
				);
				renderText(
					cell,
					value,
					column.x,
					rowY + (rowHeight - buildLabel(value, COLUMN_WIDTH, column.step.style).height) / HALF,
					COLUMN_WIDTH,
					column.step.style,
				);
			}

			rowY += rowHeight;
		}

		renderCurve();
		setSelectionAfterRender();
		const requestedHeight = options.height;

		root.style.height =
			typeof requestedHeight === "number" ? `${requestedHeight}px` : requestedHeight || "auto";
		scroll.style.height = requestedHeight
			? `calc(100% - ${options.editable ? TOOLBAR_HEIGHT : 0}px)`
			: "auto";
		updatePanel();
	}

	function setSelectionAfterRender(): void {
		for (const element of scroll.querySelectorAll<SVGElement>("[data-journey-id]")) {
			element.classList.toggle(
				"is-selected",
				selection.includes(element.getAttribute("data-journey-id") || ""),
			);
		}
	}

	/**
	 * 读取滚动内容坐标，评分拖动不改变横向位置
	 */
	function getPoint(event: PointerEvent): DiagramPoint {
		const rect = scroll.getBoundingClientRect();

		return {
			x: event.clientX - rect.left + scroll.scrollLeft,
			y: event.clientY - rect.top + scroll.scrollTop,
		};
	}

	/**
	 * 开始评分或顺序拖动，不捕获指针
	 */
	function startGesture(event: PointerEvent): void {
		event.stopPropagation();

		if (!options.editable || event.button !== 0) {
			return;
		}

		clearPanelTimer();
		const target = event.target as Element;
		const selected = target.closest("[data-journey-id]");
		const id = selected?.getAttribute("data-journey-id") || "";

		root.focus({
			preventScroll: true,
		});

		const kind = target.closest("[data-edit-kind]")?.getAttribute("data-edit-kind");
		const step = current.steps.find((entry) => entry.id === id);

		if (id && !event.shiftKey) {
			const point = getPoint(event);

			gesture = {
				id,
				mode: "text",
				start: point,
				point,
				score: step?.score || DEFAULT_SCORE,
				pointerId: event.pointerId,
				isMoved: false,
			};
			if (kind === "score" && step) {
				gesture.mode = "score";
			} else if (kind === "step" && step) {
				gesture.mode = "order";
			}

			event.preventDefault();
		}

		setSelection(id ? (event.shiftKey ? toggleId(selection, id) : [id]) : []);
	}

	/**
	 * 预览评分曲线或排序目标，仅更新相关 SVG 属性
	 */
	function moveGesture(event: PointerEvent): void {
		const target = event.target as Element;
		const hovered = target.closest("[data-journey-step]")?.getAttribute("data-journey-step") || "";

		if (hovered !== hoveredId) {
			hoveredId = hovered;

			for (const column of scroll.querySelectorAll("[data-journey-step]")) {
				column.classList.toggle(
					"is-hovered",
					column.getAttribute("data-journey-step") === hoveredId,
				);
			}
		}

		if (!gesture || gesture.mode === "text" || gesture.pointerId !== event.pointerId) {
			return;
		}

		gesture.point = getPoint(event);
		gesture.isMoved ||=
			Math.hypot(gesture.point.x - gesture.start.x, gesture.point.y - gesture.start.y) >
			DRAG_THRESHOLD;

		if (!gesture.isMoved) {
			return;
		}

		root.classList.add("is-journey-dragging");

		if (gesture.mode === "score") {
			gesture.score = normalizeScore(MAX_SCORE - (gesture.point.y - plotTop) / SCORE_GAP);
			renderCurve(gesture.id, gesture.score);
		} else {
			const view = stageViews.find(
				(entry) => gesture && gesture.point.x >= entry.x && gesture.point.x < entry.x + entry.width,
			);

			for (const stage of scroll.querySelectorAll("[data-journey-stage]")) {
				stage.classList.toggle(
					"is-drop-target",
					stage.getAttribute("data-journey-stage") === view?.stage.id,
				);
			}
		}
	}

	/**
	 * 将步骤插入目标阶段内指针对应的位置，保留其他步骤顺序
	 */
	function buildReorderedSteps(active: JourneyGesture): JourneyStep[] | null {
		const view = stageViews.find(
			(entry) => active.point.x >= entry.x && active.point.x < entry.x + entry.width,
		);
		const source = current.steps.find((entry) => entry.id === active.id);

		if (!view || !source) {
			return null;
		}

		const insertionIndex = Math.floor((active.point.x - view.x) / COLUMN_WIDTH);
		const result: JourneyStep[] = [];
		let isInserted = false;
		let stageIndex = 0;
		const moved = {
			...source,
			stage: view.stage.id,
		};

		for (const stage of current.stages) {
			for (const step of current.steps) {
				if (step.stage !== stage.id || step.id === active.id) {
					continue;
				}

				if (stage.id === view.stage.id) {
					if (stageIndex === insertionIndex) {
						result.push(moved);
						isInserted = true;
					}

					stageIndex++;
				}

				result.push(step);
			}

			if (stage.id === view.stage.id && !isInserted) {
				result.push(moved);
				isInserted = true;
			}
		}

		return result;
	}

	/**
	 * 完成一次拖动并记录一次历史，离开组件同样结束
	 */
	function finishGesture(): void {
		const active = gesture;

		gesture = null;
		root.classList.remove("is-journey-dragging");

		for (const stage of scroll.querySelectorAll(".is-drop-target")) {
			stage.classList.remove("is-drop-target");
		}

		if (!active?.isMoved) {
			clearPanelTimer();
			panelTimer = setTimeout(updatePanel, PANEL_OPEN_DELAY);

			return;
		}

		const steps: JourneyStep[] = [];

		if (active.mode === "score") {
			let isChanged = false;

			for (const step of current.steps) {
				if (step.id === active.id && step.score !== active.score) {
					steps.push({
						...step,
						score: active.score,
					});
					isChanged = true;
				} else {
					steps.push(step);
				}
			}

			if (isChanged) {
				commitChange({
					...current,
					steps,
				});
			}
		} else {
			const reordered = buildReorderedSteps(active);

			if (reordered && JSON.stringify(reordered) !== JSON.stringify(current.steps)) {
				commitChange({
					...current,
					steps: reordered,
				});
			}
		}
	}

	/**
	 * 延迟显示面板以保留双击目标位置，拖动期间隐藏面板
	 */
	function clearPanelTimer(): void {
		if (panelTimer !== null) {
			clearTimeout(panelTimer);
			panelTimer = null;
		}
	}

	function cancelGesture(): void {
		gesture = null;
		root.classList.remove("is-journey-dragging");

		for (const stage of scroll.querySelectorAll(".is-drop-target")) {
			stage.classList.remove("is-drop-target");
		}

		renderCurve();
		updatePanel();
	}

	/**
	 * 双击阶段、步骤或单元格，使用公共原地编辑器
	 */
	function editText(event: MouseEvent): void {
		event.stopPropagation();

		if (!options.editable) {
			return;
		}

		clearPanelTimer();
		const target = event.target as Element;
		const editTarget = target.closest("[data-edit-kind]");
		const selected = target.closest("[data-journey-id]");
		const id = selected?.getAttribute("data-journey-id") || "";
		const kind = editTarget?.getAttribute("data-edit-kind");
		const rowId = editTarget?.getAttribute("data-row-id") || "";
		const stage = current.stages.find((entry) => entry.id === id);
		const step = current.steps.find((entry) => entry.id === id);

		if (!editTarget || !kind || kind === "score" || (!stage && !step)) {
			return;
		}

		const value =
			kind === "cell" ? String(step?.cells?.[rowId] ?? "") : (stage || step)?.label || "";
		const rect = editTarget.getBoundingClientRect();
		const rootRect = root.getBoundingClientRect();

		controller.setViewport({
			x: 0,
			y: 0,
			zoom: 1,
		});
		cancelEditor = openTextEditor(root, controller, {
			box: {
				x: rect.left - rootRect.left,
				y: rect.top - rootRect.top,
				width: rect.width || COLUMN_WIDTH,
				height: rect.height || MIN_ROW_HEIGHT,
			},
			value,
			fontSize: getFontSizePx((stage || step)?.style?.fontSize, getLook()),
			isSketch: getLook() === "sketch",
			onCancel: () => updatePanel(),
			onCommit: (text) => {
				if (text === value) {
					updatePanel();

					return;
				}

				const next = normalizeData(current);
				const entry =
					kind === "stage"
						? next.stages.find((candidate) => candidate.id === id)
						: next.steps.find((candidate) => candidate.id === id);

				if (!entry) {
					return;
				}

				if (kind === "cell") {
					(entry as JourneyStep).cells = {
						...(entry as JourneyStep).cells,
						[rowId]: text,
					};
				} else {
					entry.label = text;
				}

				commitChange(next);
			},
		});
	}

	/**
	 * 删除阶段时同时删除所属步骤
	 */
	function deleteElements(ids: string[]): void {
		const stages: JourneyStage[] = [];
		const steps: JourneyStep[] = [];

		for (const stage of current.stages) {
			if (!ids.includes(stage.id)) {
				stages.push(stage);
			}
		}

		for (const step of current.steps) {
			if (!ids.includes(step.id) && stages.some((stage) => stage.id === step.stage)) {
				steps.push(step);
			}
		}

		if (stages.length !== current.stages.length || steps.length !== current.steps.length) {
			commitChange({
				...current,
				stages,
				steps,
			});
		}
	}

	function undoChange(): void {
		const previous = history.undo(current);

		if (previous) {
			applyChange(previous);
		}
	}

	function redoChange(): void {
		const next = history.redo(current);

		if (next) {
			applyChange(next);
		}
	}

	/**
	 * 新增阶段或步骤后立即打开文字编辑
	 */
	function addElement(kind: "stage" | "step"): void {
		const next = normalizeData(current);
		const id = createUid(kind);

		if (kind === "stage") {
			next.stages.push({
				id,
				label: "新阶段",
			});
		} else {
			if (!next.stages.length) {
				next.stages.push({
					id: createUid("stage"),
					label: "新阶段",
				});
			}

			let stageId = next.stages[next.stages.length - 1].id;

			for (const selectedId of selection) {
				const selectedStage = next.stages.find((stage) => stage.id === selectedId);
				const selectedStep = next.steps.find((step) => step.id === selectedId);

				if (selectedStage || selectedStep) {
					stageId = selectedStage?.id || selectedStep?.stage || stageId;
					break;
				}
			}

			next.steps.push({
				id,
				stage: stageId,
				label: "新步骤",
				score: DEFAULT_SCORE,
			});
		}

		commitChange(next);
		setSelection([id]);
		const selected = scroll.querySelector(`[data-journey-id="${id}"]`);
		const editTarget =
			kind === "stage" ? selected : selected?.querySelector("[data-edit-kind=step]");

		editTarget?.scrollIntoView?.({
			block: "nearest",
			inline: "nearest",
		});
		editTarget?.dispatchEvent(
			new MouseEvent("dblclick", {
				bubbles: true,
			}),
		);
	}

	/**
	 * 提交新数据前保存历史，不修改传入的数据对象
	 */
	function commitChange(next: JourneyData): void {
		history.push(current);
		applyChange(next);
	}

	function applyChange(next: JourneyData): void {
		current = normalizeData(next);
		lastEmitted = current;
		const retained: string[] = [];

		for (const id of selection) {
			if ([...current.stages, ...current.steps].some((entry) => entry.id === id)) {
				retained.push(id);
			}
		}

		selection = retained;
		renderChart();
		options.onChange?.(current);
		root.focus({
			preventScroll: true,
		});
	}

	for (const [kind, label] of [
		["stage", "新增阶段"],
		["step", "新增步骤"],
	] as const) {
		const button = document.createElement("button");

		button.type = "button";
		button.className = "ch-diagram__tool ch-journey__tool";
		button.title = label;
		button.setAttribute("aria-label", label);
		button.textContent = label;
		button.addEventListener("click", () => addElement(kind));
		toolbar.appendChild(button);
	}

	/**
	 * 固定版式保留原生滚动，阻止公共画布监听进行缩放
	 */
	function stopCanvasEvent(event: Event): void {
		event.stopPropagation();
	}

	function leaveChart(): void {
		finishGesture();
		hoveredId = "";

		for (const column of scroll.querySelectorAll(".is-hovered")) {
			column.classList.remove("is-hovered");
		}
	}

	function loadFont(): void {
		if (getLook() === "sketch") {
			void loadSketchFont().then(() => {
				if (!isDestroyed) {
					renderChart();
				}
			});
		}
	}

	scroll.addEventListener("pointerdown", startGesture);
	scroll.addEventListener("pointermove", moveGesture);
	scroll.addEventListener("pointerup", finishGesture);
	scroll.addEventListener("pointercancel", cancelGesture);
	scroll.addEventListener("dblclick", editText);
	scroll.addEventListener("wheel", stopCanvasEvent);
	root.addEventListener("pointerleave", leaveChart);
	const observer =
		typeof IntersectionObserver !== "undefined"
			? new IntersectionObserver((entries) => {
					for (const entry of entries) {
						if (entry.isIntersecting) {
							root.classList.add("is-in");
							observer?.disconnect();
						}
					}
				})
			: null;

	observer?.observe(root);

	if (!observer) {
		root.classList.add("is-in");
	}

	renderChart();
	loadFont();

	return {
		update(next: JourneyOptions): void {
			const previousLook = getLook();

			options = {
				...options,
				...next,
			};

			if ("data" in next && next.data !== lastEmitted) {
				cancelEditor?.();
				cancelGesture();
				history.clear();
				current = normalizeData(next.data || EMPTY_DATA);
				selection = [];
			}

			if (!options.editable) {
				cancelGesture();
				cancelEditor?.();
				selection = [];
			}

			renderChart();

			if (previousLook !== getLook()) {
				loadFont();
			}
		},
		getData(): JourneyData {
			return current;
		},
		destroy(): void {
			isDestroyed = true;
			clearPanelTimer();
			cancelEditor?.();
			observer?.disconnect();
			controller.destroy();
			panel.destroy();
			root.removeEventListener("pointerleave", leaveChart);
			toolbar.remove();
			scroll.remove();
		},
	};
}
