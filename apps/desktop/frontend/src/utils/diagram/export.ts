/**
 * 将图示内容转换为独立 SVG 并绘制为 PNG 图片
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { DIAGRAM_EXPORT_FONT } from "./exportFont";

export interface DiagramExportOptions {
	background?: "white" | "dark";
	scale?: number;
}

export interface DiagramExportHandle {
	exportPng: (options?: DiagramExportOptions) => Promise<Blob>;
}

export interface DiagramExportResult {
	blob: Blob;
	scale: number;
	message: string;
}

export interface DiagramExportSvg {
	svg: SVGSVGElement;
	width: number;
	height: number;
}

const EXPORT_PADDING = 32;
const EXPORT_DEFAULT_SCALE = 2;
const EXPORT_MAX_SIDE = 16384;
const EXPORT_MAX_PIXELS = 16777216;
const EXPORT_SVG_NS = "http://www.w3.org/2000/svg";
const EXPORT_ERROR = "导出失败，请降低倍率";
const EXPORT_RULE_SELECTOR =
	/:root|\[data-ch-theme|\.ch-(?:diagram|flowchart|mind-map|org-chart|erdiagram|state-diagram|architecture|sequence|swimlane|gantt|funnel|sankey|quadrant|venn|pyramid|journey)(?=[\s.#:[>+~,{_\-]|$)/;
const EXPORT_STYLE_OVERRIDES =
	"*{animation:none!important;transition:none!important;caret-color:transparent!important}.ch-diagram__node-body{opacity:1!important;transform:none!important}.is-draw{stroke-dashoffset:0!important}.ch-diagram__world{transform:none!important}.ch-diagram{container-type:normal!important}.ch-gantt__scroll{overflow:visible!important;height:auto!important}.ch-gantt__content{width:max-content!important}";
const EXPORT_EXCLUDED =
	"[data-diagram-export-exclude], [data-diagram-ui], .ch-diagram__selection, .ch-diagram__ports, .ch-diagram__port, .ch-diagram__edge-controls, .ch-diagram__edge-hit, .ch-diagram__marquee, .ch-diagram__editor, .ch-gantt__resize, .ch-gantt__handle, .ch-gantt__link-handle, .ch-gantt__tooltip, .ch-gantt__fold, .ch-gantt__port, .ch-gantt__handles, .ch-sequence__port, .ch-org-chart__toggle, .ch-mind-map__toggle, [class$='__hit'], [class$='-hit'], .ch-funnel__drop, .ch-pyramid__drop, [data-port], [data-edge-control]";
const EXPORT_SVG_PROPERTIES = [
	"fill",

	"stop-color",

	"stop-opacity",

	"filter",

	"clip-path",

	"vector-effect",

	"fill-opacity",

	"fill-rule",

	"stroke",

	"stroke-width",

	"stroke-opacity",

	"stroke-dasharray",

	"stroke-linecap",

	"stroke-linejoin",

	"stroke-miterlimit",

	"opacity",

	"color",

	"font-family",

	"font-size",

	"font-weight",

	"font-style",

	"letter-spacing",

	"text-anchor",

	"dominant-baseline",

	"paint-order",

	"visibility",

	"display",
];

/**
 * 检查正文 SVG，排除工具图标与可见空态
 */
export function hasDiagramExportContent(root: HTMLElement): boolean {
	if (root.querySelector(".ch-diagram__empty:not([hidden])")) {
		return false;
	}

	for (const svg of root.querySelectorAll("svg")) {
		if (!svg.closest(EXPORT_EXCLUDED)) {
			return true;
		}
	}

	return false;
}

/**
 * 标记并移除交互元素，清除选择与动画状态
 */
export function removeDiagramExportUi(root: Element): void {
	for (const element of root.querySelectorAll(EXPORT_EXCLUDED)) {
		element.setAttribute("data-diagram-export-exclude", "");
		element.remove();
	}

	for (const element of [
		root,

		...root.querySelectorAll("*"),
	]) {
		element.classList.remove(
			"is-selected",
			"is-hovered",
			"is-dimmed",
			"is-drop-target",
			"is-animated",
			"has-journey-selection",
			"has-edge-controls",
			"is-journey-dragging",
		);
	}
}

/**
 * 读取主题与图示规则，保留条件分组及导入顺序
 */
