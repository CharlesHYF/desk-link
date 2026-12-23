/**
 * 图示样式面板：按各图声明的样式项在画布内生成面板，显示选中元素的当前样式并把修改交给组件提交
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import { DIAGRAM_PANEL_ICONS } from "@/utils/diagram/icons";
import { DIAGRAM_ARROW_KINDS, DIAGRAM_COLOR_NAMES, DIAGRAM_FILL_STYLES, DIAGRAM_FONT_SIZES, DIAGRAM_ROUTINGS, DIAGRAM_STROKE_STYLES, DIAGRAM_STROKE_WIDTHS, DIAGRAM_TEXT_ALIGNS } from "@/utils/diagram/style";

import type { DiagramLook, DiagramStyleChange, DiagramStylePanel, DiagramStyleSchema, DiagramStyleSelection } from "@/types";

type PanelTarget = "node" | "edge";

interface PanelOption {
	value: string;
	label: string;
	icon?: string;
	text?: string;
	dot?: number;
}

const PANEL_GAP = 10;
const PANEL_MIN_SIZE = 36;
const PANEL_NARROW_WIDTH = 479;
const FIXED_LAYOUT_NAMES = new Set([
	"漏斗图",

	"金字塔图",

	"韦恩图",

	"象限图",

	"甘特图",

	"桑基图",

	"旅程图",
]);
const PANEL_TOGGLE_ICON = '<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" aria-hidden="true"><path d="m12 5-5 5 5 5"></path></svg>';

const COLOR_LABELS: Record<string, string> = {
	default: "默认",
	gray: "灰",
	red: "红",
	orange: "橙",
	yellow: "黄",
	green: "绿",
	blue: "蓝",
	violet: "紫",
};

const KEY_LABELS: Record<string, string> = {
	stroke: "描边色",
	fill: "背景色",
	fillStyle: "填充样式",
	strokeWidth: "描边宽度",
	strokeStyle: "描边样式",
	fontSize: "文字大小",
	size: "大小",
	textAlign: "文字对齐",
	shape: "形状",
	icon: "图标",
	fromCardinality: "起点基数",
	toCardinality: "终点基数",
	identifying: "识别关系",
	kind: "消息类型",
	startArrow: "起点箭头",
	endArrow: "终点箭头",
	routing: "走线",
	animated: "流动",
};

const EDGE_KEY_LABELS: Record<string, string> = {
	stroke: "颜色",
	strokeWidth: "宽度",
	strokeStyle: "线型",
};

const OPTION_LABELS: Record<string, string> = {
	"hachure": "排线",
	"cross-hatch": "交叉排线",
	"solid": "实心",
	"thin": "细",
	"regular": "中",
	"bold": "粗",
	"dashed": "虚线",
	"dotted": "点线",
	"sm": "小",
	"md": "中",
	"lg": "大",
	"left": "左对齐",
	"center": "居中",
	"right": "右对齐",
	"none": "无",
	"arrow": "箭头",
	"triangle": "实心三角",
	"dot": "圆点",
	"diamond": "菱形",
	"bar": "竖线",
	"orthogonal": "正交折线",
	"straight": "直线",
	"curved": "曲线",
};

const STROKE_STYLE_LABELS: Record<string, string> = {
	solid: "实线",
	dashed: "虚线",
	dotted: "点线",
};

const FONT_TEXTS: Record<string, string> = {
	sm: "S",
	md: "M",
	lg: "L",
};

const SIZE_VALUES = ["1", "2", "3", "4", "5"];

const SIZE_DOT_PX: Record<string, number> = {
	"1": 6,
	"2": 9,
	"3": 12,
	"4": 15,
	"5": 18,
};

const NODE_DEFAULTS: Record<string, string> = {
	stroke: "default",
	fill: "default",
	fillStyle: "hachure",
	strokeWidth: "regular",
	strokeStyle: "solid",
	fontSize: "md",
	textAlign: "center",
};

const EDGE_DEFAULTS: Record<string, string> = {
	stroke: "default",
	strokeWidth: "regular",
	strokeStyle: "solid",
	startArrow: "none",
	endArrow: "arrow",
};

const MIXED = "\u0000mixed";

/**
 * 组装某一样式项的可选项
 */
