<!--
官网导航，默认透明叠在首屏上并随滚动变为实色，居中菜单带悬停大菜单
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<ChNavbar
		:model-value="modelValue"
		:items="items"
		:variant="variant"
		:transparent="transparent"
		:sticky="sticky"
		:center="center"
		:scroll-target="scrollTarget"
		:scroll-offset="scrollOffset"
		@update:model-value="(value: string) => emit('update:modelValue', value)"
		@select="(item: NavItem) => emit('select', item)"
	>
		<template
			#brand
		>
			<slot
				name="brand"
			>
			</slot>
		</template>

		<template
			#actions
		>
			<slot
				name="actions"
			>
			</slot>
		</template>
	</ChNavbar>
</template>

<script setup lang="ts">
import ChNavbar from "@/components/ChNavbar/index.vue";

import type { NavItem } from "@/types";

interface SiteNavProps {
	modelValue?: string;
	items?: NavItem[];
	variant?: "line" | "pill";
	transparent?: boolean;
	sticky?: boolean;
	center?: boolean;
	scrollTarget?: string;
	scrollOffset?: number;
}

withDefaults(defineProps<SiteNavProps>(), {
	modelValue: undefined,
	items: () => [],
	variant: "line",
	transparent: true,
	sticky: true,
	center: true,
	scrollTarget: "parent",
	scrollOffset: 24,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	select: [item: NavItem];
}>();
</script>