function getExportRules(rules: CSSRuleList): string {
	let styles = "";

	for (const rule of rules) {
		if (rule.type === CSSRule.IMPORT_RULE) {
			const imported = rule as CSSImportRule;
			const contents = imported.styleSheet ? getExportRules(imported.styleSheet.cssRules) : "";

			styles += imported.media.mediaText
				? `@media ${imported.media.mediaText}{${contents}}`
				: contents;
		} else if (rule.type === CSSRule.STYLE_RULE) {
			if (EXPORT_RULE_SELECTOR.test((rule as CSSStyleRule).selectorText)) {
				styles += `${rule.cssText}\n`;
			}
		} else if ("cssRules" in rule) {
			const contents = getExportRules((rule as CSSGroupingRule).cssRules);

			if (contents) {
				styles += `${rule.cssText.slice(0, rule.cssText.indexOf("{"))}{${contents}}\n`;
			}
		}
	}

	return styles;
}

/**
 * 加载不可读的原样式表，使目标主题中的克隆节点可计算样式
 */
async function loadExportStyleSheet(
	sheet: CSSStyleSheet,
	source: Document,
	target: Document,
): Promise<void> {
	if (sheet.href) {
		await new Promise<void>((resolve, reject) => {
			const link = target.createElement("link");

			link.rel = "stylesheet";
			link.href = sheet.href!;
			link.media = sheet.media?.mediaText || "";
			link.onload = () => resolve();
			link.onerror = () => reject(new Error(EXPORT_ERROR));
			target.head.appendChild(link);
		});

		return;
	}

	for (const element of source.querySelectorAll<HTMLStyleElement>("style")) {
		if (element.sheet === sheet) {
			target.head.appendChild(target.importNode(element, true));

			return;
		}
	}
}

/**
 * 为离屏目标主题加载实时样式并保留页面自定义变量
 */
async function buildExportStyles(source: Document, target: Document): Promise<void> {
	for (const sheet of source.styleSheets) {
		if (sheet.disabled) {
			continue;
		}

		try {
			const style = target.createElement("style");

			style.textContent = getExportRules(sheet.cssRules);
			style.media = sheet.media?.mediaText || "";
			target.head.appendChild(style);
		} catch {
			await loadExportStyleSheet(sheet, source, target);
		}
	}

	for (let index = 0; index < source.documentElement.style.length; index++) {
		const property = source.documentElement.style[index];

		if (property.startsWith("--ch-")) {
			target.documentElement.style.setProperty(
				property,
				source.documentElement.style.getPropertyValue(property),
			);
		}
	}

	const style = target.createElement("style");

	style.textContent = EXPORT_STYLE_OVERRIDES;
	target.head.appendChild(style);
}

/**
 * 将计算样式写为具体属性，保留图示坐标与裁剪定义
 */
export function inlineDiagramExportStyles(source: Element, target: Element, view: Window): void {
	const sources = [
		source,

		...source.querySelectorAll("*"),
	];
	const targets = [
		target,

		...target.querySelectorAll("*"),
	];

	for (let index = 0; index < sources.length; index++) {
		const computed = view.getComputedStyle(sources[index]);
		const destination = targets[index] as SVGElement;

		destination.removeAttribute("style");

		for (const property of EXPORT_SVG_PROPERTIES) {
			const value = computed.getPropertyValue(property);

			if (value && !value.includes("var(")) {
				destination.style.setProperty(property, value);
			}
		}

		destination.style.setProperty("animation", "none");
		destination.style.setProperty("transition", "none");
		destination.style.removeProperty("stroke-dashoffset");
	}
}

/**
 * 为 HTML 表格中的文字与底色生成对应 SVG，避免外部资源影响画布读取
 */
