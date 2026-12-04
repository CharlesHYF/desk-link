/**
 * 组装字段属性、选项、校验与联动的面板描述
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema, getDuplicateNames, isInvalidPattern } from "@/utils/lowcode";
import { createElement, createTool, createProperty, createChoice } from "./propertyNodes";

import type { LowcodeField, LowcodeOption, LowcodeRule, LowcodeCondition } from "@/types";
import type { DesignerState } from "@/utils/lowcode";
export function buildProperties(editor: DesignerState) {
	const schema = editor.schema;
	const selectedId = editor.selectedId;
	const properties = createElement("div", "ch-lc__property-list");
	function updateField(patch: Partial<LowcodeField>): void {
		editor.updateField(patch);
	}
	function renderProperties(): void {
		properties.append(
			createElement("h3", "ch-lc__panel-title", selectedId ? "字段属性" : "表单设置"),
		);
		const field = editor.schema.fields.find((entry) => entry.id === selectedId);
		if (!field) {
			function updateSettings(key: string, value: unknown): void {
				const next = cloneSchema(schema);
				Object.assign(next.settings, {
					[key]: value,
				});
				editor.updateSchema(next);
			}
			createChoice(
				properties,
				"标签位置",
				schema.settings.labelPosition,
				[
					["top", "顶部"],

					["left", "左侧"],
				],
				(value) => {
					updateSettings("labelPosition", value);
				},
			);
			createProperty(
				properties,
				"标签宽度",
				String(schema.settings.labelWidth || 100),
				(value) => {
					updateSettings("labelWidth", Number(value));
				},
				"number",
			);
			createChoice(
				properties,
				"尺寸",
				schema.settings.size,
				[
					["comfortable", "舒适"],

					["compact", "紧凑"],
				],
				(value) => {
					updateSettings("size", value);
				},
			);
			createProperty(properties, "提交按钮文字", schema.settings.submitText, (value) => {
				updateSettings("submitText", value);
			});
			createChoice(
				properties,
				"显示重置按钮",
				String(schema.settings.showReset),
				[
					["true", "是"],

					["false", "否"],
				],
				(value) => {
					updateSettings("showReset", value === "true");
				},
			);

			return;
		}
		createProperty(properties, "标签", field.label, (value) => {
			updateField({
				label: value,
			});
		});
		createProperty(properties, "字段名", field.name, (value) => {
			updateField({
				name: value,
			});
		});
		const warning = createElement("div", "ch-lc__error");
		warning.dataset.nameError = "";
		warning.textContent = getDuplicateNames(schema.fields).has(field.name)
			? "字段名重复，提交时以后出现的字段为准"
			: "";
		properties.append(warning);
		createProperty(properties, "占位提示", String(field.props.placeholder || ""), (value) => {
			const current = editor.schema.fields.find((entry) => entry.id === selectedId);
			updateField({
				props: {
					...current?.props,
					placeholder: value,
				},
			});
		});
		createProperty(
			properties,
			"默认值",
			typeof field.defaultValue === "string"
				? field.defaultValue
				: JSON.stringify(field.defaultValue ?? ""),
			(value) => {
				let parsed: unknown = value;
				try {
					parsed = JSON.parse(value);
				} catch {
					parsed = value;
				}
				updateField({
					defaultValue: parsed,
				});
			},
		);
		createProperty(properties, "帮助说明", field.help || "", (value) => {
			updateField({
				help: value,
			});
		});
		createChoice(
			properties,
			"栅格宽度",
			String(field.span || 1),
			[
				["1", "整行"],

				["0.5", "1/2"],

				[String(1 / 3), "1/3"],

				[String(2 / 3), "2/3"],
			],
			(value) => {
				updateField({
					span: Number(value),
				});
			},
		);
		for (const [key, label] of [
			["disabled", "禁用"],

			["readOnly", "只读"],
		]) {
			createChoice(
				properties,
				label,
				String(Boolean(field.props[key])),
				[
					["false", "否"],

					["true", "是"],
				],
				(value) => {
					const current = editor.schema.fields.find((entry) => entry.id === selectedId);
					updateField({
						props: {
							...current?.props,
							[key]: value === "true",
						},
					});
				},
			);
		}
		if (["select", "multi-select", "radio", "checkbox"].includes(field.type)) {
			renderOptions(field);
		}
		renderRules(field);
		renderConditions(field);
	}
	function renderOptions(field: LowcodeField): void {
		properties.append(createElement("h4", "", "选项编辑"));
		let entries = cloneSchema((field.props.options || []) as LowcodeOption[]);
		function updateOptions(next: LowcodeOption[], redraw = false): void {
			entries = cloneSchema(next);
			const current = editor.schema.fields.find((entry) => entry.id === selectedId);
			updateField({
				props: {
					...current?.props,
					options: next,
				},
			});
			if (redraw) {
				editor.refresh();
			}
		}
		for (let index = 0; index < entries.length; index += 1) {
			const row = createElement("div", "ch-lc__option");
			row.dataset.optionIndex = String(index);
			const handle = createTool(`拖动选项 ${index + 1}`, () => {});
			handle.addEventListener("pointerdown", () => {
				editor.optionDragIndex = index;
			});
			row.addEventListener("pointerup", () => {
				if (editor.optionDragIndex < 0 || editor.optionDragIndex === index) {
					editor.optionDragIndex = -1;

					return;
				}
				const next = cloneSchema(entries);
				const [moved] = next.splice(editor.optionDragIndex, 1);
				next.splice(index, 0, moved);
				editor.optionDragIndex = -1;
				updateOptions(next, true);
			});
			row.append(handle);
			createProperty(row, `选项文字 ${index + 1}`, entries[index].label, (value) => {
				const next = cloneSchema(
					(editor.schema.fields.find((entry) => entry.id === selectedId)?.props.options ||
						[]) as LowcodeOption[],
				);
				next[index].label = value;
				updateOptions(next);
			});
			createProperty(row, `选项值 ${index + 1}`, entries[index].value, (value) => {
				const next = cloneSchema(
					(editor.schema.fields.find((entry) => entry.id === selectedId)?.props.options ||
						[]) as LowcodeOption[],
				);
				next[index].value = value;
				updateOptions(next);
			});
			row.append(
				createTool(`上移选项 ${index + 1}`, () => {
					if (!index) {
						return;
					}
					const next = cloneSchema(entries);
					const [moved] = next.splice(index, 1);
					next.splice(index - 1, 0, moved);
					updateOptions(next, true);
				}),
				createTool(`删除选项 ${index + 1}`, () => {
					const next = cloneSchema(entries);
					next.splice(index, 1);
					updateOptions(next, true);
				}),
			);
			properties.append(row);
		}
		properties.append(
			createTool("新增选项", () => {
				updateOptions(
					[
						...entries,

						{
							label: "新选项",
							value: `option_${entries.length + 1}`,
						},
					],
					true,
				);
			}),
		);
	}
	function renderRules(field: LowcodeField): void {
		properties.append(createElement("h4", "", "校验规则"));
		let rules = cloneSchema(field.rules || []);
		function updateRules(next: LowcodeRule[], redraw = false): void {
			rules = cloneSchema(next);
			updateField({
				rules: next,
			});
			if (redraw) {
				editor.refresh();
			}
		}
		for (let index = 0; index < rules.length; index += 1) {
			const rule = rules[index];
			const row = createElement("div", "ch-lc__rule");
			createChoice(
				row,
				"规则类型",
				rule.type,
				[
					["required", "必填"],

					["length", "文本长度"],

					["range", "数字范围"],

					["pattern", "正则"],
				],
				(value) => {
					const next = cloneSchema(rules);
					next[index].type = value as LowcodeRule["type"];
					updateRules(next, true);
				},
			);
			if (["length", "range"].includes(rule.type)) {
				for (const [key, label] of [
					["min", "最小值"],

					["max", "最大值"],
				]) {
					createProperty(
						row,
						label,
						String(rule[key as "min"] ?? ""),
						(value) => {
							const next = cloneSchema(
								editor.schema.fields.find((entry) => entry.id === selectedId)?.rules || [],
							);
							next[index][key as "min"] = value === "" ? undefined : Number(value);
							updateRules(next);
						},
						"number",
					);
				}
			}
			if (rule.type === "pattern") {
				createChoice(
					row,
					"正则预设",
					rule.preset || "",
					[
						["", "自定义"],

						["phone", "手机号"],

						["email", "邮箱"],

						["idCard", "身份证号"],

						["url", "网址"],
					],
					(value) => {
						const next = cloneSchema(rules);
						next[index].preset = value;
						updateRules(next, true);
					},
				);
				const invalid = createElement(
					"div",
					"ch-lc__error",
					isInvalidPattern(rule) ? "正则无法编译，此规则将跳过" : "",
				);
				createProperty(row, "正则表达式", rule.pattern || "", (value) => {
					const next = cloneSchema(
						editor.schema.fields.find((entry) => entry.id === selectedId)?.rules || [],
					);
					next[index].pattern = value;
					updateRules(next);
					invalid.textContent = isInvalidPattern(next[index]) ? "正则无法编译，此规则将跳过" : "";
				});
				row.append(invalid);
			}
			createProperty(row, "错误提示", rule.message || "", (value) => {
				const next = cloneSchema(
					editor.schema.fields.find((entry) => entry.id === selectedId)?.rules || [],
				);
				next[index].message = value;
				updateRules(next);
			});
			row.append(
				createTool(`删除规则 ${index + 1}`, () => {
					const next = cloneSchema(rules);
					next.splice(index, 1);
					updateRules(next, true);
				}),
			);
			properties.append(row);
		}
		properties.append(
			createTool("新增规则", () => {
				updateRules(
					[
						...rules,

						{
							type: "required",
							message: "请填写此字段",
						},
					],
					true,
				);
			}),
		);
	}
	function renderConditions(field: LowcodeField): void {
		properties.append(createElement("h4", "", "显示条件"));
		const visibility = cloneSchema(
			field.visibleWhen || {
				match: "all" as const,
				conditions: [],
			},
		);
		function updateConditions(conditions: LowcodeCondition[], redraw = false): void {
			visibility.conditions = cloneSchema(conditions);
			updateField({
				visibleWhen: {
					...visibility,
					conditions,
				},
			});
			if (redraw) {
				editor.refresh();
			}
		}
		createChoice(
			properties,
			"条件关系",
			visibility.match,
			[
				["all", "全部满足"],

				["any", "任一满足"],
			],
			(value) => {
				updateField({
					visibleWhen: {
						...visibility,
						match: value as "all" | "any",
					},
				});
				editor.refresh();
			},
		);
		for (let index = 0; index < visibility.conditions.length; index += 1) {
			const condition = visibility.conditions[index];
			const row = createElement("div", "ch-lc__rule");
			const choices = [["", "选择字段"]];
			for (const entry of schema.fields) {
				if (entry.id !== field.id) {
					choices.push([entry.name, entry.label]);
				}
			}
			createChoice(row, "联动字段", condition.field, choices, (value) => {
				const next = cloneSchema(visibility.conditions);
				next[index].field = value;
				updateConditions(next, true);
			});
			createChoice(
				row,
				"运算符",
				condition.operator,
				[
					["eq", "等于"],

					["ne", "不等于"],

					["contains", "包含"],

					["empty", "为空"],

					["notEmpty", "不为空"],
				],
				(value) => {
					const next = cloneSchema(visibility.conditions);
					next[index].operator = value as LowcodeCondition["operator"];
					updateConditions(next, true);
				},
			);
			createProperty(
				row,
				"条件值",
				typeof condition.value === "string"
					? condition.value
					: JSON.stringify(condition.value ?? ""),
				(value) => {
					const current =
						editor.schema.fields.find((entry) => entry.id === selectedId)?.visibleWhen
							?.conditions || [];
					const next = cloneSchema(current);
					let parsed: unknown = value;
					try {
						parsed = JSON.parse(value);
					} catch {
						parsed = value;
					}
					next[index].value = parsed;
					updateConditions(next);
				},
			);
			row.append(
				createTool(`删除条件 ${index + 1}`, () => {
					const next = cloneSchema(visibility.conditions);
					next.splice(index, 1);
					updateConditions(next, true);
				}),
			);
			properties.append(row);
		}
		properties.append(
			createTool("新增条件", () => {
				updateConditions(
					[
						...visibility.conditions,

						{
							field: "",
							operator: "eq",
							value: "",
						},
					],
					true,
				);
			}),
		);
	}

	renderProperties();

	return properties;
}
