<!--
描述列表，按列数排列字段名与字段值，可带边框
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<dl
		class="ch-desc"
		:class="{
			'is-bordered': bordered,
		}"
		:style="{
			'--cols': columns,
		}"
	>
		<div
			v-for="item in items"
			:key="item.label"
			class="ch-desc__item"
		>
			<dt>
				{{ item.label }}
			</dt>

			<dd>
				{{ item.value }}
			</dd>
		</div>
	</dl>
</template>

<script setup lang="ts">
import type { DescriptionItem } from "@/types";

interface DescriptionsProps {
	items?: DescriptionItem[];
	columns?: number;
	bordered?: boolean;
}

withDefaults(defineProps<DescriptionsProps>(), {
	items: () => [],
	columns: 3,
});
</script>
