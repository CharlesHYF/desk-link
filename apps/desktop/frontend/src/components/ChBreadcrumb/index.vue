<!--
面包屑，超长路径时折叠中间项，点击省略号展开
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<nav
		class="ch-crumbs"
		aria-label="面包屑"
	>
		<TransitionGroup
			name="ch-crumb"
		>
			<span
				v-for="(crumb, crumbIndex) in visibleCrumbs"
				:key="crumb.key"
				class="ch-crumb"
				:style="{
					animationDelay: `${crumbIndex * CRUMB_STAGGER_MS}ms`,
				}"
			>
				<span
					v-if="crumbIndex > 0"
					class="ch-crumb__sep"
					v-html="ICONS.right"
				>
				</span>

				<button
					v-if="crumb.isMore"
					type="button"
					aria-label="展开全部"
					@click="isExpanded = true"
				>
					…
				</button>

				<span
					v-else-if="crumbIndex === visibleCrumbs.length - 1"
					class="ch-crumb__cur"
					aria-current="page"
				>
					{{ crumb.label }}
				</span>

				<a
					v-else
					:href="crumb.href || '#'"
					@click="selectCrumb($event, crumb)"
				>
					{{ crumb.label }}
				</a>
			</span>
		</TransitionGroup>
	</nav>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { ICONS } from "@/utils/icons";

import type { BreadcrumbItem, BreadcrumbSource } from "@/types";

interface BreadcrumbProps {
	items?: BreadcrumbSource[];
	maxItems?: number;
}

interface CrumbView extends BreadcrumbItem {
	key: string;
	index: number;
	isMore: boolean;
}

const CRUMB_STAGGER_MS = 40;

const props = withDefaults(defineProps<BreadcrumbProps>(), {
	items: () => [],
	maxItems: 0,
});

const emit = defineEmits<{
	select: [crumb: BreadcrumbItem, index: number];
}>();

const isExpanded = ref(false);

const allCrumbs = computed<CrumbView[]>(() => {
	const crumbs: CrumbView[] = [];

	for (const [index, source] of props.items.entries()) {
		const item: BreadcrumbItem = typeof source === "string" ? {
			label: source,
		} : source;
		crumbs.push({
			...item,
			key: `${index}-${item.label}`,
			index,
			isMore: false,
		});
	}

	return crumbs;
});

const visibleCrumbs = computed<CrumbView[]>(() => {
	const crumbs = allCrumbs.value;

	if (!props.maxItems || isExpanded.value || crumbs.length <= props.maxItems) {
		return crumbs;
	}

	const tail = crumbs.slice(crumbs.length - (props.maxItems - 1));

	return [
		crumbs[0],

		{
			label: "…",
			key: "more",
			index: -1,
			isMore: true,
		},

		...tail,
	];
});

watch(() => props.items.length, () => {
	isExpanded.value = false;
});

/**
 * 点击面包屑项，没有链接时阻止跳转并派发选择事件
 * @param event 点击事件
 * @param crumb 面包屑项
 */
function selectCrumb(event: MouseEvent, crumb: CrumbView): void {
	if (!crumb.href) {
		event.preventDefault();
	}

	emit("select", {
		label: crumb.label,
		href: crumb.href,
	}, crumb.index);
}
</script>