function buildOptions(key: string, target: PanelTarget, schema: DiagramStyleSchema): PanelOption[] {
	const options: PanelOption[] = [];

	if (schema.options?.[key]) {
		return schema.options[key];
	}

	if (key === "stroke" || key === "fill") {
		if (key === "fill") {
			options.push({
				value: "transparent",
				label: "透明",
			});
		}

		for (const name of DIAGRAM_COLOR_NAMES) {
			options.push({
				value: name,
				label: COLOR_LABELS[name],
			});
		}

		return options;
	}

	if (key === "shape") {
		for (const shape of schema.shapes || []) {
			options.push({
				value: shape.value,
				label: shape.label,
				icon: shape.icon,
			});
		}

		return options;
	}

	if (key === "size") {
		for (const value of SIZE_VALUES) {
			options.push({
				value,
				label: `大小 ${value}`,
				dot: SIZE_DOT_PX[value],
			});
		}

		return options;
	}

	const tables: Record<string, readonly string[]> = {
		fillStyle: DIAGRAM_FILL_STYLES,
		strokeWidth: DIAGRAM_STROKE_WIDTHS,
		strokeStyle: DIAGRAM_STROKE_STYLES,
		fontSize: DIAGRAM_FONT_SIZES,
		textAlign: DIAGRAM_TEXT_ALIGNS,
		startArrow: DIAGRAM_ARROW_KINDS,
		endArrow: DIAGRAM_ARROW_KINDS,
		routing: DIAGRAM_ROUTINGS,
	};
	const iconPrefixes: Record<string, string> = {
		fillStyle: "fill",
		strokeWidth: "width",
		strokeStyle: "dash",
		textAlign: "align",
		startArrow: "arrow",
		endArrow: "arrow",
		routing: "routing",
	};

	for (const value of tables[key] || []) {
		const label = key === "strokeStyle" ? STROKE_STYLE_LABELS[value] : OPTION_LABELS[value];
		const option: PanelOption = {
			value,
			label: target === "edge" && key === "strokeWidth" ? `${label}线` : label,
		};

		if (key === "fontSize") {
			option.text = FONT_TEXTS[value];
		} else {
			option.icon = DIAGRAM_PANEL_ICONS[`${iconPrefixes[key]}-${value}`];
		}

		options.push(option);
	}

	return options;
}

/**
 * 创建按钮元素
 */
function createButton(className: string, label: string): HTMLButtonElement {
	const button = document.createElement("button");

	button.type = "button";
	button.className = className;
	button.setAttribute("data-ch-tooltip", "");
	button.setAttribute("aria-label", label);

	return button;
}

/**
 * 在图示根元素内创建样式面板；选择为空时隐藏，onChange 收到修改后由组件写入数据并记入撤销历史
 */
