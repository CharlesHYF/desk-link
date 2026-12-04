/**
 * 适配各字段类型的 CH UI 控件与值转换
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { createElement } from "./dom";

import type { LowcodeOption, LowcodeControlInstance, LowcodeMountControl } from "@/types";
export type LowcodeMountAtom = (
	host: HTMLElement,
	type: string,
	props: Record<string, unknown>,
	value: unknown,
	onChange: (value: unknown) => void,
) => LowcodeControlInstance;
export function createControlAdapter(mountAtom: LowcodeMountAtom): LowcodeMountControl {
	return (host, field, initialValue, onChange) => {
		const controls: LowcodeControlInstance[] = [];
		let current = initialValue;
		if (current === "" || current === undefined) {
			if (["checkbox", "multi-select", "upload", "date-range"].includes(field.type)) {
				current = [];
			}
			if (["rating", "slider"].includes(field.type)) {
				current = 0;
			}
			if (field.type === "switch") {
				current = false;
			}
		}
		const props = {
			...field.props,
			disabled: Boolean(field.props.disabled || field.props.readOnly),
			readonly: Boolean(field.props.readOnly),
			readOnly: Boolean(field.props.readOnly),
		};
		function mount(
			type: string,
			value: unknown,
			changed: (value: unknown) => void,
			extra: Record<string, unknown> = {},
		): void {
			const child = createElement("div", "ch-lc-control");
			host.append(child);
			controls.push(
				mountAtom(
					child,
					type,
					{
						...props,
						...extra,
					},
					value,
					changed,
				),
			);
		}
		function commit(value: unknown): void {
			current = value;
			onChange(value);
		}
		if (field.type === "checkbox") {
			const options = (field.props.options || []) as LowcodeOption[];
			for (const option of options) {
				const label = createElement("div", "ch-lc-control__option");
				label.append(createElement("span", "", option.label));
				host.append(label);
				const child = createElement("div");
				label.prepend(child);
				controls.push(
					mountAtom(
						child,
						"checkbox",
						props,
						Array.isArray(current) && current.includes(option.value),
						(checked) => {
							const next: unknown[] = [];
							if (Array.isArray(current)) {
								for (const entry of current) {
									if (entry !== option.value) {
										next.push(entry);
									}
								}
							}
							if (checked) {
								next.push(option.value);
							}
							commit(next);
						},
					),
				);
			}
		} else if (field.type === "date-range") {
			for (let index = 0; index < 2; index += 1) {
				mount(
					"date-picker",
					Array.isArray(current) ? current[index] || "" : "",
					(value) => {
						const next = Array.isArray(current) ? [...current] : ["", ""];
						next[index] = value;
						commit(next);
					},
					{
						placeholder: index ? "结束日期" : "开始日期",
					},
				);
			}
		} else {
			let type = field.type;
			const extras: Record<string, unknown> = {};
			if (["input", "number", "password"].includes(type)) {
				extras.type = type === "input" ? "text" : type;
				type = "input";
			}
			if (["select", "multi-select"].includes(type)) {
				extras.multiple = type === "multi-select";
				type = "select";
			}
			if (type === "radio") {
				type = "radio-group";
			}
			if (type === "date") {
				type = "date-picker";
			}
			if (type === "time") {
				type = "time-picker";
			}
			if (
				[
					"input",

					"textarea",

					"select",

					"radio-group",

					"switch",

					"date-picker",

					"time-picker",

					"rating",

					"slider",

					"upload",

					"button",

					"alert",

					"tag",
				].includes(type)
			) {
				mount(
					type,
					current,
					(value) => {
						commit(field.type === "number" && value !== "" ? Number(value) : value);
					},
					extras,
				);
			} else {
				host.append(createElement("div", "ch-lc__unknown", `未知字段类型：${field.type}`));
			}
		}

		return {
			update(value: unknown): void {
				current = value;
				for (let index = 0; index < controls.length; index += 1) {
					let next = value;
					if (field.type === "checkbox") {
						const options = field.props.options as LowcodeOption[];
						next = Array.isArray(value) && value.includes(options[index].value);
					}
					if (field.type === "date-range") {
						next = Array.isArray(value) ? value[index] : "";
					}
					controls[index].update(next);
				}
			},
			destroy(): void {
				for (const control of controls) {
					control.destroy();
				}
				host.replaceChildren();
			},
		};
	};
}
