<!--
空状态，展示图标、标题、说明与可选操作
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-empty"
	>
		<span
			class="ch-empty__icon"
			v-html="icon || ICONS.empty"
		>
		</span>

		<b>
			{{ title }}
		</b>

		<span
			v-if="description"
		>
			{{ description }}
		</span>

		<slot>
		</slot>
	</div>
</template>

<script setup lang="ts">
import { ICONS } from "@/utils/icons";

interface EmptyProps {
	title?: string;
	description?: string;
	icon?: string;
}

withDefaults(defineProps<EmptyProps>(), {
	title: "暂无数据",
	description: "",
	icon: "",
});
</script>
