/**
 * 渲染可联动校验与提交的低代码表单
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema } from "@/utils/lowcode";
import { evaluateVisibility } from "@/utils/lowcode";
import { validateRules } from "@/utils/lowcode";
import { isDisplayField, formMaterialRegistry } from "@/utils/lowcode";
import { createElement } from "./dom";

import type {
	LowcodeValues,
	LowcodeMountControl,
	LowcodeRendererOptions,
	LowcodeControlInstance,
} from "@/types";
const FORM_COLUMNS = 6;
export function createFormRenderer(
	host: HTMLElement,
	initial: LowcodeRendererOptions,
	mountControl: LowcodeMountControl,
) {
	let options = initial;
	let values: LowcodeValues = {};
	const controls = new Map<string, LowcodeControlInstance>();
	const wrappers = new Map<string, HTMLElement>();
	const errors = new Map<string, LowcodeControlInstance>();
	const form = createElement("form", "ch-lc-form");
	host.append(form);
	function getDefaults(): LowcodeValues {
		const defaults: LowcodeValues = {};
		for (const field of options.schema.fields) {
			if (isDisplayField(field.type)) {
				continue;
			}
			let value: unknown = "";
			if (["checkbox", "multi-select", "upload", "date-range"].includes(field.type)) {
				value = [];
			}
			if (field.type === "switch") {
				value = false;
			}
			if (["rating", "slider"].includes(field.type)) {
				value = 0;
			}
			defaults[field.name] = field.defaultValue ?? value;
		}

		return cloneSchema({
			...defaults,
			...options.defaultValues,
		});
	}
	function updateVisibility(): void {
		for (const field of options.schema.fields) {
			const wrapper = wrappers.get(field.id);
			if (wrapper) {
				wrapper.hidden = !evaluateVisibility(field.visibleWhen, values);
			}
		}
	}
	function validateField(id: string): string {
		const field = options.schema.fields.find((entry) => entry.id === id);
		if (!field || isDisplayField(field.type) || !evaluateVisibility(field.visibleWhen, values)) {
			return "";
		}
		const message = validateRules(values[field.name], field.rules);
		const error = errors.get(id);
		if (error) {
			error.update(message);
			const errorHost = wrappers.get(id)?.querySelector<HTMLElement>(".ch-lc__error");
			if (errorHost) {
				errorHost.hidden = !message;
			}
		}
		wrappers.get(id)?.classList.toggle("is-error", Boolean(message));

		return message;
	}
	function changeValue(name: string, value: unknown): void {
		values = {
			...values,
			[name]: value,
		};
		updateVisibility();
		options.onValuesChange?.(cloneSchema(values));
	}
	function destroyControls(): void {
		for (const control of controls.values()) {
			control.destroy();
		}
		controls.clear();
		wrappers.clear();
		for (const error of errors.values()) {
			error.destroy();
		}
		errors.clear();
	}
	function renderForm(): void {
		destroyControls();
		form.replaceChildren();
		const settings = options.schema.settings;
		form.dataset.labelPosition = settings.labelPosition;
		form.dataset.size = settings.size;
		form.style.setProperty("--lc-label-width", `${settings.labelWidth || 100}px`);
		const grid = createElement("div", "ch-lc-form__grid");
		form.append(grid);
		for (const field of options.schema.fields) {
			const wrapper = createElement("div", "ch-lc-form__field");
			wrapper.dataset.field = field.name;
			wrapper.style.gridColumn = `span ${Math.round((field.span || 1) * FORM_COLUMNS)}`;
			wrappers.set(field.id, wrapper);
			grid.append(wrapper);
			if (isDisplayField(field.type)) {
				wrapper.append(
					createElement(
						field.type === "heading" ? "h3" : "div",
						`ch-lc-form__${field.type}`,
						field.type === "divider" ? "" : field.label,
					),
				);
				continue;
			}
			const label = createElement("div", "ch-lc-form__label", field.label);
			wrapper.append(label);
			const content = createElement("div", "ch-lc-form__content");
			const controlHost = createElement("div", "ch-lc-form__control");
			content.append(controlHost);
			wrapper.append(content);
			controls.set(
				field.id,
				(
					formMaterialRegistry.getMaterial(field.type)?.render ||
					((target, node, context) =>
						context.mountControl(target, node as typeof field, context.value, context.onChange))
				)(controlHost, field, {
					value: values[field.name],
					onChange(value) {
						changeValue(field.name, value);
					},
					mountControl,
				}),
			);
			const error = createElement("div", "ch-lc__error");
			error.setAttribute("role", "alert");
			errors.set(
				field.id,
				mountControl(
					error,
					{
						id: `error_${field.id}`,
						type: "alert",
						name: "",
						label: "",
						props: {
							type: "danger",
						},
					},
					"",
					() => {},
				),
			);
			error.hidden = true;
			content.append(createElement("small", "ch-lc-form__help", field.help || ""), error);
			wrapper.addEventListener("focusout", () => {
				validateField(field.id);
			});
			controlHost.addEventListener("focusin", () => {
				for (const input of controlHost.querySelectorAll("input, textarea")) {
					input.setAttribute("aria-label", field.label);
				}
			});
		}
		const actions = createElement("div", "ch-lc-form__actions");
		function appendAction(label: string, action: () => void, variant: string): void {
			const actionHost = createElement("div");
			actions.append(actionHost);
			controls.set(
				`action_${label}`,
				mountControl(
					actionHost,
					{
						id: label,
						name: label,
						type: "button",
						label,
						props: {
							label,
							title: label,
							"aria-label": label,
							variant,
						},
					},
					"",
					action,
				),
			);
		}
		appendAction(
			settings.submitText || "提交",
			() => {
				submitForm();
			},
			"primary",
		);
		if (settings.showReset) {
			appendAction(
				"重置",
				() => {
					resetForm();
				},
				"ghost",
			);
		}
		form.append(actions);
		updateVisibility();
	}
	function resetForm(): void {
		values = getDefaults();
		renderForm();
		options.onReset?.();
		options.onValuesChange?.(cloneSchema(values));
	}
	function submitForm(): LowcodeValues | null {
		let hasErrors = false;
		const submitted: LowcodeValues = {};
		for (const field of options.schema.fields) {
			if (isDisplayField(field.type) || !evaluateVisibility(field.visibleWhen, values)) {
				continue;
			}
			if (validateField(field.id)) {
				hasErrors = true;
			}
			submitted[field.name] = values[field.name];
		}
		if (hasErrors) {
			form.querySelector<HTMLElement>(".is-error input, .is-error button")?.focus();

			return null;
		}
		options.onSubmit?.(cloneSchema(submitted));

		return submitted;
	}
	form.onsubmit = (event) => {
		event.preventDefault();
		submitForm();
	};
	values = getDefaults();
	renderForm();

	return {
		update(next: LowcodeRendererOptions): void {
			options = next;
			values = getDefaults();
			renderForm();
		},
		getValues(): LowcodeValues {
			return cloneSchema(values);
		},
		submit: submitForm,
		reset: resetForm,
		destroy(): void {
			destroyControls();
			form.remove();
		},
	};
}
