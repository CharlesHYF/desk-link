<!--
时间线，按时间顺序依次浮现事件节点
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<ul
		class="ch-timeline"
	>
		<li
			v-for="(item, itemIndex) in items"
			:key="item.title"
			class="ch-timeline__item"
			:class="{
				'is-active': item.isActive,
			}"
			:style="{
				animationDelay: `${itemIndex * ITEM_STAGGER_MS}ms`,
			}"
		>
			<span
				class="ch-timeline__dot"
			>
			</span>

			<div
				class="ch-timeline__body"
			>
				<b>
					{{ item.title }}
				</b>

				<small>
					{{ item.time }}
				</small>

				<p>
					{{ item.content }}
				</p>
			</div>
		</li>
	</ul>
</template>

<script setup lang="ts">
import type { TimelineItem } from "@/types";

interface TimelineProps {
	items?: TimelineItem[];
}

const ITEM_STAGGER_MS = 60;

withDefaults(defineProps<TimelineProps>(), {
	items: () => [],
});
</script>
