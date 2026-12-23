<!--
差异表格单元格的值，标签列显示色点标签，文本列超长时省略
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<span
		v-if="column.type === 'tag'"
		class="ch-diff-table__tag"
		:class="className"
		:title="text"
	>
		<span
			class="ch-diff-table__dot"
			:style="{
				'--diff-table-dot': color,
			}"
		>
		</span>

		<span
			class="ch-diff-table__tag-text"
		>
			{{ text }}
		</span>
	</span>

	<span
		v-else
		class="ch-diff-table__text"
		:class="className"
		:title="text"
	>
		{{ text }}
	</span>
</template>

<script setup lang="ts">
import { computed } from "vue";

import type { DiffTableCellValue, DiffTableColumn } from "@/types";

interface DiffTableValueProps {
	column: DiffTableColumn;
	value?: DiffTableCellValue;
	className?: string;
}

const props = withDefaults(defineProps<DiffTableValueProps>(), {
	value: undefined,
	className: "",
});

const text = computed(() => {
	if (props.value === undefined || props.value === null) {
		return "";
	}

	return typeof props.value === "string" ? props.value : props.value.text;
});

const color = computed(() => (props.value && typeof props.value !== "string" ? props.value.color : undefined));
</script>
