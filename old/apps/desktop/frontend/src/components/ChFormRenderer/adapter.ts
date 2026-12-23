/**
 * 挂载 Vue 表单字段使用的 CH UI 控件
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { h, render } from "vue";
import ChInput from "@/components/ChInput/index.vue";
import ChTextarea from "@/components/ChTextarea/index.vue";
import ChSelect from "@/components/ChSelect/index.vue";
import ChRadioGroup from "@/components/ChRadioGroup/index.vue";
import ChCheckbox from "@/components/ChCheckbox/index.vue";
import ChSwitch from "@/components/ChSwitch/index.vue";
import ChDatePicker from "@/components/ChDatePicker/index.vue";
import ChTimePicker from "@/components/ChTimePicker/index.vue";
import ChRating from "@/components/ChRating/index.vue";
import ChSlider from "@/components/ChSlider/index.vue";
import ChUpload from "@/components/ChUpload/index.vue";

import ChButton from "@/components/ChButton/index.vue";
import ChAlert from "@/components/ChAlert/index.vue";
import ChTag from "@/components/ChTag/index.vue";

import { createControlAdapter } from "./control";

import type { Component } from "vue";
const COMPONENTS: Record<string, Component> = {
	button: ChButton,
	alert: ChAlert,
	tag: ChTag,
	input: ChInput,
	textarea: ChTextarea,
	select: ChSelect,
	"radio-group": ChRadioGroup,
	checkbox: ChCheckbox,
	switch: ChSwitch,
	"date-picker": ChDatePicker,
	"time-picker": ChTimePicker,
	rating: ChRating,
	slider: ChSlider,
	upload: ChUpload,
};
export const mountLowcodeControl = createControlAdapter(
	(host, type, props, initialValue, onChange) => {
		function renderValue(value: unknown): void {
			const properties: Record<string, unknown> = {
				...props,
			};
			if (["input", "textarea", "date-picker", "time-picker"].includes(type)) {
				value = String(value ?? "");
			}
			properties.modelValue = value;
			properties["onUpdate:modelValue"] = (next: unknown) => {
				renderValue(next);
				onChange(next);
			};
			if (type === "button") {
				properties.onClick = onChange;
			}
			if (type === "alert") {
				properties.title = String(value ?? "");
			}
			render(
				h(COMPONENTS[type], properties, () => String(props.label || "")),
				host,
			);
		}
		renderValue(initialValue);

		return {
			update: renderValue,
			destroy(): void {
				render(null, host);
			},
		};
	},
);
