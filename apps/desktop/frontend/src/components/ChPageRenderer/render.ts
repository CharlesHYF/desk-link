/**
 * 组装页面画布与预览共用的 CH UI 节点
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { pageMaterialRegistry, isPageNodeVisible, interpolatePageText } from "@/utils/lowcode";
import { ui } from "@/components/ChFormDesigner/framework";
import type { UiNode } from "@/components/ChFormDesigner/framework";
import type { LowcodePageNode, LowcodeValues } from "@/types";
export interface PageRenderContext {
	values: LowcodeValues;
	isDesign?: boolean;
	selectedId?: string | null;
	tabs: Record<string, string>;
	selectTab(id: string, value: string): void;
	selectNode?(id: string): void;
	actions?(node: LowcodePageNode): UiNode;
	setVariable(variable: string, value: unknown): void;
	form(schema: unknown): UiNode;
}
function getLength(value: unknown): string | undefined {
	if (value === undefined || value === "" || value === "auto") {
		return undefined;
	}

	return typeof value === "number" ? `${value}px` : String(value);
}
export function renderPageNode(
	node: LowcodePageNode,
	context: PageRenderContext,
	isRoot = false,
): UiNode {
	if (!context.isDesign && !isPageNodeVisible(node, context.values)) {
		return null;
	}
	const props = node.props;
	const children: UiNode[] = [];
	const isDrop = [
		"container",

		"card",

		"grid-column",

		"tab-pane"
	].includes(node.type);
	const content: UiNode[] = [];
	for (const child of node.children || []) {
		content.push(renderPageNode(child, context));
	}
	const layoutStyle: Record<string, unknown> = {
		gap: getLength(props.gap),
		padding: getLength(props.padding),
		alignItems: props.align,
		flexDirection: props.direction,
	};
	const area = ui(
		"div",
		{
			className: `ch-page__children ch-page__children--${node.type}`,
			"data-drop-id": context.isDesign ? node.id : undefined,
			style: layoutStyle,
		},
		content.length
			? content
			: context.isDesign && isDrop
				? [
					ui("ChEmpty", {
					title: "拖入物料",
					description: "在此放置子元素"
				})
				]
				: [],
	);
	switch (node.type) {
		case "container":
		case "grid-column":
		case "tab-pane":
			children.push(area);
			break;
		case "grid": {
			const ratios = String(props.ratios || "").split(",");
			const widths: string[] = [];
			for (let index = 0; index < (node.children || []).length; index += 1) {
				widths.push(`${Math.max(1, Number(ratios[index]) || 1)}fr`);
			}
			children.push(
				ui(
					"div",
					{
						className: "ch-page__grid",
						style: {
							gridTemplateColumns: widths.join(" "),
							gap: getLength(props.gap),
						},
					},
					content,
				),
			);
			break;
		}
		case "card":
			children.push(
				ui(
					"ChCard",
					{
						title: props.title,
						subtitle: props.subtitle,
						reveal: false,
					},
					[
						area,
					],
				),
			);
			break;
		case "tabs": {
			const panes = node.children || [];
			const items: Array<{ value: string; label: string }> = [];
			for (const pane of panes) {
				items.push({
					value: pane.id,
					label: String(pane.props.title || "标签"),
				});
			}
			const active =
				context.tabs[node.id] && panes.some((pane) => pane.id === context.tabs[node.id])
					? context.tabs[node.id]
					: panes[0]?.id;
			children.push(
				ui("ChTabs", {
					items,
					value: active,
					onChange: (value: string) => {
						context.selectTab(node.id, value);
					},
				}),
			);
			const pane = panes.find((entry) => entry.id === active);
			if (pane) {
				children.push(renderPageNode(pane, context));
			}
			break;
		}
		case "heading":
			children.push(
				ui(
					`h${Math.max(1, Math.min(4, Number(props.level) || 2))}`,
					{
						className: "ch-page__heading",
					},
					[
						interpolatePageText(props.text, context.values) ||
							(context.isDesign ? (node.type === "heading" ? "请输入标题" : "请输入文本") : ""),
					],
				),
			);
			break;
		case "text":
			children.push(
				ui(
					"p",
					{
						className: "ch-page__text",
					},
					[
						interpolatePageText(props.text, context.values) ||
							(context.isDesign ? "请输入文本" : ""),
					],
				),
			);
			break;
		case "button":
			children.push(
				ui(
					"ChButton",
					{
						variant: props.variant,
						size: props.size,
						onClick: () => {
							if (props.action === "setVariable" && !context.isDesign) {
								context.setVariable(String(props.variable), props.actionValue);
							}
						},
					},
					[
						String(props.text || (context.isDesign ? "按钮" : "")),
					],
				),
			);
			break;
		case "image":
			children.push(
				ui(
					"div",
					{
						className: "ch-page__image",
						style: {
							aspectRatio: props.ratio,
							borderRadius: getLength(props.radius),
						},
					},
					[
						ui("ChImage", {
							src: props.src,
							alt: props.alt,
						}),
					],
				),
			);
			break;
		case "tag":
			children.push(
				ui(
					"ChTag",
					{
						type: props.variant,
					},
					[
						String(props.text || ""),
					],
				),
			);
			break;
		case "badge":
			children.push(
				ui(
					"ChBadge",
					{
						value: props.value,
					},
					[
						String(props.text || ""),
					],
				),
			);
			break;
		case "avatar":
			children.push(
				ui("ChAvatar", {
					name: props.name,
					src: props.src,
					size: props.size,
				}),
			);
			break;
		case "divider":
			children.push(
				ui("hr", {
					className: "ch-page__divider",
				}),
			);
			break;
		case "spacer":
			children.push(
				ui("div", {
					style: {
						height: getLength(props.height),
					},
					"aria-label": "间距",
				}),
			);
			break;
		case "statistic":
			children.push(
				ui("ChStatistic", {
					label: props.title,
					value: `${props.prefix || ""}${props.value ?? ""}${props.suffix || ""}`,
					delta: props.delta,
					isUp: props.isUp,
				}),
			);
			break;
		case "table":
			children.push(
				ui("ChTable", {
					columns: Array.isArray(props.columns) ? props.columns : [],
					data: Array.isArray(props.rows) ? props.rows : [],
				}),
			);
			break;
		case "progress":
			children.push(
				ui("ChProgress", {
					value: props.value,
					type: props.type,
				}),
			);
			break;
		case "descriptions":
			children.push(
				ui("ChDescriptions", {
					items: Array.isArray(props.items) ? props.items : [],
					columns: props.columns,
				}),
			);
			break;
		case "alert":
			children.push(
				ui(
					"ChAlert",
					{
						type: props.type,
						title: props.title,
					},
					[
						String(props.content || ""),
					],
				),
			);
			break;
		case "empty":
			children.push(
				ui("ChEmpty", {
					title: props.title,
					description: props.description,
				}),
			);
			break;
		case "form":
			children.push(context.form(props.schema));
			break;
		default:
			children.push(
				ui(
					"div",
					{
						className: "ch-page__unknown",
					},
					[
						`未知组件：${node.type}`,
					],
				),
			);
	}
	if (context.isDesign && !isRoot && context.selectedId === node.id && context.actions) {
		children.push(context.actions(node));
	}

	return ui(
		"div",
		{
			key: node.id,
			className: `${context.isDesign && !isRoot ? "ch-lc__node " : ""}ch-page__node${context.selectedId === node.id ? " is-selected" : ""}`,
			"data-node-id": context.isDesign && !isRoot ? node.id : undefined,
			"data-page-id": node.id,
			"data-type": pageMaterialRegistry.getMaterial(node.type)?.name || node.type,
			tabIndex: context.isDesign && !isRoot ? 0 : undefined,
			style: {
				margin: getLength(props.margin),
				width: getLength(props.width),
			},
			onClick: (event: Event) => {
				if (context.isDesign) {
					event.stopPropagation();
					context.selectNode?.(isRoot ? "" : node.id);
				}
			},
		},
		children,
	);
}
