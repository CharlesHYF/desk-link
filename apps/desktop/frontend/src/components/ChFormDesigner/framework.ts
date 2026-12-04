/**
 * 适配 Vue 设计器子组件与字段预览
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { h, defineComponent, onMounted, onBeforeUnmount, ref, watch } from "vue";
import ChButton from "@/components/ChButton/index.vue";
import ChInput from "@/components/ChInput/index.vue";
import ChTextarea from "@/components/ChTextarea/index.vue";
import ChSelect from "@/components/ChSelect/index.vue";
import ChSwitch from "@/components/ChSwitch/index.vue";
import ChTabs from "@/components/ChTabs/index.vue";
import ChCollapse from "@/components/ChCollapse/index.vue";
import ChCollapseItem from "@/components/ChCollapseItem/index.vue";
import ChDrawer from "@/components/ChDrawer/index.vue";
import ChModal from "@/components/ChModal/index.vue";
import ChTooltip from "@/components/ChTooltip/index.vue";
import ChEmpty from "@/components/ChEmpty/index.vue";
import ChTag from "@/components/ChTag/index.vue";
import ChAlert from "@/components/ChAlert/index.vue";
import ChFormRenderer from "@/components/ChFormRenderer/index.vue";
import { mountLowcodeControl } from "@/components/ChFormRenderer/adapter";
import ChCard from "@/components/ChCard/index.vue";
import ChTable from "@/components/ChTable/index.vue";
import ChStatistic from "@/components/ChStatistic/index.vue";
import ChProgress from "@/components/ChProgress/index.vue";
import ChDescriptions from "@/components/ChDescriptions/index.vue";
import ChBadge from "@/components/ChBadge/index.vue";
import ChAvatar from "@/components/ChAvatar/index.vue";
import ChImage from "@/components/ChImage/index.vue";
import { ICONS } from "@/utils/icons";

import type { VNodeChild, Component, PropType } from "vue";
import type { LowcodeField, LowcodeControlInstance } from "@/types";
export { ICONS };
export const FormPreview = ChFormRenderer;
export type UiNode = VNodeChild;
const COMPONENTS: Record<string, Component> = {
	ChCard,
	ChTable,
	ChStatistic,
	ChProgress,
	ChDescriptions,
	ChBadge,
	ChAvatar,
	ChImage,
	ChButton,
	ChInput,
	ChTextarea,
	ChSelect,
	ChSwitch,
	ChTabs,
	ChCollapse,
	ChCollapseItem,
	ChDrawer,
	ChModal,
	ChTooltip,
	ChEmpty,
	ChTag,
	ChAlert,
};
export function ui(
	component: string | Component | ((props: never) => UiNode),
	props: Record<string, unknown> = {},
	children: UiNode[] = [],
): UiNode {
	const properties = {
		...props,
	};
	const isPrimitive = typeof component === "string" && Boolean(COMPONENTS[component]);
	const target = typeof component === "string" ? COMPONENTS[component] || component : component;
	if (properties.className !== undefined) {
		properties.class = properties.className;
	}
	delete properties.className;
	if (properties.html) {
		properties.innerHTML = properties.html;
		delete properties.html;
	}
	if (component === "ChDescriptions" && Array.isArray(properties.items)) {
		const entries = [];
		for (const entry of properties.items) {
			entries.push({
				label: entry[0],
				value: entry[1],
			});
		}
		properties.items = entries;
	}
	if (isPrimitive) {
		if (
			"value" in properties &&
			![
				"ChStatistic",

				"ChProgress",

				"ChBadge",
			].includes(String(component))
		) {
			properties.modelValue = properties.value;
			delete properties.value;
		}
		if ("checked" in properties) {
			properties.modelValue = properties.checked;
			delete properties.checked;
		}
		if ("defaultValue" in properties) {
			properties.modelValue = properties.defaultValue;
			delete properties.defaultValue;
		}
		if ("open" in properties) {
			properties.modelValue = properties.open;
			delete properties.open;
		}
		if (properties.onChange) {
			properties["onUpdate:modelValue"] = properties.onChange;
			delete properties.onChange;
		}
	}
	if (
		component === "ChInput" ||
		((component === "ChTabs" || component === "ChCollapse") && props.label)
	) {
		const updateInput = (node: { el: HTMLElement }) => {
			const input = node.el.querySelector("input");
			for (const button of node.el.querySelectorAll("button")) {
				const label = button.textContent?.trim() || String(props.label || "");
				button.title = label;
				button.setAttribute("aria-label", label);
			}

			for (const attribute of [
				"min",

				"max",
			]) {
				if (input && props[attribute] !== undefined) {
					input.setAttribute(attribute, String(props[attribute]));
				}
			}
		};
		properties.onVnodeMounted = updateInput;
		properties.onVnodeUpdated = updateInput;
	}

	return h(
		target as Component,
		properties,
		typeof target === "string"
			? children
			: {
				default: () => children,
			},
	);
}
export const FieldPreview = defineComponent({
	props: {
		field: {
			type: Object as PropType<LowcodeField>,
			required: true,
		},
	},
	setup(props) {
		const host = ref<HTMLElement | null>(null);
		let instance: LowcodeControlInstance | null = null;
		function mountField(): void {
			instance?.destroy();
			instance = null;
			if (host.value && !["text", "heading", "divider"].includes(props.field.type)) {
				instance = mountLowcodeControl(
					host.value,
					props.field,
					props.field.defaultValue ?? "",
					() => {},
				);
			}
		}
		onMounted(mountField);
		watch(() => JSON.stringify(props.field), mountField);
		onBeforeUnmount(() => {
			instance?.destroy();
		});

		return () => {
			if (props.field.type === "divider") {
				return h(ChTag, {}, () => "分割线");
			}
			if (props.field.type === "text" || props.field.type === "heading") {
				return h(ChTag, {}, () => props.field.label);
			}

			return h("div", {
				ref: host,
			});
		};
	},
});
