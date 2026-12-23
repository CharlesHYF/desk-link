/**
 * 图示文字的测量与换行，两种外观取较宽的测量结果，保证切换外观时节点尺寸不变
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramTextBlock, DiagramTextOptions } from "@/types";

export const SKETCH_FONT_FAMILY = "Excalifont, \"Kaiti SC\", \"STKaiti\", \"KaiTi\"";

// 手绘字体加载前测量时不引用 Excalifont，避免商务外观下触发字体下载
const SKETCH_FALLBACK_FAMILY = "\"Kaiti SC\", \"STKaiti\", \"KaiTi\"";

const FALLBACK_FONT_FAMILY = "system-ui, sans-serif";

const WIDE_CHAR_RATIO = 1;

const NARROW_CHAR_RATIO = 0.58;

const WIDE_CHAR_PATTERN = /[⺀-鿿가-힯豈-﫿＀-￯]/;

const BREAK_AFTER_PATTERN = /[\s\-/]/;

const CLOSE_PUNCT_PATTERN = /[，。、；：！？）】》\u300d\u300f〉\]\)…·]/;

const SKETCH_FONT_PROBE = "16px Excalifont";

const MEASURE_CACHE_LIMIT = 4000;

let measureContext: CanvasRenderingContext2D | null | undefined;

let sketchFontPromise: Promise<void> | null = null;

const measureCache = new Map<string, number>();

/**
 * 读取页面字体变量 --ch-font，读取失败时使用系统字体
 */
function getFormalFontFamily(): string {
	if (typeof document === "undefined") {
		return FALLBACK_FONT_FAMILY;
	}

	const family = getComputedStyle(document.documentElement).getPropertyValue("--ch-font").trim();

	return family || FALLBACK_FONT_FAMILY;
}

/**
 * 获取共用的画布测量上下文，环境不支持时返回 null
 */
function getMeasureContext(): CanvasRenderingContext2D | null {
	if (measureContext !== undefined) {
		return measureContext;
	}

	measureContext = null;

	if (typeof document === "undefined") {
		return measureContext;
	}

	try {
		measureContext = document.createElement("canvas").getContext("2d");
	} catch {
		measureContext = null;
	}

	return measureContext;
}

/**
 * 估算文字宽度：中日韩字符按一个字号，其余按约六成字号
 */
function estimateTextWidth(text: string, fontSize: number): number {
	let width = 0;

	for (const char of text) {
		width += fontSize * (WIDE_CHAR_PATTERN.test(char) ? WIDE_CHAR_RATIO : NARROW_CHAR_RATIO);
	}

	return width;
}

/**
 * 测量一段文字在指定字体下的宽度，结果按字体与文字缓存
 */
export function measureTextWidth(text: string, fontSize: number, fontFamily: string): number {
	const key = `${fontSize}|${fontFamily}|${text}`;
	const cached = measureCache.get(key);

	if (cached !== undefined) {
		return cached;
	}

	const context = getMeasureContext();
	let width = estimateTextWidth(text, fontSize);

	if (context) {
		context.font = `${fontSize}px ${fontFamily}`;
		width = context.measureText(text).width;
	}

	if (measureCache.size > MEASURE_CACHE_LIMIT) {
		measureCache.clear();
	}

	measureCache.set(key, width);

	return width;
}

/**
 * 测量文字在两种外观下的较大宽度
 */
function measureBothLooks(text: string, options: DiagramTextOptions): number {
	const formalWidth = measureTextWidth(text, options.formalSize, getFormalFontFamily());
	const sketchFamily = sketchFontPromise ? SKETCH_FONT_FAMILY : SKETCH_FALLBACK_FAMILY;
	const sketchWidth = measureTextWidth(text, options.sketchSize, `${sketchFamily}, ${getFormalFontFamily()}`);

	return Math.max(formalWidth, sketchWidth);
}

/**
 * 把一段不含换行的文字按最大宽度拆成多行：优先在空格、斜杠、连字符等词边界断行，闭口标点紧贴前一字符不另起一行
 */
function wrapParagraph(paragraph: string, options: DiagramTextOptions): string[] {
	const lines: string[] = [];
	let line = "";
	let wordBreak = -1;
	let cjkBreak = -1;

	for (const char of paragraph) {
		const candidate = line + char;
		const fits = !line || measureBothLooks(candidate, options) <= options.maxWidth;

		if (!fits && CLOSE_PUNCT_PATTERN.test(char)) {
			line = candidate;
			cjkBreak = line.length;

			continue;
		}

		if (fits) {
			line = candidate;

			if (BREAK_AFTER_PATTERN.test(char)) {
				wordBreak = line.length;
			} else if (WIDE_CHAR_PATTERN.test(char)) {
				cjkBreak = line.length;
			}

			continue;
		}

		const breakAt = wordBreak > 0 ? wordBreak : cjkBreak > 0 ? cjkBreak : line.length;

		if (breakAt > 0 && breakAt < line.length) {
			lines.push(line.slice(0, breakAt).trimEnd());
			line = line.slice(breakAt) + char;
		} else {
			lines.push(line.trimEnd());
			line = char.trim() ? char : "";
		}

		wordBreak = -1;
		cjkBreak = -1;

		if (BREAK_AFTER_PATTERN.test(char)) {
			wordBreak = line.length;
		} else if (WIDE_CHAR_PATTERN.test(char)) {
			cjkBreak = line.length;
		}
	}

	lines.push(line);

	return lines;
}

/**
 * 计算文字块：按换行符与最大宽度拆行，宽度取两种外观测量值的较大者
 */
export function buildTextBlock(text: string, options: DiagramTextOptions): DiagramTextBlock {
	const lines: string[] = [];
	let width = 0;

	for (const paragraph of String(text || "").split("\n")) {
		for (const line of wrapParagraph(paragraph, options)) {
			lines.push(line);
			width = Math.max(width, measureBothLooks(line, options));
		}
	}

	return {
		lines,
		width: Math.ceil(width),
		height: lines.length * options.lineHeight,
	};
}

/**
 * 加载手绘字体，加载完成后清空测量缓存；只在手绘外观下调用
 */
export function loadSketchFont(): Promise<void> {
	if (sketchFontPromise) {
		return sketchFontPromise;
	}

	if (typeof document === "undefined" || !document.fonts || typeof document.fonts.load !== "function") {
		sketchFontPromise = Promise.resolve();

		return sketchFontPromise;
	}

	sketchFontPromise = document.fonts.load(SKETCH_FONT_PROBE).then(() => {
		measureCache.clear();
	}, () => {
		measureCache.clear();
	});

	return sketchFontPromise;
}
