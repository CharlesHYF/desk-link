/**
 * 图示样式字段的校验与换算：预设色、描边宽度、线型、字号、箭头与走线默认值，以及写到元素上的 CSS 变量与类名
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramArrowKind, DiagramEdgeStyle, DiagramFontSize, DiagramLook, DiagramNodeStyle, DiagramRouting, DiagramStyleChange, DiagramStrokeStyle, DiagramStrokeWidth, DiagramTextAlign } from "@/types";

export const DIAGRAM_COLOR_NAMES = ["default", "gray", "red", "orange", "yellow", "green", "blue", "violet"];

export const DIAGRAM_FILL_STYLES: Array<"hachure" | "cross-hatch" | "solid"> = ["hachure", "cross-hatch", "solid"];

export const DIAGRAM_STROKE_WIDTHS: DiagramStrokeWidth[] = ["thin", "regular", "bold"];

export const DIAGRAM_STROKE_STYLES: DiagramStrokeStyle[] = ["solid", "dashed", "dotted"];

export const DIAGRAM_FONT_SIZES: DiagramFontSize[] = ["sm", "md", "lg"];

export const DIAGRAM_TEXT_ALIGNS: DiagramTextAlign[] = ["left", "center", "right"];

export const DIAGRAM_ARROW_KINDS: DiagramArrowKind[] = ["none", "arrow", "triangle", "dot", "diamond", "bar"];

export const DIAGRAM_ROUTINGS: DiagramRouting[] = ["orthogonal", "straight", "curved"];

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;

const FORMAL_WIDTHS: Record<DiagramStrokeWidth, number> = {
	thin: 1,
	regular: 1.5,
	bold: 2.5,
};

const SKETCH_WIDTHS: Record<DiagramStrokeWidth, number> = {
	thin: 1,
	regular: 2,
	bold: 4,
};

const FORMAL_FONT_SIZES: Record<DiagramFontSize, number> = {
	sm: 12,
	md: 14,
	lg: 18,
};

// 手绘字体字形偏小，字号按 16 比 14 放大
const SKETCH_FONT_RATIO = 16 / 14;

const CUSTOM_FILL_TINT = 16;

const HACHURE_TINT = 55;

/**
 * 判断颜色取值是否合法：预设色名或 #rrggbb，背景色另可为 transparent
 */
export function isValidColor(value: unknown, isFill: boolean): boolean {
	if (typeof value !== "string") {
		return false;
	}

	if (isFill && value === "transparent") {
		return true;
	}

	return DIAGRAM_COLOR_NAMES.includes(value) || HEX_COLOR_PATTERN.test(value);
}

/**
 * 读取取值合法的枚举字段，不合法时返回 undefined
 */
function pickEnum<TValue extends string>(value: unknown, values: readonly TValue[]): TValue | undefined {
	return typeof value === "string" && values.includes(value as TValue) ? value as TValue : undefined;
}

/**
 * 规范化节点样式：去掉不合法的字段
 */
export function normalizeNodeStyle(style: unknown): DiagramNodeStyle {
	const source = (style && typeof style === "object" ? style : {}) as Record<string, unknown>;
	const result: DiagramNodeStyle = {};

	if (isValidColor(source.stroke, false)) {
		result.stroke = source.stroke as string;
	}

	if (isValidColor(source.fill, true)) {
		result.fill = source.fill as string;
	}

	const fillStyle = pickEnum(source.fillStyle, DIAGRAM_FILL_STYLES);
	const strokeWidth = pickEnum(source.strokeWidth, DIAGRAM_STROKE_WIDTHS);
	const strokeStyle = pickEnum(source.strokeStyle, DIAGRAM_STROKE_STYLES);
	const fontSize = pickEnum(source.fontSize, DIAGRAM_FONT_SIZES);
	const textAlign = pickEnum(source.textAlign, DIAGRAM_TEXT_ALIGNS);

	if (fillStyle) {
		result.fillStyle = fillStyle;
	}

	if (strokeWidth) {
		result.strokeWidth = strokeWidth;
	}

	if (strokeStyle) {
		result.strokeStyle = strokeStyle;
	}

	if (fontSize) {
		result.fontSize = fontSize;
	}

	if (textAlign) {
		result.textAlign = textAlign;
	}

	return result;
}

/**
 * 规范化连线样式：去掉不合法的字段
 */
export function normalizeEdgeStyle(style: unknown): DiagramEdgeStyle {
	const source = (style && typeof style === "object" ? style : {}) as Record<string, unknown>;
	const result: DiagramEdgeStyle = {};

	if (isValidColor(source.stroke, false)) {
		result.stroke = source.stroke as string;
	}

	const strokeWidth = pickEnum(source.strokeWidth, DIAGRAM_STROKE_WIDTHS);
	const strokeStyle = pickEnum(source.strokeStyle, DIAGRAM_STROKE_STYLES);
	const startArrow = pickEnum(source.startArrow, DIAGRAM_ARROW_KINDS);
	const endArrow = pickEnum(source.endArrow, DIAGRAM_ARROW_KINDS);
	const routing = pickEnum(source.routing, DIAGRAM_ROUTINGS);

	if (strokeWidth) {
		result.strokeWidth = strokeWidth;
	}

	if (strokeStyle) {
		result.strokeStyle = strokeStyle;
	}

	if (startArrow) {
		result.startArrow = startArrow;
	}

	if (endArrow) {
		result.endArrow = endArrow;
	}

	if (routing) {
		result.routing = routing;
	}

	return result;
}