function buildHtmlExportSvg(content: HTMLElement, view: Window): SVGSVGElement {
	const document = content.ownerDocument;
	const svg = document.createElementNS(EXPORT_SVG_NS, "svg");
	const origin = content.getBoundingClientRect();
	const width = Math.max(content.scrollWidth, origin.width, 1);
	const height = Math.max(content.scrollHeight, origin.height, 1);

	svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
	svg.setAttribute("width", String(width));
	svg.setAttribute("height", String(height));

	const paintElement = (element: Element): void => {
		const computed = view.getComputedStyle(element);

		if (computed.display === "none" || computed.visibility === "hidden") {
			return;
		}

		const rect = element.getBoundingClientRect();

		if (element.namespaceURI === EXPORT_SVG_NS) {
			const clone = element.cloneNode(true) as SVGSVGElement;

			inlineDiagramExportStyles(element, clone, view);
			clone.setAttribute("x", String(rect.left - origin.left));
			clone.setAttribute("y", String(rect.top - origin.top));
			clone.setAttribute("width", String(rect.width));
			clone.setAttribute("height", String(rect.height));
			svg.appendChild(clone);

			return;
		}

		const background = document.createElementNS(EXPORT_SVG_NS, "rect");

		background.setAttribute("x", String(rect.left - origin.left));
		background.setAttribute("y", String(rect.top - origin.top));
		background.setAttribute("width", String(rect.width));
		background.setAttribute("height", String(rect.height));
		background.setAttribute("fill", computed.backgroundColor || "transparent");
		svg.appendChild(background);

		if (parseFloat(computed.borderBottomWidth) > 0) {
			const border = document.createElementNS(EXPORT_SVG_NS, "path");

			border.setAttribute(
				"d",
				`M${rect.left - origin.left} ${rect.bottom - origin.top}h${rect.width}`,
			);
			border.setAttribute("stroke", computed.borderBottomColor);
			svg.appendChild(border);
		}

		for (const child of element.childNodes) {
			if (child.nodeType === Node.ELEMENT_NODE) {
				paintElement(child as Element);
			} else if (child.nodeType === Node.TEXT_NODE && child.textContent?.trim()) {
				const range = document.createRange();

				range.selectNodeContents(child);
				const textRect =
					typeof range.getBoundingClientRect === "function" ? range.getBoundingClientRect() : rect;
				const text = document.createElementNS(EXPORT_SVG_NS, "text");

				text.setAttribute("x", String(textRect.left - origin.left));
				text.setAttribute("y", String(textRect.top - origin.top));
				text.setAttribute("dominant-baseline", "text-before-edge");
				text.setAttribute("fill", computed.color);
				text.setAttribute("font-family", computed.fontFamily);
				text.setAttribute("font-size", computed.fontSize);
				text.setAttribute("font-weight", computed.fontWeight);
				text.textContent = child.textContent;
				svg.appendChild(text);
			}
		}
	};

	paintElement(content);

	return svg;
}

/**
 * 按内容包围盒加入固定留白并嵌入手绘字体
 */
export function prepareDiagramExportSvg(
	svg: SVGSVGElement,
	bounds: { x: number; y: number; width: number; height: number },
	background: "white" | "dark",
	isSketch: boolean,
): DiagramExportSvg {
	const width = Math.max(1, bounds.width) + EXPORT_PADDING * 2;
	const height = Math.max(1, bounds.height) + EXPORT_PADDING * 2;
	const left = bounds.x - EXPORT_PADDING;
	const top = bounds.y - EXPORT_PADDING;
	const fill = background === "dark" ? "#0f0f11" : "#ffffff";

	svg.setAttribute("viewBox", `${left} ${top} ${width} ${height}`);
	svg.setAttribute("width", String(width));
	svg.setAttribute("height", String(height));
	svg.style.setProperty("background", fill);

	const backdrop = svg.ownerDocument.createElementNS(EXPORT_SVG_NS, "rect");

	backdrop.setAttribute("x", String(left));
	backdrop.setAttribute("y", String(top));
	backdrop.setAttribute("width", String(width));
	backdrop.setAttribute("height", String(height));
	backdrop.setAttribute("fill", fill);
	svg.prepend(backdrop);

	if (isSketch) {
		const style = svg.ownerDocument.createElementNS(EXPORT_SVG_NS, "style");

		style.textContent = `@font-face{font-family:Excalifont;src:url("${DIAGRAM_EXPORT_FONT}") format("woff2");font-weight:400;font-style:normal}`;
		svg.prepend(style);
	}

	return {
		svg,
		width,
		height,
	};
}

/**
 * 克隆图示到独立主题文档，读取完整内容而不继承页面平移缩放
 */
