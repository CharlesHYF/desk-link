/**
 * 组装设计器的框架子组件与 CH UI 控件
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { formMaterialRegistry } from "@/utils/lowcode";
import { buildProperties } from "./properties";
import { ui, FieldPreview, FormPreview, ICONS } from "./framework";

import type { UiNode } from "./framework";
import type { PropertyNode } from "./propertyNodes";
import type { DesignerState } from "@/utils/lowcode";
export type SharedEditor = { jsonLabel?: string; title?: string; filename?: string } & Pick<
	DesignerState,
	| "ownerId"
	| "selectedId"
	| "isPreview"
	| "isMaterialsOpen"
	| "isPropertiesOpen"
	| "isMaterialsCollapsed"
	| "isPropertiesCollapsed"
	| "isNarrow"
	| "device"
	| "search"
	| "dialog"
	| "json"
	| "message"
	| "canUndo"
	| "canRedo"
	| "height"
	| "refresh"
	| "selectField"
	| "operateField"
	| "undo"
	| "redo"
	| "openDialog"
	| "closePanels"
	| "confirmImport"
	| "confirmClear"
>;
interface SharedViewProps {
	editor: SharedEditor;
}
interface ViewProps {
	editor: DesignerState;
}
const DEVICE_OPTIONS = [
	{
		value: "desktop",
		label: "桌面",
	},

	{
		value: "tablet",
		label: "平板",
	},

	{
		value: "mobile",
		label: "手机",
	},
];
const DEVICE_WIDTHS: Record<string, string> = {
	desktop: "100%",
	tablet: "768px",
	mobile: "375px",
};
const MATERIAL_GROUPS = ["文本", "选择", "高级", "布局"];
const SELECTION_ACTIONS = ["上移", "下移", "复制", "删除", "选中父级"];
const FORM_COLUMNS = 6;
export function Tool(props: {
	label: string;
	action: () => void;
	disabled?: boolean;
	primary?: boolean;
	icon?: string;
}): UiNode {
	return ui(
		props.icon ? "ChTooltip" : "span",
		{
			content: props.icon ? props.label : undefined,
		},
		[
			ui(
				"ChButton",
				{
					"aria-label": props.label,
					size: "sm",
					variant: props.primary ? "primary" : "ghost",
					disabled: props.disabled,
					icon: Boolean(props.icon),
					onClick: (event: Event) => {
						event.stopPropagation();
						props.action();
					},
				},
				props.icon
					? [
							ui("span", {
								className: "ch-lc__tool-icon",
								html: props.icon,
							}),
						]
					: [props.label],
			),
		],
	);
}
export function tool(label: string, action: () => void, disabled = false): UiNode {
	return ui(Tool, {
		label,
		action,
		disabled,
	});
}
export function Toolbar({ editor }: SharedViewProps): UiNode {
	function togglePanel(kind: "Materials" | "Properties"): void {
		const openKey = kind === "Materials" ? "isMaterialsOpen" : "isPropertiesOpen";
		const collapsedKey = kind === "Materials" ? "isMaterialsCollapsed" : "isPropertiesCollapsed";
		editor[openKey] = !editor[openKey];
		if (!editor.isNarrow) {
			editor[collapsedKey] = !editor[collapsedKey];
		}
		editor.refresh();
	}

	return ui(
		"div",
		{
			className: "ch-lc__toolbar",
		},
		[
			tool("物料", () => {
				togglePanel("Materials");
			}),

			tool("属性", () => {
				togglePanel("Properties");
			}),

			tool("撤销", editor.undo, !editor.canUndo),

			tool("重做", editor.redo, !editor.canRedo),

			ui("ChTabs", {
				items: DEVICE_OPTIONS,
				value: editor.device,
				variant: "pill",
				onChange: (value: string) => {
					editor.device = value;
					editor.refresh();
				},
			}),

			tool(editor.isPreview ? "返回编辑" : "预览", () => {
				editor.isPreview = !editor.isPreview;
				editor.refresh();
			}),

			tool("导入 JSON", () => {
				editor.openDialog("import");
			}),

			tool("导出 JSON", () => {
				editor.openDialog("export");
			}),

			tool("清空", () => {
				editor.openDialog("clear");
			}),
		],
	);
}
export function MaterialPanel({ editor }: ViewProps): UiNode {
	const groups: UiNode[] = [];
	for (const group of MATERIAL_GROUPS) {
		const materials: UiNode[] = [];
		for (const material of formMaterialRegistry.getMaterials()) {
			if (material.group !== group || !material.name.includes(editor.search)) {
				continue;
			}
			materials.push(
				ui(
					"ChButton",
					{
						key: material.type,
						title: material.name,
						"aria-label": material.name,
						"data-material": material.type,
						variant: "ghost",
						size: "sm",
						block: true,
						onClick: () => {
							editor.addField(material.type);
						},
					},
					[
						ui("span", {
							className: "ch-lc__material-icon",
							html: ICONS.plus,
						}),

						material.name,
					],
				),
			);
		}
		groups.push(
			ui(
				"ChCollapseItem",
				{
					key: group,
					name: group,
					title: group,
				},
				materials,
			),
		);
	}

	return ui(
		"div",
		{
			className: "ch-lc__panel-content",
			"data-lowcode-owner": editor.ownerId,
		},
		[
			ui(
				"h3",
				{
					className: "ch-lc__panel-title",
				},
				["字段物料"],
			),

			ui("ChInput", {
				label: "搜索物料",
				value: editor.search,
				onChange: (value: string) => {
					editor.search = value;
					editor.refresh();
				},
			}),

			ui(
				"ChCollapse",
				{
					defaultValue: MATERIAL_GROUPS,
				},
				groups,
			),
		],
	);
}
export function SelectionActions({ editor }: SharedViewProps): UiNode {
	const icons: Record<string, string> = {
		上移: ICONS.arrowUp,
		下移: ICONS.arrowDown,
		复制: ICONS.copy,
		删除: ICONS.trash,
		选中父级: ICONS.layers,
	};
	const tools: UiNode[] = [];
	for (const action of SELECTION_ACTIONS) {
		tools.push(
			ui(Tool, {
				label: action,
				icon: icons[action],
				action: () => {
					editor.operateField(action);
				},
			}),
		);
	}

	return ui(
		"div",
		{
			className: "ch-lc__selection-tools",
			onPointerDown: (event: Event) => {
				event.stopPropagation();
			},
			onClick: (event: Event) => {
				event.stopPropagation();
			},
		},
		tools,
	);
}
export function Breadcrumb({ editor }: ViewProps): UiNode {
	const children: UiNode[] = [
		tool("表单", () => {
			editor.selectField(null);
		}),
	];
	const field = editor.schema.fields.find((entry) => entry.id === editor.selectedId);
	if (field) {
		children.push(
			ui("span", {}, ["/"]),
			tool(field.label, () => {
				editor.selectField(field.id);
			}),
		);
	}

	return ui(
		"div",
		{
			className: "ch-lc__breadcrumb",
		},
		children,
	);
}
export function Canvas({ editor }: ViewProps): UiNode {
	const nodes: UiNode[] = [];
	if (editor.isPreview) {
		nodes.push(
			ui(FormPreview, {
				key: "preview",
				schema: editor.schema,
				onSubmit: (values: unknown) => {
					editor.message = `提交成功：${JSON.stringify(values)}`;
					editor.refresh();
				},
			}),
		);
	} else {
		for (const field of editor.schema.fields) {
			const content: UiNode[] = [
				ui(
					"div",
					{
						className: "ch-lc__node-label",
					},
					[field.label],
				),

				ui(
					"div",
					{
						className: "ch-lc__node-control",
					},
					[
						ui(FieldPreview, {
							field,
						}),
					],
				),
			];
			if (field.id === editor.selectedId) {
				content.push(
					ui(SelectionActions, {
						editor,
					}),
				);
			}
			nodes.push(
				ui(
					"div",
					{
						key: field.id,
						className: `ch-lc__node${field.id === editor.selectedId ? " is-selected" : ""}`,
						"data-node-id": field.id,
						"data-type": formMaterialRegistry.getMaterial(field.type)?.name || field.type,
						tabIndex: 0,
						"aria-label": `选择 ${field.label}`,
						style: {
							gridColumn: `span ${Math.round((field.span || 1) * FORM_COLUMNS)}`,
						},
						onClick: () => {
							editor.selectField(field.id);
						},
						onKeyDown: (event: KeyboardEvent) => {
							if (event.key === "Enter") {
								event.preventDefault();
								editor.selectField(field.id);
							}
						},
					},
					content,
				),
			);
		}
		if (!nodes.length) {
			nodes.push(
				ui(
					"div",
					{
						className: "ch-lc__empty",
					},
					[
						ui("ChEmpty", {
							title: "拖入字段开始设计",
							description: "也可点击物料或按 Enter 添加",
						}),
					],
				),
			);
		}
	}

	return ui(
		"div",
		{
			className: "ch-lc__canvas",
			"data-device": editor.device,
			style: {
				width: DEVICE_WIDTHS[editor.device],
			},
		},
		nodes,
	);
}
function renderProperty(node: PropertyNode, index = 0): UiNode {
	if (node.tag === "tool") {
		const properties: Record<string, unknown> = {
			key: index,
		};
		if (node.events.pointerdown) {
			properties.onPointerDown = node.events.pointerdown;
		}

		return ui("div", properties, [
			ui(Tool, {
				label: node.textContent,
				action: node.onclick,
			}),
		]);
	}
	if (node.tag === "property" || node.tag === "choice") {
		const properties: Record<string, unknown> = {
			key: index,
			label: node.textContent,
			value: node.value,
			onChange: node.onChange,
		};
		let component = "ChInput";
		if (node.tag === "choice") {
			if (node.value === "true" || node.value === "false") {
				component = "ChSwitch";
				properties.checked = node.value === "true";
				delete properties.value;
				properties.onChange = (value: boolean) => {
					node.onChange?.(String(value));
				};
			} else {
				component = "ChSelect";
				const options: Array<{ value: string; label: string }> = [];
				for (const [value, label] of node.choices) {
					options.push({
						value,
						label,
					});
				}
				properties.options = options;
			}
		} else {
			properties.type = node.type;
		}

		return ui(
			"div",
			{
				key: index,
				className: node.className,
			},
			[ui(component, properties, component === "ChSwitch" ? [node.textContent] : [])],
		);
	}
	const children: UiNode[] = [];
	if (node.textContent) {
		if (node.className === "ch-lc__error") {
			children.push(
				ui("ChAlert", {
					type: "danger",
					title: node.textContent,
				}),
			);
		} else {
			children.push(node.textContent);
		}
	}
	let childIndex = 0;
	for (const child of node.children) {
		children.push(renderProperty(child, childIndex));
		childIndex += 1;
	}
	const properties: Record<string, unknown> = {
		key: index,
		className: node.className,
	};
	for (const [name, value] of Object.entries(node.dataset)) {
		const attribute = name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`);
		properties[`data-${attribute}`] = value;
	}
	for (const [name, listener] of Object.entries(node.events)) {
		const eventNames: Record<string, string> = {
			pointerdown: "onPointerDown",
			pointerup: "onPointerUp",
		};
		properties[eventNames[name]] = listener;
	}

	return ui(node.tag, properties, children);
}
export function PropertyPanel({ editor }: ViewProps): UiNode {
	return ui(
		"div",
		{
			key: editor.selectedId || "settings",
			className: "ch-lc__property-context",
		},
		[renderProperty(buildProperties(editor))],
	);
}
export function Dialogs({ editor }: SharedViewProps): UiNode {
	if (!editor.dialog) {
		return null;
	}
	const isExport = editor.dialog === "export";
	const isClear = editor.dialog === "clear";
	const title = isClear ? "确认清空" : isExport ? "导出 JSON" : "导入 JSON";
	const content: UiNode[] = [];
	if (isClear) {
		content.push(ui("p", {}, ["确认清空全部内容？"]));
	} else {
		content.push(
			ui(
				"div",
				{
					className: "ch-lc__json",
				},
				[
					ui("ChTextarea", {
						label: editor.jsonLabel || "表单 JSON",
						rows: 12,
						autosize: false,
						value: editor.json,
						onChange: (value: string) => {
							editor.json = value;
							editor.refresh();
						},
					}),
				],
			),
		);
	}
	const actions: UiNode[] = [];
	if (isClear) {
		actions.push(tool("确认清空", editor.confirmClear), tool("取消", editor.closePanels));
	} else if (isExport) {
		actions.push(
			tool("复制 JSON", () => {
				navigator.clipboard
					?.writeText(editor.json)
					.then(() => {
						editor.message = "已复制 JSON";
						editor.refresh();
					})
					.catch(() => {
						editor.message = "复制失败，请手动复制";
						editor.refresh();
					});
			}),
			tool("下载 JSON", () => {
				const link = document.createElement("a");
				const url = URL.createObjectURL(
					new Blob([editor.json], {
						type: "application/json",
					}),
				);
				link.href = url;
				link.download = editor.filename || "form.json";
				link.click();
				URL.revokeObjectURL(url);
			}),
		);
	} else {
		actions.push(tool("确认导入", editor.confirmImport));
	}
	if (!isClear) {
		actions.push(tool("关闭", editor.closePanels));
	}
	content.push(
		ui(
			"div",
			{
				className: "ch-lc__dialog-actions",
			},
			actions,
		),
	);

	return ui(
		"ChModal",
		{
			open: Boolean(editor.dialog),
			title,
			width: "720px",
			onClose: editor.closePanels,
		},
		content,
	);
}
export function DesignerView({ editor }: ViewProps): UiNode {
	return EditorLayout({
		editor,
		materials: ui(MaterialPanel, {
			editor,
		}),
		properties: ui(PropertyPanel, {
			editor,
		}),
		breadcrumb: ui(Breadcrumb, {
			editor,
		}),
		canvas: ui(Canvas, {
			editor,
		}),
	});
}
export function EditorLayout({
	editor,
	materials,
	properties,
	breadcrumb,
	canvas,
	extra,
}: {
	editor: SharedEditor;
	materials: UiNode;
	properties: UiNode;
	breadcrumb: UiNode;
	canvas: UiNode;
	extra?: UiNode;
}): UiNode {
	const classes = ["ch-lc"];
	if (editor.isMaterialsOpen) {
		classes.push("is-materials-open");
	}
	if (editor.isPropertiesOpen) {
		classes.push("is-properties-open");
	}
	if (editor.isMaterialsCollapsed) {
		classes.push("is-materials-collapsed");
	}
	if (editor.isPropertiesCollapsed) {
		classes.push("is-properties-collapsed");
	}
	const panels: UiNode[] = [];
	if (editor.isNarrow) {
		panels.push(
			ui(
				"ChDrawer",
				{
					key: "materials",
					open: editor.isMaterialsOpen,
					title: "物料",
					placement: "left",
					size: "280px",
					onClose: () => {
						editor.isMaterialsOpen = false;
						editor.refresh();
					},
				},
				[materials],
			),
		);
		panels.push(
			ui(
				"ChDrawer",
				{
					key: "properties",
					open: editor.isPropertiesOpen,
					title: "属性设置",
					placement: "right",
					size: "300px",
					onClose: () => {
						editor.isPropertiesOpen = false;
						editor.refresh();
					},
				},
				[properties],
			),
		);
	}
	const height = typeof editor.height === "string" ? editor.height : `${editor.height}px`;

	return ui(
		"div",
		{
			className: classes.join(" "),
			tabIndex: 0,
			"aria-label": editor.title || "表单设计器",
			style: {
				height,
			},
		},
		[
			ui(Toolbar, {
				editor,
			}),

			ui(
				"div",
				{
					className: "ch-lc__message",
					role: "status",
				},
				editor.message
					? [
							ui("ChAlert", {
								type: "info",
								title: editor.message,
							}),
						]
					: [],
			),

			ui(
				"div",
				{
					className: "ch-lc__body",
				},
				[
					!editor.isNarrow
						? ui(
								"aside",
								{
									key: "materials-panel",
									className: "ch-lc__materials",
								},
								[materials],
							)
						: null,

					ui(
						"div",
						{
							key: "workspace",
							className: "ch-lc__workspace",
						},
						[breadcrumb, canvas],
					),

					!editor.isNarrow
						? ui(
								"aside",
								{
									key: "properties-panel",
									className: "ch-lc__properties",
								},
								[properties],
							)
						: null,
				],
			),

			ui("div", {
				className: "ch-lc__ghost",
				hidden: true,
			}),

			ui("div", {
				className: "ch-lc__drop-line",
				hidden: true,
			}),

			...panels,

			extra,

			ui(Dialogs, {
				editor,
			}),
		],
	);
}