export function createStylePanel(root: HTMLElement, schema: DiagramStyleSchema, onChange: (change: DiagramStyleChange) => void): DiagramStylePanel {
	const panel = document.createElement("div");
	const head = document.createElement("div");
	const title = document.createElement("span");
	const toggleButton = createButton("ch-diagram__panel-toggle", "收起样式面板");
	const resetButton = createButton("ch-diagram__panel-reset", "重置样式");
	const sections: Record<PanelTarget, HTMLElement> = {
		node: document.createElement("section"),
		edge: document.createElement("section"),
	};
	const customInputs: HTMLInputElement[] = [];
	let isCollapsed = false;
	let isDestroyed = false;
	let resizeObserver: ResizeObserver | null = null;
	let avoidFrame = 0;
	let currentLook: DiagramLook = "formal";

	panel.className = "ch-diagram__panel";
	panel.setAttribute("data-diagram-ui", "");
	panel.setAttribute("role", "region");
	panel.setAttribute("aria-label", "样式面板");
	panel.hidden = true;
	head.className = "ch-diagram__panel-head";
	title.className = "ch-diagram__panel-title";
	title.textContent = "样式";
	resetButton.innerHTML = `${DIAGRAM_PANEL_ICONS.reset}<span>重置样式</span>`;
	head.appendChild(title);
	head.appendChild(resetButton);
	head.appendChild(toggleButton);
	toggleButton.innerHTML = PANEL_TOGGLE_ICON;
	toggleButton.setAttribute("aria-expanded", "true");
	panel.appendChild(head);

	const clearPlacement = (): void => {
		for (const property of ["left", "right", "top", "bottom", "width", "max-height", "overflow-y"]) {
			panel.style.removeProperty(property);
		}
	};

	const avoidSelection = (): void => {
		if (isCollapsed && root.getBoundingClientRect().width <= PANEL_NARROW_WIDTH) {
			clearPlacement();
		}

		if (panel.hidden || isCollapsed) {
			return;
		}

		clearPlacement();
		const selected = root.querySelectorAll<SVGElement>("svg .is-selected:not([data-diagram-ui])");
		let left = Infinity;
		let top = Infinity;
		let right = -Infinity;
		let bottom = -Infinity;

		for (const element of selected) {
			const rect = element.getBoundingClientRect();

			if (!rect.width && !rect.height) {
				continue;
			}

			left = Math.min(left, rect.left);
			top = Math.min(top, rect.top);
			right = Math.max(right, rect.right);
			bottom = Math.max(bottom, rect.bottom);
		}

		const bounds = panel.getBoundingClientRect();

		if (
			left >= bounds.right ||
			right <= bounds.left ||
			top >= bounds.bottom ||
			bottom <= bounds.top ||
			!Number.isFinite(left)
		) {
			return;
		}

		const canvas = root.getBoundingClientRect();
		const isNarrow = canvas.width <= PANEL_NARROW_WIDTH;
		const offset = {
			x: isNarrow ? 0 : bounds.right + PANEL_GAP - left,
			y: isNarrow ? bounds.top - PANEL_GAP - bottom : Math.max(0, canvas.top + PANEL_GAP - top),
		};
		const canFit = isNarrow
			? top + offset.y >= canvas.top + PANEL_GAP
			: right + offset.x <= canvas.right - PANEL_GAP;
		const request = new CustomEvent("ch:diagram-panel-pan", {
			cancelable: true,
			detail: offset,
		});

		if (
			!FIXED_LAYOUT_NAMES.has(root.getAttribute("aria-label") || "") &&
			canFit &&
			!root.dispatchEvent(request)
		) {
			return;
		}

		const candidates = [
			{
				left: right + PANEL_GAP,
				top: canvas.top + PANEL_GAP,
				width: canvas.right - right - PANEL_GAP * 2,
				height: canvas.height - PANEL_GAP * 2,
			},

			{
				left: canvas.left + PANEL_GAP,
				top: bottom + PANEL_GAP,
				width: canvas.width - PANEL_GAP * 2,
				height: canvas.bottom - bottom - PANEL_GAP * 2,
			},

			{
				left: canvas.left + PANEL_GAP,
				top: canvas.top + PANEL_GAP,
				width: canvas.width - PANEL_GAP * 2,
				height: top - canvas.top - PANEL_GAP * 2,
			},

			{
				left: canvas.left + PANEL_GAP,
				top: canvas.top + PANEL_GAP,
				width: left - canvas.left - PANEL_GAP * 2,
				height: canvas.height - PANEL_GAP * 2,
			},
		];
		let available = candidates[0];
		let largestArea = 0;

		for (const candidate of candidates) {
			const area =
				Math.min(bounds.width, candidate.width) * Math.min(bounds.height, candidate.height);

			if (
				candidate.width >= PANEL_MIN_SIZE &&
				candidate.height >= PANEL_MIN_SIZE &&
				area > largestArea
			) {
				available = candidate;
				largestArea = area;
			}
		}

		if (largestArea > 0) {
			panel.style.left = `${available.left - canvas.left}px`;
			panel.style.top = `${available.top - canvas.top}px`;
			panel.style.right = "auto";
			panel.style.bottom = "auto";
			panel.style.width = `${Math.min(bounds.width, available.width)}px`;
			panel.style.maxHeight = `${available.height}px`;
			panel.style.overflowY = "auto";
		}
	};

	const requestAvoidance = (): void => {
		if (isDestroyed) {
			return;
		}

		root.dispatchEvent(new CustomEvent("ch:diagram-panel-cancel"));
		cancelAnimationFrame(avoidFrame);
		avoidFrame = requestAnimationFrame(avoidSelection);
	};

	/**
	 * 生成一个目标（节点或连线）的全部样式项
	 */
	const buildSection = (target: PanelTarget, keys: string[]): void => {
		const section = sections[target];
		const sectionTitle = document.createElement("div");

		section.className = "ch-diagram__panel-section";
		section.setAttribute("data-panel-target", target);
		sectionTitle.className = "ch-diagram__panel-section-title";
		sectionTitle.textContent = target === "node" ? "节点" : "连线";
		section.appendChild(sectionTitle);

		for (const key of keys) {
			const row = document.createElement("div");
			const label = document.createElement("div");
			const options = document.createElement("div");

			row.className = "ch-diagram__panel-row";
			row.setAttribute("data-key", key);
			label.className = "ch-diagram__panel-label";
			label.textContent = target === "edge" && EDGE_KEY_LABELS[key] ? EDGE_KEY_LABELS[key] : KEY_LABELS[key] || key;
			options.className = "ch-diagram__panel-options";

			if (key === "icon") {
				options.classList.add("is-icon-grid");
			}

			if (key === "animated") {
				const button = createButton("ch-switch", "流动");
				const track = document.createElement("span");
				const thumb = document.createElement("span");
				const switchLabel = document.createElement("span");
				const description = document.createElement("div");

				button.setAttribute("role", "switch");
				button.setAttribute("aria-checked", "false");
				button.setAttribute("data-animated", "");
				button.removeAttribute("data-ch-tooltip");
				button.setAttribute("aria-description", "沿方向流动的虚线，表示数据流");
				track.className = "ch-switch__track";
				thumb.className = "ch-switch__thumb";
				switchLabel.className = "ch-switch__label";
				switchLabel.textContent = "流动";
				description.className = "ch-diagram__panel-label";
				description.textContent = "沿方向流动的虚线，表示数据流";
				track.appendChild(thumb);
				button.appendChild(track);
				button.appendChild(switchLabel);
				options.appendChild(button);
				row.appendChild(options);
				row.appendChild(description);
				section.appendChild(row);
				continue;
			} else if (key === "reverse") {
				const button = createButton("ch-diagram__panel-option is-wide", "反转方向");

				button.setAttribute("data-action", "reverse");
				button.innerHTML = `${DIAGRAM_PANEL_ICONS.reverse}<span>反转方向</span>`;
				label.textContent = "方向";
				options.appendChild(button);
			} else {
				for (const option of buildOptions(key, target, schema)) {
					const isColor = key === "stroke" || key === "fill";
					const button = createButton(isColor ? `ch-diagram__swatch is-${key} is-${option.value}` : "ch-diagram__panel-option", `${label.textContent}：${option.label}`);

					button.setAttribute("data-value", option.value);
					button.setAttribute("aria-pressed", "false");

					if (option.icon) {
						button.innerHTML = option.icon;
					} else if (option.dot) {
						button.classList.add("is-size");
						button.style.setProperty("--dg-size-dot", `${option.dot}px`);
						button.innerHTML = '<span class="ch-diagram__size-dot"></span>';
					} else if (option.text) {
						button.textContent = option.text;
					} else if (schema.options?.[key]) {
						button.textContent = option.label;
					}

					options.appendChild(button);
				}

				if (key === "stroke" || key === "fill") {
					const custom = document.createElement("label");
					const input = document.createElement("input");

					custom.className = "ch-diagram__swatch is-custom";
					custom.title = "自定义颜色";
					input.type = "color";
					input.setAttribute("aria-label", "自定义颜色");
					input.setAttribute("data-custom", key);
					custom.appendChild(input);
					options.appendChild(custom);
					customInputs.push(input);
				}
			}

			if (key === "startArrow") {
				row.classList.add("is-start");
			}

			row.appendChild(label);
			row.appendChild(options);
			section.appendChild(row);
		}

		panel.appendChild(section);
	};

	buildSection("node", schema.node);
	buildSection("edge", schema.edge);

	/**
	 * 处理面板内的点击：选项写入样式，重置与反转作用于对应目标
	 */
	const handleClick = (event: MouseEvent): void => {
		const target = event.target as Element | null;
		const button = target ? target.closest("button") : null;

		if (!button || !panel.contains(button)) {
			return;
		}

		if (button === toggleButton) {
			root.dispatchEvent(new CustomEvent("ch:diagram-panel-cancel"));
			const panelLeft = panel.offsetLeft;
			const panelTop = panel.offsetTop;
			isCollapsed = !isCollapsed;
			clearPlacement();
			panel.classList.toggle("is-collapsed", isCollapsed);

			if (isCollapsed && root.clientWidth > PANEL_NARROW_WIDTH) {
				panel.style.left = `${panelLeft}px`;
				panel.style.top = `${panelTop}px`;
			}

			toggleButton.innerHTML = isCollapsed
				? `${DIAGRAM_PANEL_ICONS.palette}<span class="ch-diagram__panel-toggle-label" aria-hidden="true">样式</span>`
				: PANEL_TOGGLE_ICON;
			toggleButton.setAttribute("aria-expanded", String(!isCollapsed));
			toggleButton.setAttribute("aria-label", isCollapsed ? "展开样式面板" : "收起样式面板");
			avoidSelection();

			return;
		}

		if (button === resetButton) {
			if (!sections.node.hidden) {
				onChange({
					target: "node",
					reset: true,
				});
			}

			if (!sections.edge.hidden) {
				onChange({
					target: "edge",
					reset: true,
				});
			}

			return;
		}

		const section = button.closest("[data-panel-target]");
		const row = button.closest("[data-key]");

		if (!section || !row) {
			return;
		}

		const panelTarget = section.getAttribute("data-panel-target") as PanelTarget;
		const key = row.getAttribute("data-key") || "";
		const value = button.getAttribute("data-value") || "";

		if (button.getAttribute("data-action") === "reverse") {
			onChange({
				target: "edge",
				reverse: true,
			});

			return;
		}

		if (schema.options?.[key]) {
			onChange({
				target: panelTarget,
				property: {
					key,
					value,
				},
			});

			return;
		}

		if (key === "animated") {
			onChange({
				target: panelTarget,
				animated: button.getAttribute("aria-checked") !== "true",
			});

			return;
		}

		if (key === "shape") {
			onChange({
				target: panelTarget,
				shape: value,
			});

			return;
		}

		if (key === "size") {
			onChange({
				target: panelTarget,
				size: Number(value),
			});

			return;
		}

		onChange({
			target: panelTarget,
			patch: {
				[key]: value,
			},
		});
	};

	/**
	 * 自定义取色确认后写入样式
	 */
	const handleColorChange = (event: Event): void => {
		const input = event.target as HTMLInputElement;
		const key = input.getAttribute("data-custom");
		const section = input.closest("[data-panel-target]");

		if (!key || !section) {
			return;
		}

		onChange({
			target: section.getAttribute("data-panel-target") as PanelTarget,
			patch: {
				[key]: input.value,
			},
		});
	};

	panel.addEventListener("click", handleClick);
	panel.addEventListener("change", handleColorChange);
	root.appendChild(panel);

	/**
	 * 读取一组元素在某一项上的共同取值，取值不同时返回混合标记
	 */
	const getCommonValue = (values: string[]): string => {
		if (!values.length) {
			return MIXED;
		}

		for (const value of values) {
			if (value !== values[0]) {
				return MIXED;
			}
		}

		return values[0];
	};

	/**
	 * 按共同取值更新一行的选中态，自定义色时取色块显示该颜色
	 */
	const updateRow = (row: Element, value: string): void => {
		const isCustom = value.startsWith("#");
		const toggle = row.querySelector("[data-animated]");

		if (toggle) {
			const isOn = value === "true";

			toggle.classList.toggle("is-on", isOn);
			toggle.setAttribute("aria-checked", String(isOn));
		}

		for (const button of row.querySelectorAll("[data-value]")) {
			const isActive = button.getAttribute("data-value") === value;

			button.classList.toggle("is-active", isActive);
			button.setAttribute("aria-pressed", String(isActive));
		}

		const custom = row.querySelector<HTMLElement>(".ch-diagram__swatch.is-custom");

		if (!custom) {
			return;
		}

		custom.classList.toggle("is-active", isCustom);
		custom.style.setProperty("--dg-swatch", isCustom ? value : "");

		const input = custom.querySelector("input");

		if (input && isCustom) {
			input.value = value;
		}
	};

	return {
		update(selection: DiagramStyleSelection): void {
			if (selection.look) {
				currentLook = selection.look;
			}

			const hasNodes = selection.nodes.length > 0 && schema.node.length > 0;
			const hasEdges = selection.edges.length > 0 && schema.edge.length > 0;

			panel.hidden = !hasNodes && !hasEdges;

			if (!panel.hidden && !resizeObserver && typeof ResizeObserver !== "undefined") {
				resizeObserver = new ResizeObserver(requestAvoidance);
				resizeObserver.observe(root);
			}

			requestAvoidance();
			sections.node.hidden = !hasNodes;
			sections.edge.hidden = !hasEdges;

			for (const key of schema.node) {
				const row = sections.node.querySelector<HTMLElement>(`[data-key="${key}"]`);
				const values: string[] = [];

				if (!row) {
					continue;
				}

				row.hidden = key === "fillStyle" && currentLook !== "sketch";

				for (const node of selection.nodes) {
					const style = node.style as Record<string, string | undefined>;

					if (schema.options?.[key]) {
						values.push(node.properties?.[key] ?? MIXED);
					} else if (key === "size") {
						values.push(node.size === undefined || node.size === null ? "" : String(node.size));
					} else {
						values.push(key === "shape" ? node.shape || "" : style[key] || NODE_DEFAULTS[key]);
					}
				}

				if (schema.options?.[key]) {
					row.hidden = values.includes(MIXED);
				}

				updateRow(row, getCommonValue(values));
			}

			for (const key of schema.edge) {
				const row = sections.edge.querySelector(`[data-key="${key}"]`);
				const values: string[] = [];

				if (!row) {
					continue;
				}

				for (const edge of selection.edges) {
					const style = edge as Record<string, string | undefined>;
					let fallback = EDGE_DEFAULTS[key] || "";

					if (key === "routing") {
						fallback = currentLook === "sketch" ? "curved" : "orthogonal";
					}

					if (schema.options?.[key]) {
						values.push(edge.properties?.[key] ?? MIXED);
					} else {
						values.push(key === "animated" ? String(edge.animated === true) : style[key] || fallback);
					}
				}

				updateRow(row, getCommonValue(values));
			}
		},

		destroy(): void {
			isDestroyed = true;
			root.dispatchEvent(new CustomEvent("ch:diagram-panel-cancel"));
			cancelAnimationFrame(avoidFrame);
			resizeObserver?.disconnect();
			panel.removeEventListener("click", handleClick);
			panel.removeEventListener("change", handleColorChange);
			panel.remove();
			customInputs.length = 0;
		},
	};
}