export async function buildDiagramExportSvg(
	root: HTMLElement,
	options: DiagramExportOptions = {},
): Promise<DiagramExportSvg> {
	if (!hasDiagramExportContent(root)) {
		throw new Error("暂无可导出内容");
	}

	const document = root.ownerDocument;
	const frame = document.createElement("iframe");
	const background =
		options.background || (document.documentElement.dataset.chTheme === "dark" ? "dark" : "white");

	frame.title = "图示导出主题计算";
	frame.setAttribute("aria-hidden", "true");
	frame.style.cssText = `position:fixed;left:-100000px;top:0;width:${Math.max(root.clientWidth, 800)}px;height:1000px;border:0;pointer-events:none`;
	document.body.appendChild(frame);

	try {
		const targetDocument = frame.contentDocument;
		const view = frame.contentWindow;

		if (!targetDocument || !view) {
			throw new Error(EXPORT_ERROR);
		}

		targetDocument.documentElement.dataset.chTheme = background === "dark" ? "dark" : "light";
		const base = targetDocument.createElement("base");

		base.href = document.baseURI;
		targetDocument.head.appendChild(base);
		const sheet = targetDocument.createElement("style");

		await buildExportStyles(document, targetDocument);

		if (root.classList.contains("is-sketch")) {
			sheet.textContent += `@font-face{font-family:Excalifont;src:url("${DIAGRAM_EXPORT_FONT}") format("woff2")}`;
		}
		targetDocument.head.appendChild(sheet);
		const clone = root.cloneNode(true) as HTMLElement;

		removeDiagramExportUi(clone);
		clone.classList.add("is-in");
		clone.style.width = `${root.clientWidth || 800}px`;
		clone.style.overflow = "visible";
		targetDocument.body.appendChild(clone);

		if (root.classList.contains("is-sketch") && targetDocument.fonts) {
			await targetDocument.fonts.load("16px Excalifont");
		}

		const world = clone.querySelector<SVGGraphicsElement>(".ch-diagram__world");

		world?.removeAttribute("transform");
		const htmlContent = clone.querySelector<HTMLElement>(".ch-gantt__content");
		const source = clone.querySelector<SVGSVGElement>(".ch-diagram__svg, .ch-journey__svg, svg");

		if (!source) {
			throw new Error(EXPORT_ERROR);
		}

		const svg = htmlContent
			? buildHtmlExportSvg(htmlContent, view)
			: (source.cloneNode(true) as SVGSVGElement);

		if (!htmlContent) {
			inlineDiagramExportStyles(source, svg, view);
		}

		let bounds = {
			x: 0,
			y: 0,
			width: Number(svg.getAttribute("width")) || root.clientWidth || 800,
			height: Number(svg.getAttribute("height")) || root.clientHeight || 420,
		};

		if (!htmlContent && typeof source.getBBox === "function") {
			const measured = (world || source).getBBox();

			if (measured.width > 0 && measured.height > 0) {
				bounds = measured;
			}
		}

		return prepareDiagramExportSvg(svg, bounds, background, root.classList.contains("is-sketch"));
	} finally {
		frame.remove();
	}
}

/**
 * 限制像素面积与单边尺寸，保证超大图仍能导出
 */
export function getDiagramExportScale(
	width: number,
	height: number,
	scale = EXPORT_DEFAULT_SCALE,
): number {
	if (!Number.isFinite(scale) || scale <= 0) {
		throw new Error("导出倍率必须大于 0");
	}

	return Math.min(
		scale,
		EXPORT_MAX_SIDE / width,
		EXPORT_MAX_SIDE / height,
		Math.sqrt(EXPORT_MAX_PIXELS / (width * height)),
	);
}

/**
 * 加载独立 SVG 并按安全倍率生成 PNG，同时返回倍率调整提示
 */
export async function exportDiagramPng(
	root: HTMLElement,
	options: DiagramExportOptions = {},
): Promise<DiagramExportResult> {
	const prepared = await buildDiagramExportSvg(root, options);
	const requestedScale = options.scale ?? EXPORT_DEFAULT_SCALE;
	const scale = getDiagramExportScale(prepared.width, prepared.height, requestedScale);
	const serialized = new XMLSerializer().serializeToString(prepared.svg);
	const url = URL.createObjectURL(
		new Blob([
			serialized,
		], {
			type: "image/svg+xml;charset=utf-8",
		}),
	);

	try {
		const image = new Image();

		await new Promise<void>((resolve, reject) => {
			image.onload = () => resolve();
			image.onerror = () => reject(new Error(EXPORT_ERROR));
			image.src = url;
		});

		const canvas = root.ownerDocument.createElement("canvas");

		canvas.width = Math.max(1, Math.floor(prepared.width * scale));
		canvas.height = Math.max(1, Math.floor(prepared.height * scale));
		const context = canvas.getContext("2d");

		if (!context) {
			throw new Error(EXPORT_ERROR);
		}

		context.drawImage(image, 0, 0, canvas.width, canvas.height);
		const blob = await new Promise<Blob>((resolve, reject) => {
			canvas.toBlob((result) => {
				if (result) {
					resolve(result);
				} else {
					reject(new Error(EXPORT_ERROR));
				}
			}, "image/png");
		});

		return {
			blob,
			scale,
			message: scale < requestedScale ? `画布尺寸过大，已自动降低倍率至 ${scale.toFixed(2)}x` : "",
		};
	} finally {
		URL.revokeObjectURL(url);
	}
}
