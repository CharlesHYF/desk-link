<!--
折叠面板的单个面板，展开时高度平滑过渡
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-collapse__item"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-collapse__head"
			:aria-expanded="isOpen"
			@click="toggleItem"
		>
			<span>
				<slot
					name="title"
				>
					{{ title }}
				</slot>
			</span>

			<span
				class="ch-collapse__arrow"
				v-html="ICONS.chev"
			>
			</span>
		</button>

		<div
			class="ch-collapse__body"
		>
			<div
				class="ch-collapse__inner"
			>
				<div
					class="ch-collapse__content"
				>
					<slot>
					</slot>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, inject, ref } from "vue";

import { COLLAPSE_CONTEXT_KEY } from "@/types";
import { ICONS } from "@/utils/icons";

import type { CollapseName } from "@/types";

interface CollapseItemProps {
	name?: CollapseName;
	title?: string;
}

const props = withDefaults(defineProps<CollapseItemProps>(), {
	name: "",
	title: "",
});

const context = inject(COLLAPSE_CONTEXT_KEY, null);
const isLocalOpen = ref(false);

const isOpen = computed(() => {
	if (context) {
		return context.isOpen(props.name);
	}

	return isLocalOpen.value;
});

/**
 * 切换展开状态，无父容器时自行维护
 */
function toggleItem(): void {
	if (context) {
		context.toggle(props.name);

		return;
	}

	isLocalOpen.value = !isLocalOpen.value;
}
</script>
