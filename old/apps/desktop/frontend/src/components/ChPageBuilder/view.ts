/**
 * 组装页面物料、属性与共用设计器布局
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import {
	cloneSchema,
	getNode,
	getPath,
	pageMaterialRegistry,
	getPageVariables,
} from "@/utils/lowcode";
import { EditorLayout, SelectionActions, tool } from "@/components/ChFormDesigner/view";
import { ui, ICONS } from "@/components/ChFormDesigner/framework";
import { renderPageNode } from "@/components/ChPageRenderer/render";
import { FormEditor, FormPreview, PagePreview } from "./framework";
import type { UiNode } from "@/components/ChFormDesigner/framework";
import type { PageDesignerState } from "@/utils/lowcode";
import type { LowcodePageNode, LowcodePageSchema, LowcodeFormSchema } from "@/types";
const GROUPS = [
	"布局",

	"基础",

	"数据展示",

	"反馈",

	"表单"
];
const WIDTHS: Record<string, string> = {
	desktop: "100%",
	tablet: "768px",
	mobile: "375px"
};
const PROPERTY_CHOICES: Record<string, string[]> = {
	direction: [
		"column",

		"row",
	],
	align: [
		"stretch",

		"flex-start",

		"center",

		"flex-end",
	],
	"button.variant": [
		"primary",

		"secondary",

		"soft",

		"ghost",

		"danger",
	],
	"tag.variant": [
		"default",

		"primary",

		"success",

		"warning",

		"danger",
	],
	"button.size": [
		"sm",

		"md",

		"lg",
	],
	action: [
		"none",

		"setVariable",
	],
	"alert.type": [
		"info",

		"success",

		"warning",

		"danger",
	],
	"progress.type": [
		"line",

		"circle",
	],
	level: [
		"1",

		"2",

		"3",

		"4",
	],
};
const CHOICE_LABELS: Record<string, string> = {
	column: "纵向",
	row: "横向",
	stretch: "拉伸",
	"flex-start": "起始",
	center: "居中",
	"flex-end": "末尾",
	primary: "主要",
	secondary: "次要",
	soft: "柔和",
	ghost: "简洁",
	danger: "危险",
	default: "默认",
	success: "成功",
	warning: "警告",
	info: "信息",
	sm: "小",
	md: "中",
	lg: "大",
	none: "无动作",
	setVariable: "设置变量",
	line: "条形",
	circle: "环形",
	eq: "等于",
	ne: "不等于",
	gt: "大于",
	lt: "小于",
	contains: "包含",
	empty: "为空",
	notEmpty: "不为空",
	auto: "自动",
	percent: "百分比",
	pixel: "像素",
};
const MAX_LENGTH = 4096;
const MAX_PERCENT = 100;
const MAX_NUMBER = 1000000000;
const MAX_TAB_COUNT = 20;
const MAX_GRID_COUNT = 4;
const MAX_DESCRIPTION_COLUMNS = 3;
const VARIABLE_DRAFTS = new WeakMap<
	PageDesignerState,
	{
		snapshot: string;
		variables: LowcodePageSchema["variables"];
		pending?: LowcodePageSchema["variables"];
	}
>();
function parsePropertyValue(value: unknown): unknown {
	try {
		return JSON.parse(String(value));
	} catch {
		return String(value);
	}
}
function getVariableError(variables: LowcodePageSchema["variables"], index: number): string {
	const name = variables[index].name.trim();
	if (!name) {
		return "变量名称不能为空";
	}
	for (let position = 0; position < variables.length; position += 1) {
		if (position !== index && variables[position].name.trim() === name) {
			return "变量名称重复";
		}
	}

	return "";
}
function updateVariableReferences(
	node: LowcodePageNode,
	name: string,
	replacement?: string,
): number {
	let count = 0;
	if (node.visibleWhen?.variable === name) {
		count += 1;
		if (replacement) {
			node.visibleWhen.variable = replacement;
		} else {
			delete node.visibleWhen;
		}
	}
	if (node.props.variable === name) {
		count += 1;
		node.props.variable = replacement || "";
		if (!replacement) {
			node.props.action = "none";
			delete node.props.actionValue;
		}
	}
	for (const key of [
		"text",

		"title",

		"subtitle",

		"content",

		"description",
	]) {
		if (typeof node.props[key] !== "string") {
			continue;
		}
		node.props[key] = String(node.props[key]).replace(
			/\{\{\s*([^{}]+?)\s*\}\}/g,
			(match, variable: string) => {
				if (variable !== name) {
					return match;
				}
				count += 1;

				return replacement ? `{{${replacement}}}` : "";
			},
		);
	}
	for (const child of node.children || []) {
		count += updateVariableReferences(child, name, replacement);
	}

	return count;
}
export function PageBuilderView({ editor }: { editor: PageDesignerState }): UiNode {
	const nodes = editor.schema.root.children || [];
	const selected = getNode(nodes, editor.selectedId || "") as LowcodePageNode | null;
	const materialGroups: UiNode[] = [];
	for (const group of GROUPS) {
		const materials: UiNode[] = [];
		for (const material of pageMaterialRegistry.getMaterials()) {
			if (material.group !== group || !material.name.includes(editor.search)) {
				continue;
			}
			materials.push(
				ui(
					"ChButton",
					{
						key: material.type,
						"data-material": material.type,
						title: material.name,
						"aria-label": material.name,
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
		materialGroups.push(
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
	const materials = ui(
		"div",
		{
			className: "ch-lc__panel-content",
			"data-lowcode-owner": editor.ownerId
		},
		[
			ui("h3", {
				className: "ch-lc__panel-title"
			}, [
				"页面物料"
			]),

			ui("ChInput", {
				label: "搜索物料",
				value: editor.search,
				onChange: (value: string) => {
					editor.search = value;
					editor.refresh();
				},
			}),

			ui("ChCollapse", {
				defaultValue: GROUPS
			}, materialGroups),
		],
	);
	const controls: UiNode[] = [];
	function control(
		label: string,
		value: unknown,
		change: (value: unknown) => void,
		kind = "text",
		choices?: string[],
		key = label,
		limits: [number, number] = [
			0,

			MAX_LENGTH,
		],
		error = "",
	): UiNode {
		let component = "ChInput";
		if (kind === "boolean") {
			component = "ChSwitch";
		} else if (kind === "json") {
			component = "ChTextarea";
		} else if (choices) {
			component = key === "level" ? "ChTabs" : "ChSelect";
		}
		let displayValue = value ?? "";
		if (kind === "json") {
			displayValue = JSON.stringify(value, null, 2);
		} else if (kind === "value" && typeof value !== "string") {
			displayValue = JSON.stringify(value);
		}

		const props: Record<string, unknown> = {
			label,
			error,
			value: displayValue,
			onChange: (next: unknown) => {
				try {
					let parsed = next;
					if (kind === "json") {
						parsed = JSON.parse(String(next));
					} else if (kind === "value") {
						parsed = parsePropertyValue(next);
					} else if (kind === "number") {
						parsed = Math.max(limits[0], Math.min(limits[1], Number(next)));
					}
					editor.message = "";
					change(parsed);
				} catch {
					editor.message = `${label} 格式无效`;
					editor.refresh();
				}
			},
		};
		if (kind === "number") {
			props.type = "number";
			props.min = limits[0];
			props.max = limits[1];
		}
		if (kind === "color") {
			props.type = "color";
		}
		if (kind === "boolean") {
			props.checked = value;
			delete props.value;
		}
		if (choices) {
			const options: Array<{ value: string; label: string }> = [];
			for (const choice of choices) {
				let choiceLabel = CHOICE_LABELS[choice] || choice;
				if (key === "variable" || key === "visibility") {
					choiceLabel = choice;
				}

				if (choice === "") {
					choiceLabel = "不按变量";
				}

				options.push({
					value: choice,
					label: choiceLabel,
				});
			}
			props.options = options;
			if (component === "ChTabs") {
				props.items = options;
				props.value = String(value);
				props.variant = "pill";
				props.block = true;
			}
		}
		const content: UiNode[] = [];
		if (component === "ChTabs") {
			content.push(
				ui(
					"span",
					{
						className: "ch-field__label",
					},
					[
						label,
					],
				),
			);
		}
		content.push(ui(component, props, kind === "boolean" ? [
			label,
		] : []));
		const result = ui(
			"div",
			{
				key,
				className: "ch-lc__property",
				"data-property": key,
			},
			content,
		);
		controls.push(result);

		return result;
	}
	const variableChoices = [
		"",
	];
	for (const variable of editor.schema.variables) {
		variableChoices.push(variable.name);
	}
	function showVariableHint(): void {
		if (!editor.schema.variables.length) {
			controls.push(
				ui(
					"p",
					{
						className: "ch-page__variable-hint",
					},
					[
						"先在页面设置中添加变量",
					],
				),
			);
			controls.push(
				tool("前往页面设置", () => {
					editor.selectField(null);
				}),
			);
		}
	}

	if (selected) {
		const material = pageMaterialRegistry.getMaterial(selected.type);
		controls.push(
			ui(
				"h3",
				{
					className: "ch-lc__panel-title",
				},
				[
					material?.name || selected.type,
				],
			),
		);
		const properties = material?.properties || [];
		for (const property of properties) {
			if (
				property.key === "schema" ||
				([
					"variable",

					"actionValue",
				].includes(property.key) &&
					selected.props.action !== "setVariable")
			) {
				continue;
			}
			let kind: string = property.kind;
			let choices =
				PROPERTY_CHOICES[`${selected.type}.${property.key}`] || PROPERTY_CHOICES[property.key];
			let limits: [number, number] = [
				0,

				MAX_LENGTH,
			];
			if (property.key === "columns") {
				if (selected.type === "table") {
					kind = "json";
				} else {
					limits = [
						1,

						selected.type === "grid" ? MAX_GRID_COUNT : MAX_DESCRIPTION_COLUMNS,
					];
				}
			}
			if (property.key === "count") {
				limits = [
					1,

					MAX_TAB_COUNT,
				];
			}
			if (property.key === "value") {
				limits = selected.type === "progress" ? [
					0,

					MAX_PERCENT,
				] : [
					-MAX_NUMBER,

					MAX_NUMBER,
				];
			}
			if (property.key === "actionValue") {
				kind = "value";
			}
			if (property.key === "variable") {
				choices = variableChoices;
			}
			if (property.key.toLowerCase().includes("color")) {
				kind = "color";
			}
			control(
				property.label,
				selected.props[property.key],
				(value) => {
					editor.updateNode({
						props: {
							...selected.props,
							[property.key]: value,
						},
					});
				},
				kind,
				choices,
				property.key,
				limits,
			);
			if (property.key === "variable") {
				showVariableHint();
			}
		}

		if ([
			"grid-column",

			"tab-pane",
		].includes(selected.type)) {
			control("标题", selected.props.title, (value) => {
				editor.updateNode({
					props: {
						...selected.props,
						title: value,
					},
				});
			});
		}
		if (selected.type === "form") {
			controls.push(
				tool("在表单设计器中编辑", () => {
					editor.formSchema = cloneSchema(selected.props.schema as LowcodeFormSchema);
					editor.refresh();
				}),
			);
		}
		controls.push(
			ui(
				"h3",
				{
					className: "ch-lc__panel-title",
				},
				[
					"通用",
				],
			),
		);
		control("外边距", selected.props.margin || "", (value) => {
			editor.updateNode({
				props: {
					...selected.props,
					margin: value,
				},
			});
		});
		const width = String(selected.props.width || "auto");
		let widthMode = "auto";
		if (width !== "auto") {
			widthMode = width.endsWith("%") ? "percent" : "pixel";
		}
		control(
			"宽度模式",
			widthMode,
			(value) => {
				editor.updateNode({
					props: {
						...selected.props,
						width: (
							{
								auto: "auto",
								percent: "100%",
								pixel: "320px",
							} as Record<string, string>
						)[String(value)],
					},
				});
			},
			"text",
			[
				"auto",

				"percent",

				"pixel",
			],
			"widthMode",
		);
		if (widthMode !== "auto") {
			control(
				"宽度数值",
				parseFloat(width),
				(value) => {
					editor.updateNode({
						props: {
							...selected.props,
							width: `${value}${widthMode === "percent" ? "%" : "px"}`,
						},
					});
				},
				"number",
				undefined,
				"width",
				[
					0,

					widthMode === "percent" ? MAX_PERCENT : MAX_LENGTH,
				],
			);
		}

		control(
			"显示变量",
			selected.visibleWhen?.variable || "",
			(value) => {
				editor.updateNode({
					visibleWhen: value
						? {
							variable: String(value),
							operator: selected.visibleWhen?.operator || "eq",
							value: selected.visibleWhen?.value ?? true,
						}
						: undefined,
				});
			},
			"text",
			variableChoices,
			"visibility",
		);
		showVariableHint();
		if (selected.visibleWhen) {
			control(
				"运算符",
				selected.visibleWhen.operator,
				(value) => {
					editor.updateNode({
						visibleWhen: {
							...selected.visibleWhen!,
							operator: value as never,
						},
					});
				},
				"text",
				[
					"eq",

					"ne",

					"gt",

					"lt",

					...([
						"contains",

						"empty",

						"notEmpty",
					].includes(selected.visibleWhen.operator)
						? [
							selected.visibleWhen.operator,
						]
						: []),
				],
				"operator",
			);
			control(
				"值",
				selected.visibleWhen.value ?? "",
				(value) => {
					editor.updateNode({
						visibleWhen: {
							...selected.visibleWhen!,
							value,
						},
					});
				},
				"value",
			);
		}
	} else {
		controls.push(
			ui(
				"h3",
				{
					className: "ch-lc__panel-title",
				},
				[
					"页面设置",
				],
			),
		);
		const snapshot = JSON.stringify(editor.schema.variables);
		let draft = VARIABLE_DRAFTS.get(editor);
		if (!draft || draft.snapshot !== snapshot) {
			draft = {
				snapshot,
				variables: cloneSchema(editor.schema.variables),
			};
			VARIABLE_DRAFTS.set(editor, draft);
		}
		const settings = draft;
		function saveVariables(
			variables: LowcodePageSchema["variables"],
			isConfirmed = false,
			rename?: [string, string],
		): void {
			for (let index = 0; index < variables.length; index += 1) {
				if (getVariableError(variables, index)) {
					settings.variables = variables;
					editor.refresh();

					return;
				}
				variables[index].name = variables[index].name.trim();
			}
			const next = cloneSchema(editor.schema);
			let references = 0;
			if (rename) {
				updateVariableReferences(next.root, rename[0], rename[1]);
			}
			for (const variable of editor.schema.variables) {
				if (
					rename?.[0] !== variable.name &&
					!variables.some((entry) => entry.name === variable.name)
				) {
					references += updateVariableReferences(next.root, variable.name);
				}
			}
			if (references && !isConfirmed) {
				settings.pending = variables;
				editor.message = `删除变量将清除 ${references} 处引用`;
				editor.refresh();

				return;
			}
			settings.pending = undefined;
			editor.message = "";
			next.variables = variables;
			settings.variables = cloneSchema(variables);
			settings.snapshot = JSON.stringify(variables);
			editor.updateSchema(next);
		}
		for (let index = 0; index < settings.variables.length; index += 1) {
			const variable = settings.variables[index];
			const row: UiNode[] = [];
			const nameControl = control(
				`变量名称 ${index + 1}`,
				variable.name,
				(value) => {
					const variables = cloneSchema(settings.variables);
					variables[index].name = String(value);
					const original = editor.schema.variables[index]?.name;
					saveVariables(variables, false, original ? [
						original,

						String(value).trim(),
					] : undefined);
				},
				"text",
				undefined,
				`variable-name-${index}`,
				undefined,
				getVariableError(settings.variables, index),
			);
			controls.pop();
			row.push(nameControl);
			const valueControl = control(
				`初始值 ${index + 1}`,
				typeof variable.value === "string" ? variable.value : JSON.stringify(variable.value),
				(value) => {
					const variables = cloneSchema(settings.variables);
					variables[index].value = value;
					saveVariables(variables);
				},
				"value",
				undefined,
				`variable-value-${index}`,
			);
			controls.pop();
			row.push(
				valueControl,
				tool(`删除变量 ${index + 1}`, () => {
					const variables = cloneSchema(settings.variables);
					variables.splice(index, 1);
					saveVariables(variables);
				}),
			);
			controls.push(
				ui(
					"div",
					{
						key: `variable-${index}`,
						className: "ch-page__variable-row",
					},
					row,
				),
			);
		}
		controls.push(
			tool("添加变量", () => {
				settings.variables.push({
					name: "",
					value: "",
				});
				editor.refresh();
			}),
		);
		const advanced = control(
			"页面变量 JSON",
			editor.schema.variables,
			(value) => {
				if (!Array.isArray(value)) {
					throw new Error("变量必须是数组");
				}
				for (const variable of value) {
					if (!variable || typeof variable.name !== "string" || !Object.hasOwn(variable, "value")) {
						throw new Error("变量结构无效");
					}
				}
				saveVariables(value);
			},
			"json",
		);
		controls.pop();
		controls.push(
			ui(
				"ChCollapse",
				{
					label: "高级变量编辑",
					defaultValue: [],
				},
				[
					ui(
						"ChCollapseItem",
						{
							name: "json",
							title: "以 JSON 编辑",
						},
						[
							advanced,
						],
					),
				],
			),
		);
		if (settings.pending) {
			controls.push(
				ui(
					"ChModal",
					{
						open: true,
						title: "删除变量",
						onClose: () => {
							settings.pending = undefined;
							editor.message = "";
							editor.refresh();
						},
					},
					[
						ui("p", {}, [
							editor.message,
						]),

						tool("取消删除变量", () => {
							settings.pending = undefined;
							editor.message = "";
							editor.refresh();
						}),

						tool("确认删除变量", () => {
							saveVariables(settings.pending!, true);
						}),
					],
				),
			);
		}
	}

	const properties = ui(
		"div",
		{
			key: editor.selectedId || "settings",
			className: "ch-lc__property-context"
		},
		controls,
	);
	const path: UiNode[] = [
		tool("页面", () => {
			editor.selectField(null);
		}),
	];
	for (const node of getPath(nodes, editor.selectedId || "")) {
		path.push(
			ui("span", {}, [
				"/",
			]),
			tool(
				String(node.props.title || pageMaterialRegistry.getMaterial(node.type)?.name || node.type),
				() => {
					editor.selectField(node.id);
				},
			),
		);
	}
	const breadcrumb = ui("div", {
		className: "ch-lc__breadcrumb"
	}, path);
	const tabs = ((editor as PageDesignerState & { tabs?: Record<string, string> }).tabs ||= {});
	const canvas = ui(
		"div",
		{
			className: "ch-lc__canvas ch-page__canvas",
			"data-device": editor.device,
			style: {
				width: WIDTHS[editor.device]
			},
		},
		[
			editor.isPreview
				? ui(PagePreview, {
					schema: editor.schema
				})
				: renderPageNode(
						editor.schema.root,
						{
							values: getPageVariables(editor.schema),
							tabs,
							isDesign: true,
							selectedId: editor.selectedId,
							selectNode: (id) => {
								editor.selectField(id || null);
							},
							selectTab: (id, value) => {
								tabs[id] = value;
								editor.refresh();
							},
							actions: () => ui(SelectionActions, {
								editor
							}),
							setVariable: () => {},
							form: (schema) => ui(FormPreview, {
								schema
							}),
						},
						true,
					),
		],
	);
	const extra = editor.formSchema
		? ui(
				"ChModal",
				{
					open: true,
					title: "编辑表单区块",
					width: "1100px",
					onClose: () => {
						editor.formSchema = null;
						editor.refresh();
					},
				},
				[
					ui(FormEditor, {
						value: editor.formSchema,
						height: 600,
						onChange: (schema: LowcodeFormSchema) => {
							editor.formSchema = schema;
						},
					}),

					tool("保存表单", () => {
						if (selected) {
							editor.updateNode({
								props: {
								...selected.props,
								schema: editor.formSchema
							}
							});
						}
						editor.formSchema = null;
						editor.refresh();
					}),
				],
			)
		: null;

	return EditorLayout({
		editor,
		materials,
		properties,
		breadcrumb,
		canvas,
		extra,
	});
}
