<!--
头像，显示图片或姓名首字，背景色由姓名稳定计算
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-avatar"
		:class="{
			'is-more': isMore,
		}"
		:style="avatarStyle"
		:title="name"
	>
		<img
			v-if="src"
			:src="src"
			:alt="name"
		/>

		<template
			v-else
		>
			{{ initial }}
		</template>
	</span>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { hashColor } from "@/utils/color";

interface AvatarProps {
	name?: string;
	src?: string;
	size?: number;
	color?: string;
	text?: string;
	isMore?: boolean;
}

const props = withDefaults(defineProps<AvatarProps>(), {
	name: "",
	size: 36,
});

const avatarStyle = computed(() => {
	return {
		"--s": `${props.size}px`,
		"--c": props.color || hashColor(props.name),
	};
});

const initial = computed(() => {
	if (props.text) {
		return props.text;
	}

	return (props.name || "?").slice(0, 1).toUpperCase();
});
</script>