/**
 * 读取描边宽度的像素值：商务 1 / 1.5 / 2.5，手绘 1 / 2 / 4
 */
export function getStrokeWidthPx(width: DiagramStrokeWidth | undefined, look: DiagramLook): number {
	const table = look === "sketch" ? SKETCH_WIDTHS : FORMAL_WIDTHS;

	return table[width || "regular"];
}

/**
 * 读取文字字号：小、中、大为 12 / 14 / 18，手绘按比例放大
 */
export function getFontSizePx(size: DiagramFontSize | undefined, look: DiagramLook): number {
	const base = FORMAL_FONT_SIZES[size || "md"];

	return look === "sketch" ? Math.round(base * SKETCH_FONT_RATIO * 10) / 10 : base;
}

/**
 * 读取连线走线方式，未设置时商务为正交折线、手绘为曲线
 */
export function getRouting(style: DiagramEdgeStyle, look: DiagramLook): DiagramRouting {
	return style.routing || (look === "sketch" ? "curved" : "orthogonal");
}

/**
 * 组装颜色对应的 CSS 值：预设色使用随主题换值的变量，自定义色原样使用
 */
export function getColorValue(value: string, kind: "stroke" | "fill"): string {
	if (value === "transparent") {
		return "transparent";
	}

	if (DIAGRAM_COLOR_NAMES.includes(value)) {
		return `var(--dg-${kind}-${value})`;
	}

	return value;
}

/**
 * 组装节点样式写到节点元素上的 CSS 变量；商务外观背景一律为浅底
 */
export function buildNodeStyleVars(style: DiagramNodeStyle, look: DiagramLook): Record<string, string> {
	const vars: Record<string, string> = {};

	if (style.stroke) {
		vars["--dg-node-stroke"] = getColorValue(style.stroke, "stroke");
	}

	if (style.fill) {
		const isPreset = DIAGRAM_COLOR_NAMES.includes(style.fill);
		const fillStyle = style.fillStyle || "hachure";

		if (style.fill === "transparent") {
			vars["--dg-node-fill"] = "transparent";
			vars["--dg-node-hachure"] = "transparent";
		} else if (look !== "sketch") {
			vars["--dg-node-fill"] = isPreset ? getColorValue(style.fill, "fill") : `color-mix(in oklch, ${style.fill} ${CUSTOM_FILL_TINT}%, var(--ch-surface))`;
		} else if (fillStyle === "solid") {
			vars["--dg-node-fill"] = getColorValue(style.fill, "fill");
		} else {
			vars["--dg-node-hachure"] = isPreset ? `color-mix(in oklch, var(--dg-stroke-${style.fill}) ${HACHURE_TINT}%, var(--ch-surface))` : style.fill;
		}
	}

	vars["--dg-font-size"] = `${getFontSizePx(style.fontSize, look)}px`;

	return vars;
}

/**
 * 组装连线样式写到连线元素上的 CSS 变量
 */
export function buildEdgeStyleVars(style: DiagramEdgeStyle): Record<string, string> {
	const vars: Record<string, string> = {};

	if (style.stroke) {
		vars["--dg-edge-color"] = getColorValue(style.stroke, "stroke");
	}

	return vars;
}

/**
 * 组装描边宽度与线型的类名，宽度与虚线间距由样式表按外观换算
 */
export function buildStrokeClassNames(width: DiagramStrokeWidth | undefined, strokeStyle: DiagramStrokeStyle | undefined): string {
	return `is-width-${width || "regular"} is-dash-${strokeStyle || "solid"}`;
}

/**
 * 判断节点在手绘外观下的填充方式：未设置背景色时不画排线
 */
export function getSketchFillStyle(style: DiagramNodeStyle, hasToneFill: boolean): "hachure" | "cross-hatch" | "solid" | "none" {
	if (style.fill === "transparent") {
		return "none";
	}

	if (!style.fill && !hasToneFill) {
		return "none";
	}

	return style.fillStyle || "hachure";
}

/**
 * 把样式面板的修改应用到选中的元素：写入或清除 style、切换 shape、交换 from 与 to；返回新数组，未选中的元素原样保留
 */
export function applyStyleChangeToItems<TItem extends { id: string; style?: object; shape?: string; from?: string; to?: string; waypoints?: unknown; labelOffset?: number; fromPort?: unknown; toPort?: unknown; controlPoints?: unknown }>(items: TItem[], ids: string[], change: DiagramStyleChange): TItem[] {
	const result: TItem[] = [];

	for (const item of items) {
		if (!ids.includes(item.id)) {
			result.push(item);
			continue;
		}

		const next: TItem = {
			...item,
		};

		if (change.reset) {
			delete next.style;
			delete next.waypoints;
			delete next.labelOffset;
			delete next.fromPort;
			delete next.toPort;
			delete next.controlPoints;
		}

		if (change.patch) {
			next.style = {
				...(item.style || {}),
				...change.patch,
			};
		}

		if (change.shape) {
			next.shape = change.shape;
		}

		if (change.reverse && item.from !== undefined && item.to !== undefined) {
			next.from = item.to;
			next.to = item.from;
			next.fromPort = item.toPort;
			next.toPort = item.fromPort;

			if (Array.isArray(item.controlPoints)) {
				next.controlPoints = item.controlPoints.slice().reverse();
			}

			if (Array.isArray(item.waypoints)) {
				next.waypoints = item.waypoints.slice().reverse();
			}
		}

		result.push(next);
	}

	return result;
}
