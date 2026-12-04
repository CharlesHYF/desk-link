<!--
渲染页面结构并处理变量动作
创建日期：2026-10-15
修改日期：2026-12-04
-->
<script lang="ts">
import { defineComponent, ref, watch } from "vue";
import { getPageVariables, createPageSchema } from "@/utils/lowcode";
import { ui } from "@/components/ChFormDesigner/framework";
import ChFormRenderer from "@/components/ChFormRenderer/index.vue";
import { renderPageNode } from "./render";
import type { PropType } from "vue";
import type { LowcodePageSchema } from "@/types";
export default defineComponent({
	props: { schema: { type: Object as PropType<LowcodePageSchema>, default: createPageSchema } },
	emits: ["action"],
	setup(props, { emit }) {
		const values = ref(getPageVariables(props.schema));
		const tabs = ref<Record<string, string>>({});
		watch(
			() => JSON.stringify(props.schema),
			() => {
				values.value = getPageVariables(props.schema);
				tabs.value = {};
			},
		);

		return () =>
			ui("div", { className: "ch-page-renderer" }, [
				renderPageNode(
					props.schema.root,
					{
						values: values.value,
						tabs: tabs.value,
						selectTab: (id, value) => {
							tabs.value = { ...tabs.value, [id]: value };
						},
						setVariable: (variable, value) => {
							if (Object.hasOwn(values.value, variable)) {
								values.value = { ...values.value, [variable]: value };
								emit("action", { type: "setVariable", variable, value });
							}
						},
						form: (schema) => ui(ChFormRenderer, { schema }),
					},
					true,
				),
			]);
	},
});
</script>
