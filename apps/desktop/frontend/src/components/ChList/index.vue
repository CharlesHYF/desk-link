<!--
列表，每行包含头像、标题、描述与右侧操作区
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<ul
		class="ch-list"
	>
		<li
			v-for="(item, itemIndex) in items"
			:key="item.id"
			class="ch-list__item"
			:style="{
				animationDelay: `${itemIndex * ITEM_STAGGER_MS}ms`,
			}"
		>
			<ChAvatar
				:name="item.title"
				:size="avatarSize"
			/>

			<div
				class="ch-list__main"
			>
				<b>
					{{ item.title }}
				</b>

				<span>
					{{ item.desc }}
				</span>
			</div>

			<slot
				name="extra"
				:item="item"
			>
			</slot>
		</li>
	</ul>
</template>

<script setup lang="ts">
import ChAvatar from "@/components/ChAvatar/index.vue";

import type { ListItem } from "@/types";

interface ListProps {
	items?: ListItem[];
	avatarSize?: number;
}

const ITEM_STAGGER_MS = 40;

withDefaults(defineProps<ListProps>(), {
	items: () => [],
	avatarSize: 36,
});
</script>
