<!--
头像组，超出数量时显示剩余人数
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-avatar-group"
		:style="{
			'--s': `${size}px`,
		}"
	>
		<ChAvatar
			v-for="(member, memberIndex) in visibleMembers"
			:key="memberIndex"
			:name="member.name"
			:src="member.src"
			:size="size"
		/>

		<span
			v-if="items.length > max"
			class="ch-avatar is-more"
		>
			+{{ items.length - max }}
		</span>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import ChAvatar from "@/components/ChAvatar/index.vue";

interface AvatarMember {
	name: string;
	src?: string;
}

interface AvatarGroupProps {
	items?: AvatarMember[];
	max?: number;
	size?: number;
}

const props = withDefaults(defineProps<AvatarGroupProps>(), {
	items: () => [],
	max: 5,
	size: 36,
});

const visibleMembers = computed(() => props.items.slice(0, props.max));
</script>
